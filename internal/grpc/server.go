package grpc

import (
	"context"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/glekoz/teleservice/gen/telegram"
	"github.com/glekoz/teleservice/internal/messaging"
	"github.com/glekoz/teleservice/internal/session"
)

type Manager interface {
	Create(ctx context.Context) (*session.Session, error)
	Get(id string) (*session.Session, error)
	Delete(id string) error
}

type Server struct {
	pb.UnimplementedTelegramServiceServer
	manager Manager
}

func NewServer(manager Manager) *Server {
	return &Server{manager: manager}
}

func (s *Server) CreateSession(ctx context.Context, _ *pb.CreateSessionRequest) (*pb.CreateSessionResponse, error) {
	sess, err := s.manager.Create(ctx)
	if err != nil {
		slog.Error("create session failed", "error", err)
		return nil, status.Errorf(codes.Internal, "create session: %v", err)
	}

	select {
	case qrURL := <-sess.QRReady():
		slog.Info("returning QR code", "session_id", sess.ID)
		return &pb.CreateSessionResponse{
			SessionId: proto.String(sess.ID),
			QrCode:    proto.String(qrURL),
		}, nil

	case err := <-sess.ErrChan():
		_ = s.manager.Delete(sess.ID)
		slog.Error("session error before QR ready", "session_id", sess.ID, "error", err)
		return nil, status.Errorf(codes.Internal, "session error: %v", err)

	case <-ctx.Done():
		_ = s.manager.Delete(sess.ID)
		return nil, status.FromContextError(ctx.Err()).Err()
	}
}

func (s *Server) DeleteSession(_ context.Context, req *pb.DeleteSessionRequest) (*pb.DeleteSessionResponse, error) {
	if req.GetSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	if err := s.manager.Delete(req.GetSessionId()); err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, status.Errorf(codes.NotFound, "session %q not found", req.GetSessionId())
		}
		return nil, status.Errorf(codes.Internal, "delete session: %v", err)
	}

	return &pb.DeleteSessionResponse{}, nil
}

func (s *Server) SendMessage(ctx context.Context, req *pb.SendMessageRequest) (*pb.SendMessageResponse, error) {
	if req.GetSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	if req.GetPeer() == "" {
		return nil, status.Error(codes.InvalidArgument, "peer is required")
	}
	if req.GetText() == "" {
		return nil, status.Error(codes.InvalidArgument, "text is required")
	}

	sess, err := s.manager.Get(req.GetSessionId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "session %q not found", req.GetSessionId())
	}

	if sess.State != session.StateAuthorized {
		return nil, status.Errorf(codes.FailedPrecondition,
			"session %q is not authorized (state: %s)", req.GetSessionId(), sess.State)
	}

	api := sess.API.Load()
	if api == nil {
		return nil, status.Error(codes.Internal, "session API not initialized")
	}

	msgID, err := messaging.SendTextRaw(ctx, api, req.GetPeer(), req.GetText())
	if err != nil {
		slog.Error("send message failed",
			"session_id", req.GetSessionId(),
			"peer", req.GetPeer(),
			"error", err,
		)
		return nil, status.Errorf(codes.Internal, "send message: %v", err)
	}

	return &pb.SendMessageResponse{MessageId: proto.Int64(msgID)}, nil
}

func (s *Server) SubscribeMessages(req *pb.SubscribeMessagesRequest, stream pb.TelegramService_SubscribeMessagesServer) error {
	if req.GetSessionId() == "" {
		return status.Error(codes.InvalidArgument, "session_id is required")
	}

	sess, err := s.manager.Get(req.GetSessionId())
	if err != nil {
		return status.Errorf(codes.NotFound, "session %q not found", req.GetSessionId())
	}

	slog.Info("subscribe messages started", "session_id", req.GetSessionId())

	for {
		select {
		case update, ok := <-sess.MsgChan():
			if !ok {
				return nil
			}
			if err := stream.Send(&pb.MessageUpdate{
				MessageId: proto.Int64(update.MessageID),
				From:      proto.String(update.From),
				Text:      proto.String(update.Text),
				Timestamp: proto.Int64(update.Timestamp),
			}); err != nil {
				slog.Error("stream send failed", "session_id", req.GetSessionId(), "error", err)
				return err
			}

		case clientErr := <-sess.ErrChan():
			slog.Error("session error during subscribe", "session_id", req.GetSessionId(), "error", clientErr)
			return status.Errorf(codes.Internal, "session error: %v", clientErr)

		case <-stream.Context().Done():
			slog.Info("subscribe messages: client disconnected", "session_id", req.GetSessionId())
			return nil
		}
	}
}
