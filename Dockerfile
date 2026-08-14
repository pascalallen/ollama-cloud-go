FROM golang:1.26-alpine AS go-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -v -o /usr/local/bin/ollama-chat ./cmd/ollama-chat

FROM alpine:latest
RUN apk add --no-cache ca-certificates
COPY --from=go-builder /usr/local/bin/ollama-chat /usr/local/bin/ollama-chat
ENTRYPOINT ["/usr/local/bin/ollama-chat"]
