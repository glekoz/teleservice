.PHONY: proto build run tidy lint

PROTOC_MIN_VERSION := 26

proto:
	@which protoc > /dev/null 2>&1 || (echo "protoc not found. Install protoc >= $(PROTOC_MIN_VERSION)" && exit 1)
	@which protoc-gen-go > /dev/null 2>&1 || go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	@which protoc-gen-go-grpc > /dev/null 2>&1 || go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	mkdir -p gen/telegram
	protoc \
		--proto_path=proto \
		--go_out=gen \
		--go_opt=paths=source_relative \
		--go-grpc_out=gen \
		--go-grpc_opt=paths=source_relative \
		proto/telegram/telegram.proto

tidy:
	go mod tidy

build: tidy
	go build -o bin/teleservice ./cmd/teleservice

run:
	go run ./cmd/teleservice
