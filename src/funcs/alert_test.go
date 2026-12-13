package funcs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"smartping/src/g"
	"sync/atomic"
	"testing"
	"time"
)

func TestStartAlertContextDoesNotStartWhenCanceled(t *testing.T) {
	atomic.StoreInt32(&alertRunning, 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	StartAlertContext(ctx)
	if got := atomic.LoadInt32(&alertRunning); got != 0 {
		t.Fatalf("alertRunning = %d after canceled call, want 0", got)
	}
}

func TestAlertSnapshotCancellationReleasesRunningGuard(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	defer g.SetConfig(oldConfig)
	oldRunning := atomic.LoadInt32(&alertRunning)
	atomic.StoreInt32(&alertRunning, 0)
	defer atomic.StoreInt32(&alertRunning, oldRunning)
	g.SetConfig(g.Config{Addr: "192.0.2.1", Network: map[string]g.NetworkMember{
		"192.0.2.1": {Addr: "192.0.2.1", Ping: make([]string, 1024)},
	}})
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &mappingCancelOnCheckContext{Context: base, cancel: cancel, cancelAt: 6}
	StartAlertContext(ctx)
	if base.Err() != context.Canceled {
		t.Fatal("alert snapshot did not observe cancellation during copying")
	}
	if atomic.LoadInt32(&alertRunning) != 0 {
		t.Fatal("canceled snapshot retained alert guard")
	}
	if !g.CfgLock.TryLock() {
		t.Fatal("canceled snapshot retained configuration lock")
	}
	g.CfgLock.Unlock()
	// No topology rules: the following check completes without SQL or tracing.
	StartAlertContext(context.Background())
	if atomic.LoadInt32(&alertRunning) != 0 {
		t.Fatal("subsequent alert check retained guard")
	}
}

func TestMeasuredLossAtThresholdTriggersAlert(t *testing.T) {
	withFuncTestDB(t, []string{`CREATE TABLE pinglog (
		logtime TEXT, target TEXT, maxdelay TEXT, mindelay TEXT, avgdelay TEXT,
		sendpk INTEGER, revcpk INTEGER, losspk TEXT, UNIQUE(logtime, target));`}, func(db *sql.DB) {
		now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.Local)
		stat := g.PingSt{SendPk: 100, RevcPk: 71, MinDelay: 10, AvgDelay: 10, MaxDelay: 10}
		stat.UpdateLoss()
		PingStorageContext(context.Background(), stat, "192.0.2.1", now.Format("2006-01-02 15:04"))
		var loss int
		if err := db.QueryRow(`SELECT losspk FROM pinglog`).Scan(&loss); err != nil {
			t.Fatal(err)
		}
		if loss != 29 {
			t.Errorf("stored loss = %d%%, want 29%%", loss)
		}
		healthy, err := checkAlertStatusAt(map[string]string{
			"Addr": "192.0.2.1", "Thdchecksec": "60", "Thdoccnum": "1",
			"Thdavgdelay": "200", "Thdloss": "29",
		}, now)
		if err != nil || healthy {
			t.Fatalf("loss at threshold should alert: healthy=%v, error=%v", healthy, err)
		}
	})
}

func TestStartAlertSkipsOverlappingCheck(t *testing.T) {
	atomic.StoreInt32(&alertRunning, 1)
	defer atomic.StoreInt32(&alertRunning, 0)

	StartAlert()
	if got := atomic.LoadInt32(&alertRunning); got != 1 {
		t.Fatalf("alertRunning = %d, want existing check to remain active", got)
	}
}

type cancelOnQueuedAlertContext struct {
	context.Context
	cancel context.CancelFunc
	target string
}

func (ctx cancelOnQueuedAlertContext) Err() error {
	g.AlertStatusLock.RLock()
	status, exists := g.AlertStatus[ctx.target]
	g.AlertStatusLock.RUnlock()
	if exists && !status {
		ctx.cancel()
	}
	return ctx.Context.Err()
}

