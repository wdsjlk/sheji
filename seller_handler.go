// seller_handler.go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// PublishProductRequest 发布商品请求
type PublishProductRequest struct {
	Name        string   `json:"name"`
	Price       float64  `json:"price"`
	Pingtai     string   `json:"pingtai"` // 自营 或 其它
	Categories  []string `json:"categories"`
	Images      []string `json:"images"` // 图片URL数组
	Description string   `json:"description"`
	Stock       int      `json:"stock"`
	Url         string   `json:"url"`      // 第三方链接
	IsDraft     bool     `json:"is_draft"` // 是否草稿
}

var publishLocks sync.Map

// PublishProduct 发布商品
func PublishProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	var req PublishProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误: " + err.Error()})
		return
	}
	if req.Name == "" || req.Price <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "名称和价格不能为空"})
		return
	}
	if req.Pingtai == "自营" && req.Stock <= 0 {
		req.Stock = 1
	}
	if req.Pingtai != "自营" && req.Url != "" {
		if !strings.HasPrefix(req.Url, "http://") && !strings.HasPrefix(req.Url, "https://") {
			req.Url = "https://" + req.Url
		}
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Head(req.Url)
		if err != nil || resp.StatusCode >= 400 {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "商品链接无法访问"})
			if resp != nil && resp.Body != nil {
				resp.Body.Close()
			}
			return
		}
		if resp.Body != nil {
			resp.Body.Close()
		}
	}

	finalImages := moveProductImages("audit_"+fmt.Sprintf("%d", time.Now().UnixNano()), req.Images)
	imagesJSON, _ := json.Marshal(finalImages)
	categoriesJSON, _ := json.Marshal(req.Categories)
	mainImage := ""
	if len(finalImages) > 0 {
		mainImage = finalImages[0]
	}
	status := "pending"
	if req.IsDraft {
		status = "draft"
	}

	audit := &ProductAudit{
		Uid:         "",
		Name:        req.Name,
		Price:       req.Price,
		Pingtai:     req.Pingtai,
		Images:      string(imagesJSON),
		Image:       mainImage,
		Description: req.Description,
		Stock:       req.Stock,
		Url:         req.Url,
		Categories:  string(categoriesJSON),
		SellerID:    user.ID,
		Status:      status,
		IsNew:       true,
	}
	db.Create(audit)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已提交审核"})
}

// UpdateSellProduct 编辑商品
func UpdateSellProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}
	uid := c.Param("uid")

	var req PublishProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if req.Name == "" || req.Price <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "名称和价格不能为空"})
		return
	}

	// 检查商品是否存在且属于该用户
	var product Product
	if err := db.Where("uid = ? AND seller_id = ?", uid, user.ID).First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "商品不存在"})
		return
	}

	finalImages := moveProductImages("audit_"+uid, req.Images)
	imagesJSON, _ := json.Marshal(finalImages)
	categoriesJSON, _ := json.Marshal(req.Categories)
	mainImage := ""
	if len(finalImages) > 0 {
		mainImage = finalImages[0]
	}
	status := "pending"
	if req.IsDraft {
		status = "draft"
	}

	audit := &ProductAudit{
		Uid:         uid,
		Name:        req.Name,
		Price:       req.Price,
		Pingtai:     req.Pingtai,
		Images:      string(imagesJSON),
		Image:       mainImage,
		Description: req.Description,
		Stock:       req.Stock,
		Url:         req.Url,
		Categories:  string(categoriesJSON),
		SellerID:    user.ID,
		Status:      status,
		IsNew:       false,
	}
	db.Create(audit)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已提交修改审核"})
}

func GetAuditProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id := c.Param("id")
	var audit ProductAudit
	if err := db.Where("id = ? AND seller_id = ?", id, user.ID).First(&audit).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false})
		return
	}

	var images, cats []string
	json.Unmarshal([]byte(audit.Images), &images)
	json.Unmarshal([]byte(audit.Categories), &cats)
	if images == nil {
		images = []string{}
	}
	if cats == nil {
		cats = []string{}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"id":          audit.ID,
			"name":        audit.Name,
			"price":       audit.Price,
			"pingtai":     audit.Pingtai,
			"images":      images,
			"categories":  cats,
			"description": audit.Description,
			"stock":       audit.Stock,
			"url":         audit.Url,
			"is_new":      audit.IsNew,
		},
	})
}

func UpdateAuditProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id := c.Param("id")
	var audit ProductAudit
	if err := db.Where("id = ? AND seller_id = ?", id, user.ID).First(&audit).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false})
		return
	}

	// 删除该商品的其他审核记录（和当前审核记录同uid或同为空的旧记录）
	if audit.Uid != "" {
		db.Where("uid = ? AND id != ? AND seller_id = ?", audit.Uid, audit.ID, user.ID).Delete(&ProductAudit{})
	} else {
		db.Where("uid = '' AND id != ? AND seller_id = ?", audit.ID, user.ID).Delete(&ProductAudit{})
	}

	var req PublishProductRequest
	c.ShouldBindJSON(&req)

	finalImages := moveProductImages("audit_"+audit.Uid, req.Images)
	imagesJSON, _ := json.Marshal(finalImages)
	categoriesJSON, _ := json.Marshal(req.Categories)
	mainImage := ""
	if len(finalImages) > 0 {
		mainImage = finalImages[0]
	}

	db.Model(&audit).Updates(map[string]interface{}{
		"name": req.Name, "price": req.Price, "pingtai": req.Pingtai,
		"images": string(imagesJSON), "image": mainImage,
		"description": req.Description, "stock": req.Stock,
		"url": req.Url, "categories": string(categoriesJSON),
		"status": "pending", "reject_reason": "",
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已更新"})
}

func DeleteAuditProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id := c.Param("id")
	db.Where("id = ? AND seller_id = ?", id, user.ID).Delete(&ProductAudit{})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func GetMyAuditProducts(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	var audits []ProductAudit
	db.Where("seller_id = ? AND status IN ?", user.ID, []string{"pending", "rejected", "draft"}).Order("created_at DESC").Find(&audits)

	type AuditItem struct {
		ID           uint     `json:"id"`
		Name         string   `json:"name"`
		Price        float64  `json:"price"`
		Image        string   `json:"image"`
		Categories   []string `json:"categories"`
		Status       string   `json:"status"`
		RejectReason string   `json:"reject_reason"`
		CreatedAt    string   `json:"created_at"`
	}
	result := make([]AuditItem, 0)
	for _, a := range audits {
		var cats []string
		json.Unmarshal([]byte(a.Categories), &cats)
		if cats == nil {
			cats = []string{}
		}
		result = append(result, AuditItem{
			ID: a.ID, Name: a.Name, Price: a.Price, Image: a.Image,
			Categories: cats, Status: a.Status, RejectReason: a.RejectReason,
			CreatedAt: a.UpdatedAt.Format("2006-01-02 15:04"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// GetSellProduct 获取单个商品详情（用于编辑回显）
func GetSellProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	uid := c.Param("uid")
	var product Product
	if err := db.Where("uid = ? AND seller_id = ?", uid, user.ID).First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "商品不存在"})
		return
	}

	var images []string
	json.Unmarshal(product.Images, &images)
	if images == nil {
		images = []string{}
	}

	var cats []string
	categories, _ := GetCategoriesByUID(db, uid)
	for _, c := range categories {
		cats = append(cats, c.Fenlei)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"name":        product.Name,
			"price":       product.Price,
			"pingtai":     product.Pingtai,
			"images":      images,
			"description": product.Description,
			"stock":       product.Stock,
			"url":         product.Url,
			"categories":  cats,
			"status":      product.Status,
		},
	})
}

// moveProductImages 移动图片到商品目录
func moveProductImages(uid string, images []string) []string {
	productDir := fmt.Sprintf("./static/uploads/products/%s", uid)
	os.MkdirAll(productDir, 0755)

	result := make([]string, 0, len(images))
	for i, img := range images {
		// 如果已经在目标文件夹中，直接使用
		if strings.Contains(img, "/products/"+uid+"/") {
			result = append(result, img)
			continue
		}

		oldPath := "." + img
		ext := filepath.Ext(img)
		newName := fmt.Sprintf("%s_%d%s", uid, i+1, ext)
		newPath := filepath.Join(productDir, newName)
		newURL := fmt.Sprintf("/static/uploads/products/%s/%s", uid, newName)

		if copyFile(oldPath, newPath) == nil {
			result = append(result, newURL)
		} else {
			result = append(result, img)
		}
	}
	return result
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

// GetSellProducts 获取用户发布的商品列表
func GetSellProducts(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	strPage := c.DefaultQuery("page", "1")
	strStatus := c.DefaultQuery("status", "")

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	var products []Product
	query := db.Where("seller_id = ?", user.ID)
	if strStatus != "" {
		query = query.Where("status = ?", strStatus)
	}

	var total int64
	query.Model(&Product{}).Count(&total)
	query.Order("created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&products)

	type SellProductItem struct {
		Uid          string  `json:"uid"`
		Name         string  `json:"name"`
		Price        float64 `json:"price"`
		Image        string  `json:"image"`
		Status       string  `json:"status"`
		RejectReason string  `json:"reject_reason"`
		ViewCount    int     `json:"view_count"`
		Stock        int     `json:"stock"`
		Pingtai      string  `json:"pingtai"`
		CreatedAt    string  `json:"created_at"`
	}

	result := make([]SellProductItem, 0, len(products))
	for _, p := range products {
		result = append(result, SellProductItem{
			Uid:          p.Uid,
			Name:         p.Name,
			Price:        p.Price,
			Image:        p.Image,
			Status:       p.Status,
			RejectReason: p.RejectReason,
			ViewCount:    GetViewCount(p.Uid),
			Stock:        p.Stock,
			Pingtai:      p.Pingtai,
			CreatedAt:    p.CreatedAt.Format("2006-01-02 15:04"),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        result,
		"total":       total,
		"total_pages": (int(total) + 9) / 10,
		"page":        page,
	})
}

// DeleteSellProduct 删除自己的商品
func DeleteSellProduct(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	uid := c.Param("uid")

	result := db.Where("uid = ? AND seller_id = ?", uid, user.ID).Delete(&Product{})
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "商品不存在或无权操作"})
		return
	}

	// 删除关联的审核记录
	db.Where("uid = ? AND seller_id = ?", uid, user.ID).Delete(&ProductAudit{})

	// 删除缓存
	GlobalCache.Delete(CachePrefixProduct + uid)
	GlobalCache.Delete(CachePrefixViewCount + uid)
	go rebuildViewOrder()

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}
