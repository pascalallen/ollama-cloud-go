// Package ollamacloud is a dependency-free Go client for the Ollama Cloud
// API (https://ollama.com). It authenticates with an API key, supports
// non-streaming chat completions via Client.Chat, and streams NDJSON chat
// responses via Client.ChatStream as an iter.Seq2 the caller can range over:
//
//	client, err := ollamacloud.NewClient() // reads OLLAMA_API_KEY
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	req := ollamacloud.ChatRequest{
//		Model:    "gpt-oss:20b",
//		Messages: []ollamacloud.Message{{Role: ollamacloud.RoleUser, Content: "Why is the sky blue?"}},
//	}
//
//	for chunk, err := range client.ChatStream(ctx, req) {
//		if err != nil {
//			log.Fatal(err)
//		}
//		fmt.Print(chunk.Message.Content)
//	}
package ollamacloud
