// search_handler.go
package main

import (
	"net/http"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetSearchFilters 获取搜索页面的筛选条件
func GetSearchFilters(c *gin.Context) {
	keyword := c.Query("keyword")

	shops := GetShopListFromCache()
	categories := GetCategoryListFromCache()
	pingtais := GetPingtaiListFromCache()
	minPrice, maxPrice := GetPriceRangeFromCache()

	// 获取符合条件的商品总数
	var total int64
	query := db.Model(&Product{})
	if keyword != "" {
		query = query.Where("name LIKE ?", "%"+keyword+"%")
	}
	query.Count(&total)

	// 如果有keyword，获取该关键词下的分类和店铺
	if keyword != "" {
		var productUIDs []string
		db.Model(&Product{}).Where("name LIKE ?", "%"+keyword+"%").Pluck("uid", &productUIDs)

		if len(productUIDs) > 0 {
			// 关键词相关分类
			var cats []Category
			db.Model(&Category{}).
				Select("DISTINCT categories.*").
				Joins("INNER JOIN product_categories ON product_categories.fenlei_id = categories.id").
				Where("product_categories.uid IN ?", productUIDs).
				Find(&cats)
			keywordCats := make([]string, 0, len(cats))
			for _, c := range cats {
				keywordCats = append(keywordCats, c.Fenlei)
			}
			if len(keywordCats) > 0 {
				categories = keywordCats
			}

			// 关键词相关店铺
			var keywordShops []string
			db.Model(&Product{}).Where("uid IN ?", productUIDs).Distinct("shop").Where("shop != ''").Pluck("shop", &keywordShops)
			if len(keywordShops) > 0 {
				shops = keywordShops
			}

			// 关键词相关平台
			var keywordPingtais []string
			db.Model(&Product{}).Where("uid IN ?", productUIDs).Distinct("pingtai").Where("pingtai != ''").Pluck("pingtai", &keywordPingtais)
			if len(keywordPingtais) > 0 {
				pingtais = keywordPingtais
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"categories": categories,
		"shops":      shops,
		"pingtais":   pingtais,
		"min_price":  minPrice,
		"max_price":  maxPrice,
		"total":      total,
	})
}

// SearchProducts 搜索商品
func SearchProducts(c *gin.Context) {
	keyword := c.Query("keyword")
	strPage := c.DefaultQuery("page", "1")
	strLimit := c.DefaultQuery("limit", "12")

	page, err := strconv.Atoi(strPage)
	if err != nil || page < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "页码错误"})
		return
	}

	limit, err := strconv.Atoi(strLimit)
	if err != nil || limit <= 0 || limit > 30 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "每页数量错误"})
		return
	}

	priceMin, _ := strconv.ParseFloat(c.Query("price_min"), 64)
	priceMax, _ := strconv.ParseFloat(c.Query("price_max"), 64)
	shops := c.QueryArray("shops")
	categories := c.QueryArray("categories")
	pingtais := c.QueryArray("pingtais")
	orderBy := c.DefaultQuery("order_by", "") // 默认空（综合排序）
	orderDir := c.DefaultQuery("order_dir", "DESC")

	// view_count 不能传给数据库，数据库没有这个字段
	dbOrderBy := orderBy
	if orderBy == "view_count" {
		dbOrderBy = "" // 不传排序字段，后面内存排序
	}

	params := ProductQueryParams{
		Keyword:    keyword,
		Start:      0,     // 先取全部符合条件的数据
		Limit:      10000, // 设大一点，后续内存排序再分页
		PriceMin:   priceMin,
		PriceMax:   priceMax,
		Shops:      shops,
		Categories: categories,
		Pingtai:    pingtais,
		OrderBy:    dbOrderBy,
		OrderDir:   orderDir,
	}

	products, total, err := ProductQuery(db, params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "搜索失败"})
		return
	}

	// 如果需要按查看量排序，在内存中排序
	if orderBy == "view_count" {
		sort.SliceStable(products, func(i, j int) bool {
			vi := GetViewCount(products[i].Uid)
			vj := GetViewCount(products[j].Uid)
			if orderDir == "ASC" {
				return vi < vj
			}
			return vi > vj
		})
	}

	// 更新商品缓存
	for i := range products {
		SetProductToCache(&products[i])
	}

	// 内存分页
	start := (page - 1) * limit
	var pagedProducts []Product
	if start < len(products) {
		end := start + limit
		if end > len(products) {
			end = len(products)
		}
		pagedProducts = products[start:end]
	} else {
		pagedProducts = []Product{}
	}

	// 添加查看量
	type ProductWithViewCount struct {
		Product
		ViewCount int `json:"view_count"`
	}

	result := make([]ProductWithViewCount, 0, len(pagedProducts))
	for _, p := range pagedProducts {
		result = append(result, ProductWithViewCount{
			Product:   p,
			ViewCount: GetViewCount(p.Uid),
		})
	}

	hasMore := (page * limit) < int(total)

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"products": result,
		"total":    total,
		"has_more": hasMore,
		"page":     page,
	})
}