func TestStartAlertCancellationDuringChecksRestoresQueuedAlerts(t *testing.T) {
	withFuncTestDB(t, []string{`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`}, func(db *sql.DB) {
		const target = "192.0.2.1"
		g.AlertStatusLock.Lock()
		oldStatus := g.AlertStatus
		g.AlertStatus = map[string]bool{}
		g.AlertStatusLock.Unlock()
		defer func() {
			g.AlertStatusLock.Lock()
			g.AlertStatus = oldStatus
			g.AlertStatusLock.Unlock()
		}()
		g.Cfg.Network = map[string]g.NetworkMember{
			g.Cfg.Addr: {Addr: g.Cfg.Addr, Topology: []map[string]string{
				{"Addr": target, "Thdchecksec": "600", "Thdoccnum": "1", "Thdavgdelay": "200", "Thdloss": "30"},
				{"Addr": "192.0.2.2", "Thdchecksec": "600", "Thdoccnum": "1", "Thdavgdelay": "200", "Thdloss": "30"},
			}},
		}
		if _, err := db.Exec(`INSERT INTO pinglog VALUES (?, ?, '300', '0')`, time.Now().Format("2006-01-02 15:04"), target); err != nil {
			t.Fatal(err)
		}
		base, cancel := context.WithCancel(context.Background())
		defer cancel()
		StartAlertContext(cancelOnQueuedAlertContext{Context: base, cancel: cancel, target: target})
		if base.Err() != context.Canceled {
			t.Fatal("expected cancellation after the first alert was queued")
		}
		g.AlertStatusLock.RLock()
		status, exists := g.AlertStatus[target]
		g.AlertStatusLock.RUnlock()
		if !exists || !status {
			t.Fatal("queued alert must be eligible for retry after cancellation")
		}
		if got := atomic.LoadInt32(&alertRunning); got != 0 {
			t.Fatalf("alertRunning = %d after cancellation, want 0", got)
		}
	})
}

func TestRunAlertTraceJobsBoundsConcurrencyAndProcessesEveryAlert(t *testing.T) {
	const (
		jobCount    = 9
		concurrency = 3
	)
	alerts := make([]alertTraceJob, jobCount)
	for i := range alerts {
		alerts[i].Targetip = fmt.Sprintf("192.0.2.%d", i+1)
	}

	started := make(chan struct{}, jobCount)
	release := make(chan struct{})
	done := make(chan struct{})
	var active atomic.Int32
	var peak atomic.Int32
	var processed atomic.Int32
	go func() {
		_ = runAlertTraceJobsContext(context.Background(), alerts, concurrency, func(_ context.Context, _ alertTraceJob) {
			current := active.Add(1)
			for {
				observed := peak.Load()
				if current <= observed || peak.CompareAndSwap(observed, current) {
					break
				}
			}
			started <- struct{}{}
			<-release
			processed.Add(1)
			active.Add(-1)
		})
		close(done)
	}()

	for i := 0; i < concurrency; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("expected workers did not start")
		}
	}
	select {
	case <-started:
		t.Fatal("runner exceeded its concurrency limit")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("alert jobs did not finish")
	}
	if got := processed.Load(); got != jobCount {
		t.Fatalf("processed jobs = %d, want %d", got, jobCount)
	}
	if got := peak.Load(); got != concurrency {
		t.Fatalf("peak concurrency = %d, want %d", got, concurrency)
	}
}

func TestRunAlertTraceJobsReturnsItemsNotStartedAfterCancellation(t *testing.T) {
	alerts := []alertTraceJob{
		{AlertLog: g.AlertLog{Targetip: "192.0.2.1"}},
		{AlertLog: g.AlertLog{Targetip: "192.0.2.2"}},
		{AlertLog: g.AlertLog{Targetip: "192.0.2.3"}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var processed atomic.Int32

	unprocessed := runAlertTraceJobsContext(ctx, alerts, 1, func(context.Context, alertTraceJob) {
		processed.Add(1)
	})

	if got := processed.Load(); got != 0 {
		t.Fatalf("processed jobs = %d, want 0", got)
	}
	if len(unprocessed) != len(alerts) {
		t.Fatalf("unprocessed jobs = %d, want %d", len(unprocessed), len(alerts))
	}
	for index := range alerts {
		if unprocessed[index].Targetip != alerts[index].Targetip {
			t.Fatalf("unprocessed[%d] = %q, want %q", index, unprocessed[index].Targetip, alerts[index].Targetip)
		}
	}
}

func withFuncTestDB(t *testing.T, schema []string, fn func(db *sql.DB)) {
	t.Helper()
	oldDB := g.Db
	oldCfg := g.Cfg

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory sqlite failed: %v", err)
	}
	defer db.Close()

	for _, stmt := range schema {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("init schema failed: %v", err)
		}
	}

	g.Db = db
	g.Cfg = g.Config{Name: "from", Addr: "127.0.0.1"}

	defer func() {
		g.Db = oldDB
		g.Cfg = oldCfg
	}()

	fn(db)
}

