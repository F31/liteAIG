package redis

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"time"

	credentialpool "github.com/F31/liteAIG/internal/resilience/credentialpool"
	routingmodel "github.com/F31/liteAIG/internal/routing/model"
	goredis "github.com/redis/go-redis/v9"
)

const (
	redisRoutingStateTimeout = 250 * time.Millisecond
	affinityKeyPrefix        = "liteaig:routing:affinity:"
	unavailableKeyPrefix     = "liteaig:routing:unavailable:"
	quotaKeyPrefix           = "liteaig:routing:quota:"
	quotaWindowGrace         = time.Minute
)

func redisStateContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), redisRoutingStateTimeout)
}

func encodedKey(key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(key))
}

type errorObserver struct {
	onError func(op string, err error)
}

func (o *errorObserver) SetErrorObserver(observer func(op string, err error)) {
	if o != nil {
		o.onError = observer
	}
}

func (o *errorObserver) report(op string, err error) {
	if o != nil && o.onError != nil && err != nil && !errors.Is(err, goredis.Nil) {
		o.onError(op, err)
	}
}

// RedisAffinityStore is the Standard-tier, cross-replica conversation
// affinity store. Redis failures fail open to an affinity miss.
type RedisAffinityStore struct {
	client goredis.Cmdable
	ttl    time.Duration
	errorObserver
}

func NewRedisAffinityStore(client goredis.Cmdable, ttl time.Duration) *RedisAffinityStore {
	if ttl <= 0 {
		ttl = routingmodel.DefaultAffinityTTL
	}
	return &RedisAffinityStore{client: client, ttl: ttl}
}

