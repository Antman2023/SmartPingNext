package http

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"smartping/src/g"
	"smartping/src/nettools"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

const maxPingRangeMinutes = 31 * 24 * 60

const (
	maxPasswordFormBytes  = 64 << 10
	maxConfigFormBytes    = 16 << 20
	apiCacheControl       = "no-store"
	passwordFailureLimit  = 5
	passwordFailureWindow = 5 * time.Minute
	maxPasswordClients    = 4096
	maxToolClients        = 4096
	maxConcurrentTools    = 16
)

type passwordAttempt struct {
	failures    int
	windowStart time.Time
}

type passwordAttemptTracker struct {
	mu       sync.Mutex
	attempts map[string]passwordAttempt
}

var configPasswordAttempts = newPasswordAttemptTracker()
var toolRequestSlots = make(chan struct{}, maxConcurrentTools)

func newPasswordAttemptTracker() *passwordAttemptTracker {
	return &passwordAttemptTracker{attempts: make(map[string]passwordAttempt)}
}

func RenderJson(w http.ResponseWriter, v any) {
	renderJSONWithStatus(w, v, http.StatusOK)
}

func renderJSONContext(ctx context.Context, w http.ResponseWriter, v any) {
	renderJSONWithStatusContext(ctx, w, v, http.StatusOK)
}

func renderJSONWithStatus(w http.ResponseWriter, v any, status int) {
	renderJSONWithStatusContext(context.Background(), w, v, status)
}

func renderJSONWithStatusContext(ctx context.Context, w http.ResponseWriter, v any, status int) {
	if err := ctx.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	bs, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The standard encoder cannot be interrupted. Discard its result if the
	// request ended during encoding, before committing success headers or bytes.
	if err := ctx.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := writeJSONResponse(w, bs, status); err != nil {
		logrus.Debug("[func:RenderJson] Write response: ", err)
	}
}

func writeJSONResponse(w http.ResponseWriter, body []byte, status int) error {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, err := w.Write(body)
	return err
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	return false
}

func passwordMatches(submitted, expected string) bool {
	submittedDigest := sha256.Sum256([]byte(submitted))
	expectedDigest := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(submittedDigest[:], expectedDigest[:]) == 1
}

func (t *passwordAttemptTracker) verify(remoteAddr, submitted, expected string, submittedPresent bool, now time.Time) (bool, time.Duration) {
	clientKey := parseRemoteIP(remoteAddr)
	if clientKey == "" {
		clientKey = strings.TrimSpace(remoteAddr)
	}
	if clientKey == "" {
		clientKey = "unknown"
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	attempt, exists := t.attempts[clientKey]
	if exists && (now.Before(attempt.windowStart) || !now.Before(attempt.windowStart.Add(passwordFailureWindow))) {
		delete(t.attempts, clientKey)
		attempt = passwordAttempt{}
		exists = false
	}
	if exists && attempt.failures >= passwordFailureLimit {
		return false, attempt.windowStart.Add(passwordFailureWindow).Sub(now)
	}
	if submittedPresent && passwordMatches(submitted, expected) {
		delete(t.attempts, clientKey)
		return true, 0
	}

	if !exists {
		t.makeRoomForClient()
		attempt.windowStart = now
	}
	attempt.failures++
	t.attempts[clientKey] = attempt
	if attempt.failures >= passwordFailureLimit {
		return false, attempt.windowStart.Add(passwordFailureWindow).Sub(now)
	}
	return false, 0
}

func (t *passwordAttemptTracker) makeRoomForClient() {
	if len(t.attempts) < maxPasswordClients {
		return
	}
	oldestKey := ""
	var oldestStart time.Time
	for key, attempt := range t.attempts {
		if oldestKey == "" || attempt.windowStart.Before(oldestStart) {
			oldestKey = key
			oldestStart = attempt.windowStart
		}
	}
	delete(t.attempts, oldestKey)
}

func withResponseHeaders(next http.Handler) http.Handler {
	if next == nil {
		next = http.DefaultServeMux
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", apiCacheControl)
			w.Header().Set("Pragma", "no-cache")
		}
		if isForbiddenCrossOriginRequest(r) {
			http.Error(w, "Cross-Origin Request Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isForbiddenCrossOriginRequest(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") &&
		strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}
	originURL, err := url.Parse(origin)
	if err != nil || originURL.Host == "" || originURL.User != nil {
		return true
	}
	return !strings.EqualFold(originURL.Host, r.Host)
}

func parseFormLimited(w http.ResponseWriter, r *http.Request, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseForm(); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "Request Body Too Large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "Invalid Form Data", http.StatusBadRequest)
		}
		return false
	}
	return true
}

