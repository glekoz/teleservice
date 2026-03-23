package session_test

import (
	"context"
	"errors"
	"testing"

	"github.com/glekoz/teleservice/internal/session"
)

func newTestSession(t *testing.T) (*session.Session, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	_ = ctx
	sess := session.NewSession("test-id", cancel)
	return sess, cancel
}

func TestNewSession(t *testing.T) {
	sess, _ := newTestSession(t)

	if sess.ID != "test-id" {
		t.Errorf("ID = %q; want %q", sess.ID, "test-id")
	}
	if sess.State != session.StatePending {
		t.Errorf("State = %v; want StatePending", sess.State)
	}
}

func TestSession_SendQRURL(t *testing.T) {
	sess, _ := newTestSession(t)

	sess.SendQRURL("tg://login?token=abc")

	select {
	case got := <-sess.QRReady():
		if got != "tg://login?token=abc" {
			t.Errorf("QRReady() = %q; want %q", got, "tg://login?token=abc")
		}
	default:
		t.Fatal("expected QR URL in channel, got nothing")
	}
}

func TestSession_SendQRURL_NonBlocking(t *testing.T) {
	sess, _ := newTestSession(t)

	sess.SendQRURL("first")
	sess.SendQRURL("second")

	got := <-sess.QRReady()
	if got != "first" {
		t.Errorf("expected first URL to be kept, got %q", got)
	}
}

func TestSession_CloseLoginDone_Idempotent(t *testing.T) {
	sess, _ := newTestSession(t)

	sess.CloseLoginDone()
	sess.CloseLoginDone()

	select {
	case <-sess.LoginDone():
	default:
		t.Fatal("LoginDone channel should be closed")
	}
}

func TestSession_PushMessage(t *testing.T) {
	sess, _ := newTestSession(t)

	update := session.MessageUpdate{
		MessageID: 42,
		From:      "@alice",
		Text:      "hello",
		Timestamp: 1000000,
	}

	if !sess.PushMessage(update) {
		t.Fatal("PushMessage returned false on empty channel")
	}

	got := <-sess.MsgChan()
	if got != update {
		t.Errorf("MsgChan got %+v; want %+v", got, update)
	}
}

func TestSession_PushMessage_DropWhenFull(t *testing.T) {
	sess, _ := newTestSession(t)

	update := session.MessageUpdate{Text: "msg"}

	for i := range 256 {
		if !sess.PushMessage(update) {
			t.Fatalf("channel should accept message %d", i)
		}
	}

	if sess.PushMessage(update) {
		t.Error("PushMessage should return false when channel is full")
	}
}

func TestSession_SendError(t *testing.T) {
	sess, _ := newTestSession(t)

	want := errors.New("fatal error")
	sess.SendError(want)

	select {
	case got := <-sess.ErrChan():
		if got != want {
			t.Errorf("ErrChan got %v; want %v", got, want)
		}
	default:
		t.Fatal("expected error in ErrChan, got nothing")
	}
}

func TestSession_SendError_NonBlocking(t *testing.T) {
	sess, _ := newTestSession(t)

	sess.SendError(errors.New("first"))
	sess.SendError(errors.New("second"))
}

func TestSession_Cancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	sess := session.NewSession("id", cancel)

	sess.Cancel()

	select {
	case <-ctx.Done():
	default:
		t.Fatal("Cancel() should have canceled the context")
	}
}

func TestSession_CloseMsgChan(t *testing.T) {
	sess, _ := newTestSession(t)

	sess.CloseMsgChan()

	_, ok := <-sess.MsgChan()
	if ok {
		t.Error("MsgChan should be closed (ok should be false)")
	}
}
