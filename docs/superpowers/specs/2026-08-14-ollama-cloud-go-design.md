# Plan: `ollama-cloud-go` — Go client library for Ollama Cloud

## Context

Pascal wants a Go client for **Ollama Cloud** as a real-world learning project. Assessment: worth building. Ollama Cloud is a plain HTTPS API (`https://ollama.com/api/*`, `Authorization: Bearer $OLLAMA_API_KEY`) — no local Ollama toolchain, no GPU; the "containerized, nothing on the host" requirement is satisfied by construction (host needs only Docker). Ollama ships official SDKs for Python/JS only, so a dependency-light Go client fills a real gap and fits Pascal's OSS/Medium lane. Bonus: carline has a designed-but-unimplemented Ollama NDJSON client (`carline/docs/superpowers/plans/2026-04-13-llm-assistant.md` ~lines 380–500 — NDJSON scan-loop prior art) — this library proves out that pattern.

## Decisions (confirmed with Pascal)

- **Shape**: reusable library + demo CLI under `cmd/` — pubsub/hmac library-quality bar (flat root package, semver, `-race` tests, govulncheck CI). NOT the DDD/CQRS service scaffold.
- **Repo/module**: dir `~/code/ollama-cloud-go`, module `github.com/pascalallen/ollama-cloud-go`, package `ollamacloud`, `go 1.26` (matches pubsub/hmac).
- **v1 scope**: `POST /api/chat` only — non-streaming + streaming (NDJSON). Types leave room for tool calls/thinking/embed later without breaking changes.
- **HTTP layer**: hand-rolled `net/http`, zero runtime deps; testify is the only (test-)dependency.
- **Streaming surface**: `ChatStream(ctx, req) iter.Seq2[ChatChunk, error]`.
- Model names are always caller-supplied config (cloud catalog has deprecations scheduled through 2026); the CLI's `-model` default is `gpt-oss:20b` (verify at smoke time; docs use `gpt-oss:120b`).
- Git: I init the repo only; Pascal creates the GitHub repo and handles all commits/pushes/tags himself.

## File layout

```
ollama-cloud-go/
├── go.mod / go.sum             # module github.com/pascalallen/ollama-cloud-go; go 1.26; testify test-only
├── doc.go                      # package ollamacloud doc comment (pubsub tone)
├── client.go                   # Client, Option funcs, NewClient, shared newRequest/decodeError helpers
├── chat.go                     # ChatRequest, Message, Options, Metrics, ChatResponse, ChatChunk + Chat()
├── stream.go                   # ChatStream() iter.Seq2 NDJSON loop (the hard part)
├── errors.go                   # APIError, ErrMissingAPIKey
├── client_test.go / chat_test.go / stream_test.go
├── integration_test.go         # //go:build integration — live smoke, skips w/o OLLAMA_API_KEY
├── cmd/ollama-chat/main.go     # demo CLI (~90 lines, stdlib only)
├── bin/{up,down,exec}          # carline-style bash: up=compose up -d --wait; exec=compose exec go "$@"
├── compose.yaml                # single `go` service: golang:1.26-alpine, bind mount, sleep infinity,
│                               #   go-mod + go-build cache volumes, GOFLAGS=-buildvcs=false, env_file .env (required: false)
├── Dockerfile                  # 2-stage CLI build (CGO_ENABLED=0; alpine + ca-certificates for TLS)
├── .github/workflows/go.yml    # clone of pubsub's CI + `go build ./...` step (cmd/ isn't compiled by tests)
├── docs/superpowers/specs/2026-08-14-ollama-cloud-go-design.md   # this design, committed into the repo
├── README.md                   # pubsub-style: badges, install, Chat + range-over ChatStream usage, CLI, Docker dev, testing
├── LICENSE (MIT 2026) · .env.example (OLLAMA_API_KEY=) · .gitignore (.idea, /coverage.out, /.env)
```

## Public API surface

