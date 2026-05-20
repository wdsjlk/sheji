// cache.go
package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// CacheItem 缓存项
type CacheItem struct {
	Key        string
	Value      interface{}
	ExpireAt   time.Time // 过期时间
	LastAccess time.Time // 最后访问时间
	Persist    bool      // 是否需要持久化到数据库
	Dirty      bool      // 是否有未写回的更改
}

// MemoryCache 内存缓存
type MemoryCache struct {
	mu    sync.RWMutex
	items map[string]*CacheItem

	defaultTTL  time.Duration // 默认过期时间
	cleanupTick time.Duration // 清理间隔

	stopChan chan struct{}
}

// 全局缓存实例
var GlobalCache *MemoryCache

// NewMemoryCache 创建缓存实例
func NewMemoryCache(defaultTTL, cleanupTick time.Duration) *MemoryCache {
	cache := &MemoryCache{
		items:       make(map[string]*CacheItem),
		defaultTTL:  defaultTTL,
		cleanupTick: cleanupTick,
		stopChan:    make(chan struct{}),
	}
	go cache.startCleanup()
	return cache
}

// Get 获取缓存值，存在则续期
func (c *MemoryCache) Get(key string) (interface{}, bool) {
	c.mu.RLock()
	item, exists := c.items[key]
	c.mu.RUnlock()

	if !exists {
		return nil, false
	}

	if time.Now().After(item.ExpireAt) {
		c.Delete(key)
		return nil, false
	}

	// 续期
	c.mu.Lock()
	item.LastAccess = time.Now()
	item.ExpireAt = time.Now().Add(c.defaultTTL)
	c.mu.Unlock()

	return item.Value, true
}

// GetOrSet 获取缓存，不存在则调用loader加载并缓存
func (c *MemoryCache) GetOrSet(key string, loader func() (interface{}, error)) (interface{}, error) {
	// 先查缓存
	val, exists := c.Get(key)
	if exists {
		return val, nil
	}

	// 缓存不存在，调用loader
	val, err := loader()
	if err != nil {
		return nil, err
	}

	// 存入缓存
	c.Set(key, val, c.defaultTTL, false)
	return val, nil
}

// Set 设置缓存
func (c *MemoryCache) Set(key string, value interface{}, ttl time.Duration, persist bool) {
	if ttl == 0 {
		ttl = c.defaultTTL
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.items[key] = &CacheItem{
		Key:        key,
		Value:      value,
		ExpireAt:   time.Now().Add(ttl),
		LastAccess: time.Now(),
		Persist:    persist,
		Dirty:      false,
	}
}

// SetDirty 标记缓存项为脏（需要写回数据库）
func (c *MemoryCache) SetDirty(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if item, exists := c.items[key]; exists {
		item.Dirty = true
	}
}

// Delete 删除缓存
func (c *MemoryCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, key)
}

// DeleteByPrefix 删除指定前缀的所有缓存
func (c *MemoryCache) DeleteByPrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.items {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.items, key)
		}
	}
}

// Keys 获取所有匹配前缀的key
func (c *MemoryCache) Keys(prefix string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	keys := make([]string, 0)
	for key := range c.items {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			keys = append(keys, key)
		}
	}
	return keys
}

// GetAllByPrefix 获取所有匹配前缀的缓存值
func (c *MemoryCache) GetAllByPrefix(prefix string) map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string]interface{})
	for key, item := range c.items {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			if time.Now().Before(item.ExpireAt) {
				result[key] = item.Value
			}
		}
	}
	return result
}

// GetDirtyItems 获取所有需要写回数据库的项
func (c *MemoryCache) GetDirtyItems() map[string]*CacheItem {
	c.mu.RLock()
	defer c.mu.RUnlock()

	dirty := make(map[string]*CacheItem)
	for key, item := range c.items {
		if item.Dirty && item.Persist {
			dirty[key] = item
		}
	}
	return dirty
}

// ClearDirty 清除脏标记（写回数据库后调用）
func (c *MemoryCache) ClearDirty(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if item, exists := c.items[key]; exists {
		item.Dirty = false
	}
}

// startCleanup 启动定时清理（每分钟检查过期项）
func (c *MemoryCache) startCleanup() {
	ticker := time.NewTicker(c.cleanupTick)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.cleanup()
		case <-c.stopChan:
			return
		}
	}
}

// cleanup 清理过期项
func (c *MemoryCache) cleanup() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	expiredKeys := make([]string, 0)

	for key, item := range c.items {
		if now.After(item.ExpireAt) {
			// 如果是持久化且脏的，先写回数据库
			if item.Persist && item.Dirty {
				c.flushItemToDB(key, item)
			}
			expiredKeys = append(expiredKeys, key)
		}
	}

	for _, key := range expiredKeys {
		delete(c.items, key)
	}

	if len(expiredKeys) > 0 {
		fmt.Printf("清理过期缓存: %d项\n", len(expiredKeys))
	}
}

