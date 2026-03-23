package grpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/glekoz/teleservice/gen/telegram"
	svcgrpc "github.com/glekoz/teleservice/internal/grpc"
	"github.com/glekoz/teleservice/internal/session"
)

type mockManager struct {
	createFn func(ctx context.Context) (*session.Session, error)
	getFn    func(id string) (*session.Session, error)
	deleteFn func(id string) error
}

func (m *mockManager) Create(ctx context.Context) (*session.Session, error) {
	if m.createFn != nil {
		return m.createFn(ctx)
	}
	return nil, errors.New("Create not implemented")
}

func (m *mockManager) Get(id string) (*session.Session, error) {
	if m.getFn != nil {
		return m.getFn(id)
	}
	return nil, errors.New("session not found")
}

func (m *mockManager) Delete(id string) error {
	if m.deleteFn != nil {
		return m.deleteFn(id)
	}
	return errors.New("session not found")
}

type mockStream struct {
	ctx     context.Context
	sent    []*pb.MessageUpdate
	sendErr error
}

func (m *mockStream) Send(u *pb.MessageUpdate) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.sent = append(m.sent, u)
	return nil
}

func (m *mockStream) Context() context.Context     { return m.ctx }
func (m *mockStream) SetHeader(metadata.MD) error  { return nil }
func (m *mockStream) SendHeader(metadata.MD) error { return nil }
func (m *mockStream) SetTrailer(metadata.MD)       {}
func (m *mockStream) SendMsg(any) error            { return nil }
func (m *mockStream) RecvMsg(any) error            { return nil }

func newTestSession(id string) *session.Session {
	_, cancel := context.WithCancel(context.Background())
	return session.NewSession(id, cancel)
}

func grpcCode(err error) codes.Code {
	if s, ok := status.FromError(err); ok {
		return s.Code()
	}
	return codes.Unknown
}

func TestCreateSession_ManagerError(t *testing.T) {
	mgr := &mockManager{
		createFn: func(ctx context.Context) (*session.Session, error) {
			return nil, errors.New("connection refused")
		},
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.CreateSession(context.Background(), &pb.CreateSessionRequest{})
	if grpcCode(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", grpcCode(err))
	}
}

func TestCreateSession_QRReady(t *testing.T) {
	sess := newTestSession("sess-1")
	sess.SendQRURL("tg://login?token=abc123")

	mgr := &mockManager{
		createFn: func(ctx context.Context) (*session.Session, error) {
			return sess, nil
		},
	}
	srv := svcgrpc.NewServer(mgr)

	resp, err := srv.CreateSession(context.Background(), &pb.CreateSessionRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.GetSessionId() != "sess-1" {
		t.Errorf("SessionId = %q; want %q", resp.GetSessionId(), "sess-1")
	}
	if resp.GetQrCode() != "tg://login?token=abc123" {
		t.Errorf("QrCode = %q; want %q", resp.GetQrCode(), "tg://login?token=abc123")
	}
}

func TestCreateSession_SessionError(t *testing.T) {
	sess := newTestSession("sess-err")
	sess.SendError(errors.New("auth failed"))

	mgr := &mockManager{
		createFn: func(ctx context.Context) (*session.Session, error) {
			return sess, nil
		},
		deleteFn: func(id string) error { return nil },
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.CreateSession(context.Background(), &pb.CreateSessionRequest{})
	if grpcCode(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", grpcCode(err))
	}
}

func TestCreateSession_ContextCanceled(t *testing.T) {
	sess := newTestSession("sess-ctx")

	mgr := &mockManager{
		createFn: func(ctx context.Context) (*session.Session, error) {
			return sess, nil
		},
		deleteFn: func(id string) error { return nil },
	}
	srv := svcgrpc.NewServer(mgr)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := srv.CreateSession(ctx, &pb.CreateSessionRequest{})
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
}

func TestDeleteSession_EmptyID(t *testing.T) {
	srv := svcgrpc.NewServer(&mockManager{})

	_, err := srv.DeleteSession(context.Background(), &pb.DeleteSessionRequest{})
	if grpcCode(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", grpcCode(err))
	}
}

func TestDeleteSession_NotFound(t *testing.T) {
	mgr := &mockManager{
		deleteFn: func(id string) error {
			return errors.New("session not found")
		},
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.DeleteSession(context.Background(), &pb.DeleteSessionRequest{SessionId: new("ghost")})
	if grpcCode(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %v", grpcCode(err))
	}
}

func TestDeleteSession_Success(t *testing.T) {
	deleted := ""
	mgr := &mockManager{
		deleteFn: func(id string) error {
			deleted = id
			return nil
		},
	}
	srv := svcgrpc.NewServer(mgr)

	resp, err := srv.DeleteSession(context.Background(), &pb.DeleteSessionRequest{SessionId: new("my-sess")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if deleted != "my-sess" {
		t.Errorf("deleted = %q; want %q", deleted, "my-sess")
	}
}

func TestSendMessage_MissingSessionID(t *testing.T) {
	srv := svcgrpc.NewServer(&mockManager{})

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		Peer: new("@alice"), Text: new("hi"),
	})
	if grpcCode(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", grpcCode(err))
	}
}

func TestSendMessage_MissingPeer(t *testing.T) {
	srv := svcgrpc.NewServer(&mockManager{})

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		SessionId: new("s1"), Text: new("hi"),
	})
	if grpcCode(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", grpcCode(err))
	}
}

func TestSendMessage_MissingText(t *testing.T) {
	srv := svcgrpc.NewServer(&mockManager{})

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		SessionId: new("s1"), Peer: new("@alice"),
	})
	if grpcCode(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", grpcCode(err))
	}
}

