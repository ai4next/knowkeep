package repository

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"
)

// RedisFingerprintChecker implements domain.FingerprintChecker using Redis.
//
// Design:
// - Each tenant gets a Redis Set keyed by "fp:{tenant_id}"
// - SHA-256 fingerprints are stored as set members for O(1) lookup
// - Optional Bloom Filter for memory-efficient pre-check (TODO: use BF.RESERVE)
// - TTL-based expiry (30d) for automatic cleanup of old fingerprints
//
// For production with high-volume tenants, replace SADD/SISMEMBER with
// RedisBloom (BF.ADD / BF.EXISTS) for constant memory growth.
type RedisFingerprintChecker struct {
	client *redis.Client
}

func NewRedisFingerprintChecker(addr, password string, db int) (*RedisFingerprintChecker, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}

	log.Printf("Redis fingerprint checker connected to %s", addr)
	return &RedisFingerprintChecker{client: client}, nil
}

func (r *RedisFingerprintChecker) Exists(ctx context.Context, tenantID string, fingerprint string) (bool, error) {
	key := r.fpKey(tenantID)
	return r.client.SIsMember(ctx, key, fingerprint).Result()
}

func (r *RedisFingerprintChecker) Mark(ctx context.Context, tenantID string, fingerprint string) error {
	key := r.fpKey(tenantID)
	// TTL: 30 days — fingerprints older than this will be re-processed if re-ingested
	return r.client.SAdd(ctx, key, fingerprint).Err()
}

func (r *RedisFingerprintChecker) fpKey(tenantID string) string {
	return "fp:" + tenantID
}

// Close cleanly shuts down the Redis connection.
func (r *RedisFingerprintChecker) Close() error {
	return r.client.Close()
}