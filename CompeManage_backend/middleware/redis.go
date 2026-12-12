package middleware

import (
	"CompeManage_backend/config"
	"CompeManage_backend/database"
	"CompeManage_backend/logger"
	"CompeManage_backend/models"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"expvar"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var RedisClient *redis.Client

const cacheTimeout = 150 * time.Millisecond

const (
	CompetitionListCache = models.CompetitionListCache
	DashboardCache       = models.DashboardCache
	NoticeListCache      = models.NoticeListCache
)

var cacheStats = expvar.NewMap("redis_cache")
var pendingInvalidations sync.Map

func InitRedis() {
	start := time.Now()
	host := config.GetString("redis.host")
	if host == "" {
		host = "localhost"
	}
	port := config.GetInt("redis.port")
	if port == 0 {
		port = 6379
	}
	poolSize := config.GetInt("redis.pool_size")
	if poolSize == 0 {
		poolSize = 50
	}

	RedisClient = redis.NewClient(&redis.Options{
		Addr:                  net.JoinHostPort(host, strconv.Itoa(port)),
		Password:              config.GetString("redis.password"),
		DB:                    config.GetInt("redis.db"),
		MaxRetries:            config.GetInt("redis.max_retries"),
		PoolSize:              poolSize,
		DialTimeout:           cacheTimeout,
		ReadTimeout:           cacheTimeout,
		WriteTimeout:          cacheTimeout,
		ContextTimeoutEnabled: true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), cacheTimeout)
	defer cancel()
	if err := RedisClient.Ping(ctx).Err(); err != nil {
		logger.Error("Redis暂不可用，使用数据库处理缓存查询", "error", err, "耗时", time.Since(start).String())
		return
	}
	logger.Info("Redis 连接成功", "耗时", time.Since(start).String())
}

func GetRedisClient() *redis.Client { return RedisClient }

func CloseRedis() error {
	if RedisClient == nil {
		return nil
	}
	err := RedisClient.Close()
	RedisClient = nil
	return err
}

var errCacheUnavailable = errors.New("cache unavailable")

func CacheGet(ctx context.Context, key string) (string, error) {
	if RedisClient == nil || key == "" {
		return "", errCacheUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	value, err := RedisClient.WithTimeout(cacheTimeout).Get(ctx, key).Result()
	switch {
	case errors.Is(err, redis.Nil):
		cacheStats.Add("miss", 1)
	case err != nil:
		cacheStats.Add("read_error", 1)
	default:
		cacheStats.Add("hit", 1)
	}
	return value, err
}

func CacheSet(ctx context.Context, key string, value any, ttl time.Duration) {
	if RedisClient == nil || key == "" || ttl <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := RedisClient.WithTimeout(cacheTimeout).Set(ctx, key, value, ttl).Err(); err != nil {
		cacheStats.Add("write_error", 1)
	}
}

// CacheJSON refills data on a miss. Redis failures use the database response directly.
func CacheJSON(ctx context.Context, key string, value any, ttl time.Duration) []byte {
	if key == "" {
		return nil
	}
	payload, err := json.Marshal(value)
	if err != nil {
		cacheStats.Add("encode_error", 1)
		return nil
	}
	CacheSet(ctx, key, payload, ttl)
	return payload
}

func ReadVersionedCache(ctx context.Context, namespace, suffix string) (key, value string) {
	return readCacheEntry(ctx, VersionedCacheKey(ctx, namespace, suffix))
}

func readCacheEntry(ctx context.Context, key string) (string, string) {
	value, err := CacheGet(ctx, key)
	if err != nil && !errors.Is(err, redis.Nil) {
		cacheStats.Add("fallback", 1)
		return "", ""
	}
	return key, value
}

var cacheReads sync.Map

type cacheFlight struct {
	done   chan struct{}
	result CacheRead
}

type CacheRead struct {
	Key    string
	Value  string
	flight *cacheFlight
}

// BeginCacheRead 合并同一版本的并发回源。调用者 defer Finish() 以释放失败路径的等待者。
func BeginCacheRead(ctx context.Context, namespace, suffix string) CacheRead {
	key := VersionedCacheKey(ctx, namespace, suffix)
	if key == "" {
		cacheStats.Add("fallback", 1)
		return CacheRead{}
	}
	flight := &cacheFlight{done: make(chan struct{})}
	if existing, loaded := cacheReads.LoadOrStore(key, flight); loaded {
		active := existing.(*cacheFlight)
		select {
		case <-ctx.Done():
			return CacheRead{}
		case <-active.done:
			return active.result
		}
	}
	entry, data := readCacheEntry(ctx, key)
	if entry == "" || data != "" {
		flight.complete(key, CacheRead{Key: entry, Value: data})
		return flight.result
	}
	return CacheRead{Key: key, flight: flight}
}

// Store 只共享序列化结果，在为当前用户计算权限和发送响应之前唤醒等待者。
func (r *CacheRead) Store(ctx context.Context, value any, ttl time.Duration) {
	r.Value = string(CacheJSON(ctx, r.Key, value, ttl))
	r.Finish()
}

func (r *CacheRead) Finish() {
	if r.flight == nil {
		return
	}
	flight := r.flight
	r.flight = nil
	flight.complete(r.Key, *r)
}

func (f *cacheFlight) complete(key string, result CacheRead) {
	f.result = result
	cacheReads.Delete(key)
	close(f.done)
}

// VersionedCacheKey snapshots the generation before the database read. A late refill
// can only write to the generation it started with, even after Redis loses a version key.
func VersionedCacheKey(ctx context.Context, namespace, suffix string) string {
	if RedisClient == nil {
		return ""
	}
	key := "cache:generation:" + namespace
	cacheCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	client := RedisClient.WithTimeout(cacheTimeout)
	if pending, exists := pendingInvalidations.Load(namespace); exists {
		if err := client.Set(cacheCtx, key, rand.Text(), 0).Err(); err != nil {
			cacheStats.Add("invalidation_retry_error", 1)
			return ""
		}
		pendingInvalidations.CompareAndDelete(namespace, pending)
	}
	version, err := client.Get(cacheCtx, key).Result()
	if errors.Is(err, redis.Nil) {
		version = rand.Text()
		created, setErr := client.SetNX(cacheCtx, key, version, 0).Result()
		err = setErr
		if err == nil && !created {
			version, err = client.Get(cacheCtx, key).Result()
		}
	}
	if err != nil || version == "" {
		cacheStats.Add("generation_read_error", 1)
		return ""
	}
	return "cache:" + namespace + ":" + version + ":" + suffix
}

// InvalidateCaches runs after a successful database write, even if the caller disconnected.
func InvalidateCaches(ctx context.Context, namespaces ...string) {
	if RedisClient == nil || len(namespaces) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	ids, direct := database.TakeCacheEvents(ctx, namespaces)
	var err error
	if len(ids) == 0 {
		err = rotateCacheVersions(ctx, direct)
	} else {
		err = publishCacheEvents(ctx, database.DB, ids, direct)
	}
	if err != nil {
		cacheStats.Add("invalidation_error", 1)
		for _, namespace := range namespaces {
			pendingInvalidations.Store(namespace, rand.Text())
		}
		logger.Error("Redis缓存失效失败", "namespaces", namespaces, "error", err)
	}
}

func rotateCacheVersions(ctx context.Context, namespaces []string) error {
	if len(namespaces) == 0 {
		return nil
	}
	if RedisClient == nil {
		return errCacheUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	values := make([]any, 0, 2*len(namespaces))
	for _, namespace := range namespaces {
		values = append(values, "cache:generation:"+namespace, rand.Text())
	}
	return RedisClient.WithTimeout(cacheTimeout).MSet(ctx, values...).Err()
}

func RedisCacheStats() map[string]int64 {
	stats := make(map[string]int64)
	cacheStats.Do(func(entry expvar.KeyValue) {
		stats[entry.Key] = entry.Value.(*expvar.Int).Value()
	})
	return stats
}