func (s *RedisAffinityStore) Get(key string) string {
	if s == nil || s.client == nil || key == "" {
		return ""
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	value, err := s.client.Get(ctx, affinityKeyPrefix+encodedKey(key)).Result()
	if err != nil {
		s.report("affinity.get", err)
		return ""
	}
	return value
}

func (s *RedisAffinityStore) Record(key, deploymentID string) {
	if s == nil || s.client == nil || key == "" || deploymentID == "" {
		return
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	s.report("affinity.record", s.client.Set(ctx, affinityKeyPrefix+encodedKey(key), deploymentID, s.ttl).Err())
}

// RedisUnavailableStore is the Standard-tier deployment cooldown store.
// Redis failures fail open (deployment treated as available).
type RedisUnavailableStore struct {
	client goredis.Cmdable
	ttl    time.Duration
	errorObserver
}

var unavailableMarkScript = goredis.NewScript(`
local current = redis.call('GET', KEYS[1])
local changed = 0
if not current or current ~= ARGV[1] then
  changed = 1
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
return changed
`)

func NewRedisUnavailableStore(client goredis.Cmdable, ttl time.Duration) *RedisUnavailableStore {
	if ttl <= 0 {
		ttl = routingmodel.DefaultUnavailableTTL
	}
	return &RedisUnavailableStore{client: client, ttl: ttl}
}

func (s *RedisUnavailableStore) Mark(key, reason string) bool {
	if s == nil || s.client == nil || key == "" || reason == "" {
		return false
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	result, err := unavailableMarkScript.Run(ctx, s.client, []string{"liteaig:routing:unavailable:" + encodedKey(key)}, reason, s.ttl.Milliseconds()).Int()
	s.report("unavailable.mark", err)
	return err == nil && result == 1
}

func (s *RedisUnavailableStore) Reason(key string) (string, bool) {
	if s == nil || s.client == nil || key == "" {
		return "", false
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	value, err := s.client.Get(ctx, unavailableKeyPrefix+encodedKey(key)).Result()
	if err != nil {
		s.report("unavailable.reason", err)
		return "", false
	}
	return value, true
}

// Reasons reads multiple cooldowns in one MGET round trip. Missing keys and
// Redis failures are omitted (fail-open).
func (s *RedisUnavailableStore) Reasons(keys []string) map[string]string {
	result := map[string]string{}
	if s == nil || s.client == nil || len(keys) == 0 {
		return result
	}
	redisKeys := make([]string, len(keys))
	for i, key := range keys {
		redisKeys[i] = unavailableKeyPrefix + encodedKey(key)
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	values, err := s.client.MGet(ctx, redisKeys...).Result()
	if err != nil {
		s.report("unavailable.reasons", err)
		return result
	}
	for i, value := range values {
		if i >= len(keys) {
			break
		}
		reason, ok := value.(string)
		if !ok || reason == "" {
			continue
		}
		result[keys[i]] = reason
	}
	return result
}

func (s *RedisUnavailableStore) Clear(key string) {
	if s == nil || s.client == nil || key == "" {
		return
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	s.report("unavailable.clear", s.client.Del(ctx, unavailableKeyPrefix+encodedKey(key)).Err())
}

// RedisQuotaStore is the Standard-tier credential quota window counter.
// Counters are keyed by the epoch-aligned window start so a rollover starts
// from zero without extra coordination. Redis failures fail open to zero used.
type RedisQuotaStore struct {
	client goredis.Cmdable
	clock  func() time.Time
	errorObserver
}

var quotaAddScript = goredis.NewScript(`
local used = redis.call('INCRBY', KEYS[1], ARGV[1])
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return used
`)

func NewRedisQuotaStore(client goredis.Cmdable, clock func() time.Time) *RedisQuotaStore {
	if clock == nil {
		clock = time.Now
	}
	return &RedisQuotaStore{client: client, clock: clock}
}

func (s *RedisQuotaStore) quotaKey(tenantID, credentialID string, window time.Duration, start time.Time) string {
	return "liteaig:routing:quota:" + encodedKey(tenantID) + ":" + encodedKey(credentialID) + ":" +
		strconv.FormatInt(int64(window/time.Second), 10) + ":" + strconv.FormatInt(start.UnixMilli(), 10)
}

func (s *RedisQuotaStore) Used(tenantID, credentialID string, window time.Duration) float64 {
	if s == nil || s.client == nil || credentialID == "" || window <= 0 {
		return 0
	}
	start := s.clock().Truncate(window)
	ctx, cancel := redisStateContext()
	defer cancel()
	value, err := s.client.Get(ctx, s.quotaKey(tenantID, credentialID, window, start)).Result()
	if err != nil {
		s.report("quota.get", err)
		return 0
	}
	used, err := strconv.ParseFloat(value, 64)
	if err != nil || used < 0 {
		return 0
	}
	return used
}

// UsedMany reads several credential quota counters in one MGET round trip.
// Every requested key is present in the result (zero when missing or invalid).
func (s *RedisQuotaStore) UsedMany(tenantID string, keys []credentialpool.QuotaKey) map[credentialpool.QuotaKey]float64 {
	result := make(map[credentialpool.QuotaKey]float64, len(keys))
	if len(keys) == 0 {
		return result
	}
	for _, key := range keys {
		result[key] = 0
	}
	if s == nil || s.client == nil {
		return result
	}
	now := s.clock()
	queryKeys := make([]string, 0, len(keys))
	requested := make([]credentialpool.QuotaKey, 0, len(keys))
	for _, key := range keys {
		if key.CredentialID == "" || key.Window <= 0 {
			continue
		}
		start := now.Truncate(key.Window)
		queryKeys = append(queryKeys, s.quotaKey(tenantID, key.CredentialID, key.Window, start))
		requested = append(requested, key)
	}
	if len(queryKeys) == 0 {
		return result
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	values, err := s.client.MGet(ctx, queryKeys...).Result()
	if err != nil {
		s.report("quota.get_many", err)
		return result
	}
	for i, value := range values {
		if i >= len(requested) {
			break
		}
		raw, ok := value.(string)
		if !ok {
			continue
		}
		used, parseErr := strconv.ParseFloat(raw, 64)
		if parseErr != nil || used < 0 {
			continue
		}
		result[requested[i]] = used
	}
	return result
}

func (s *RedisQuotaStore) Add(tenantID, credentialID string, window time.Duration, tokens int64) {
	if s == nil || s.client == nil || credentialID == "" || window <= 0 || tokens <= 0 {
		return
	}
	now := s.clock()
	start := now.Truncate(window)
	ttl := start.Add(window).Add(quotaWindowGrace).Sub(now)
	if ttl <= 0 {
		ttl = quotaWindowGrace
	}
	ctx, cancel := redisStateContext()
	defer cancel()
	s.report("quota.add", quotaAddScript.Run(ctx, s.client, []string{s.quotaKey(tenantID, credentialID, window, start)}, tokens, ttl.Milliseconds()).Err())
}

var (
	_ routingmodel.AffinityStore            = (*RedisAffinityStore)(nil)
	_ routingmodel.UnavailableStore         = (*RedisUnavailableStore)(nil)
	_ routingmodel.UnavailableBatchReasoner = (*RedisUnavailableStore)(nil)
	_ credentialpool.QuotaStore             = (*RedisQuotaStore)(nil)
)
