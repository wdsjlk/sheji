// cache_init.go
package main

import (
	"fmt"
	"time"
)

// InitCacheSystem 初始化整个缓存系统
func InitCacheSystem() error {
	// 创建全局缓存（默认2小时过期，每1分钟清理一次）
	GlobalCache = NewMemoryCache(2*time.Hour, 1*time.Minute)

	// 注册刷新回调（将脏数据写回数据库）
	RegisterFlushCallback(flushDirtyItemToDB)

	// 预加载数据到缓存
	if err := preloadProducts(); err != nil {
		return fmt.Errorf("预加载商品失败: %w", err)
	}
	if err := preloadViewCounts(); err != nil {
		return fmt.Errorf("预加载查看量失败: %w", err)
	}
	if err := preloadSearchFilters(); err != nil {
		return fmt.Errorf("预加载搜索筛选失败: %w", err)
	}

	fmt.Println("缓存系统初始化完成")
	return nil
}

// flushDirtyItemToDB 将脏缓存项写回数据库
func flushDirtyItemToDB(key string, item *CacheItem) {
	// 查看量缓存
	if len(key) > len(CachePrefixViewCount) && key[:len(CachePrefixViewCount)] == CachePrefixViewCount {
		uid := key[len(CachePrefixViewCount):]
		count, ok := item.Value.(int)
		if !ok {
			return
		}
		// 写回查看量
		vc := ViewCount{
			Uid:   uid,
			Count: count,
		}
		if err := db.Where("uid = ?", uid).Assign(ViewCount{Count: count}).FirstOrCreate(&vc).Error; err != nil {
			fmt.Printf("写回查看量失败 uid=%s: %v\n", uid, err)
		}
		return
	}

	// 商品缓存
	if len(key) > len(CachePrefixProduct) && key[:len(CachePrefixProduct)] == CachePrefixProduct {
		// 一般商品不需要频繁写回，由 ProductAdd 直接写DB
		return
	}
}

// StartCacheFlusher 启动定时刷新任务
func StartCacheFlusher() {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		for range ticker.C {
			GlobalCache.FlushAllDirty()
		}
	}()
}

// ========== 预加载函数 ==========

// preloadProducts 预加载所有商品到缓存
func preloadProducts() error {
	var products []Product
	if err := db.Find(&products).Error; err != nil {
		return err
	}

	for i := range products {
		GlobalCache.Set(CachePrefixProduct+products[i].Uid, &products[i], 2*time.Hour, true)
	}

	fmt.Printf("预加载 %d 个商品到缓存\n", len(products))
	return nil
}

// preloadViewCounts 预加载查看量到缓存
func preloadViewCounts() error {
	var viewCounts []ViewCount
	if err := db.Find(&viewCounts).Error; err != nil {
		return err
	}

	for _, vc := range viewCounts {
		GlobalCache.Set(CachePrefixViewCount+vc.Uid, vc.Count, 2*time.Hour, true)
	}

	fmt.Printf("预加载 %d 条查看量到缓存\n", len(viewCounts))
	return nil
}

// preloadSearchFilters 预加载搜索筛选数据到缓存
func preloadSearchFilters() error {
	// 店铺列表
	var shops []string
	db.Model(&Product{}).Distinct("shop").Where("shop != ''").Pluck("shop", &shops)
	GlobalCache.Set(CachePrefixShopList, shops, 1*time.Hour, false)

	// 分类列表
	var categories []Category
	db.Find(&categories)
	catNames := make([]string, 0, len(categories))
	for _, c := range categories {
		catNames = append(catNames, c.Fenlei)
	}
	GlobalCache.Set(CachePrefixCategoryList, catNames, 1*time.Hour, false)

	// 平台列表
	var pingtais []string
	db.Model(&Product{}).Distinct("pingtai").Where("pingtai != ''").Pluck("pingtai", &pingtais)
	GlobalCache.Set("pingtai_list", pingtais, 1*time.Hour, false)

	// 价格范围
	var minPrice, maxPrice float64
	db.Model(&Product{}).Select("COALESCE(MIN(price), 0)").Scan(&minPrice)
	db.Model(&Product{}).Select("COALESCE(MAX(price), 0)").Scan(&maxPrice)
	priceRange := map[string]float64{"min": minPrice, "max": maxPrice}
	GlobalCache.Set(CachePrefixPriceRange, priceRange, 1*time.Hour, false)

	fmt.Printf("预加载搜索筛选: 店铺%d个, 分类%d个, 平台%d个, 价格%.0f-%.0f\n",
		len(shops), len(catNames), len(pingtais), minPrice, maxPrice)
	return nil
}

// ========== 缓存更新辅助函数 ==========

// UpdateProductCache 更新单个商品缓存
func UpdateProductCache(uid string) {
	var product Product
	if err := db.Where("uid = ?", uid).First(&product).Error; err == nil {
		GlobalCache.Set(CachePrefixProduct+uid, &product, 2*time.Hour, true)
	}
}

// UpdateSearchFilterCache 更新搜索筛选缓存（新增商品后调用）
func UpdateSearchFilterCache(shop string, price float64, categories []string) {
	// 更新店铺列表
	if shop != "" {
		if val, exists := GlobalCache.Get(CachePrefixShopList); exists {
			shops := val.([]string)
			found := false
			for _, s := range shops {
				if s == shop {
					found = true
					break
				}
			}
			if !found {
				shops = append(shops, shop)
				GlobalCache.Set(CachePrefixShopList, shops, 1*time.Hour, false)
			}
		}
	}

	// 更新分类列表
	if len(categories) > 0 {
		if val, exists := GlobalCache.Get(CachePrefixCategoryList); exists {
			catList := val.([]string)
			for _, c := range categories {
				found := false
				for _, cl := range catList {
					if cl == c {
						found = true
						break
					}
				}
				if !found {
					catList = append(catList, c)
				}
			}
			GlobalCache.Set(CachePrefixCategoryList, catList, 1*time.Hour, false)
		}
	}

	// 更新价格范围
	if val, exists := GlobalCache.Get(CachePrefixPriceRange); exists {
		pr := val.(map[string]float64)
		if price < pr["min"] || pr["min"] == 0 {
			pr["min"] = price
		}
		if price > pr["max"] {
			pr["max"] = price
		}
		GlobalCache.Set(CachePrefixPriceRange, pr, 1*time.Hour, false)
	}
}

// GetShopListFromCache 从缓存获取店铺列表
func GetShopListFromCache() []string {
	val, exists := GlobalCache.Get(CachePrefixShopList)
	if !exists {
		return []string{}
	}
	return val.([]string)
}

// GetCategoryListFromCache 从缓存获取分类列表
func GetCategoryListFromCache() []string {
	val, exists := GlobalCache.Get(CachePrefixCategoryList)
	if !exists {
		return []string{}
	}
	return val.([]string)
}

// GetPingtaiListFromCache 从缓存获取平台列表
func GetPingtaiListFromCache() []string {
	val, exists := GlobalCache.Get("pingtai_list")
	if !exists {
		return []string{}
	}
	return val.([]string)
}

// GetPriceRangeFromCache 从缓存获取价格范围
func GetPriceRangeFromCache() (float64, float64) {
	val, exists := GlobalCache.Get(CachePrefixPriceRange)
	if !exists {
		return 0, 0
	}
	pr := val.(map[string]float64)
	return pr["min"], pr["max"]
}
