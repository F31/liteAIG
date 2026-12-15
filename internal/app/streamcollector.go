package app

import (
	"context"
	"strings"
	"sync"
	"time"

	gatewayguardrail "github.com/F31/liteAIG/internal/gateway/guardrail"
	"github.com/F31/liteAIG/internal/kernel/contracts"
	"github.com/F31/liteAIG/internal/kernel/interaction"
)

// streamCollector tees normalized stream events to the live writer while
// assembling the unified response used by the output guardrail and accounting
// stages after the stream completes. When a three-tier StreamGuard is
// attached, text deltas run through Inline/Buffered/Shadow checks (spec §16)
// before they reach the writer; a block aborts the stream.
type streamCollector struct {
	out           contracts.StreamWriter
	gr            *gatewayguardrail.StreamGuard
	restorer      *gatewayguardrail.StreamRestorer
	toolRestorers map[int]*gatewayguardrail.StreamRestorer
	started       time.Time
	budget        *streamBudget

	mu            sync.Mutex
	reservedBytes int64
	releaseOnce   sync.Once
	ttft          time.Duration
	responseID    string
	model         string
	content       strings.Builder
	stopReason    string
	usage         *interaction.UnifiedUsage
	final         bool
}

func newStreamCollector(out contracts.StreamWriter, gr *gatewayguardrail.StreamGuard, started time.Time) *streamCollector {
	return &streamCollector{out: out, gr: gr, started: started}
}

// TTFT returns the time to the first delivered chunk. It is zero when no
// chunk reached the client (for example, a pre-delivery failure).
func (c *streamCollector) TTFT() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ttft
}

func (c *streamCollector) WriteChunk(ctx context.Context, chunk contracts.StreamChunk) error {
	event := chunk.Event
	if err := c.reserveStreamBytes(event); err != nil {
		return err
	}
	c.mu.Lock()
	if event.ID != "" {
		c.responseID = event.ID
	}
	if event.Model != "" {
		c.model = event.Model
	}
	if event.StopReason != "" {
		c.stopReason = event.StopReason
	}
	if event.Usage != nil {
		if c.usage == nil {
			usage := *event.Usage
			c.usage = &usage
		} else {
			c.usage.Merge(*event.Usage)
		}
	}
	if event.Final {
		c.final = true
	}
	c.mu.Unlock()
	delivered := event.Delta
	if c.gr != nil {
		// The three-tier guard polices the text delta before delivery. The
		// buffered layer may hold the text across chunks and release a redacted
		// window; a block error cuts the stream (the executor aborts and the
		// request is finalized as a guardrail failure).
		var err error
		delivered, err = c.gr.Write(ctx, event.Delta, event.Final)
		if err != nil {
			return err
		}
		if event.Final {
			c.gr.Stop()
		}
	}
	if c.restorer != nil {
		delivered = c.restorer.Write(delivered, event.Final)
		if len(event.ToolCallDeltas) > 0 {
			if c.toolRestorers == nil {
				c.toolRestorers = map[int]*gatewayguardrail.StreamRestorer{}
			}
			restored := make([]interaction.ToolCallDelta, len(event.ToolCallDeltas))
			for i, delta := range event.ToolCallDeltas {
				restorer := c.toolRestorers[delta.Index]
				if restorer == nil {
					restorer = c.restorer.NewPeer()
					c.toolRestorers[delta.Index] = restorer
				}
				if restorer != nil {
					delta.Arguments = restorer.Write(delta.Arguments, false)
				}
				restored[i] = delta
			}
			event.ToolCallDeltas = restored
		}
		if event.Final && len(c.toolRestorers) > 0 {
			for index, restorer := range c.toolRestorers {
				if tail := restorer.Write("", true); tail != "" {
					event.ToolCallDeltas = append(event.ToolCallDeltas, interaction.ToolCallDelta{Index: index, Arguments: tail})
				}
			}
			c.toolRestorers = nil
		}
	}
	// Only text the guardrail released reaches both the assembled response and
	// the client, so the final response always matches what was delivered.
	if delivered != "" {
		c.mu.Lock()
		c.content.WriteString(delivered)
		c.mu.Unlock()
	}
	if c.out != nil && (delivered != "" || event.StopReason != "" || event.Final || len(event.ToolCallDeltas) > 0) {
		if delivered != "" || len(event.ToolCallDeltas) > 0 {
			c.mu.Lock()
			if c.ttft == 0 && !c.started.IsZero() {
				c.ttft = time.Since(c.started)
			}
			c.mu.Unlock()
		}
		rewritten := chunk
		rewritten.Event.Delta = delivered
		rewritten.Event.ToolCallDeltas = event.ToolCallDeltas
		return c.out.WriteChunk(ctx, rewritten)
	}
	return nil
}

func (c *streamCollector) reserveStreamBytes(event interaction.StreamEvent) error {
	if c.budget == nil {
		return nil
	}
	n := int64(len(event.Delta))
	for _, delta := range event.ToolCallDeltas {
		n += int64(len(delta.Arguments))
	}
	if n <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.budget.acquire(&c.reservedBytes, n)
}

// Close releases the stream's reservation from the shared byte budget. It is
// idempotent and called after the request finishes all post-stream stages.
func (c *streamCollector) Close() {
	if c == nil || c.budget == nil {
		return
	}
	c.releaseOnce.Do(func() {
		c.mu.Lock()
		reserved := c.reservedBytes
		c.mu.Unlock()
		c.budget.release(reserved)
	})
}

// Response assembles the unified response from the collected events.
func (c *streamCollector) Response(now time.Time) *interaction.UnifiedResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	usage := interaction.UnifiedUsage{}
	if c.usage != nil {
		usage = *c.usage
	}
	stopReason := c.stopReason
	if stopReason == "" && c.final {
		stopReason = "stop"
	}
	return &interaction.UnifiedResponse{
		ID:         c.responseID,
		Model:      c.model,
		StopReason: stopReason,
		Usage:      usage,
		CreatedAt:  now,
		Choices:    []interaction.Choice{{Message: interaction.Message{Role: "assistant", Content: c.content.String()}}},
	}
}
