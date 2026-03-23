package session

import (
	"context"
	"sync/atomic"

	"github.com/gotd/td/tg"
)

const msgChanCapacity = 256

type MessageUpdate struct {
	MessageID int64
	From      string
	Text      string
	Timestamp int64
}

type Session struct {
	ID    string
	State State

	cancel    context.CancelFunc
	qrReady   chan string
	loginDone chan struct{}
	msgChan   chan MessageUpdate
	errChan   chan error

	API atomic.Pointer[tg.Client]
}

func NewSession(id string, cancel context.CancelFunc) *Session {
	return &Session{
		ID:        id,
		State:     StatePending,
		cancel:    cancel,
		qrReady:   make(chan string, 1),
		loginDone: make(chan struct{}),
		msgChan:   make(chan MessageUpdate, msgChanCapacity),
		errChan:   make(chan error, 1),
	}
}

func (s *Session) QRReady() <-chan string { return s.qrReady }

func (s *Session) LoginDone() <-chan struct{} { return s.loginDone }

func (s *Session) MsgChan() <-chan MessageUpdate { return s.msgChan }

func (s *Session) ErrChan() <-chan error { return s.errChan }

func (s *Session) SendQRURL(url string) {
	select {
	case s.qrReady <- url:
	default:
	}
}

func (s *Session) CloseLoginDone() {
	select {
	case <-s.loginDone:
	default:
		close(s.loginDone)
	}
}

func (s *Session) PushMessage(update MessageUpdate) bool {
	select {
	case s.msgChan <- update:
		return true
	default:
		return false
	}
}

func (s *Session) SendError(err error) {
	select {
	case s.errChan <- err:
	default:
	}
}

func (s *Session) Cancel() { s.cancel() }

func (s *Session) CloseMsgChan() { close(s.msgChan) }
