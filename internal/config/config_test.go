package config_test

import (
	"strings"
	"testing"

	"github.com/glekoz/teleservice/internal/config"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    config.Config
		wantErr string
	}{
		{
			name:    "missing APP_ID only",
			env:     map[string]string{"APP_HASH": "abc123"},
			wantErr: "APP_ID is required",
		},
		{
			name:    "missing APP_HASH only",
			env:     map[string]string{"APP_ID": "12345"},
			wantErr: "APP_HASH is required",
		},
		{
			name:    "APP_ID not an integer",
			env:     map[string]string{"APP_ID": "not-a-number", "APP_HASH": "abc123"},
			wantErr: "APP_ID must be an integer",
		},
		{
			name: "valid with default GRPC port",
			env:  map[string]string{"APP_ID": "12345", "APP_HASH": "abc123"},
			want: config.Config{AppID: 12345, AppHash: "abc123", GRPCAddr: ":50051"},
		},
		{
			name: "valid with custom GRPC port",
			env:  map[string]string{"APP_ID": "12345", "APP_HASH": "abc123", "GRPC_PORT": "9090"},
			want: config.Config{AppID: 12345, AppHash: "abc123", GRPCAddr: ":9090"},
		},
		{
			name: "APP_ID with leading zeros parses correctly",
			env:  map[string]string{"APP_ID": "007", "APP_HASH": "secret"},
			want: config.Config{AppID: 7, AppHash: "secret", GRPCAddr: ":50051"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, key := range []string{"APP_ID", "APP_HASH", "GRPC_PORT"} {
				t.Setenv(key, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			got, err := config.Load()

			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error %q does not contain %q", err.Error(), tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Load() = %+v; want %+v", got, tt.want)
			}
		})
	}
}

func TestLoad_BothMissingReportedTogether(t *testing.T) {
	for _, key := range []string{"APP_ID", "APP_HASH", "GRPC_PORT"} {
		t.Setenv(key, "")
	}

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error when both APP_ID and APP_HASH are missing")
	}
	msg := err.Error()
	if !strings.Contains(msg, "APP_ID") {
		t.Errorf("error %q should mention APP_ID", msg)
	}
	if !strings.Contains(msg, "APP_HASH") {
		t.Errorf("error %q should mention APP_HASH", msg)
	}
}