```go
const DefaultBaseURL = "https://ollama.com"

type Option func(*Client)
func WithBaseURL(baseURL string) Option      // trims trailing "/"
func WithAPIKey(key string) Option
func WithHTTPClient(h *http.Client) Option   // default &http.Client{} — NO client timeout (streams); ctx governs cancellation

func NewClient(opts ...Option) (*Client, error)
// key resolution: WithAPIKey > os.Getenv("OLLAMA_API_KEY"); still empty → (nil, ErrMissingAPIKey). Fail fast, not 401-at-first-call.

var ErrMissingAPIKey = errors.New("ollamacloud: missing API key (set OLLAMA_API_KEY or use WithAPIKey)")
type APIError struct { StatusCode int; Message string }   // errors.As-able; non-JSON error bodies land raw (length-capped) in Message

const ( RoleSystem = "system"; RoleUser = "user"; RoleAssistant = "assistant"; RoleTool = "tool" )

type Message struct {
    Role     string `json:"role"`
    Content  string `json:"content"`
    Thinking string `json:"thinking,omitempty"`  // thinking models; ToolCalls added later = non-breaking
}
type Options map[string]any                      // {"temperature": 0.7} — decoupled from ollama's option list
type ChatRequest struct {
    Model    string    `json:"model"`
    Messages []Message `json:"messages"`
    Options  Options   `json:"options,omitempty"`
    Think    *bool     `json:"think,omitempty"`
}
type Metrics struct {   // int64 ns decode directly into time.Duration
    TotalDuration, LoadDuration, PromptEvalDuration, EvalDuration time.Duration
    PromptEvalCount, EvalCount int
}   // json tags: total_duration, load_duration, prompt_eval_count, prompt_eval_duration, eval_count, eval_duration
type ChatResponse struct {
    Model string; CreatedAt time.Time; Message Message; Done bool; DoneReason string
    Metrics
}
type ChatChunk ChatResponse   // named distinct type; free to diverge later

func (c *Client) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
func (c *Client) ChatStream(ctx context.Context, req ChatRequest) iter.Seq2[ChatChunk, error]
```

**No exported `Stream` field.** Marshaling goes through an unexported `chatRequestWire{ ChatRequest; Stream bool }`; `Chat` sends `stream:false`, `ChatStream` sends `stream:true`. Mode is chosen structurally by which method you call — a mismatched request is unrepresentable.

## Streaming mechanics (stream.go)

Inside `func(yield func(ChatChunk, error) bool)`:
1. Marshal wire struct; build `http.NewRequestWithContext` POST `{base}/api/chat`; headers `Authorization: Bearer`, `Content-Type: application/json`, `Accept: application/x-ndjson` (helpers shared with `Chat`).
2. Any pre-stream failure (marshal/build/Do/non-2xx) → yield exactly once `(ChatChunk{}, err)`, return. Non-2xx decodes `{"error":...}` via `io.LimitReader` (1 MiB) into `*APIError`.
3. `defer resp.Body.Close()` **inside the iterator closure** — when the caller `break`s, `yield` returns false → iterator returns → defer runs. No goroutines, no leaked connections, even on caller panic.
4. `bufio.Scanner` with `sc.Buffer(make([]byte, 0, 64*1024), 1<<20)` (default 64 KiB cap would `ErrTooLong` on fat thinking/content lines).
5. Loop: per-iteration `ctx.Done()` select → yield `ctx.Err()`; skip blank lines; unmarshal failure = yielded error (no silent skip); `if !yield(chunk, nil) return`; `if chunk.Done return` — **the final stats chunk is yielded first**.
6. After loop: `sc.Err()` normalized to `ctx.Err()` when the ctx is dead (so `errors.Is(err, context.Canceled)` works when transport aborts mid-`Scan`); stream ending without `done:true` yields an `io.ErrUnexpectedEOF`-wrapped error.

`ChatStream` is lazy (no I/O until ranged) and single-use — documented.

## Demo CLI (`cmd/ollama-chat`)

