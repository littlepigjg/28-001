package cache

import (
	"container/list"
	"sync"
	"time"
)

type CacheEntry struct {
	Key        string
	Value      interface{}
	Expiration time.Time
	Element    *list.Element
	CreatedAt  time.Time
	AccessCount int
}

func (e *CacheEntry) IsExpired() bool {
	if e.Expiration.IsZero() {
		return false
	}
	return time.Now().After(e.Expiration)
}

func (e *CacheEntry) TTL() time.Duration {
	if e.Expiration.IsZero() {
		return 0
	}
	remaining := time.Until(e.Expiration)
	if remaining < 0 {
		return 0
	}
	return remaining
}

type ExpirationCallback func(key string, value interface{})

type CacheStats struct {
	Hits      int64   `json:"hits"`
	Misses    int64   `json:"misses"`
	Size      int     `json:"size"`
	MaxSize   int     `json:"max_size"`
	HitRate   float64 `json:"hit_rate"`
	Evictions int64   `json:"evictions"`
}

type Cache struct {
	mu              sync.RWMutex
	items           map[string]*CacheEntry
	order           *list.List
	maxSize         int
	defaultTTL      time.Duration
	hits            int64
	misses          int64
	evictions       int64
	expirationCb    ExpirationCallback
	stopCleanup     chan struct{}
	cleanupInterval time.Duration
	once            sync.Once
}

func NewCache(maxSize int, defaultTTL time.Duration) *Cache {
	c := &Cache{
		items:           make(map[string]*CacheEntry),
		order:           list.New(),
		maxSize:         maxSize,
		defaultTTL:      defaultTTL,
		cleanupInterval: time.Minute,
		stopCleanup:     make(chan struct{}),
	}
	if defaultTTL > 0 {
		go c.cleanupLoop()
	}
	return c
}

func (c *Cache) SetExpirationCallback(cb ExpirationCallback) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expirationCb = cb
}

func (c *Cache) SetCleanupInterval(interval time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cleanupInterval = interval
}

func (c *Cache) Get(key string) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, exists := c.items[key]
	if !exists {
		c.misses++
		return nil, false
	}

	if entry.IsExpired() {
		c.removeEntryLocked(entry)
		return nil, false
	}

	c.hits++
	entry.AccessCount++
	c.order.MoveToFront(entry.Element)
	return entry.Value, true
}

func (c *Cache) Set(key string, value interface{}, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ttl == 0 {
		ttl = c.defaultTTL
	}

	if entry, exists := c.items[key]; exists {
		entry.Value = value
		entry.CreatedAt = time.Now()
		if ttl > 0 {
			entry.Expiration = time.Now().Add(ttl)
		} else {
			entry.Expiration = time.Time{}
		}
		c.order.MoveToFront(entry.Element)
		return
	}

	if len(c.items) >= c.maxSize && c.maxSize > 0 {
		c.evictLRU()
	}

	entry := &CacheEntry{
		Key:         key,
		Value:       value,
		Expiration:  time.Now().Add(ttl),
		CreatedAt:   time.Now(),
		AccessCount: 0,
	}
	entry.Element = c.order.PushFront(entry)
	c.items[key] = entry
}

func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, exists := c.items[key]; exists {
		c.removeEntryLocked(entry)
	}
}

func (c *Cache) Exists(key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.items[key]
	if !exists {
		return false
	}
	if entry.IsExpired() {
		return false
	}
	return true
}

func (c *Cache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.expirationCb != nil {
		for _, entry := range c.items {
			c.expirationCb(entry.Key, entry.Value)
		}
	}
	c.items = make(map[string]*CacheEntry)
	c.order.Init()
}

func (c *Cache) Keys() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	keys := make([]string, 0, len(c.items))
	for k := range c.items {
		keys = append(keys, k)
	}
	return keys
}

func (c *Cache) GetStats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	total := c.hits + c.misses
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(c.hits) / float64(total) * 100
	}

	return CacheStats{
		Hits:      c.hits,
		Misses:    c.misses,
		Size:      len(c.items),
		MaxSize:   c.maxSize,
		HitRate:   hitRate,
		Evictions: c.evictions,
	}
}

func (c *Cache) ResetStats() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hits = 0
	c.misses = 0
	c.evictions = 0
}

func (c *Cache) TTL(key string) (time.Duration, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.items[key]
	if !exists {
		return 0, false
	}
	return entry.TTL(), true
}

func (c *Cache) SetTTL(key string, ttl time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, exists := c.items[key]
	if !exists {
		return false
	}
	entry.Expiration = time.Now().Add(ttl)
	return true
}

func (c *Cache) Touch(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, exists := c.items[key]
	if !exists || entry.IsExpired() {
		return false
	}
	entry.AccessCount++
	c.order.MoveToFront(entry.Element)
	return true
}

func (c *Cache) EvictExpired() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	count := 0
	var expiredKeys []string
	var expiredValues []interface{}

	for _, entry := range c.items {
		if entry.IsExpired() {
			expiredKeys = append(expiredKeys, entry.Key)
			expiredValues = append(expiredValues, entry.Value)
			c.removeEntryLocked(entry)
			count++
		}
	}

	if c.expirationCb != nil {
		for i, k := range expiredKeys {
			c.expirationCb(k, expiredValues[i])
		}
	}

	return count
}

func (c *Cache) Close() {
	c.once.Do(func() {
		close(c.stopCleanup)
		c.Clear()
	})
}

func (c *Cache) cleanupLoop() {
	ticker := time.NewTicker(c.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.EvictExpired()
		case <-c.stopCleanup:
			return
		}
	}
}

func (c *Cache) evictLRU() {
	if c.maxSize <= 0 || len(c.items) < c.maxSize {
		return
	}

	for len(c.items) >= c.maxSize {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		entry := oldest.Value.(*CacheEntry)
		c.removeEntryLocked(entry)
		c.evictions++
	}
}

func (c *Cache) removeEntryLocked(entry *CacheEntry) {
	delete(c.items, entry.Key)
	c.order.Remove(entry.Element)
}

type StringCache struct {
	cache *Cache
}

func NewStringCache(maxSize int, ttl time.Duration) *StringCache {
	return &StringCache{
		cache: NewCache(maxSize, ttl),
	}
}

func (sc *StringCache) Get(key string) (string, bool) {
	val, ok := sc.cache.Get(key)
	if !ok {
		return "", false
	}
	s, ok := val.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func (sc *StringCache) Set(key, value string, ttl time.Duration) {
	sc.cache.Set(key, value, ttl)
}

func (sc *StringCache) Delete(key string) {
	sc.cache.Delete(key)
}

func (sc *StringCache) Exists(key string) bool {
	return sc.cache.Exists(key)
}

func (sc *StringCache) Stats() CacheStats {
	return sc.cache.GetStats()
}

func (sc *StringCache) Close() {
	sc.cache.Close()
}
