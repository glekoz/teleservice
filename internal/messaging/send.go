package messaging

import (
	"context"
	"fmt"

	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/tg"
)

func SendTextRaw(ctx context.Context, api *tg.Client, peer, text string) (int64, error) {
	sender := message.NewSender(api)

	updates, err := sender.Resolve(peer).Text(ctx, text)
	if err != nil {
		return 0, fmt.Errorf("send message to %q: %w", peer, err)
	}

	id, err := extractMessageID(updates)
	if err != nil {
		return 0, fmt.Errorf("extract message ID: %w", err)
	}
	return id, nil
}

func extractMessageID(updates tg.UpdatesClass) (int64, error) {
	switch u := updates.(type) {
	case *tg.UpdateShortSentMessage:
		return int64(u.ID), nil

	case *tg.Updates:
		for _, upd := range u.Updates {
			switch upd := upd.(type) {
			case *tg.UpdateMessageID:
				return int64(upd.ID), nil
			case *tg.UpdateNewMessage:
				if msg, ok := upd.Message.(*tg.Message); ok {
					return int64(msg.ID), nil
				}
			}
		}
		return 0, fmt.Errorf("no message ID found in Updates")

	case *tg.UpdateShort:
		if upd, ok := u.Update.(*tg.UpdateMessageID); ok {
			return int64(upd.ID), nil
		}
		return 0, fmt.Errorf("no message ID in UpdateShort")

	default:
		return 0, fmt.Errorf("unexpected updates type: %T", updates)
	}
}
