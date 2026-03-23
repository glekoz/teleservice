package auth

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"time"

	"github.com/gotd/td/tg"

	"github.com/glekoz/teleservice/internal/config"
	"github.com/glekoz/teleservice/internal/session"
)

const qrRefreshBuffer = 5 * time.Second

func RunQRLogin(ctx context.Context, sess *session.Session, api *tg.Client, cfg config.Config) error {
	firstToken := true

	for {
		result, err := api.AuthExportLoginToken(ctx, &tg.AuthExportLoginTokenRequest{
			APIID:     cfg.AppID,
			APIHash:   cfg.AppHash,
			ExceptIDs: []int64{},
		})
		if err != nil {
			return fmt.Errorf("export login token: %w", err)
		}

		switch tok := result.(type) {
		case *tg.AuthLoginToken:
			encoded := base64.RawURLEncoding.EncodeToString(tok.Token)
			qrURL := "tg://login?token=" + encoded

			if firstToken {
				sess.SendQRURL(qrURL)
				firstToken = false
				slog.Info("QR code ready", "session_id", sess.ID)
			} else {
				slog.Debug("QR token refreshed", "session_id", sess.ID)
			}

			expiresAt := time.Unix(int64(tok.Expires), 0)
			refreshAt := expiresAt.Add(-qrRefreshBuffer)
			waitDur := time.Until(refreshAt)
			if waitDur < 0 {
				waitDur = 0
			}

			select {
			case <-sess.LoginDone():
				return nil
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(waitDur):
			}

		case *tg.AuthLoginTokenMigrateTo:
			imported, err := api.AuthImportLoginToken(ctx, tok.Token)
			if err != nil {
				return fmt.Errorf("migrate login token: %w", err)
			}
			if _, ok := imported.(*tg.AuthLoginTokenSuccess); ok {
				slog.Info("QR auth completed via migration", "session_id", sess.ID)
				return nil
			}
			slog.Debug("migrated DC, re-exporting token", "session_id", sess.ID)

		case *tg.AuthLoginTokenSuccess:
			slog.Info("QR auth completed", "session_id", sess.ID)
			return nil

		default:
			return fmt.Errorf("unexpected login token type: %T", result)
		}
	}
}
