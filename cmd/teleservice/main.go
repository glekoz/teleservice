package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	pb "github.com/glekoz/teleservice/gen/telegram"
	"github.com/glekoz/teleservice/internal/config"
	svcgrpc "github.com/glekoz/teleservice/internal/grpc"
	"github.com/glekoz/teleservice/internal/runner"
	"github.com/glekoz/teleservice/internal/session"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration error", "error", err)
		os.Exit(1)
	}

	manager := session.NewManager(cfg, runner.Run)

	grpcServer := grpc.NewServer()
	pb.RegisterTelegramServiceServer(grpcServer, svcgrpc.NewServer(manager))

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		slog.Error("failed to listen", "addr", cfg.GRPCAddr, "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("gRPC server listening", "addr", cfg.GRPCAddr)
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("gRPC server error", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down...")
	grpcServer.GracefulStop()
	slog.Info("server stopped")
}
