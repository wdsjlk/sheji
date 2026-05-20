// cart_handler.go
package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// AddToCart 加入购物车
func AddToCart(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	var req struct {
		ProductUID string `json:"product_uid"`
		Quantity   int    `json:"quantity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ProductUID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if req.Quantity < 1 {
		req.Quantity = 1
	}

	var cart CartItem
	db.Where("user_id = ? AND product_uid = ?", user.ID, req.ProductUID).First(&cart)
	if cart.ID > 0 {
		// 已存在
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "已在购物车中"})
		return
	}

	db.Create(&CartItem{UserID: user.ID, ProductUID: req.ProductUID, Quantity: req.Quantity})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已加入购物车"})
}

// UpdateCartQty 更新购物车数量
func UpdateCartQty(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id := c.Param("id")
	var req struct {
		Quantity int `json:"quantity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Quantity < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	db.Model(&CartItem{}).Where("id = ? AND user_id = ?", id, user.ID).Update("quantity", req.Quantity)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已更新"})
}

// GetCart 获取购物车
func GetCart(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	strPage := c.DefaultQuery("page", "1")
	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	var items []CartItem
	var total int64
	db.Where("user_id = ?", user.ID).Model(&CartItem{}).Count(&total)
	db.Where("user_id = ?", user.ID).Order("created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&items)

	type CartItemResponse struct {
		CartItem
		ProductName string  `json:"product_name"`
		Price       float64 `json:"price"`
		Image       string  `json:"image"`
		Stock       int     `json:"stock"`
		Pingtai     string  `json:"pingtai"`
	}

	result := make([]CartItemResponse, 0)
	for _, item := range items {
		var product Product
		if db.Where("uid = ?", item.ProductUID).First(&product).Error == nil {
			result = append(result, CartItemResponse{
				CartItem:    item,
				ProductName: product.Name,
				Price:       product.Price,
				Image:       product.Image,
				Stock:       product.Stock,
				Pingtai:     product.Pingtai,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        result,
		"total":       total,
		"total_pages": (int(total) + 9) / 10,
	})
}

// RemoveFromCart 从购物车移除
func RemoveFromCart(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	id := c.Param("id")
	db.Where("id = ? AND user_id = ?", id, user.ID).Delete(&CartItem{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已移除"})
}
