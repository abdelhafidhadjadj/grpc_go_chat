FROM golang:alpine AS builder

RUN apk add --no-cache protobuf-dev

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Install SPECIFIC compatible versions of protoc plugins
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.35.1
RUN go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

# Copy source
COPY . .

# Generate protobuf (this will use your locally generated files if copied)
RUN protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto/chat.proto

# Tidy
RUN go mod tidy

# Build
RUN CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server/main.go

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/

COPY --from=builder /server .

EXPOSE 8080 50051

CMD ["./server"]