package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppID    int
	AppHash  string
	GRPCAddr string
}

func Load() (Config, error) {
	var errs []string

	appIDStr := os.Getenv("APP_ID")
	appHash := os.Getenv("APP_HASH")
	grpcPort := os.Getenv("GRPC_PORT")

	if appIDStr == "" {
		errs = append(errs, "APP_ID is required")
	}
	if appHash == "" {
		errs = append(errs, "APP_HASH is required")
	}
	if len(errs) > 0 {
		return Config{}, errors.New(strings.Join(errs, "; "))
	}

	appID, err := strconv.Atoi(appIDStr)
	if err != nil {
		return Config{}, fmt.Errorf("APP_ID must be an integer: %w", err)
	}

	if grpcPort == "" {
		grpcPort = "50051"
	}

	return Config{
		AppID:    appID,
		AppHash:  appHash,
		GRPCAddr: ":" + grpcPort,
	}, nil
}
