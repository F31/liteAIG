package guardrail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/F31/liteAIG/internal/guardrail/builtin"
)

// BlockError is returned when a streaming guard cuts the output stream. It
// carries a stable code so the pipeline can classify it as non-retryable.
type BlockError struct {
	Message string
}

func (e *BlockError) Error() string {
	if e.Message == "" {
		return "stream blocked by guardrail"
	}
	return e.Message
}

var ErrStreamBlocked = errors.New("stream blocked by guardrail")

// InlineStreamGuard is Layer 1: local checks with a rolling cross-chunk window.
type InlineStreamGuard struct {
	mu          sync.Mutex
	engine      *builtin.Engine
	window      string
	windowBytes int
}

func NewInlineStreamGuard(engine *builtin.Engine, windowBytes int) *InlineStreamGuard {
	if windowBytes <= 0 {
		windowBytes = 256
	}
	return &InlineStreamGuard{engine: engine, windowBytes: windowBytes}
}

func (g *InlineStreamGuard) Evaluate(chunk string) builtin.Result {
	g.mu.Lock()
	defer g.mu.Unlock()
	combined := g.window + chunk
	result := g.engine.Evaluate(combined)
	if len(combined) > g.windowBytes {
		g.window = combined[len(combined)-g.windowBytes:]
	} else {
		g.window = combined
	}
	return result
}

// BufferedStreamGuard is Layer 2: release at sentence/newline/token boundaries.
type BufferedStreamGuard struct {
	engine    *builtin.Engine
	buffer    strings.Builder
	maxTokens int
}

func NewBufferedStreamGuard(engine *builtin.Engine, maxTokens int) *BufferedStreamGuard {
	if maxTokens <= 0 {
		maxTokens = 64
	}
	return &BufferedStreamGuard{engine: engine, maxTokens: maxTokens}
}

// Push returns release=true when a local window is complete.
func (g *BufferedStreamGuard) Push(chunk string) (result builtin.Result, release bool) {
	g.buffer.WriteString(chunk)
	value := g.buffer.String()
	release = strings.ContainsAny(chunk, ".!?\n") || len(strings.Fields(value)) >= g.maxTokens
	if !release {
		return builtin.Result{}, false
	}
	result = g.engine.Evaluate(value)
	g.buffer.Reset()
	return result, true
}

// Flush evaluates and resets the pending buffer without waiting for a
// boundary. It is used at end-of-stream so no buffered text is lost.
func (g *BufferedStreamGuard) Flush() builtin.Result {
	value := g.buffer.String()
	g.buffer.Reset()
	if value == "" {
		return builtin.Result{}
	}
	return g.engine.Evaluate(value)
}

// ShadowGuard is Layer 3: it evaluates already-released content against an
// External Guardrail asynchronously, never on the delivery path. A late
// violation stops further output and reports a retroactive disposition.
const (
	shadowMaxConcurrent = 4
	shadowEvalTimeout   = 5 * time.Second
)

type ShadowGuard struct {
	provider ExternalProvider
	failMode ExternalFailMode
	observe  func(retroactive bool)
	slots    chan struct{}
	mu       sync.Mutex
	stopped  bool
	stop     chan struct{}
}

// NewShadowGuard builds a Layer 3 guard. observe reports violations; when it
// returns, the stop channel is closed and future output is refused. An empty
// failMode defaults to fail_open so a provider outage does not cut traffic.
func NewShadowGuard(provider ExternalProvider, failMode ExternalFailMode, observe func(retroactive bool)) *ShadowGuard {
	if failMode == "" {
		failMode = ExternalFailOpen
	}
	return &ShadowGuard{provider: provider, failMode: failMode, observe: observe, slots: make(chan struct{}, shadowMaxConcurrent), stop: make(chan struct{})}
}

// Submit sends already-released content for async evaluation. It never blocks
// the caller on the provider and bounds concurrent evaluations. Evaluation uses
// a detached context so a completed stream request does not cancel its audit.
func (g *ShadowGuard) Submit(ctx context.Context, request ExternalRequest, released string) {
	select {
	case g.slots <- struct{}{}:
	default:
		// Overloaded fail-closed guards conservatively stop further output;
		// fail-open/bypass modes drop the optional audit check.
		if g.failMode == ExternalFailClosed && g.markBlocked() && g.observe != nil {
			g.observe(true)
		}
		return
	}
	go func() {
		defer func() { <-g.slots }()
		if request.Content == "" {
			request.Content = released
		}
		if request.ContentHash == "" {
			sum := sha256.Sum256([]byte(released))
			request.ContentHash = hex.EncodeToString(sum[:])
		}
		evalCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shadowEvalTimeout)
		defer cancel()
		result, err := EvaluateExternal(evalCtx, g.provider, request, g.failMode, nil)
		if err != nil {
			if g.failMode != ExternalFailClosed {
				return
			}
			result.Blocked = true
			result.Reason = "provider_unavailable"
		}
		if !result.Blocked {
			return
		}
		if g.markBlocked() && g.observe != nil {
			g.observe(true)
		}
	}()
}

func (g *ShadowGuard) markBlocked() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped {
		return false
	}
	g.stopped = true
	close(g.stop)
	return true
}

// Stop signals that the stream ended without a violation.
func (g *ShadowGuard) Stop() {
	g.markBlocked()
}

// Allow reports whether further output may be delivered.
func (g *ShadowGuard) Allow() bool {
	select {
	case <-g.stop:
		return false
	default:
		return true
	}
}
