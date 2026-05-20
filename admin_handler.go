// admin_handler.go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// ShowAdminPage 显示管理员页面
func ShowAdminPage(c *gin.Context) {
	c.HTML(http.StatusOK, "admin.html", gin.H{"title": "管理后台"})
}

// GetPendingProducts 获取待审核商品
func GetPendingProducts(c *gin.Context) {
	strPage := c.DefaultQuery("page", "1")
	strStatus := c.DefaultQuery("status", "pending")
	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	// 子查询：每个商品最新的审核记录ID
	subQuery := db.Model(&ProductAudit{}).
		Select("MAX(id)").
		Group("COALESCE(NULLIF(uid,''), CONCAT('new_', id))")

	var audits []ProductAudit
	var total int64
	query := db.Model(&ProductAudit{}).Where("status = ? AND id IN (?)", strStatus, subQuery)
	query.Count(&total)
	query.Order("created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&audits)

	type AdminProductItem struct {
		ID           uint     `json:"id"`
		Uid          string   `json:"uid"`
		Name         string   `json:"name"`
		Price        float64  `json:"price"`
		Image        string   `json:"image"`
		Pingtai      string   `json:"pingtai"`
		Stock        int      `json:"stock"`
		Description  string   `json:"description"`
		Categories   []string `json:"categories"`
		Status       string   `json:"status"`
		RejectReason string   `json:"reject_reason"`
		IsNew        bool     `json:"is_new"`
		CreatedAt    string   `json:"created_at"`
	}

	result := make([]AdminProductItem, 0, len(audits))
	for _, a := range audits {
		var cats []string
		json.Unmarshal([]byte(a.Categories), &cats)
		if cats == nil {
			cats = []string{}
		}
		// 去重
		uniqueCats := make([]string, 0, len(cats))
		seen := make(map[string]bool)
		for _, c := range cats {
			if !seen[c] {
				seen[c] = true
				uniqueCats = append(uniqueCats, c)
			}
		}
		result = append(result, AdminProductItem{
			ID: a.ID, Uid: a.Uid, Name: a.Name, Price: a.Price,
			Image: a.Image, Pingtai: a.Pingtai, Stock: a.Stock,
			Description: a.Description, Categories: uniqueCats, // 改成 uniqueCats
			Status: a.Status, RejectReason: a.RejectReason,
			IsNew: a.IsNew, CreatedAt: a.CreatedAt.Format("2006-01-02 15:04"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result, "total": total, "total_pages": (int(total) + 9) / 10, "page": page})
}

func GetAdminAuditProduct(c *gin.Context) {
	id := c.Param("id")
	var audit ProductAudit
	if err := db.First(&audit, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false})
		return
	}
	var cats []string
	json.Unmarshal([]byte(audit.Categories), &cats)
	if cats == nil {
		cats = []string{}
	}
	var images []string
	json.Unmarshal([]byte(audit.Images), &images)
	if images == nil {
		images = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"name": audit.Name, "price": audit.Price, "pingtai": audit.Pingtai,
		"image": audit.Image, "stock": audit.Stock, "url": audit.Url,
		"images":     images,
		"categories": cats, "description": audit.Description,
		"status": audit.Status, "reject_reason": audit.RejectReason,
	}})
}

// ApproveProduct 通过商品审核
func ApproveProduct(c *gin.Context) {
	auditID := c.Param("id")
	var audit ProductAudit
	if err := db.First(&audit, auditID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false})
		return
	}

	var imagesArr, categoriesArr []string
	json.Unmarshal([]byte(audit.Images), &imagesArr)
	json.Unmarshal([]byte(audit.Categories), &categoriesArr)

	if audit.IsNew {
		uid := fmt.Sprintf("%d", time.Now().UnixNano())
		finalImages := moveProductImages(uid, imagesArr)
		imagesJSON, _ := json.Marshal(finalImages)
		mainImage := ""
		if len(finalImages) > 0 {
			mainImage = finalImages[0]
		}
		shop := ""
		var seller User
		if db.First(&seller, audit.SellerID).Error == nil {
			shop = seller.Nickname
		}

		product := &Product{
			Uid: uid, Name: audit.Name, Shop: shop, Image: mainImage,
			Images: imagesJSON, Price: audit.Price, PriceTime: time.Now(),
			Pingtai: audit.Pingtai, Url: audit.Url, Stock: audit.Stock,
			Description: audit.Description, SellerID: audit.SellerID, Status: "approved",
		}
		db.Create(product)
		AddPriceHistory(db, uid, audit.Price)
		AddProductCategories(db, uid, categoriesArr)
		EnsureViewCountExists(uid)
		SetProductToCache(product)
		go rebuildViewOrder()
	} else {
		var imagesArr []string
		json.Unmarshal([]byte(audit.Images), &imagesArr)
		finalImages := moveProductImages(audit.Uid, imagesArr)
		imagesJSON, _ := json.Marshal(finalImages)
		mainImage := ""
		if len(finalImages) > 0 {
			mainImage = finalImages[0]
		}

		var existingProduct Product
		db.Where("uid = ?", audit.Uid).First(&existingProduct)
		if audit.Price != existingProduct.Price {
			AddPriceHistory(db, audit.Uid, audit.Price)
		}

		db.Model(&Product{}).Where("uid = ?", audit.Uid).Updates(map[string]interface{}{
			"name": audit.Name, "price": audit.Price, "pingtai": audit.Pingtai,
			"image": mainImage, "images": string(imagesJSON),
			"description": audit.Description, "stock": audit.Stock,
			"url": audit.Url, "status": "approved", "reject_reason": "",
		})
		db.Where("uid = ?", audit.Uid).Delete(&ProductCategory{})
		AddProductCategories(db, audit.Uid, categoriesArr)
		UpdateProductCache(audit.Uid)
	}

	db.Model(&audit).Update("status", "approved")
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已通过"})
}

