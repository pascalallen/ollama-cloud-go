//go:build integration

package ollamacloud

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// integrationModel is a cloud model expected to be available; see
// https://ollama.com/search?c=cloud for the current catalog.
const integrationModel = "gpt-oss:20b"

func TestIntegrationChat(t *testing.T) {
	if os.Getenv("OLLAMA_API_KEY") == "" {
		t.Skip("OLLAMA_API_KEY not set")
	}

	client, err := NewClient()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	req := ChatRequest{
		Model:    integrationModel,
		Messages: []Message{{Role: RoleUser, Content: "Reply with the single word: pong"}},
	}

	t.Run("completes a non-streaming chat against ollama.com", func(t *testing.T) {
		resp, err := client.Chat(ctx, req)

		require.NoError(t, err)
		assert.True(t, resp.Done)
		assert.NotEmpty(t, resp.Message.Content)
		assert.Positive(t, resp.EvalCount)
	})

	t.Run("streams a chat against ollama.com ending with a done chunk", func(t *testing.T) {
		var content string
		var sawDone bool
		for chunk, err := range client.ChatStream(ctx, req) {
			require.NoError(t, err)
			content += chunk.Message.Content
			if chunk.Done {
				sawDone = true
				assert.Positive(t, chunk.EvalCount)
			}
		}

		assert.True(t, sawDone)
		assert.NotEmpty(t, content)
	})
}
