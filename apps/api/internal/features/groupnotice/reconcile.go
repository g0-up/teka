package groupnotice

import (
	"context"
	"log/slog"
)

// ReconcileAbandoned marks every group notice send a previous process left
// sending as unknown. Called once at boot, before requests are served: the
// API runs as a single instance, so a row still sending at startup belongs
// to a process that died mid-send, and whether Zalo received the message is
// not known.
func ReconcileAbandoned(ctx context.Context, sends SendRepository, log *slog.Logger) error {
	count, err := sends.MarkAbandoned(ctx)
	if err != nil {
		return err
	}
	if count > 0 && log != nil {
		log.Warn("group notice: marked sends abandoned by a previous process as unknown", "count", count)
	}
	return nil
}
