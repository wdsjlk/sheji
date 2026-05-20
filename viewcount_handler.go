// viewcount_handler.go
package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetHomeProducts 获取首页商品（按查看量排序）
func GetHomeProducts(c *gin.Context) {
	strOffset := c.DefaultQuery("offset", "0")
	strLimit := c.DefaultQuery("limit", "12")

	offset, _ := strconv.Atoi(strOffset)
	limit, _ := strconv.Atoi(strLimit)
	if limit <= 0 || limit > 30 {
		limit = 12
	}

	// 直接从有序切片获取
	uids, total := GetTopViewCountUIDs(offset, limit)
	hasMore := offset+limit < total

	// 获取商品
	products := make([]Product, 0, len(uids))
	for _, uid := range uids {
		if product, ok := GetProductFromCache(uid); ok {
			products = append(products, *product)
		} else {
			var p Product
			if err := db.Where("uid = ?", uid).First(&p).Error; err == nil {
				products = append(products, p)
				SetProductToCache(&p)
			}
		}
	}

	type ProductWithViewCount struct {
		Product
		ViewCount int `json:"view_count"`
	}

	result := make([]ProductWithViewCount, 0, len(products))
	for _, p := range products {
		result = append(result, ProductWithViewCount{
			Product:   p,
			ViewCount: GetViewCount(p.Uid),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"products": result,
		"has_more": hasMore,
		"total":    total,
	})
}

// IncrementProductView 增加商品查看量
func IncrementProductView(c *gin.Context) {
	uid := c.Param("uid")
	if uid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "UID不能为空"})
		return
	}

	count := IncrementViewCount(uid)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   count,
	})
}
