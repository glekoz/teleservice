# teleservice

A gRPC service that manages multiple independent Telegram sessions via QR-based authentication.
Built with [gotd/td](https://github.com/gotd/td) (MTProto) and [gRPC-Go](https://github.com/grpc/grpc-go).

---

## Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| Go | 1.26+ | Runtime and build |
| protoc | 26+ | Proto code generation |
| protoc-gen-go | latest | Go proto plugin |
| protoc-gen-go-grpc | latest | Go gRPC plugin |
| grpcurl | any | Manual API testing (optional) |

Install proto plugins:
```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

Get Telegram API credentials at https://my.telegram.org → API development tools.

---

## Setup

```bash
# Clone the repository
git clone https://github.com/glekoz/teleservice
cd teleservice

# Install Go dependencies
go mod tidy

# Generate gRPC code from proto (already committed to gen/)
make proto
```

---

## Configuration

Set the following environment variables before running:

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `APP_ID` | Yes | — | Telegram API ID (integer from my.telegram.org) |
| `APP_HASH` | Yes | — | Telegram API hash (from my.telegram.org) |
| `GRPC_PORT` | No | `50051` | gRPC listen port |

---

## Running

```bash
# Build binary
make build
APP_ID=12345 APP_HASH=your_hash ./bin/teleservice

# Or run directly
APP_ID=12345 APP_HASH=your_hash make run

# Or with go run
APP_ID=12345 APP_HASH=your_hash go run ./cmd/teleservice
```

The server starts listening on `:50051` (or your configured port).

---

## API Reference

### CreateSession

Creates a new Telegram session and returns a QR code for authentication.

```bash
grpcurl -plaintext -d '{}' localhost:50051 pact.telegram.TelegramService/CreateSession
```

Response:
```json
{
  "sessionId": "550e8400-e29b-41d4-a716-446655440000",
  "qrCode": "tg://login?token=AAABBBCCC..."
}
```

**Authentication flow:**
1. Call `CreateSession` — receive `qrCode`
2. Render the `qrCode` string as a QR image (e.g. with `qrencode` or any QR library)
3. Open Telegram on your phone → **Settings → Devices → Scan QR code**
4. Scan the QR — the session is now authorized

```bash
# Render QR in terminal (requires qrencode)
echo -n "tg://login?token=AAABBB..." | qrencode -t ansiutf8
```

---

### DeleteSession

Stops a Telegram session and releases all associated resources.

```bash
grpcurl -plaintext \
  -d '{"session_id": "550e8400-e29b-41d4-a716-446655440000"}' \
  localhost:50051 pact.telegram.TelegramService/DeleteSession
```

---

### SendMessage

Sends a text message through a session. The session must be authorized first.

```bash
grpcurl -plaintext \
  -d '{
    "session_id": "550e8400-e29b-41d4-a716-446655440000",
    "peer": "@durov",
    "text": "Hello!"
  }' \
  localhost:50051 pact.telegram.TelegramService/SendMessage
```

Response:
```json
{ "messageId": 42 }
```

`peer` accepts: `@username`, `+phone_number`, or `t.me/username`.

---

### SubscribeMessages

Opens a server-side streaming connection that delivers incoming messages in real time.

```bash
grpcurl -plaintext \
  -d '{"session_id": "550e8400-e29b-41d4-a716-446655440000"}' \
  localhost:50051 pact.telegram.TelegramService/SubscribeMessages
```

Stream output (one JSON object per incoming message):
```json
{
  "messageId": 101,
  "from": "@alice",
  "text": "Hey there!",
  "timestamp": 1718000000
}
```

The stream stays open until the session is deleted or the client disconnects.

---

## Go Client Example

```go
package main

import (
    "context"
    "fmt"
    "log"

    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"

    pb "github.com/glekoz/teleservice/gen/telegram"
)

func main() {
    conn, err := grpc.NewClient("localhost:50051",
        grpc.WithTransportCredentials(insecure.NewCredentials()),
    )
    if err != nil {
        log.Fatal(err)
    }
    defer conn.Close()

    client := pb.NewTelegramServiceClient(conn)
    ctx := context.Background()

    // Create session
    resp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{})
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Session ID: %s\nQR URL: %s\n", resp.GetSessionId(), resp.GetQrCode())

    // Scan the QR, then send a message
    _, err = client.SendMessage(ctx, &pb.SendMessageRequest{
        SessionId: resp.GetSessionId(),
        Peer:      "@username",
        Text:      "Hello from teleservice!",
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

---

## Architecture

### Overview

```
gRPC Client
     │
     ▼
internal/grpc/server.go      ← 4 RPC handlers
     │
     ▼
internal/session/manager.go  ← thread-safe session registry
     │  (one goroutine per session)
     ▼
telegram.Client (gotd/td)    ← MTProto connection
     │
     ├── internal/auth/qr.go         ← QR login flow
     ├── internal/session/handlers.go ← message dispatcher
     └── internal/messaging/send.go  ← outgoing messages
```

### Session Isolation

Each session runs in its own goroutine with its own:
- `context.Context` (canceled on delete)
- `telegram.Client` with in-memory session storage
- Buffered message channel (capacity 256)
- Error channel

A panic in one session is recovered and reported via `errChan`; it does not affect other sessions.

### QR Authentication Flow

```
CreateSession RPC
      │ manager.Create() → goroutine launched
      ▼
 StatePending   ← client.Run running, ExportLoginToken called
      │             QR URL sent to qrReady channel
      │
      ▼ (gRPC handler reads qrReady, returns URL to caller)
      │
      │ user scans QR on Telegram mobile
      ▼
 StateAuthorized ← UpdateLoginToken received, loginDone closed
      │
      │ messages flow via dispatcher → msgChan → SubscribeMessages
      ▼
 StateDeleted  ← DeleteSession called, context canceled
```

QR tokens expire (~30s). The service automatically re-exports a fresh token before expiry.

### Message Fan-out

The `tg.UpdateDispatcher` pushes incoming messages to `sess.msgChan` (non-blocking). If the channel is full, the message is dropped and a WARN is logged — the Telegram update pipeline is never blocked. The `SubscribeMessages` gRPC handler reads from this channel and forwards to the gRPC stream.

---

## Project Structure

```
teleservice/
├── cmd/teleservice/main.go          # Entry point
├── internal/
│   ├── config/config.go             # Configuration (env vars)
│   ├── session/
│   │   ├── state.go                 # Session lifecycle states
│   │   ├── session.go               # Session struct + channels
│   │   ├── manager.go               # Session registry + runClient
│   │   ├── handlers.go              # Update dispatcher handlers
│   │   └── storage.go               # In-memory session storage
│   ├── auth/qr.go                   # QR login flow
│   ├── messaging/send.go            # Outgoing message sender
│   ├── runner/runner.go             # Client lifecycle runner
│   └── grpc/server.go               # gRPC service implementation
├── proto/telegram/telegram.proto    # Service definition
├── gen/telegram/                    # Generated protobuf code
├── Makefile
└── README.md
```
