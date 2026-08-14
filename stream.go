package ollamacloud

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"iter"
)

// A large thinking or content line can blow past bufio.Scanner's 64 KiB
// default cap.
const (
	scanInitialBufferBytes = 64 * 1024
	scanMaxLineBytes       = 1 << 20
)

// ChatStream sends a streaming chat request and returns an iterator over the
// NDJSON response chunks. The final chunk has Done set and carries the
// Metrics. The sequence is lazy (no I/O happens until it is ranged) and
// single-use. Any failure — before or during the stream — is yielded as the
// non-nil error of the last pair; breaking out of the loop early is safe and
// releases the underlying connection.
func (c *Client) ChatStream(ctx context.Context, req ChatRequest) iter.Seq2[ChatChunk, error] {
	return func(yield func(ChatChunk, error) bool) {
		resp, err := c.postChat(ctx, chatRequestWire{ChatRequest: req, Stream: true})
		if err != nil {
			yield(ChatChunk{}, err)
			return
		}
		// Also runs when the caller breaks out of the range loop.
		defer func() { _ = resp.Body.Close() }()

		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, scanInitialBufferBytes), scanMaxLineBytes)

		for sc.Scan() {
			select {
			case <-ctx.Done():
				yield(ChatChunk{}, ctx.Err())
				return
			default:
			}

			line := sc.Bytes()
			if len(line) == 0 {
				continue
			}

			var chunk ChatChunk
			if err := json.Unmarshal(line, &chunk); err != nil {
				yield(ChatChunk{}, fmt.Errorf("ollamacloud: decoding stream chunk: %w", err))
				return
			}

			if !yield(chunk, nil) {
				return
			}

			if chunk.Done {
				return
			}
		}

		if err := sc.Err(); err != nil {
			// A cancelled context surfaces as a transport read error; report
			// it as the context error so errors.Is(err, context.Canceled) works.
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			yield(ChatChunk{}, fmt.Errorf("ollamacloud: reading stream: %w", err))
			return
		}

		yield(ChatChunk{}, fmt.Errorf("ollamacloud: stream ended without a done chunk: %w", io.ErrUnexpectedEOF))
	}
}
