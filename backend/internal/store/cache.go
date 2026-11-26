package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"gp-sku-price-go/internal/model"
)

type memEntry struct {
	value    string
	expireAt time.Time
}

type CacheQuotaStore struct {
	mode      string
	rdb       *redis.Client
	memMu     sync.RWMutex
	mem       map[string]memEntry
	prinMu    sync.RWMutex
	prinCache map[string]principalEntry
	apiKeyMap map[string]string
	cfgMu     sync.RWMutex
	cfgCache  map[string]cfgEntry
}

type principalEntry struct {
	principal *model.UserPrincipal
	expireAt  time.Time
}

type cfgEntry struct {
	val      string
	expireAt time.Time
}

func NewCacheQuotaStore(mode, redisHost, redisPort string) *CacheQuotaStore {
	s := &CacheQuotaStore{
		mode:      strings.ToLower(strings.TrimSpace(mode)),
		mem:       make(map[string]memEntry),
		prinCache: make(map[string]principalEntry),
		apiKeyMap: make(map[string]string),
		cfgCache:  make(map[string]cfgEntry),
	}
	if s.mode == "redis" && redisHost != "" {
		addr := redisHost + ":" + redisPort
		if redisPort == "" {
			addr = redisHost + ":6379"
		}
		s.rdb = redis.NewClient(&redis.Options{
			Addr:         addr,
			PoolSize:     64,
			MinIdleConns: 8,
			DialTimeout:  3 * time.Second,
			ReadTimeout:  2 * time.Second,
			WriteTimeout: 2 * time.Second,
		})
	}
	return s
}

func (s *CacheQuotaStore) useRedis() bool {
	return s.mode == "redis" && s.rdb != nil
}

func (s *CacheQuotaStore) Ping(ctx context.Context) error {
	if !s.useRedis() {
		return nil
	}
	return s.rdb.Ping(ctx).Err()
}

func (s *CacheQuotaStore) Put(ctx context.Context, key, val string, ttl time.Duration) {
	if s.useRedis() {
		_ = s.rdb.Set(ctx, key, val, ttl).Err()
		return
	}
	s.memMu.Lock()
	s.mem[key] = memEntry{value: val, expireAt: time.Now().Add(ttl)}
	s.memMu.Unlock()
}

func (s *CacheQuotaStore) Get(ctx context.Context, key string) (string, bool) {
	if s.useRedis() {
		v, err := s.rdb.Get(ctx, key).Result()
		if err != nil {
			return "", false
		}
		return v, true
	}
	s.memMu.RLock()
	e, ok := s.mem[key]
	s.memMu.RUnlock()
	if !ok {
		return "", false
	}
	if time.Now().After(e.expireAt) {
		s.memMu.Lock()
		delete(s.mem, key)
		s.memMu.Unlock()
		return "", false
	}
	return e.value, true
}

func (s *CacheQuotaStore) Delete(ctx context.Context, key string) {
	if s.useRedis() {
		_ = s.rdb.Del(ctx, key).Err()
		return
	}
	s.memMu.Lock()
	delete(s.mem, key)
	s.memMu.Unlock()
}

func SkuCacheKey(pkg, sku, ptype, country string) string {
	return fmt.Sprintf("gp:sku:%s:%s:%s:%s", pkg, sku, strings.ToUpper(ptype), strings.ToUpper(country))
}

func (s *CacheQuotaStore) GetCachedSku(ctx context.Context, pkg, sku, ptype, country string) (*model.SkuPriceResult, bool) {
	raw, ok := s.Get(ctx, SkuCacheKey(pkg, sku, ptype, country))
	if !ok {
		return nil, false
	}
	var item model.SkuPriceResult
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		return nil, false
	}
	return &item, true
}

func (s *CacheQuotaStore) CacheSku(ctx context.Context, pkg, sku, ptype, country string, item model.SkuPriceResult, ttl time.Duration) {
	b, err := json.Marshal(item)
	if err != nil {
		return
	}
	s.Put(ctx, SkuCacheKey(pkg, sku, ptype, country), string(b), ttl)
}

func quotaKey(userID int64) string {
	return fmt.Sprintf("gp:quota:%d:%s", userID, time.Now().Format("2006-01-02"))
}