func TestSendMessage_SessionNotFound(t *testing.T) {
	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) {
			return nil, errors.New("session not found")
		},
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		SessionId: new("nope"), Peer: new("@alice"), Text: new("hi"),
	})
	if grpcCode(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %v", grpcCode(err))
	}
}

func TestSendMessage_SessionNotAuthorized(t *testing.T) {
	sess := newTestSession("pending-sess")

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		SessionId: new("pending-sess"), Peer: new("@alice"), Text: new("hi"),
	})
	if grpcCode(err) != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition, got %v", grpcCode(err))
	}
}

func TestSendMessage_APINotInitialized(t *testing.T) {
	sess := newTestSession("auth-sess")
	sess.State = session.StateAuthorized

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)

	_, err := srv.SendMessage(context.Background(), &pb.SendMessageRequest{
		SessionId: new("auth-sess"), Peer: new("@alice"), Text: new("hi"),
	})
	if grpcCode(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", grpcCode(err))
	}
}

func TestSubscribeMessages_EmptySessionID(t *testing.T) {
	srv := svcgrpc.NewServer(&mockManager{})
	stream := &mockStream{ctx: context.Background()}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{}, stream)
	if grpcCode(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", grpcCode(err))
	}
}

func TestSubscribeMessages_SessionNotFound(t *testing.T) {
	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) {
			return nil, errors.New("session not found")
		},
	}
	srv := svcgrpc.NewServer(mgr)
	stream := &mockStream{ctx: context.Background()}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("ghost")}, stream)
	if grpcCode(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %v", grpcCode(err))
	}
}

func TestSubscribeMessages_ChannelClosed(t *testing.T) {
	sess := newTestSession("sub-closed")
	sess.CloseMsgChan()

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)
	stream := &mockStream{ctx: context.Background()}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("sub-closed")}, stream)
	if err != nil {
		t.Errorf("expected nil on closed channel, got %v", err)
	}
}

func TestSubscribeMessages_ReceivesMessage(t *testing.T) {
	sess := newTestSession("sub-msg")
	sess.PushMessage(session.MessageUpdate{
		MessageID: 55,
		From:      "@bob",
		Text:      "world",
		Timestamp: 9999,
	})
	sess.CloseMsgChan()

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)
	stream := &mockStream{ctx: context.Background()}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("sub-msg")}, stream)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(stream.sent) != 1 {
		t.Fatalf("expected 1 message sent, got %d", len(stream.sent))
	}
	got := stream.sent[0]
	if got.GetMessageId() != 55 {
		t.Errorf("MessageId = %d; want 55", got.GetMessageId())
	}
	if got.GetFrom() != "@bob" {
		t.Errorf("From = %q; want %q", got.GetFrom(), "@bob")
	}
	if got.GetText() != "world" {
		t.Errorf("Text = %q; want %q", got.GetText(), "world")
	}
}

func TestSubscribeMessages_ClientDisconnects(t *testing.T) {
	sess := newTestSession("sub-disc")

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already done
	stream := &mockStream{ctx: ctx}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("sub-disc")}, stream)
	if err != nil {
		t.Errorf("expected nil on client disconnect, got %v", err)
	}
}

func TestSubscribeMessages_SessionError(t *testing.T) {
	sess := newTestSession("sub-err")
	sess.SendError(errors.New("client crashed"))

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)
	stream := &mockStream{ctx: context.Background()}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("sub-err")}, stream)
	if grpcCode(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", grpcCode(err))
	}
}

func TestSubscribeMessages_StreamSendError(t *testing.T) {
	sess := newTestSession("sub-send-err")
	sess.PushMessage(session.MessageUpdate{MessageID: 1, Text: "hi"})
	sess.CloseMsgChan()

	mgr := &mockManager{
		getFn: func(id string) (*session.Session, error) { return sess, nil },
	}
	srv := svcgrpc.NewServer(mgr)
	stream := &mockStream{
		ctx:     context.Background(),
		sendErr: errors.New("transport closed"),
	}

	err := srv.SubscribeMessages(&pb.SubscribeMessagesRequest{SessionId: new("sub-send-err")}, stream)
	if err == nil {
		t.Error("expected error when stream.Send fails")
	}
}
