package runner

import (
	"context"
	"log/slog"

	"github.com/gotd/td/tg"

	"github.com/glekoz/teleservice/internal/auth"
	"github.com/glekoz/teleservice/internal/config"
	"github.com/glekoz/teleservice/internal/session"
)

func Run(ctx context.Context, cfg config.Config, sess *session.Session, api *tg.Client) error {
	slog.Info("starting QR login", "session_id", sess.ID)

	if err := auth.RunQRLogin(ctx, sess, api, cfg); err != nil {
		return err
	}

	slog.Info("session authorized, waiting for messages", "session_id", sess.ID)

	<-ctx.Done()
	return ctx.Err()
}