// RejectProduct 拒绝商品
func RejectProduct(c *gin.Context) {
	auditID := c.Param("id")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请输入拒绝原因"})
		return
	}
	db.Model(&ProductAudit{}).Where("id = ?", auditID).Updates(map[string]interface{}{
		"status": "rejected", "reject_reason": req.Reason,
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已拒绝"})
}

// DeleteProduct 管理员删除商品
func DeleteProductAdmin(c *gin.Context) {
	uid := c.Param("uid")
	var req struct {
		Reason string `json:"reason"`
	}
	c.ShouldBindJSON(&req)

	db.Where("uid = ?", uid).Delete(&Product{})
	db.Where("uid = ?", uid).Delete(&PriceHistory{})
	db.Where("uid = ?", uid).Delete(&ProductCategory{})

	// 删除缓存
	GlobalCache.Delete(CachePrefixProduct + uid)
	GlobalCache.Delete(CachePrefixViewCount + uid)

	// 重建排行榜
	go rebuildViewOrder()

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}

// GetPendingReviews 获取待审核评论
func GetPendingReviews(c *gin.Context) {
	strPage := c.DefaultQuery("page", "1")
	strStatus := c.DefaultQuery("status", "pending") // pending / approved / rejected

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	var reviews []Review
	var total int64

	query := db.Model(&Review{}).Where("status = ?", strStatus)
	query.Count(&total)
	query.Order("pinglun_time DESC").Offset((page - 1) * 10).Limit(10).Find(&reviews)

	type AdminReviewItem struct {
		ID           uint     `json:"id"`
		Uid          string   `json:"uid"`
		Pinglun      string   `json:"pinglun"`
		PinglunTime  string   `json:"pinglun_time"`
		Nickname     string   `json:"nickname"`
		Images       []string `json:"images"`
		Status       string   `json:"status"`
		RejectReason string   `json:"reject_reason"`
		LikeCount    int      `json:"like_count"`
	}

	result := make([]AdminReviewItem, 0, len(reviews))
	for _, r := range reviews {
		var images []string
		if r.Images != "" {
			json.Unmarshal([]byte(r.Images), &images)
		}
		if images == nil {
			images = []string{}
		}

		result = append(result, AdminReviewItem{
			ID:           r.ID,
			Uid:          r.Uid,
			Pinglun:      r.Pinglun,
			PinglunTime:  r.PinglunTime.Format("2006-01-02 15:04"),
			Nickname:     r.Nickname,
			Images:       images,
			Status:       r.Status,
			RejectReason: r.RejectReason,
			LikeCount:    r.LikeCount,
		})
	}

	totalPages := (int(total) + 9) / 10

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        result,
		"total":       total,
		"total_pages": totalPages,
		"page":        page,
	})
}

// ApproveReview 通过评论
func ApproveReview(c *gin.Context) {
	id := c.Param("id")
	if err := db.Model(&Review{}).Where("id = ?", id).Update("status", "approved").Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "操作失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已通过"})
}

// RejectReview 拒绝评论
func RejectReview(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}

	updates := map[string]interface{}{
		"status":        "rejected",
		"reject_reason": req.Reason,
	}
	if err := db.Model(&Review{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "操作失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已拒绝"})
}

// DeleteReview 删除评论
func DeleteReview(c *gin.Context) {
	id := c.Param("id")
	if err := db.Delete(&Review{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "删除失败"})
		return
	}
	// 同时删除关联点赞
	db.Where("review_id = ?", id).Delete(&ReviewLike{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}
