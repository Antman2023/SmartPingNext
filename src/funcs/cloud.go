package funcs

import (
	"context"
	"errors"
	"smartping/src/g"
	"sync/atomic"

	"github.com/sirupsen/logrus"
)

var cloudMonitorRunning int32

func StartCloudMonitor() {
	StartCloudMonitorContext(context.Background())
}

var ErrCloudBusy = errors.New("cloud sync in progress")

func StartCloudMonitorContext(ctx context.Context) {
	if err := SyncCloud(ctx); err != nil && ctx.Err() == nil {
		// Transport errors can include a private endpoint URL.
		logrus.Warn("[cloud] sync failed or already running")
	}
}

func SyncCloud(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !atomic.CompareAndSwapInt32(&cloudMonitorRunning, 0, 1) {
		return ErrCloudBusy
	}
	defer atomic.StoreInt32(&cloudMonitorRunning, 0)
	mode, endpoint := g.CloudModeSnapshot()
	if mode != "cloud" || endpoint == "" {
		return errors.New("cloud mode is disabled")
	}
	_, err := g.SaveCloudConfigContext(ctx, endpoint)
	if err != nil && ctx.Err() == nil {
		g.SetCloudFailure(endpoint, err)
	}
	return err
}
