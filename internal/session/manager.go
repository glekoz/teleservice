package session

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"

	"github.com/glekoz/teleservice/internal/config"
)

type clientRunner func(ctx context.Context, cfg config.Config, sess *Session, api *tg.Client) error

type Manager struct {
	cfg    config.Config
	mu     sync.RWMutex
	store  map[string]*Session
	runner clientRunner
}

func NewManager(cfg config.Config, runner clientRunner) *Manager {
	return &Manager{
		cfg:    cfg,
		store:  make(map[string]*Session),
		runner: runner,
	}
}

func (m *Manager) Create(ctx context.Context) (*Session, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return nil, fmt.Errorf("generate session ID: %w", err)
	}

	sessCtx, cancel := context.WithCancel(ctx)
	sess := NewSession(id.String(), cancel)

	m.mu.Lock()
	m.store[sess.ID] = sess
	m.mu.Unlock()

	go m.runClient(sessCtx, sess)

	return sess, nil
}

func (m *Manager) Get(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sess, ok := m.store[id]
	if !ok {
		return nil, fmt.Errorf("session %q not found", id)
	}
	return sess, nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	sess, ok := m.store[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("session %q not found", id)
	}
	delete(m.store, id)
	sess.State = StateDeleted
	m.mu.Unlock()

	sess.Cancel()
	sess.CloseMsgChan()

	go func() {
		for range sess.MsgChan() {
		}
	}()

	slog.Info("session deleted", "session_id", id)
	return nil
}

func (m *Manager) runClient(ctx context.Context, sess *Session) {
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("session %s panicked: %v", sess.ID, r)
			slog.Error("session panic recovered", "session_id", sess.ID, "panic", r)
			sess.SendError(err)
		}
	}()

	dispatcher := tg.NewUpdateDispatcher()

	client := telegram.NewClient(m.cfg.AppID, m.cfg.AppHash, telegram.Options{
		UpdateHandler:  dispatcher,
		SessionStorage: newMemoryStorage(),
	})

	err := client.Run(ctx, func(ctx context.Context) error {
		api := client.API()
		sess.API.Store(api)

		dispatcher.OnNewMessage(makeNewMessageHandler(sess))
		dispatcher.OnLoginToken(makeLoginTokenHandler(sess, api, m.cfg))

		return m.runner(ctx, m.cfg, sess, api)
	})

	if err != nil && ctx.Err() == nil {
		slog.Error("session client error", "session_id", sess.ID, "error", err)
		sess.SendError(err)
	}

	m.mu.Lock()
	if _, exists := m.store[sess.ID]; exists {
		delete(m.store, sess.ID)
		sess.State = StateDeleted
		m.mu.Unlock()
		sess.CloseMsgChan()
	} else {
		m.mu.Unlock()
	}

	slog.Info("session client stopped", "session_id", sess.ID)
}
