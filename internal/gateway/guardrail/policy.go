package guardrail

import (
	"errors"
	"regexp"
	"strings"
	"sync"

	"github.com/F31/liteAIG/internal/guardrail/builtin"
	"github.com/F31/liteAIG/internal/kernel/runtime"
)

// Policy is the immutable compiled safety policy for one runtime snapshot:
// deterministic engine, reusable mask templates, and advanced checkpoint
// configuration. Per-request state (reverse mask map, stream buffers) stays in
// Masker/StreamGuard, never in this shared artifact.
type Policy struct {
	engine         *builtin.Engine
	maskRules      []maskRule
	mode           string
	shadowPercent  int
	shadowOverride bool
	judge          runtime.GuardrailJudge
	groundedness   runtime.GuardrailGroundedness
}

func (p *Policy) Mode() string {
	if p == nil {
		return ""
	}
	return p.mode
}

// Shadow reports whether matches are observed and audited but never alter or
// block the request/response.
func (p *Policy) Shadow() bool {
	return p != nil && (p.shadowOverride || strings.EqualFold(strings.TrimSpace(p.mode), "shadow"))
}

// ShadowFor deterministically buckets a request's tenant/project key for
// gradual shadow rollout. A nil/empty key or 0% keeps the policy enforcing.
func (p *Policy) ShadowFor(key string) *Policy {
	if p == nil || p.shadowPercent <= 0 || strings.TrimSpace(key) == "" || p.Shadow() {
		return p
	}
	if canaryBucket(key) >= p.shadowPercent {
		return p
	}
	shadowed := *p
	shadowed.shadowOverride = true
	return &shadowed
}

func canaryBucket(key string) int {
	var hash uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		hash ^= uint32(key[i])
		hash *= 16777619
	}
	return int(hash % 100)
}

func (p *Policy) Engine() *builtin.Engine {
	if p == nil {
		return nil
	}
	return p.engine
}

func (p *Policy) HasRules() bool {
	return p != nil && p.engine != nil && p.engine.HasRules()
}

// Enabled reports whether the compiled policy can produce any verdict or
// masking action, including advanced checkpoints.
func (p *Policy) Enabled() bool {
	return p != nil && (p.HasRules() || p.JudgeEnabled() || p.GroundednessEnabled() || len(p.maskRules) > 0)
}

func (p *Policy) NewMasker() *Masker {
	if p == nil || len(p.maskRules) == 0 {
		return nil
	}
	return &Masker{rules: p.maskRules, reverse: map[string]string{}}
}

func (p *Policy) JudgeEnabled() bool {
	return p != nil && p.judge.Enabled
}

func (p *Policy) JudgeModel() string {
	if p == nil {
		return ""
	}
	return p.judge.Model
}

func (p *Policy) JudgeAction() string {
	if p == nil {
		return ""
	}
	return p.judge.Action
}

func (p *Policy) GroundednessEnabled() bool {
	return p != nil && p.groundedness.Enabled
}

func (p *Policy) GroundednessMinOverlap() float64 {
	if p == nil {
		return 0
	}
	return p.groundedness.MinOverlap
}

// NewPolicyFromEngine wraps an already compiled engine as a Policy. It is used
// by embedders/tests that supply their own engine; production policies come
// from CompilePolicy so mask templates and digest stay consistent.
func NewPolicyFromEngine(engine *builtin.Engine) *Policy {
	return &Policy{engine: engine}
}

type policyCacheKey struct {
	snapshot *runtime.TenantRuntimeSnapshot
	fallback *builtin.Engine
}

type policyCache struct {
	mu    sync.RWMutex
	limit int
	items map[policyCacheKey]*Policy
	order []policyCacheKey
}

func newPolicyCache(limit int) *policyCache {
	return &policyCache{limit: limit, items: map[policyCacheKey]*Policy{}}
}

func (c *policyCache) get(key policyCacheKey) (*Policy, bool) {
	c.mu.RLock()
	value, ok := c.items[key]
	c.mu.RUnlock()
	return value, ok
}

func (c *policyCache) put(key policyCacheKey, value *Policy) *Policy {
	c.mu.Lock()
	if existing, ok := c.items[key]; ok {
		c.mu.Unlock()
		return existing
	}
	if len(c.items) >= c.limit && len(c.order) > 0 {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.items, oldest)
	}
	c.items[key] = value
	c.order = append(c.order, key)
	c.mu.Unlock()
	return value
}

var policyCacheStore = newPolicyCache(1024)

// CompilePolicy returns the immutable compiled safety policy for snapshot,
// cached by snapshot identity (and fallback engine identity when the snapshot
// has no configured guardrail mode). The request path performs one cache lookup
// instead of cloning policy rules, hashing rules, or compiling regexes.
func CompilePolicy(snapshot *runtime.TenantRuntimeSnapshot, fallback *builtin.Engine) (*Policy, error) {
	key := policyCacheKey{snapshot: snapshot, fallback: fallback}
	if cached, ok := policyCacheStore.get(key); ok {
		return cached, nil
	}
	policy := &Policy{engine: fallback}
	if snapshot != nil {
		snapshotPolicy := snapshot.GuardrailPolicy()
		policy.mode = snapshotPolicy.Mode
		policy.shadowPercent = snapshotPolicy.ShadowPercent
		policy.judge = snapshotPolicy.Judge
		policy.groundedness = snapshotPolicy.Groundedness
		if snapshotPolicy.Mode != "" {
			rules := make([]builtin.Rule, 0, len(snapshotPolicy.Rules))
			for _, rule := range snapshotPolicy.Rules {
				rules = append(rules, builtin.Rule{ID: rule.ID, Kind: rule.Kind, Pattern: rule.Pattern, Action: rule.Action, Replacement: rule.Replacement})
			}
			engine, err := builtin.New(builtin.Policy{Version: snapshot.Version, Rules: rules})
			if err != nil {
				return nil, err
			}
			policy.engine = engine
		}
		maskRules, err := compileMaskRules(snapshotPolicy.Rules)
		if err != nil {
			return nil, err
		}
		policy.maskRules = maskRules
	}
	return policyCacheStore.put(key, policy), nil
}

func compileMaskRules(rules []runtime.GuardrailRule) ([]maskRule, error) {
	var compiled []maskRule
	for _, rule := range rules {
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
		regex, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, maskRule{id: rule.ID, regex: regex})
	}
	return compiled, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