// flushItemToDB 将单个缓存项写回数据库
func (c *MemoryCache) flushItemToDB(key string, item *CacheItem) {
	// 根据key前缀判断类型并写回
	// 具体实现在 cache_init.go 中注册的回调函数处理
	if flushCallback != nil {
		flushCallback(key, item)
	}
}

// FlushAllDirty 手动刷新所有脏数据到数据库
func (c *MemoryCache) FlushAllDirty() {
	dirtyItems := c.GetDirtyItems()
	for key, item := range dirtyItems {
		if flushCallback != nil {
			flushCallback(key, item)
		}
		c.ClearDirty(key)
	}
	fmt.Printf("已刷新 %d 项到数据库\n", len(dirtyItems))
}

// Stop 停止缓存
func (c *MemoryCache) Stop() {
	c.FlushAllDirty()
	close(c.stopChan)
}

// 缓存key前缀定义
const (
	CachePrefixProduct         = "product:"          // 商品缓存
	CachePrefixCategory        = "category:"         // 分类缓存
	CachePrefixViewCount       = "view_count:"       // 查看量缓存
	CachePrefixHotKeywords     = "hot_keywords"      // 热门关键词
	CachePrefixShopList        = "shop_list"         // 店铺列表
	CachePrefixCategoryList    = "category_list"     // 分类列表
	CachePrefixPriceRange      = "price_range"       // 价格范围
	CachePrefixKeywordProducts = "keyword_products:" // 关键词对应的商品UID列表
)

// FlushCallback 刷新回调函数类型
type FlushCallback func(key string, item *CacheItem)

var flushCallback FlushCallback

// RegisterFlushCallback 注册刷新回调
func RegisterFlushCallback(cb FlushCallback) {
	flushCallback = cb
}

// ========== 辅助函数 ==========

// GetProductFromCache 从缓存获取商品
func GetProductFromCache(uid string) (*Product, bool) {
	val, exists := GlobalCache.Get(CachePrefixProduct + uid)
	if !exists {
		return nil, false
	}
	product, ok := val.(*Product)
	if !ok {
		return nil, false
	}
	return product, true
}

// SetProductToCache 设置商品缓存
func SetProductToCache(product *Product) {
	GlobalCache.Set(CachePrefixProduct+product.Uid, product, 2*time.Hour, true)
}

// GetViewCountFromCache 从缓存获取查看量
func GetViewCountFromCache(uid string) int {
	val, exists := GlobalCache.Get(CachePrefixViewCount + uid)
	if !exists {
		return 0
	}
	count, ok := val.(int)
	if !ok {
		return 0
	}
	return count
}

// IncrementViewCountInCache 增加查看量
func IncrementViewCountInCache(uid string) int {
	// 构建key
	key := CachePrefixViewCount + uid

	// 先获取当前值
	currentCount := GetViewCountFromCache(uid)

	// 设置新值并标记脏
	GlobalCache.Set(key, currentCount+1, 2*time.Hour, true)
	GlobalCache.SetDirty(key)

	return currentCount + 1
}

// GetTopViewCountUIDsFromCache 获取查看量最高的UID列表
func GetTopViewCountUIDsFromCache(offset, limit int) ([]string, int) {
	items := GlobalCache.GetAllByPrefix(CachePrefixViewCount)

	type kv struct {
		Uid   string
		Count int
	}

	kvSlice := make([]kv, 0, len(items))
	for key, val := range items {
		uid := key[len(CachePrefixViewCount):]
		count, ok := val.(int)
		if ok {
			kvSlice = append(kvSlice, kv{Uid: uid, Count: count})
		}
	}

	// 按查看量降序排序
	for i := 0; i < len(kvSlice); i++ {
		for j := i + 1; j < len(kvSlice); j++ {
			if kvSlice[j].Count > kvSlice[i].Count {
				kvSlice[i], kvSlice[j] = kvSlice[j], kvSlice[i]
			}
		}
	}

	total := len(kvSlice)

	if offset >= len(kvSlice) {
		return []string{}, total
	}

	end := offset + limit
	if end > len(kvSlice) {
		end = len(kvSlice)
	}

	uids := make([]string, 0, end-offset)
	for i := offset; i < end; i++ {
		uids = append(uids, kvSlice[i].Uid)
	}

	return uids, total
}

// ========== 缓存序列化辅助 ==========