func (s *CacheQuotaStore) GetUsedQuotaToday(ctx context.Context, userID int64) int {
	val, ok := s.Get(ctx, quotaKey(userID))
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(val)
	return n
}

func (s *CacheQuotaStore) IncrementQuotaToday(ctx context.Context, userID int64, delta int) int {
	key := quotaKey(userID)
	if s.useRedis() {
		n, err := s.rdb.IncrBy(ctx, key, int64(delta)).Result()
		if err == nil {
			if n <= int64(delta) {
				_ = s.rdb.Expire(ctx, key, 24*time.Hour).Err()
			}
			return int(n)
		}
	}
	s.memMu.Lock()
	defer s.memMu.Unlock()
	cur := 0
	if e, ok := s.mem[key]; ok && time.Now().Before(e.expireAt) {
		cur, _ = strconv.Atoi(e.value)
	}
	next := cur + delta
	s.mem[key] = memEntry{value: strconv.Itoa(next), expireAt: time.Now().Add(24 * time.Hour)}
	return next
}

func (s *CacheQuotaStore) GetLoginFailCount(ctx context.Context, username string) int {
	val, ok := s.Get(ctx, "gp:login_fail:"+username)
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(val)
	return n
}

func (s *CacheQuotaStore) RecordLoginFail(ctx context.Context, username string) {
	key := "gp:login_fail:" + username
	if s.useRedis() {
		n, err := s.rdb.Incr(ctx, key).Result()
		if err == nil {
			if n == 1 {
				_ = s.rdb.Expire(ctx, key, 15*time.Minute).Err()
			}
			return
		}
	}
	next := s.GetLoginFailCount(ctx, username) + 1
	s.Put(ctx, key, strconv.Itoa(next), 15*time.Minute)
}

func (s *CacheQuotaStore) ClearLoginFail(ctx context.Context, username string) {
	s.Delete(ctx, "gp:login_fail:"+username)
}

// L1 Principal cache (30s) eliminates repeated multi-table joins under high concurrency.
func (s *CacheQuotaStore) GetCachedPrincipalByUsername(username string) (*model.UserPrincipal, bool) {
	s.prinMu.RLock()
	e, ok := s.prinCache[username]
	s.prinMu.RUnlock()
	if !ok || time.Now().After(e.expireAt) {
		return nil, false
	}
	return e.principal, true
}

func (s *CacheQuotaStore) GetCachedPrincipalByAPIKey(apiKey string) (*model.UserPrincipal, bool) {
	s.prinMu.RLock()
	username, ok := s.apiKeyMap[apiKey]
	if !ok {
		s.prinMu.RUnlock()
		return nil, false
	}
	e, ok := s.prinCache[username]
	s.prinMu.RUnlock()
	if !ok || time.Now().After(e.expireAt) {
		return nil, false
	}
	return e.principal, true
}

func (s *CacheQuotaStore) SetCachedPrincipal(p *model.UserPrincipal) {
	if p == nil {
		return
	}
	s.prinMu.Lock()
	s.prinCache[p.User.Username] = principalEntry{
		principal: p,
		expireAt:  time.Now().Add(30 * time.Second),
	}
	if p.User.ApiKey != nil && *p.User.ApiKey != "" {
		s.apiKeyMap[*p.User.ApiKey] = p.User.Username
	}
	s.prinMu.Unlock()
}

func (s *CacheQuotaStore) InvalidateAllPrincipals() {
	s.prinMu.Lock()
	s.prinCache = make(map[string]principalEntry)
	s.apiKeyMap = make(map[string]string)
	s.prinMu.Unlock()
}

func (s *CacheQuotaStore) GetCachedConfig(key string) (string, bool) {
	s.cfgMu.RLock()
	e, ok := s.cfgCache[key]
	s.cfgMu.RUnlock()
	if !ok || time.Now().After(e.expireAt) {
		return "", false
	}
	return e.val, true
}

func (s *CacheQuotaStore) SetCachedConfig(key, val string) {
	s.cfgMu.Lock()
	s.cfgCache[key] = cfgEntry{val: val, expireAt: time.Now().Add(30 * time.Second)}
	s.cfgMu.Unlock()
}

func (s *CacheQuotaStore) InvalidateConfigs() {
	s.cfgMu.Lock()
	s.cfgCache = make(map[string]cfgEntry)
	s.cfgMu.Unlock()
}
