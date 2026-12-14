package guardrail

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"sync"

	"github.com/F31/liteAIG/internal/guardrail/builtin"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

const (
	maskPrefix              = "__LITEAIG_MASK_"
	maskPlaceholderMaxBytes = len(maskPrefix) + 6 + 1 + 16 + 2
)

var maskPlaceholderPattern = regexp.MustCompile(`__LITEAIG_MASK_[0-9a-f]{6}_[0-9a-f]{16}__`)

type maskRule struct {
	id    string
	regex *regexp.Regexp
}

// Masker implements reversible tenant-policy privacy masking: matched spans are
// replaced with stable, JSON-safe placeholders before the provider call and
// restored in the response. Original values live only in this per-request
// in-memory map and are never written to events or storage.
type Masker struct {
	mu      sync.Mutex
	rules   []maskRule
	reverse map[string]string
}

// NewMasker compiles the snapshot guardrail rules whose action is "mask".
// It returns (nil, nil) when the tenant has no reversible masking rules.
func NewMasker(snapshot *runtime.TenantRuntimeSnapshot) (*Masker, error) {
	if snapshot == nil {
		return nil, nil
	}
	policy := snapshot.GuardrailPolicy()
	var rules []maskRule
	for _, rule := range policy.Rules {
		if rule.Action != "mask" {
			continue
		}
		if rule.ID == "" || rule.Pattern == "" {
			return nil, errors.New("invalid mask guardrail rule")
		}
		if !containsString(builtin.RuleKinds, rule.Kind) {
			return nil, errors.New("unsupported mask guardrail rule kind")
		}
		pattern := rule.Pattern
		if rule.Kind == "keyword" {
			pattern = regexp.QuoteMeta(rule.Pattern)
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		rules = append(rules, maskRule{id: rule.ID, regex: compiled})
	}
	if len(rules) == 0 {
		return nil, nil
	}
	return &Masker{rules: rules, reverse: map[string]string{}}, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// HasRules reports whether the masker has any compiled rules.
func (m *Masker) HasRules() bool {
	return m != nil && len(m.rules) > 0
}

// Mask replaces every match with a deterministic placeholder and returns the
// masked content plus match metadata (rule id + content hash, never the value).
func (m *Masker) Mask(content string) (string, []builtin.Match) {
	if m == nil || content == "" {
		return content, nil
	}
	sum := sha256.Sum256([]byte(content))
	contentHash := hex.EncodeToString(sum[:])
	masked := content
	var matches []builtin.Match
	for _, rule := range m.rules {
		matched := false
		masked = rule.regex.ReplaceAllStringFunc(masked, func(value string) string {
			matched = true
			placeholder := maskPlaceholder(rule.id, value)
			m.mu.Lock()
			m.reverse[placeholder] = value
			m.mu.Unlock()
			return placeholder
		})
		if matched {
			matches = append(matches, builtin.Match{RuleID: rule.id, Action: "mask", ContentHash: contentHash})
		}
	}
	return masked, matches
}

// Restore replaces complete placeholders with their original values.
func (m *Masker) Restore(content string) string {
	if m == nil || content == "" {
		return content
	}
	return maskPlaceholderPattern.ReplaceAllStringFunc(content, func(placeholder string) string {
		m.mu.Lock()
		original, ok := m.reverse[placeholder]
		m.mu.Unlock()
		if !ok {
			return placeholder
		}
		return original
	})
}

func maskPlaceholder(ruleID, value string) string {
	ruleSum := sha256.Sum256([]byte(ruleID))
	valueSum := sha256.Sum256([]byte(value))
	return maskPrefix + hex.EncodeToString(ruleSum[:3]) + "_" + hex.EncodeToString(valueSum[:8]) + "__"
}

// StreamRestorer restores placeholders across streaming chunks without leaking
// a placeholder split on a chunk boundary. It is driven by one stream reader
// and is not safe for concurrent use.
type StreamRestorer struct {
	masker  *Masker
	pending string
}

// NewStreamRestorer builds a stream restorer bound to a per-request masker.
func NewStreamRestorer(masker *Masker) *StreamRestorer {
	if masker == nil {
		return nil
	}
	return &StreamRestorer{masker: masker}
}

// NewPeer creates an independent restorer sharing the same masker, for a
// parallel stream branch such as one tool-call argument stream.
func (r *StreamRestorer) NewPeer() *StreamRestorer {
	if r == nil || r.masker == nil {
		return nil
	}
	return &StreamRestorer{masker: r.masker}
}

// Write restores complete placeholders in the accumulated text and holds back a
// trailing partial placeholder until the next chunk or final flush.
func (r *StreamRestorer) Write(delta string, final bool) string {
	if r == nil || r.masker == nil {
		return delta
	}
	r.pending = r.masker.Restore(r.pending + delta)
	if final {
		flushed := r.pending
		r.pending = ""
		return flushed
	}
	hold := partialMaskSuffix(r.pending)
	if hold == "" {
		released := r.pending
		r.pending = ""
		return released
	}
	released := r.pending[:len(r.pending)-len(hold)]
	r.pending = hold
	return released
}

// partialMaskSuffix returns the longest suffix of text that could still grow
// into a placeholder.
func partialMaskSuffix(text string) string {
	start := len(text) - maskPlaceholderMaxBytes + 1
	if start < 0 {
		start = 0
	}
	for cut := start; cut < len(text); cut++ {
		suffix := text[cut:]
		if strings.HasPrefix(maskPrefix, suffix) {
			return suffix
		}
		if strings.HasPrefix(suffix, maskPrefix) && validPartialPlaceholder(suffix) {
			return suffix
		}
	}
	return ""
}

func validPartialPlaceholder(suffix string) bool {
	if len(suffix) >= maskPlaceholderMaxBytes {
		return false
	}
	body := suffix[len(maskPrefix):]
	for i := 0; i < len(body); i++ {
		c := body[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || c == '_' {
			continue
		}
		return false
	}
	return true
}