func AuthUserIp(RemoteAddr string) bool {
	g.AuthIpLock.RLock()
	defer g.AuthIpLock.RUnlock()
	if len(g.AuthUserIpMap) == 0 {
		return true
	}

	ip := parseRemoteIP(RemoteAddr)
	if ip == "" {
		return false
	}

	if _, ok := g.AuthUserIpMap[ip]; ok {
		return true
	}
	return false
}

func AuthAgentIp(RemoteAddr string, drt bool) bool {
	g.AuthIpLock.RLock()
	defer g.AuthIpLock.RUnlock()
	if drt {
		if len(g.AuthUserIpMap) == 0 {
			return true
		}
	}
	if len(g.AuthAgentIpMap) == 0 {
		return true
	}

	ip := parseRemoteIP(RemoteAddr)
	if ip == "" {
		return false
	}

	if _, ok := g.AuthAgentIpMap[ip]; ok {
		return true
	}
	return false
}

func parseRemoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}

	host = strings.Trim(host, "[]")
	if host == "" {
		return ""
	}

	parsed := net.ParseIP(host)
	if parsed == nil {
		return host
	}

	if v4 := parsed.To4(); v4 != nil {
		return v4.String()
	}
	return parsed.String()
}

func normalizeToolTarget(rawTarget string) (string, error) {
	target := strings.TrimSpace(rawTarget)
	if target == "" {
		return "", errors.New("target empty")
	}

	if parsedIP := net.ParseIP(strings.Trim(target, "[]")); parsedIP != nil {
		return parsedIP.String(), nil
	}

	parseTarget := target
	if !strings.Contains(target, "://") {
		parseTarget = "//" + target
	}
	parsedURL, err := url.Parse(parseTarget)
	if err != nil {
		return "", errors.New("invalid target")
	}
	if parsedURL.Scheme != "" && parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return "", errors.New("invalid target")
	}

	host := strings.TrimSuffix(parsedURL.Hostname(), ".")
	if host == "" {
		return "", errors.New("invalid target")
	}
	return host, nil
}

func resolveToolIPAddr(target string) (*net.IPAddr, error) {
	return resolveToolIPAddrContext(context.Background(), target)
}

func resolveToolIPAddrContext(ctx context.Context, target string) (*net.IPAddr, error) {
	return resolveToolFamily(ctx, target, "")
}

func resolveToolFamily(ctx context.Context, target, family string) (*net.IPAddr, error) {
	resolve := nettools.ResolveIPContext
	switch family {
	case "v4":
		resolve = nettools.ResolveIPv4Context
	case "v6":
		resolve = nettools.ResolveIPv6Context
	case "", "auto":
	default:
		return nil, errors.New("invalid target family")
	}
	ipaddr, err := resolve(ctx, target)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, errors.New("unable to resolve destination host")
	}
	return ipaddr, nil
}

func resolvePingTimeRange(values url.Values, now time.Time, location *time.Location) (time.Time, time.Time, error) {
	if location == nil {
		location = time.Local
	}
	end := now.In(location).Truncate(time.Minute)
	start := end.Add(-6 * time.Hour)
	startRaw, hasStart := values["starttime"]
	endRaw, hasEnd := values["endtime"]
	if !hasStart && !hasEnd {
		return start, end, nil
	}
	if !hasStart || !hasEnd || len(startRaw) != 1 || len(endRaw) != 1 || startRaw[0] == "" || endRaw[0] == "" {
		return time.Time{}, time.Time{}, errors.New("Invalid Time Range!")
	}

	parsedStart, err := parseQueryMinuteInLocation(startRaw[0], location)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("Invalid Time Range!")
	}
	parsedEnd, err := parseQueryMinuteInLocation(endRaw[0], location)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("Invalid Time Range!")
	}
	delta := parsedEnd.Unix() - parsedStart.Unix()
	if delta < 0 || delta > int64(maxPingRangeMinutes*60) {
		return time.Time{}, time.Time{}, errors.New("Invalid Time Range!")
	}
	return parsedStart, parsedEnd, nil
}

