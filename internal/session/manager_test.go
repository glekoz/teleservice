package session

import (
	"context"
	"sync"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/glekoz/teleservice/internal/config"
)

func newTestManager() *Manager {
	cfg := config.Config{AppID: 1, AppHash: "test"}
	return &Manager{
		cfg:   cfg,
		store: make(map[string]*Session),
		runner: func(ctx context.Context, _ config.Config, _ *Session, _ *tg.Client) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}
}

func insertSession(m *Manager, id string) *Session {
	_, cancel := context.WithCancel(context.Background())
	sess := NewSession(id, cancel)
	m.mu.Lock()
	m.store[id] = sess
	m.mu.Unlock()
	return sess
}

func TestManager_Get_Found(t *testing.T) {
	m := newTestManager()
	insertSession(m, "abc")

	got, err := m.Get("abc")
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}
	if got.ID != "abc" {
		t.Errorf("Get() ID = %q; want %q", got.ID, "abc")
	}
}

func TestManager_Get_NotFound(t *testing.T) {
	m := newTestManager()

	_, err := m.Get("missing")
	if err == nil {
		t.Fatal("Get() expected error for missing session, got nil")
	}
}

func TestManager_Delete_RemovesFromStore(t *testing.T) {
	m := newTestManager()
	insertSession(m, "del-me")

	if err := m.Delete("del-me"); err != nil {
		t.Fatalf("Delete() unexpected error: %v", err)
	}

	m.mu.RLock()
	_, exists := m.store["del-me"]
	m.mu.RUnlock()

	if exists {
		t.Error("Delete() should remove the session from the store")
	}
}

func TestManager_Delete_SetsStateDeleted(t *testing.T) {
	m := newTestManager()
	sess := insertSession(m, "del-state")

	if err := m.Delete("del-state"); err != nil {
		t.Fatalf("Delete() unexpected error: %v", err)
	}

	if sess.State != StateDeleted {
		t.Errorf("State = %v; want StateDeleted", sess.State)
	}
}

func TestManager_Delete_ClosesMsgChan(t *testing.T) {
	m := newTestManager()
	sess := insertSession(m, "del-chan")

	if err := m.Delete("del-chan"); err != nil {
		t.Fatalf("Delete() unexpected error: %v", err)
	}

	_, ok := <-sess.MsgChan()
	if ok {
		t.Error("msgChan should be closed after Delete()")
	}
}

func TestManager_Delete_NotFound(t *testing.T) {
	m := newTestManager()

	err := m.Delete("ghost")
	if err == nil {
		t.Fatal("Delete() expected error for missing session, got nil")
	}
}

func TestManager_Delete_Concurrent(t *testing.T) {
	m := newTestManager()
	for i := 0; i < 10; i++ {
		insertSession(m, string(rune('a'+i)))
	}

	var wg sync.WaitGroup
	for i := range 10 {
		id := string(rune('a' + i))
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_ = m.Delete(id)
		}(id)
	}
	wg.Wait()

	m.mu.RLock()
	remaining := len(m.store)
	m.mu.RUnlock()

	if remaining != 0 {
		t.Errorf("expected 0 sessions after concurrent delete, got %d", remaining)
	}
}
