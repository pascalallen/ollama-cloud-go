# ollama-cloud-go

[![Go Reference](https://pkg.go.dev/badge/github.com/pascalallen/ollama-cloud-go.svg)](https://pkg.go.dev/github.com/pascalallen/ollama-cloud-go)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/pascalallen/ollama-cloud-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/pascalallen/ollama-cloud-go)](https://goreportcard.com/report/github.com/pascalallen/ollama-cloud-go)
![GitHub Workflow Status (with branch)](https://img.shields.io/github/actions/workflow/status/pascalallen/ollama-cloud-go/go.yml?branch=main)
![GitHub](https://img.shields.io/github/license/pascalallen/ollama-cloud-go)
![GitHub code size in bytes](https://img.shields.io/github/languages/code-size/pascalallen/ollama-cloud-go)

ollama-cloud-go is a dependency-free Go client for the [Ollama Cloud](https://docs.ollama.com/cloud) API. It supports non-streaming and streaming (NDJSON) chat completions; streams are exposed as an `iter.Seq2` you simply `range` over. No local Ollama install or GPU is required — requests go straight to `https://ollama.com` with an API key.

Create an API key at [ollama.com/settings/keys](https://ollama.com/settings/keys) and export it as `OLLAMA_API_KEY`.

## Installation

Use the Go CLI tool [go](https://go.dev/dl/) to install ollama-cloud-go.

```bash
go get github.com/pascalallen/ollama-cloud-go
```

## Usage

```go
import (
    "context"
    "fmt"
    "log"

    ollamacloud "github.com/pascalallen/ollama-cloud-go"
)

client, err := ollamacloud.NewClient() // reads OLLAMA_API_KEY; or ollamacloud.WithAPIKey("...")
if err != nil {
    log.Fatal(err)
}

req := ollamacloud.ChatRequest{
    Model: "gpt-oss:20b", // catalog: https://ollama.com/search?c=cloud
    Messages: []ollamacloud.Message{
        {Role: ollamacloud.RoleUser, Content: "Why is the sky blue?"},
    },
}

// Non-streaming
resp, err := client.Chat(context.Background(), req)
if err != nil {
    log.Fatal(err)
}
fmt.Println(resp.Message.Content)

// Streaming — the final chunk has Done set and carries the metrics
for chunk, err := range client.ChatStream(context.Background(), req) {
    if err != nil {
        log.Fatal(err)
    }
    fmt.Print(chunk.Message.Content)
}
```

API errors are typed: `errors.As(err, &apiErr)` with `var apiErr *ollamacloud.APIError` exposes the HTTP status code and server message. Cancellation and deadlines come from the `context.Context`; the default `http.Client` deliberately has no timeout so long streams are never cut off mid-response.

## CLI

`cmd/ollama-chat` is a small demo CLI that streams a completion to stdout (stats go to stderr, so stdout stays pipeable):

```bash
export OLLAMA_API_KEY=...
go run ./cmd/ollama-chat "Why is the sky blue?"
echo "Summarize: ..." | go run ./cmd/ollama-chat -model gpt-oss:120b
```

Or containerized via the dev container — no Go on the host, and no exports either, since the key is read from `.env` (see `.env.example`):

```bash
bin/up
bin/exec go run ./cmd/ollama-chat "Why is the sky blue?"
```

Or as a standalone image:

```bash
docker build -t ollama-chat .
docker run --rm --env-file .env ollama-chat "Why is the sky blue?"
```

## Development

Everything runs inside Docker; the host needs only Docker itself.

```bash
bin/up                                  # start the dev container
bin/exec go test -race -cover ./...     # run the test suite
bin/exec gofmt -l .                     # formatting check
bin/down                                # tear down
```

The test suite is fully hermetic (`httptest`-driven). Live tests against ollama.com are opt-in — put your key in `.env` (see `.env.example`) and run:

```bash
bin/exec go test -tags=integration -run TestIntegration ./...
```

## License

[MIT](https://choosealicense.com/licenses/mit/)
