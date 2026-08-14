package ollamacloud

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Message roles accepted by the Ollama Cloud chat API.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message is a single chat message.
type Message struct {
	Role     string `json:"role"`
	Content  string `json:"content"`
	Thinking string `json:"thinking,omitempty"`
}

// Options holds model parameters such as {"temperature": 0.7}. Keys and
// values pass through to the API verbatim.
type Options map[string]any

// ChatRequest describes a chat completion request. There is no stream field:
// Chat sends stream=false and ChatStream sends stream=true, so the mode
// always matches the method called.
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Options  Options   `json:"options,omitempty"`
	Think    *bool     `json:"think,omitempty"`
}

type chatRequestWire struct {
	ChatRequest
	Stream bool `json:"stream"`
}

// Metrics carries the timing and token counts reported on a completed
// response. Durations arrive from the API as integer nanoseconds and decode
// directly into time.Duration.
type Metrics struct {
	TotalDuration      time.Duration `json:"total_duration"`
	LoadDuration       time.Duration `json:"load_duration"`
	PromptEvalCount    int           `json:"prompt_eval_count"`
	PromptEvalDuration time.Duration `json:"prompt_eval_duration"`
	EvalCount          int           `json:"eval_count"`
	EvalDuration       time.Duration `json:"eval_duration"`
}

// ChatResponse is a complete (non-streaming) chat response.
type ChatResponse struct {
	Model      string    `json:"model"`
	CreatedAt  time.Time `json:"created_at"`
	Message    Message   `json:"message"`
	Done       bool      `json:"done"`
	DoneReason string    `json:"done_reason,omitempty"`
	Metrics
}

// ChatChunk is one NDJSON line of a streaming chat response. The final chunk
// has Done set and carries the Metrics.
type ChatChunk ChatResponse

// Chat sends a chat request and blocks until the complete response arrives.
func (c *Client) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	resp, err := c.postChat(ctx, chatRequestWire{ChatRequest: req, Stream: false})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var out ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("ollamacloud: decoding chat response: %w", err)
	}

	return &out, nil
}
