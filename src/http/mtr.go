package http

import (
	"context"
	"net/http"
	"time"

	"smartping/src/nettools"
)

// Each active hop has its own sampler. Limit these longer checks separately
// while keeping the shared tools quota and per-client cooldown.
var mtrSlots = make(chan struct{}, 2)

type mtrRunner func(context.Context, string, time.Duration, int, int) ([]nettools.Mtr, error)

func serveMTR(w http.ResponseWriter, r *http.Request, ip string, run mtrRunner) {
	select {
	case mtrSlots <- struct{}{}:
		defer func() { <-mtrSlots }()
	default:
		w.Header().Set("Retry-After", "10")
		renderJSONWithStatus(w, map[string]string{"status": "false", "error": "Too Many MTR Requests"}, http.StatusTooManyRequests)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	hops, err := run(ctx, ip, time.Second, 32, 6)
	if r.Context().Err() != nil {
		return
	}
	if err != nil || len(hops) == 0 || ctx.Err() != nil {
		message := "MTR failed"
		if ctx.Err() != nil {
			message = "MTR timed out"
		}
		RenderJson(w, map[string]string{"status": "false", "error": message, "ip": ip})
		return
	}
	RenderJson(w, map[string]any{"status": "true", "error": "", "ip": ip, "mtr": hops})
}
