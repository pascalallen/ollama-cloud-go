package ollamacloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeChunk(t *testing.T, w http.ResponseWriter, chunk ChatChunk) {
	t.Helper()

	data, err := json.Marshal(chunk)
	require.NoError(t, err)
	_, err = w.Write(append(data, '\n'))
	require.NoError(t, err)
	w.(http.Flusher).Flush()
}

func contentChunk(content string) ChatChunk {
	return ChatChunk{Message: Message{Role: RoleAssistant, Content: content}}
}

func TestChatStream(t *testing.T) {
	t.Run("yields chunks in order and ends with the done chunk", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeChunk(t, w, contentChunk("Hello"))
			writeChunk(t, w, contentChunk(" world"))
			writeChunk(t, w, ChatChunk{Done: true, DoneReason: "stop", Metrics: Metrics{EvalCount: 2}})
		}))

		var contents []string
		var last ChatChunk
		for chunk, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			require.NoError(t, err)
			contents = append(contents, chunk.Message.Content)
			last = chunk
		}

		assert.Equal(t, []string{"Hello", " world", ""}, contents)
		assert.True(t, last.Done)
		assert.Equal(t, "stop", last.DoneReason)
		assert.Equal(t, 2, last.EvalCount)
	})

	t.Run("forces stream true in the request payload", func(t *testing.T) {
		var gotStream any
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			gotStream = body["stream"]
			writeChunk(t, w, ChatChunk{Done: true})
		}))

		for _, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			require.NoError(t, err)
		}

		assert.Equal(t, true, gotStream)
	})

	t.Run("yields exactly one error when the request cannot be sent", func(t *testing.T) {
		client, err := NewClient(WithAPIKey("key"), WithBaseURL("http://127.0.0.1:1"))
		require.NoError(t, err)

		var yields int
		var lastErr error
		for _, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			yields++
			lastErr = err
		}

		assert.Equal(t, 1, yields)
		require.Error(t, lastErr)
	})

	t.Run("yields APIError before any chunk on auth failure", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error": "invalid api key"}`))
		}))

		var yields int
		var lastErr error
		for chunk, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			yields++
			lastErr = err
			assert.Zero(t, chunk)
		}

		assert.Equal(t, 1, yields)
		var apiErr *APIError
		require.ErrorAs(t, lastErr, &apiErr)
		assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	})

	t.Run("stops with the context error on mid-stream cancel", func(t *testing.T) {
		release := make(chan struct{})
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			writeChunk(t, w, contentChunk("one"))
			writeChunk(t, w, contentChunk("two"))
			select {
			case <-r.Context().Done():
			case <-release:
			}
		}))
		t.Cleanup(func() { close(release) })

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		var contents []string
		var lastErr error
		for chunk, err := range client.ChatStream(ctx, ChatRequest{Model: "m"}) {
			if err != nil {
				lastErr = err
				break
			}
			contents = append(contents, chunk.Message.Content)
			if len(contents) == 2 {
				cancel()
			}
		}

		assert.Equal(t, []string{"one", "two"}, contents)
		require.Error(t, lastErr)
		assert.True(t, errors.Is(lastErr, context.Canceled))
	})

	t.Run("closes the response body when the caller breaks early", func(t *testing.T) {
		disconnected := make(chan struct{})
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			for i := 0; ; i++ {
				select {
				case <-r.Context().Done():
					close(disconnected)
					return
				default:
				}
				data, err := json.Marshal(contentChunk(fmt.Sprintf("chunk %d", i)))
				require.NoError(t, err)
				if _, err := w.Write(append(data, '\n')); err != nil {
					close(disconnected)
					return
				}
				w.(http.Flusher).Flush()
				time.Sleep(5 * time.Millisecond)
			}
		}))

		for _, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			require.NoError(t, err)
			break
		}

		select {
		case <-disconnected:
		case <-time.After(5 * time.Second):
			t.Fatal("server never observed the client disconnect; response body was not closed")
		}
	})

	t.Run("handles chunk lines larger than the default scanner buffer", func(t *testing.T) {
		bigContent := strings.Repeat("a", 200*1024)
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeChunk(t, w, contentChunk(bigContent))
			writeChunk(t, w, ChatChunk{Done: true})
		}))

		var contents []string
		for chunk, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			require.NoError(t, err)
			contents = append(contents, chunk.Message.Content)
		}

		require.Len(t, contents, 2)
		assert.Equal(t, bigContent, contents[0])
	})

	t.Run("yields an error on malformed NDJSON", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeChunk(t, w, contentChunk("ok"))
			_, _ = w.Write([]byte("this is not json\n"))
			w.(http.Flusher).Flush()
		}))

		var contents []string
		var lastErr error
		for chunk, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			if err != nil {
				lastErr = err
				break
			}
			contents = append(contents, chunk.Message.Content)
		}

		assert.Equal(t, []string{"ok"}, contents)
		require.Error(t, lastErr)
	})

	t.Run("yields an error when the stream ends without a done chunk", func(t *testing.T) {
		client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeChunk(t, w, contentChunk("partial"))
		}))

		var lastErr error
		for _, err := range client.ChatStream(context.Background(), ChatRequest{Model: "m"}) {
			if err != nil {
				lastErr = err
			}
		}

		require.Error(t, lastErr)
		assert.True(t, errors.Is(lastErr, io.ErrUnexpectedEOF))
	})
}
