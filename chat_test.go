package ollamacloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client, err := NewClient(WithAPIKey("test-key"), WithBaseURL(srv.URL))
	require.NoError(t, err)

	return client
}

func TestChat(t *testing.T) {
	t.Run("sends bearer token, JSON content type, and stream false", func(t *testing.T) {
		var (
			gotAuth        string
			gotContentType string
			gotMethod      string
			gotPath        string
			gotBody        map[string]any
		)
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotContentType = r.Header.Get("Content-Type")
			gotMethod = r.Method
			gotPath = r.URL.Path
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_ = json.NewEncoder(w).Encode(map[string]any{"done": true})
		}))

		_, err := client.Chat(context.Background(), ChatRequest{
			Model:    "gpt-oss:20b",
			Messages: []Message{{Role: RoleUser, Content: "hi"}},
		})

		require.NoError(t, err)
		assert.Equal(t, "Bearer test-key", gotAuth)
		assert.Equal(t, "application/json", gotContentType)
		assert.Equal(t, http.MethodPost, gotMethod)
		assert.Equal(t, "/api/chat", gotPath)
		assert.Equal(t, false, gotBody["stream"])
		assert.Equal(t, "gpt-oss:20b", gotBody["model"])
	})

	t.Run("decodes a completed response including metrics", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{
				"model": "gpt-oss:20b",
				"created_at": "2026-08-14T12:00:00Z",
				"message": {"role": "assistant", "content": "hello there"},
				"done": true,
				"done_reason": "stop",
				"total_duration": 1500000000,
				"eval_count": 12,
				"eval_duration": 900000000
			}`))
		}))

		resp, err := client.Chat(context.Background(), ChatRequest{Model: "gpt-oss:20b"})

		require.NoError(t, err)
		assert.Equal(t, "hello there", resp.Message.Content)
		assert.Equal(t, RoleAssistant, resp.Message.Role)
		assert.True(t, resp.Done)
		assert.Equal(t, "stop", resp.DoneReason)
		assert.Equal(t, 12, resp.EvalCount)
		assert.Equal(t, 1500*time.Millisecond, resp.TotalDuration)
		assert.Equal(t, 900*time.Millisecond, resp.EvalDuration)
		assert.Equal(t, time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC), resp.CreatedAt)
	})

	t.Run("returns APIError for non-2xx responses", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error": "invalid api key"}`))
		}))

		resp, err := client.Chat(context.Background(), ChatRequest{Model: "gpt-oss:20b"})

		assert.Nil(t, resp)
		var apiErr *APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
		assert.Equal(t, "invalid api key", apiErr.Message)
	})

	t.Run("keeps a raw non-JSON error body as the message", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>bad gateway</html>"))
		}))

		_, err := client.Chat(context.Background(), ChatRequest{Model: "gpt-oss:20b"})

		var apiErr *APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, "<html>bad gateway</html>", apiErr.Message)
	})

	t.Run("returns the context error when cancelled", func(t *testing.T) {
		release := make(chan struct{})
		client := newTestClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		// Registered after newTestClient so it runs before srv.Close (LIFO),
		// unblocking the handler the server is still waiting on.
		t.Cleanup(func() { close(release) })

		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()

		_, err := client.Chat(ctx, ChatRequest{Model: "gpt-oss:20b"})

		require.Error(t, err)
		assert.True(t, errors.Is(err, context.Canceled))
	})
}
