package session

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gotd/td/tg"

	"github.com/glekoz/teleservice/internal/config"
)

func makeNewMessageHandler(sess *Session) func(context.Context, tg.Entities, *tg.UpdateNewMessage) error {
	return func(_ context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		msg, ok := u.Message.(*tg.Message)
		if !ok || msg.Out {
			return nil
		}

		text := msg.Message
		if text == "" {
			return nil
		}

		update := MessageUpdate{
			MessageID: int64(msg.ID),
			From:      resolveSender(msg, e),
			Text:      text,
			Timestamp: int64(msg.Date),
		}

		if !sess.PushMessage(update) {
			slog.Warn("message channel full, dropping message",
				"session_id", sess.ID,
				"message_id", msg.ID,
			)
		}
		return nil
	}
}

func makeLoginTokenHandler(
	sess *Session,
	api *tg.Client,
	cfg config.Config,
) func(context.Context, tg.Entities, *tg.UpdateLoginToken) error {
	return func(ctx context.Context, _ tg.Entities, _ *tg.UpdateLoginToken) error {
		result, err := api.AuthExportLoginToken(ctx, &tg.AuthExportLoginTokenRequest{
			APIID:     cfg.AppID,
			APIHash:   cfg.AppHash,
			ExceptIDs: []int64{},
		})
		if err != nil {
			slog.Error("re-export login token on update failed", "session_id", sess.ID, "error", err)
			return nil
		}

		if _, ok := result.(*tg.AuthLoginTokenSuccess); ok {
			sess.State = StateAuthorized
			sess.CloseLoginDone()
			slog.Info("QR auth completed", "session_id", sess.ID)
		}
		return nil
	}
}

func resolveSender(msg *tg.Message, e tg.Entities) string {
	peer, ok := msg.GetFromID()
	if !ok {
		peer = msg.PeerID
	}

	switch p := peer.(type) {
	case *tg.PeerUser:
		if user, ok := e.Users[p.UserID]; ok {
			if user.Username != "" {
				return "@" + user.Username
			}
			return formatName(user.FirstName, user.LastName)
		}
		return "user:" + strconv.FormatInt(p.UserID, 10)
	case *tg.PeerChat:
		return "chat:" + strconv.FormatInt(p.ChatID, 10)
	case *tg.PeerChannel:
		return "channel:" + strconv.FormatInt(p.ChannelID, 10)
	}
	return "unknown"
}

func formatName(first, last string) string {
	if last == "" {
		return first
	}
	if first == "" {
		return last
	}
	return first + " " + last
}
