package ollamacloud

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Run("returns ErrMissingAPIKey when no key is configured", func(t *testing.T) {
		t.Setenv("OLLAMA_API_KEY", "")

		client, err := NewClient()

		require.ErrorIs(t, err, ErrMissingAPIKey)
		assert.Nil(t, client)
	})

	t.Run("falls back to the OLLAMA_API_KEY environment variable", func(t *testing.T) {
		t.Setenv("OLLAMA_API_KEY", "env-key")

		client, err := NewClient()

		require.NoError(t, err)
		assert.Equal(t, "env-key", client.apiKey)
	})

	t.Run("prefers WithAPIKey over the environment", func(t *testing.T) {
		t.Setenv("OLLAMA_API_KEY", "env-key")

		client, err := NewClient(WithAPIKey("option-key"))

		require.NoError(t, err)
		assert.Equal(t, "option-key", client.apiKey)
	})

	t.Run("defaults the base URL to ollama.com", func(t *testing.T) {
		client, err := NewClient(WithAPIKey("key"))

		require.NoError(t, err)
		assert.Equal(t, DefaultBaseURL, client.baseURL)
	})

	t.Run("trims a trailing slash from WithBaseURL", func(t *testing.T) {
		client, err := NewClient(WithAPIKey("key"), WithBaseURL("http://localhost:8080/"))

		require.NoError(t, err)
		assert.Equal(t, "http://localhost:8080", client.baseURL)
	})
}

func TestAPIError(t *testing.T) {
	t.Run("formats status code and message", func(t *testing.T) {
		err := &APIError{StatusCode: 401, Message: "invalid api key"}

		assert.Equal(t, "ollamacloud: API error (status 401): invalid api key", err.Error())
	})

	t.Run("is matchable with errors.As through wrapping", func(t *testing.T) {
		var wrapped error = &APIError{StatusCode: 500, Message: "boom"}
		wrapped = errors.Join(errors.New("outer"), wrapped)

		var apiErr *APIError
		require.ErrorAs(t, wrapped, &apiErr)
		assert.Equal(t, 500, apiErr.StatusCode)
	})
}
