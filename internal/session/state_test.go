package session_test

import (
	"testing"

	"github.com/glekoz/teleservice/internal/session"
)

func TestState_String(t *testing.T) {
	tests := []struct {
		state session.State
		want  string
	}{
		{session.StatePending, "pending"},
		{session.StateAuthorized, "authorized"},
		{session.StateDeleted, "deleted"},
		{session.State(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := tt.state.String()
			if got != tt.want {
				t.Errorf("State(%d).String() = %q; want %q", int(tt.state), got, tt.want)
			}
		})
	}
}