func resolveMappingDataKey(values url.Values, now time.Time, location *time.Location) (string, error) {
	if location == nil {
		location = time.Local
	}
	defaultKey := now.In(location).Add(-time.Minute).Format("2006-01-02 15:04")
	raw, exists := values["d"]
	if !exists {
		return defaultKey, nil
	}
	if len(raw) != 1 || raw[0] == "" {
		return "", errors.New("Invalid Mapping Time!")
	}
	parsed, err := parseQueryMinuteInLocation(raw[0], location)
	if err != nil {
		return "", errors.New("Invalid Mapping Time!")
	}
	return parsed.Format("2006-01-02 15:04"), nil
}

func parseQueryMinuteInLocation(value string, location *time.Location) (time.Time, error) {
	const layout = "2006-01-02 15:04"
	// Parse the civil fields independently of timezone transitions. This keeps
	// accepted spellings (such as a single-digit hour) while checking that the
	// requested local minute was not silently moved across a clock gap.
	civil, err := time.Parse(layout, value)
	if err != nil {
		return time.Time{}, err
	}
	parsed, err := time.ParseInLocation(layout, value, location)
	if err != nil {
		return time.Time{}, err
	}
	if parsed.Format(layout) != civil.Format(layout) {
		return time.Time{}, errors.New("Nonexistent Local Query Time!")
	}
	return parsed, nil
}

func completedPingTimelineSize(lastcheck []string, populated []bool, now time.Time, location *time.Location) int {
	size := len(lastcheck)
	if size == 0 || len(populated) < size {
		return size
	}
	if location == nil {
		location = time.Local
	}
	currentMinute := now.In(location).Format("2006-01-02 15:04")
	if lastcheck[size-1] == currentMinute && !populated[size-1] {
		return size - 1
	}
	return size
}

func allowToolRequest(remoteAddr string, now int, limit int) bool {
	if limit <= 0 {
		return true
	}

	clientKey := parseRemoteIP(remoteAddr)
	if clientKey == "" {
		clientKey = remoteAddr
	}
	retention := limit
	if retention < 60 {
		retention = 60
	}

	g.ToolLimitLock.Lock()
	defer g.ToolLimitLock.Unlock()
	if g.ToolLimit == nil {
		g.ToolLimit = make(map[string]int)
	}
	for key, lastSeen := range g.ToolLimit {
		if now < lastSeen || now-lastSeen > retention {
			delete(g.ToolLimit, key)
		}
	}
	if lastSeen, ok := g.ToolLimit[clientKey]; ok && now-lastSeen < limit {
		return false
	}
	if _, exists := g.ToolLimit[clientKey]; !exists && len(g.ToolLimit) >= maxToolClients {
		evictOldestToolClient()
	}
	g.ToolLimit[clientKey] = now
	return true
}

func acquireToolRequest() bool {
	select {
	case toolRequestSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func releaseToolRequest() {
	<-toolRequestSlots
}

func evictOldestToolClient() {
	oldestKey := ""
	oldestSeen := 0
	for key, lastSeen := range g.ToolLimit {
		if oldestKey == "" || lastSeen < oldestSeen {
			oldestKey = key
			oldestSeen = lastSeen
		}
	}
	if oldestKey != "" {
		delete(g.ToolLimit, oldestKey)
	}
}

func StartHttp() {
	server := NewServer()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Println("[StartHttp]", err)
	}
}

func NewServer() *http.Server {
	config := g.ConfigMetadataSnapshot()
	logrus.Info("[func:StartHttp] starting to listen on ", config.Port)
	return newHTTPServer(fmt.Sprintf(":%d", config.Port), newAppHandler())
}

func newAppHandler() http.Handler {
	mux := http.NewServeMux()
	configApiRoutes(mux)
	configIndexRoutes(mux)
	return mux
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           withResponseHeaders(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