// SerializeCacheItem 序列化缓存项（用于存储到数据库）
func SerializeCacheItem(item *CacheItem) (string, error) {
	data, err := json.Marshal(item.Value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ========== 查看量排行缓存 ==========

var (
	// 查看量字典：uid -> count
	viewCountMap   = make(map[string]int)
	viewCountMapMu sync.RWMutex

	// 查看量排行榜切片：按查看量降序排列的uid列表
	viewOrderSlice   []string
	viewOrderSliceMu sync.RWMutex
)

// InitViewCountCache 初始化查看量缓存（预加载时调用）
func InitViewCountCache() {
	var viewCounts []ViewCount
	if err := db.Find(&viewCounts).Error; err != nil {
		fmt.Printf("加载查看量失败: %v\n", err)
		return
	}

	viewCountMapMu.Lock()
	for _, vc := range viewCounts {
		viewCountMap[vc.Uid] = vc.Count
	}
	viewCountMapMu.Unlock()

	// 生成初始排行榜
	rebuildViewOrder()
	fmt.Printf("查看量缓存初始化完成: %d条\n", len(viewCounts))
}

// GetViewCount 获取单个商品查看量
func GetViewCount(uid string) int {
	viewCountMapMu.RLock()
	defer viewCountMapMu.RUnlock()
	return viewCountMap[uid]
}

// IncrementViewCount 增加查看量
func IncrementViewCount(uid string) int {
	viewCountMapMu.Lock()
	viewCountMap[uid]++
	count := viewCountMap[uid]
	viewCountMapMu.Unlock()

	// 标记需要重建排行榜
	needRebuild.Store(true)

	// 标记脏数据
	markViewCountDirty(uid, count)

	return count
}

// EnsureViewCountExists 确保查看量记录存在
func EnsureViewCountExists(uid string) {
	viewCountMapMu.Lock()
	if _, exists := viewCountMap[uid]; !exists {
		viewCountMap[uid] = 0
		// 数据库创建记录
		db.Where("uid = ?", uid).FirstOrCreate(&ViewCount{Uid: uid, Count: 0})
	}
	viewCountMapMu.Unlock()
}

// GetTopViewCountUIDs 从有序切片获取排行（无需排序，直接切片）
func GetTopViewCountUIDs(offset, limit int) ([]string, int) {
	viewOrderSliceMu.RLock()
	defer viewOrderSliceMu.RUnlock()

	total := len(viewOrderSlice)

	if offset >= total {
		return []string{}, total
	}

	end := offset + limit
	if end > total {
		end = total
	}

	result := make([]string, end-offset)
	copy(result, viewOrderSlice[offset:end])

	return result, total
}

// rebuildViewOrder 重建排行榜切片
func rebuildViewOrder() {
	viewCountMapMu.RLock()
	kvSlice := make([]kv, 0, len(viewCountMap))
	for uid, count := range viewCountMap {
		kvSlice = append(kvSlice, kv{Uid: uid, Count: count})
	}
	viewCountMapMu.RUnlock()

	// 稳定排序：优先按查看量降序，相同时按uid升序
	sort.SliceStable(kvSlice, func(i, j int) bool {
		if kvSlice[i].Count != kvSlice[j].Count {
			return kvSlice[i].Count > kvSlice[j].Count
		}
		return kvSlice[i].Uid < kvSlice[j].Uid
	})

	uids := make([]string, len(kvSlice))
	for i, item := range kvSlice {
		uids[i] = item.Uid
	}

	viewOrderSliceMu.Lock()
	viewOrderSlice = uids
	viewOrderSliceMu.Unlock()
}

type kv struct {
	Uid   string
	Count int
}

// 重建标记
var needRebuild atomic.Bool

// StartViewOrderRebuilder 启动定时重建排行榜
func StartViewOrderRebuilder() {
	// 先重建一次
	rebuildViewOrder()

	ticker := time.NewTicker(15 * time.Second)
	go func() {
		for range ticker.C {
			if needRebuild.Swap(false) {
				rebuildViewOrder()
			}
		}
	}()
}

// ========== 查看量持久化 ==========

var (
	viewCountDirty   = make(map[string]bool)
	viewCountDirtyMu sync.Mutex
)

func markViewCountDirty(uid string, count int) {
	viewCountDirtyMu.Lock()
	viewCountDirty[uid] = true
	viewCountDirtyMu.Unlock()
}

// FlushViewCounts 写回脏数据到数据库
func FlushViewCounts() {
	viewCountDirtyMu.Lock()
	dirtyUids := make([]string, 0, len(viewCountDirty))
	for uid := range viewCountDirty {
		dirtyUids = append(dirtyUids, uid)
	}
	viewCountDirty = make(map[string]bool)
	viewCountDirtyMu.Unlock()

	if len(dirtyUids) == 0 {
		return
	}

	viewCountMapMu.RLock()
	for _, uid := range dirtyUids {
		count := viewCountMap[uid]
		vc := ViewCount{Uid: uid, Count: count}
		if err := db.Where("uid = ?", uid).Assign(ViewCount{Count: count}).FirstOrCreate(&vc).Error; err != nil {
			fmt.Printf("写回查看量失败 uid=%s: %v\n", uid, err)
		}
	}
	viewCountMapMu.RUnlock()

	fmt.Printf("已写回 %d 条查看量\n", len(dirtyUids))
}

// StartViewCountFlusher 启动定时写回
func StartViewCountFlusher() {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		for range ticker.C {
			FlushViewCounts()
		}
	}()
}