Flags `-model` (default `gpt-oss:20b`), `-system`. Prompt from args, else stdin (pipeable). `signal.NotifyContext(…, os.Interrupt)` so Ctrl-C cancels the stream. Streams `chunk.Message.Content` to stdout; on the `Done` chunk prints eval_count + tokens/sec summary to **stderr** (stdout stays pipeable). `ErrMissingAPIKey` → friendly hint, exit 1.

## Testing plan

testify, `t.Run` subtests reading as sentences, `t.Parallel()` where safe (`t.Setenv` tests can't). All hermetic via `httptest.Server` + `WithBaseURL(srv.URL)`:

- **client_test.go**: missing-key error; env fallback; `WithAPIKey` beats env; base-URL slash trim.
- **chat_test.go**: bearer/content-type/`stream:false` asserted server-side; response decode incl. Metrics as `time.Duration`; 401 → `errors.As` `*APIError`; blocked handler + cancel → `context.Canceled`.
- **stream_test.go**: chunk order ending with `Done`+stats; `stream:true` forced in payload; unreachable host → exactly one error yield; 401 → `APIError` before any chunk; mid-stream cancel; **early-break closes body** (handler observes `r.Context().Done()`, test asserts via channel + timeout); ~200 KiB line survives scanner; malformed NDJSON errors; missing `done:true` errors.
- **integration_test.go**: `//go:build integration` + skip w/o `OLLAMA_API_KEY`; one live Chat + ChatStream against ollama.com. Tag over `-short` so plain `go test ./...` is hermetic everywhere; live is explicit opt-in: `bin/exec go test -tags=integration ./...`.

## CI

`.github/workflows/go.yml` mirrors `pubsub/.github/workflows/go.yml` (gofmt check, vet, `go test -race -cover ./...`, govulncheck; checkout@v5, setup-go@v6 `go-version-file: go.mod`) + added `go build ./...` step. Same filename keeps the README badge pattern.

## Implementation order

1. `mkdir ~/code/ollama-cloud-go && git init`; `.gitignore`, `LICENSE`, `.env.example`; copy this design into `docs/superpowers/specs/2026-08-14-ollama-cloud-go-design.md`.
2. `compose.yaml` + `bin/{up,down,exec}` (`chmod +x`); `bin/up`; verify `bin/exec go version` → go1.26.x.
3. `bin/exec go mod init github.com/pascalallen/ollama-cloud-go`.
4. TDD (superpowers:test-driven-development), all inside `bin/exec`: `errors.go` → `client.go` → `chat.go` → `stream.go`, each with its tests; testify at first test; `doc.go` last.
5. `cmd/ollama-chat/main.go`; `bin/exec go build ./...`.
6. `integration_test.go`; `Dockerfile`; `.github/workflows/go.yml`; `README.md`.

## Verification

- Green gate (all in Docker): `bin/exec gofmt -l .` empty · `bin/exec go vet ./...` · `bin/exec go build ./...` · `bin/exec go test -race -cover ./...`.
- Live smoke (needs Pascal's real key in `.env` — will ask when we get there): `bin/exec go run ./cmd/ollama-chat "Say hello in five words"` streams tokens; Ctrl-C cancels cleanly; then `bin/exec go test -tags=integration ./...`.
- **Verify wire-format assumptions against the live response before calling it done** (green tests ≠ correctness): `done_reason`/duration field names, `created_at` RFC3339, model availability of `gpt-oss:20b` (fallback `gpt-oss:120b`).
- Containerized CLI: `docker build -t ollama-chat . && docker run --rm -e OLLAMA_API_KEY ollama-chat "why is the sky blue?"`.
- Pascal handles GitHub repo creation, commits, and the eventual `v0.1.0`/`v1.0.0` semver tag.

## Risks

- Cloud wire format is assumed identical to local ollama's `api/types.go` — confirmed shape during live smoke before tagging.
- 429/5xx bodies may be LB HTML, not JSON — covered by APIError's raw-body fallback.
- `env_file: required: false` needs Compose ≥ 2.24; fallback is `cp .env.example .env` in `bin/up`.
- No retry/backoff in v1 (deliberate YAGNI); noted in README as caller responsibility / future addition.
