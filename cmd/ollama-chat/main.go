// Command ollama-chat streams a chat completion from Ollama Cloud to stdout.
//
//	export OLLAMA_API_KEY=...
//	ollama-chat -model gpt-oss:20b "Why is the sky blue?"
//	echo "Summarize this" | ollama-chat
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	ollamacloud "github.com/pascalallen/ollama-cloud-go"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ollama-chat:", err)
		os.Exit(1)
	}
}

func run() error {
	model := flag.String("model", "gpt-oss:20b", "model name (see https://ollama.com/search?c=cloud)")
	system := flag.String("system", "", "optional system prompt")
	flag.Parse()

	prompt := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if prompt == "" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("reading prompt from stdin: %w", err)
		}
		prompt = strings.TrimSpace(string(data))
	}
	if prompt == "" {
		return errors.New("no prompt given (pass it as arguments or on stdin)")
	}

	client, err := ollamacloud.NewClient()
	if errors.Is(err, ollamacloud.ErrMissingAPIKey) {
		return errors.New("no API key found; create one at https://ollama.com/settings/keys and export OLLAMA_API_KEY")
	}
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var messages []ollamacloud.Message
	if *system != "" {
		messages = append(messages, ollamacloud.Message{Role: ollamacloud.RoleSystem, Content: *system})
	}
	messages = append(messages, ollamacloud.Message{Role: ollamacloud.RoleUser, Content: prompt})

	req := ollamacloud.ChatRequest{Model: *model, Messages: messages}

	for chunk, err := range client.ChatStream(ctx, req) {
		if err != nil {
			return err
		}

		fmt.Print(chunk.Message.Content)

		if chunk.Done {
			fmt.Println()
			if chunk.EvalDuration > 0 {
				tokensPerSecond := float64(chunk.EvalCount) / chunk.EvalDuration.Seconds()
				fmt.Fprintf(os.Stderr, "[%s: %d tokens, %.1f tok/s]\n", chunk.Model, chunk.EvalCount, tokensPerSecond)
			}
		}
	}

	return nil
}