func TestCheckAlertStatus(t *testing.T) {
	schema := []string{
		`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`,
	}

	t.Run("true when count less than threshold", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			now := time.Now().Format("2006-01-02 15:04")
			_, _ = db.Exec(`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`, now, "1.1.1.1", "250", "0")

			v := map[string]string{
				"Thdchecksec": "600",
				"Addr":        "1.1.1.1",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "2",
			}

			healthy, err := CheckAlertStatus(v)
			if err != nil {
				t.Fatalf("CheckAlertStatus returned error: %v", err)
			}
			if !healthy {
				t.Fatalf("CheckAlertStatus should return true when count < threshold")
			}
		})
	})

	t.Run("false when count equals threshold", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			now := time.Now().Format("2006-01-02 15:04")
			_, _ = db.Exec(`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`, now, "1.1.1.1", "250", "0")

			v := map[string]string{
				"Thdchecksec": "600",
				"Addr":        "1.1.1.1",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "1",
			}

			healthy, err := CheckAlertStatus(v)
			if err != nil {
				t.Fatalf("CheckAlertStatus returned error: %v", err)
			}
			if healthy {
				t.Fatalf("CheckAlertStatus should return false when count equals threshold")
			}
		})
	})

	t.Run("loss equal to threshold counts as an occurrence", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			now := time.Now().Format("2006-01-02 15:04")
			_, _ = db.Exec(`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`, now, "3.3.3.3", "20", "30")

			v := map[string]string{
				"Thdchecksec": "600",
				"Addr":        "3.3.3.3",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "1",
			}

			healthy, err := CheckAlertStatus(v)
			if err != nil {
				t.Fatalf("CheckAlertStatus returned error: %v", err)
			}
			if healthy {
				t.Fatalf("CheckAlertStatus should count loss equal to the configured threshold")
			}
		})
	})

	t.Run("false when count greater than threshold", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			now := time.Now().Format("2006-01-02 15:04")
			_, _ = db.Exec(`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`, now, "2.2.2.2", "300", "0")
			_, _ = db.Exec(`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`, now, "2.2.2.2", "320", "0")

			v := map[string]string{
				"Thdchecksec": "600",
				"Addr":        "2.2.2.2",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "1",
			}

			healthy, err := CheckAlertStatus(v)
			if err != nil {
				t.Fatalf("CheckAlertStatus returned error: %v", err)
			}
			if healthy {
				t.Fatalf("CheckAlertStatus should return false when count > threshold")
			}
		})
	})

	t.Run("unknown when no matching rows", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			v := map[string]string{
				"Thdchecksec": "600",
				"Addr":        "9.9.9.9",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "1",
			}

			healthy, err := CheckAlertStatus(v)
			if healthy || !errors.Is(err, ErrNoAlertSamples) {
				t.Fatalf("CheckAlertStatus = %v, %v, want unknown with ErrNoAlertSamples", healthy, err)
			}
		})
	})

	t.Run("database error is returned", func(t *testing.T) {
		withFuncTestDB(t, schema, func(db *sql.DB) {
			if err := db.Close(); err != nil {
				t.Fatalf("close test database failed: %v", err)
			}
			_, err := CheckAlertStatus(map[string]string{
				"Thdchecksec": "600",
				"Addr":        "9.9.9.9",
				"Thdavgdelay": "200",
				"Thdloss":     "30",
				"Thdoccnum":   "1",
			})
			if err == nil {
				t.Fatalf("CheckAlertStatus should return database error")
			}
		})
	})
}

