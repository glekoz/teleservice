package messaging

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestExtractMessageID(t *testing.T) {
	tests := []struct {
		name    string
		updates tg.UpdatesClass
		wantID  int64
		wantErr bool
	}{
		{
			name:    "UpdateShortSentMessage",
			updates: &tg.UpdateShortSentMessage{ID: 42},
			wantID:  42,
		},
		{
			name: "Updates with UpdateMessageID",
			updates: &tg.Updates{
				Updates: []tg.UpdateClass{
					&tg.UpdateMessageID{ID: 7},
				},
			},
			wantID: 7,
		},
		{
			name: "Updates with UpdateNewMessage",
			updates: &tg.Updates{
				Updates: []tg.UpdateClass{
					&tg.UpdateNewMessage{
						Message: &tg.Message{ID: 99},
					},
				},
			},
			wantID: 99,
		},
		{
			name: "Updates UpdateMessageID takes priority over UpdateNewMessage",
			updates: &tg.Updates{
				Updates: []tg.UpdateClass{
					&tg.UpdateMessageID{ID: 5},
					&tg.UpdateNewMessage{Message: &tg.Message{ID: 10}},
				},
			},
			wantID: 5,
		},
		{
			name:    "Updates empty — no ID found",
			updates: &tg.Updates{Updates: []tg.UpdateClass{}},
			wantErr: true,
		},
		{
			name: "Updates with irrelevant update type",
			updates: &tg.Updates{
				Updates: []tg.UpdateClass{
					&tg.UpdateUserStatus{},
				},
			},
			wantErr: true,
		},
		{
			name: "UpdateShort with UpdateMessageID",
			updates: &tg.UpdateShort{
				Update: &tg.UpdateMessageID{ID: 33},
			},
			wantID: 33,
		},
		{
			name: "UpdateShort with non-message update",
			updates: &tg.UpdateShort{
				Update: &tg.UpdateUserStatus{},
			},
			wantErr: true,
		},
		{
			name:    "unknown updates type",
			updates: &tg.UpdatesTooLong{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractMessageID(tt.updates)

			if tt.wantErr {
				if err == nil {
					t.Errorf("extractMessageID() expected error, got nil (id=%d)", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("extractMessageID() unexpected error: %v", err)
			}
			if got != tt.wantID {
				t.Errorf("extractMessageID() = %d; want %d", got, tt.wantID)
			}
		})
	}
}

func TestExtractMessageID_UpdateNewMessage_NonMessage(t *testing.T) {
	updates := &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{
				Message: &tg.MessageEmpty{ID: 1},
			},
		},
	}

	_, err := extractMessageID(updates)
	if err == nil {
		t.Error("expected error when UpdateNewMessage contains non-Message type")
	}
}
