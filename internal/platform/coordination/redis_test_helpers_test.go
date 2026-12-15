package coordination

import (
	"context"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
)

const coordinationTestRedisDB = 15

func testRedisClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("LITEAIG_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("LITEAIG_TEST_REDIS_ADDR is not configured")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, DB: coordinationTestRedisDB})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return client
}