func TestAlertWindowStartUsesMinuteSamples(t *testing.T) {
	now := time.Date(2026, 7, 31, 12, 0, 57, 0, time.Local)
	tests := []struct {
		name          string
		windowSeconds int
		want          time.Time
	}{
		{name: "sub-minute legacy window", windowSeconds: 1, want: time.Date(2026, 7, 31, 12, 0, 0, 0, time.Local)},
		{name: "fifteen minute window", windowSeconds: 900, want: time.Date(2026, 7, 31, 11, 46, 0, 0, time.Local)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := alertWindowStart(now, tt.windowSeconds); !got.Equal(tt.want) {
				t.Fatalf("alertWindowStart = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckAlertStatusIgnoresOutOfWindowAndOtherTargetSamples(t *testing.T) {
	withFuncTestDB(t, []string{`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`}, func(db *sql.DB) {
		for _, sample := range []struct{ stamp, target string }{
			{"2026-09-06 11:49", "1.1.1.1"},
			{"2026-09-06 12:01", "1.1.1.1"},
			{"2026-09-06 12:00", "2.2.2.2"},
		} {
			if _, err := db.Exec(`INSERT INTO pinglog VALUES (?, ?, '20', '0')`, sample.stamp, sample.target); err != nil {
				t.Fatal(err)
			}
		}
		healthy, err := checkAlertStatusAt(map[string]string{
			"Addr": "1.1.1.1", "Thdchecksec": "600", "Thdoccnum": "1", "Thdavgdelay": "200", "Thdloss": "30",
		}, time.Date(2026, 9, 6, 12, 0, 30, 0, time.Local))
		if healthy || !errors.Is(err, ErrNoAlertSamples) {
			t.Fatalf("status = %v, %v, want unknown", healthy, err)
		}
	})
}

func TestStartAlertWithoutSamplesPreservesPreviousState(t *testing.T) {
	for _, seconds := range []string{"600", "36000"} {
		t.Run(seconds, func(t *testing.T) {
			testStartAlertWithoutSamplesPreservesPreviousState(t, seconds)
		})
	}
}

func testStartAlertWithoutSamplesPreservesPreviousState(t *testing.T, seconds string) {
	t.Helper()
	for _, previous := range []map[string]bool{{}, {"1.1.1.1": false}, {"1.1.1.1": true}} {
		withFuncTestDB(t, []string{`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`}, func(_ *sql.DB) {
			g.AlertStatusLock.Lock()
			old := g.AlertStatus
			g.AlertStatus = previous
			before, existed := previous["1.1.1.1"]
			g.AlertStatusLock.Unlock()
			defer func() {
				g.AlertStatusLock.Lock()
				g.AlertStatus = old
				g.AlertStatusLock.Unlock()
			}()
			g.Cfg.Network = map[string]g.NetworkMember{
				g.Cfg.Addr: {Addr: g.Cfg.Addr, Topology: []map[string]string{{
					"Addr": "1.1.1.1", "Thdchecksec": seconds, "Thdoccnum": "1", "Thdavgdelay": "200", "Thdloss": "30",
				}}},
			}
			StartAlert()
			g.AlertStatusLock.RLock()
			after, exists := g.AlertStatus["1.1.1.1"]
			g.AlertStatusLock.RUnlock()
			if after != before || exists != existed {
				t.Fatalf("unknown status changed alert state: %v/%v -> %v/%v", before, existed, after, exists)
			}
		})
	}
}

func TestCheckAlertStatusIncludesRoundThatFinishesAcrossMinuteBoundary(t *testing.T) {
	schema := []string{
		`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`,
	}

	withFuncTestDB(t, schema, func(db *sql.DB) {
		_, _ = db.Exec(
			`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`,
			"2026-08-10 12:00", "1.1.1.1", "250", "0",
		)
		rule := map[string]string{
			"Thdchecksec": "60",
			"Addr":        "1.1.1.1",
			"Thdavgdelay": "200",
			"Thdloss":     "30",
			"Thdoccnum":   "1",
		}

		healthy, err := checkAlertStatusAt(rule, time.Date(2026, 8, 10, 12, 1, 1, 0, time.Local))
		if err != nil {
			t.Fatalf("checkAlertStatusAt returned error: %v", err)
		}
		if healthy {
			t.Fatalf("a failing round completed just after the minute boundary should trigger an alert")
		}
	})
}

func TestCheckAlertStatusHonorsCanceledContext(t *testing.T) {
	schema := []string{
		`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`,
	}

	withFuncTestDB(t, schema, func(_ *sql.DB) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := checkAlertStatusAtContext(ctx, map[string]string{
			"Thdchecksec": "600",
			"Addr":        "1.1.1.1",
			"Thdavgdelay": "200",
			"Thdloss":     "30",
			"Thdoccnum":   "1",
		}, time.Now())
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("checkAlertStatusAtContext error = %v, want context canceled", err)
		}
	})
}

func TestCheckAlertStatusGracePeriodDoesNotAddAnExtraSample(t *testing.T) {
	schema := []string{
		`CREATE TABLE pinglog (logtime TEXT, target TEXT, avgdelay TEXT, losspk TEXT);`,
	}

	withFuncTestDB(t, schema, func(db *sql.DB) {
		_, _ = db.Exec(
			`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`,
			"2026-08-10 11:59", "1.1.1.1", "250", "0",
		)
		_, _ = db.Exec(
			`INSERT INTO pinglog(logtime,target,avgdelay,losspk) VALUES (?,?,?,?)`,
			"2026-08-10 12:00", "1.1.1.1", "20", "0",
		)
		rule := map[string]string{
			"Thdchecksec": "60",
			"Addr":        "1.1.1.1",
			"Thdavgdelay": "200",
			"Thdloss":     "30",
			"Thdoccnum":   "1",
		}

		healthy, err := checkAlertStatusAt(rule, time.Date(2026, 8, 10, 12, 0, 30, 0, time.Local))
		if err != nil {
			t.Fatalf("checkAlertStatusAt returned error: %v", err)
		}
		if !healthy {
			t.Fatalf("the boundary grace period should not count an extra stale sample")
		}
	})
}

func TestAlertStorage(t *testing.T) {
	schema := []string{
		`CREATE TABLE alertlog (logtime TEXT, targetip TEXT, targetname TEXT, tracert TEXT, UNIQUE(logtime, targetip));`,
	}

	withFuncTestDB(t, schema, func(db *sql.DB) {
		item := g.AlertLog{
			Logtime:    time.Now().Format("2006-01-02 15:04"),
			Targetip:   "8.8.8.8",
			Targetname: "google-dns",
			Tracert:    "[]",
		}

		AlertStorage(item)
		item.Targetname = "updated-name"
		item.Tracert = `[{"Host":"192.0.2.1"}]`
		AlertStorage(item)

		var cnt int
		var targetname, tracert string
		err := db.QueryRow(`SELECT count(1), targetname, tracert FROM alertlog WHERE targetip = ? GROUP BY targetname, tracert`, item.Targetip).Scan(&cnt, &targetname, &tracert)
		if err != nil {
			t.Fatalf("query inserted alert failed: %v", err)
		}
		if cnt != 1 {
			t.Fatalf("inserted row count = %d, want 1", cnt)
		}
		if targetname != item.Targetname || tracert != item.Tracert {
			t.Fatalf("duplicate alert was not updated: targetname=%q tracert=%q", targetname, tracert)
		}
	})
}

func TestAlertStorageContextReturnsDatabaseError(t *testing.T) {
	schema := []string{
		`CREATE TABLE alertlog (logtime TEXT, targetip TEXT, targetname TEXT, tracert TEXT, UNIQUE(logtime, targetip));`,
	}

	withFuncTestDB(t, schema, func(db *sql.DB) {
		if err := db.Close(); err != nil {
			t.Fatalf("close test database: %v", err)
		}
		err := AlertStorageContext(context.Background(), g.AlertLog{
			Logtime:    "2026-09-02 20:30",
			Targetip:   "192.0.2.1",
			Targetname: "remote",
		})
		if err == nil {
			t.Fatal("AlertStorageContext should return a database error")
		}
	})
}

func TestTraceAndStoreAlertRestoresRetryStateWhenCanceled(t *testing.T) {
	const target = "192.0.2.1"
	config, job := newAlertTraceTestJob(t, target)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	traceAndStoreAlertContext(ctx, job)

	g.AlertStatusLock.RLock()
	status, exists := g.AlertStatus[job.AlertLog.Targetip]
	g.AlertStatusLock.RUnlock()
	if !exists || !status {
		t.Fatalf("canceled alert state = (%v, %v), want existing healthy retry state", status, exists)
	}
	if !g.RecordAlertCheck(config.Addr, config.Network[config.Addr].Topology[0], false) {
		t.Fatal("canceled alert must be eligible for retry")
	}
}

func TestRestoreAlertStatusDoesNotRecreateRemovedTarget(t *testing.T) {
	const target = "192.0.2.1"
	_, job := newAlertTraceTestJob(t, target)
	g.SetConfig(g.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	traceAndStoreAlertContext(ctx, job)

	g.AlertStatusLock.RLock()
	_, exists := g.AlertStatus[job.AlertLog.Targetip]
	g.AlertStatusLock.RUnlock()
	if exists {
		t.Fatal("retry restoration recreated a target removed by configuration reconciliation")
	}
}

func TestRestoreAlertStatusDoesNotResetNewRule(t *testing.T) {
	const target = "192.0.2.1"
	config, job := newAlertTraceTestJob(t, target)
	rule := config.Network[config.Addr].Topology[0]
	rule["Thdloss"] = "10"
	g.SetConfig(config)
	if !g.RecordAlertCheck(config.Addr, rule, false) {
		t.Fatal("new rule did not start an alert")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	traceAndStoreAlertContext(ctx, job)
	g.AlertStatusLock.RLock()
	status := g.AlertStatus[target]
	g.AlertStatusLock.RUnlock()
	if status {
		t.Fatal("old alert retry reset the new rule's active alert")
	}
}

func newAlertTraceTestJob(t *testing.T, target string) (g.Config, alertTraceJob) {
	t.Helper()
	oldConfig := g.ConfigSnapshot()
	g.AlertStatusLock.Lock()
	oldStatus := g.AlertStatus
	g.AlertStatusLock.Unlock()
	t.Cleanup(func() {
		g.SetConfig(oldConfig)
		g.AlertStatusLock.Lock()
		g.AlertStatus = oldStatus
		g.AlertStatusLock.Unlock()
	})
	config := g.Config{Addr: "127.0.0.1", Network: map[string]g.NetworkMember{
		"127.0.0.1": {Addr: "127.0.0.1", Topology: []map[string]string{{
			"Addr": target, "Thdchecksec": "600", "Thdoccnum": "1", "Thdavgdelay": "200", "Thdloss": "30",
		}}},
	}}
	g.SetConfig(g.Config{})
	g.SetConfig(config)
	rule := config.Network[config.Addr].Topology[0]
	episode := g.RecordAlertCheckEpisode(config.Addr, rule, false)
	if episode == nil {
		t.Fatal("old rule did not start an alert")
	}
	return config, alertTraceJob{AlertLog: g.AlertLog{Targetip: target}, episode: episode}
}

func TestTraceAndStoreAlertWriteFailureRetriesOnlyItsEpisode(t *testing.T) {
	for _, replaceRule := range []bool{false, true} {
		t.Run(fmt.Sprint("replaced rule=", replaceRule), func(t *testing.T) {
			// A malformed host fails resolution immediately, avoiding DNS
			// and raw sockets while exercising the real trace/store error path.
			config, job := newAlertTraceTestJob(t, "invalid host !@")
			job.Logtime = "2026-10-04 12:00"
			if replaceRule {
				config.Network[config.Addr].Topology[0]["Thdloss"] = "10"
				g.SetConfig(config)
				if !g.RecordAlertCheck(config.Addr, config.Network[config.Addr].Topology[0], false) {
					t.Fatal("replacement rule did not start an alert")
				}
			}
			db := alertTraceTestDB(t)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			traceAndStoreAlertContext(context.Background(), job)
			g.AlertStatusLock.RLock()
			status, exists := g.AlertStatus[job.Targetip]
			g.AlertStatusLock.RUnlock()
			if !exists || status == replaceRule {
				t.Fatalf("retry state = %v/%v, want healthy=%v", status, exists, !replaceRule)
			}
		})
	}
}

func TestTraceAndStoreAlertKeepsEpisodeAfterSuccessfulWrite(t *testing.T) {
	config, job := newAlertTraceTestJob(t, "invalid host !@")
	job.Logtime = "2026-10-04 12:00"
	db := alertTraceTestDB(t)
	if _, err := db.Exec(`CREATE TABLE alertlog (logtime TEXT, targetip TEXT, targetname TEXT, tracert TEXT, UNIQUE(logtime, targetip))`); err != nil {
		t.Fatal(err)
	}
	traceAndStoreAlertContext(context.Background(), job)
	var trace string
	if err := db.QueryRow(`SELECT tracert FROM alertlog WHERE targetip = ?`, job.Targetip).Scan(&trace); err != nil {
		t.Fatal(err)
	}
	if trace != "Unable to resolve destination host" {
		t.Fatalf("stored trace = %q, want resolution error", trace)
	}
	if g.RecordAlertCheck(config.Addr, config.Network[config.Addr].Topology[0], false) {
		t.Fatal("successful storage caused a duplicate alert")
	}
}

func alertTraceTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	oldDB := g.Db
	g.Db = db
	t.Cleanup(func() {
		g.Db = oldDB
		_ = db.Close()
	})
	return db
}
