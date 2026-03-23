package session

import (
	"context"
	"testing"

	"github.com/gotd/td/tg"
)

func TestFormatName(t *testing.T) {
	tests := []struct {
		first, last string
		want        string
	}{
		{"Alice", "Smith", "Alice Smith"},
		{"Alice", "", "Alice"},
		{"", "Smith", "Smith"},
		{"", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatName(tt.first, tt.last)
			if got != tt.want {
				t.Errorf("formatName(%q, %q) = %q; want %q", tt.first, tt.last, got, tt.want)
			}
		})
	}
}

func TestResolveSender_UserWithUsername(t *testing.T) {
	msg := &tg.Message{PeerID: &tg.PeerUser{UserID: 100}}
	e := tg.Entities{
		Users: map[int64]*tg.User{
			100: {Username: "alice"},
		},
	}

	got := resolveSender(msg, e)
	if got != "@alice" {
		t.Errorf("resolveSender = %q; want %q", got, "@alice")
	}
}

func TestResolveSender_UserWithoutUsername(t *testing.T) {
	msg := &tg.Message{PeerID: &tg.PeerUser{UserID: 101}}
	e := tg.Entities{
		Users: map[int64]*tg.User{
			101: {FirstName: "Bob", LastName: "Jones"},
		},
	}

	got := resolveSender(msg, e)
	if got != "Bob Jones" {
		t.Errorf("resolveSender = %q; want %q", got, "Bob Jones")
	}
}

func TestResolveSender_UserNotInEntities(t *testing.T) {
	msg := &tg.Message{PeerID: &tg.PeerUser{UserID: 999}}
	e := tg.Entities{}

	got := resolveSender(msg, e)
	if got != "user:999" {
		t.Errorf("resolveSender = %q; want %q", got, "user:999")
	}
}

func TestResolveSender_Chat(t *testing.T) {
	msg := &tg.Message{PeerID: &tg.PeerChat{ChatID: 42}}
	got := resolveSender(msg, tg.Entities{})
	if got != "chat:42" {
		t.Errorf("resolveSender = %q; want %q", got, "chat:42")
	}
}

func TestResolveSender_Channel(t *testing.T) {
	msg := &tg.Message{PeerID: &tg.PeerChannel{ChannelID: 7}}
	got := resolveSender(msg, tg.Entities{})
	if got != "channel:7" {
		t.Errorf("resolveSender = %q; want %q", got, "channel:7")
	}
}

func TestResolveSender_UnknownPeer(t *testing.T) {
	msg := &tg.Message{}
	got := resolveSender(msg, tg.Entities{})
	if got != "unknown" {
		t.Errorf("resolveSender = %q; want %q", got, "unknown")
	}
}

func makeTestSession(id string) *Session {
	_, cancel := context.WithCancel(context.Background())
	return NewSession(id, cancel)
}

func TestMakeNewMessageHandler_ValidMessage(t *testing.T) {
	sess := makeTestSession("h1")
	handler := makeNewMessageHandler(sess)

	u := &tg.UpdateNewMessage{
		Message: &tg.Message{
			ID:      10,
			Message: "hello",
			Date:    1000,
			PeerID:  &tg.PeerUser{UserID: 5},
		},
	}

	if err := handler(context.Background(), tg.Entities{}, u); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}

	select {
	case got := <-sess.MsgChan():
		if got.MessageID != 10 {
			t.Errorf("MessageID = %d; want 10", got.MessageID)
		}
		if got.Text != "hello" {
			t.Errorf("Text = %q; want %q", got.Text, "hello")
		}
		if got.Timestamp != 1000 {
			t.Errorf("Timestamp = %d; want 1000", got.Timestamp)
		}
	default:
		t.Fatal("expected message in channel, got nothing")
	}
}

func TestMakeNewMessageHandler_OutgoingSkipped(t *testing.T) {
	sess := makeTestSession("h2")
	handler := makeNewMessageHandler(sess)

	u := &tg.UpdateNewMessage{
		Message: &tg.Message{ID: 11, Message: "outgoing", Out: true},
	}

	if err := handler(context.Background(), tg.Entities{}, u); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}

	select {
	case <-sess.MsgChan():
		t.Error("outgoing message should be skipped")
	default:
	}
}

func TestMakeNewMessageHandler_NonTextSkipped(t *testing.T) {
	sess := makeTestSession("h3")
	handler := makeNewMessageHandler(sess)

	u := &tg.UpdateNewMessage{
		Message: &tg.Message{ID: 12, Message: ""},
	}

	if err := handler(context.Background(), tg.Entities{}, u); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}

	select {
	case <-sess.MsgChan():
		t.Error("empty-text message should be skipped")
	default:
	}
}

func TestMakeNewMessageHandler_NonMessageTypeSkipped(t *testing.T) {
	sess := makeTestSession("h4")
	handler := makeNewMessageHandler(sess)

	u := &tg.UpdateNewMessage{Message: &tg.MessageEmpty{ID: 99}}

	if err := handler(context.Background(), tg.Entities{}, u); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}

	select {
	case <-sess.MsgChan():
		t.Error("non-message update should be skipped")
	default:
	}
}

func TestMakeNewMessageHandler_FullChannelDrops(t *testing.T) {
	sess := makeTestSession("h5")
	handler := makeNewMessageHandler(sess)

	for i := 0; i < msgChanCapacity; i++ {
		sess.PushMessage(MessageUpdate{Text: "fill"})
	}

	u := &tg.UpdateNewMessage{
		Message: &tg.Message{ID: 1, Message: "overflow"},
	}

	if err := handler(context.Background(), tg.Entities{}, u); err != nil {
		t.Fatalf("handler returned error: %v", err)
	}
}
