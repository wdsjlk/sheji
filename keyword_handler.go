// keyword_handler.go
package main

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// LoadHomeCategories 从数据库加载首页分类
func LoadHomeCategories() {
	var cats []KeywordStat
	db.Where("is_active = ?", true).Order("sort_order ASC").Find(&cats)
	HomeCategoriesMu.Lock()
	HomeCategories = cats
	HomeCategoriesMu.Unlock()
}

// GetAdminKeywords 获取关键词管理列表
func GetAdminKeywords(c *gin.Context) {
	strPage := c.DefaultQuery("page", "1")
	sortBy := c.DefaultQuery("sort_by", "total_count")
	sortDir := c.DefaultQuery("sort_dir", "desc")

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	today := time.Now().Format("2006-01-02")
	thisMonth := time.Now().Format("2006-01")

	// 先查所有数据（为了排序）
	var allKeywords []KeywordStat
	db.Find(&allKeywords)

	// 构建带统计的列表
	type KeywordItem struct {
		Keyword    string `json:"keyword"`
		ID         uint   `json:"id"`
		TotalCount int    `json:"total_count"`
		TodayCount int    `json:"today_count"`
		MonthCount int    `json:"month_count"`
		ColorStyle string `json:"color_style"`
		IsActive   bool   `json:"is_active"`
	}

	items := make([]KeywordItem, 0)
	for _, k := range allKeywords {
		var todayCount, monthCount int
		db.Model(&KeywordDaily{}).Where("keyword = ? AND date = ?", k.Keyword, today).Select("COALESCE(SUM(count),0)").Scan(&todayCount)
		db.Model(&KeywordDaily{}).Where("keyword = ? AND date LIKE ?", k.Keyword, thisMonth+"%").Select("COALESCE(SUM(count),0)").Scan(&monthCount)

		items = append(items, KeywordItem{
			ID:         k.ID,
			Keyword:    k.Keyword,
			TotalCount: k.TotalCount,
			TodayCount: todayCount,
			MonthCount: monthCount,
			ColorStyle: k.ColorStyle,
			IsActive:   k.IsActive,
		})
	}

	// 排序
	sort.SliceStable(items, func(i, j int) bool {
		var vi, vj int
		switch sortBy {
		case "today_count":
			vi, vj = items[i].TodayCount, items[j].TodayCount
		case "month_count":
			vi, vj = items[i].MonthCount, items[j].MonthCount
		default:
			vi, vj = items[i].TotalCount, items[j].TotalCount
		}
		if sortDir == "asc" {
			return vi < vj
		}
		return vi > vj
	})

	total := len(items)
	totalPages := (total + 9) / 10
	start := (page - 1) * 10
	end := start + 10
	if end > total {
		end = total
	}
	if start > total {
		start = total
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        items[start:end],
		"total":       total,
		"total_pages": totalPages,
		"page":        page,
	})
}

// DeleteKeyword 删除关键词
func DeleteKeyword(c *gin.Context) {
	id := c.Param("id")
	var ks KeywordStat
	if err := db.First(&ks, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "不存在"})
		return
	}
	kw := ks.Keyword
	db.Delete(&ks)
	db.Where("keyword = ?", kw).Delete(&KeywordDaily{})
	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}

// GetActiveKeywords 获取已启用的首页关键词
func GetActiveKeywords(c *gin.Context) {
	HomeCategoriesMu.RLock()
	defer HomeCategoriesMu.RUnlock()
	c.JSON(http.StatusOK, gin.H{"success": true, "data": HomeCategories})
}

// AddKeyword 添加关键词
func AddKeyword(c *gin.Context) {
	var req struct {
		Keyword    string `json:"keyword"`
		ColorStyle string `json:"color_style"`
		IsActive   *bool  `json:"is_active"` // 指针类型，可选
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Keyword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if req.ColorStyle == "" {
		req.ColorStyle = "default"
	}

	var ks KeywordStat
	db.Where("keyword = ?", req.Keyword).First(&ks)

	updates := map[string]interface{}{
		"color_style": req.ColorStyle,
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
		if *req.IsActive {
			updates["set_at"] = time.Now()
		}
	}

	if ks.ID > 0 {
		db.Model(&ks).Updates(updates)
	} else {
		ks = KeywordStat{
			Keyword:    req.Keyword,
			ColorStyle: req.ColorStyle,
			SortOrder:  999,
			IsActive:   false,
			SetAt:      time.Now(),
		}
		if req.IsActive != nil {
			ks.IsActive = *req.IsActive
		}
		db.Create(&ks)
	}

	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "操作成功"})
}

// RemoveKeyword 取消关键词
func RemoveKeyword(c *gin.Context) {
	id := c.Param("id")
	db.Model(&KeywordStat{}).Where("id = ?", id).Update("is_active", false)
	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已取消"})
}

// EnableKeyword 启用关键词
func EnableKeyword(c *gin.Context) {
	id := c.Param("id")
	var ks KeywordStat
	if err := db.First(&ks, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "不存在"})
		return
	}
	db.Model(&ks).Updates(map[string]interface{}{
		"is_active": true,
		"set_at":    time.Now(),
	})
	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已启用"})
}

// UpdateKeywordStyle 更新关键词颜色
func UpdateKeywordStyle(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		ColorStyle string `json:"color_style"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	db.Model(&KeywordStat{}).Where("id = ?", id).Update("color_style", req.ColorStyle)
	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "更新成功"})
}

// ResetKeywordCount 重置关键词次数
func ResetKeywordCount(c *gin.Context) {
	id := c.Param("id")
	resetType := c.Query("type") // total / today / month

	var ks KeywordStat
	db.First(&ks, id)

	switch resetType {
	case "total":
		db.Model(&ks).Update("total_count", 0)
		db.Where("keyword = ?", ks.Keyword).Delete(&KeywordDaily{})
	case "today":
		today := time.Now().Format("2006-01-02")
		var daily KeywordDaily
		if err := db.Where("keyword = ? AND date = ?", ks.Keyword, today).First(&daily).Error; err == nil {
			db.Model(&ks).Update("total_count", ks.TotalCount-daily.Count)
			db.Delete(&daily)
		}
	case "month":
		thisMonth := time.Now().Format("2006-01")
		var monthTotal int
		db.Model(&KeywordDaily{}).Where("keyword = ? AND date LIKE ?", ks.Keyword, thisMonth+"%").Select("COALESCE(SUM(count),0)").Scan(&monthTotal)
		db.Model(&ks).Update("total_count", ks.TotalCount-monthTotal)
		db.Where("keyword = ? AND date LIKE ?", ks.Keyword, thisMonth+"%").Delete(&KeywordDaily{})
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已重置"})
}

// SaveKeywordOrder 保存关键词排序
func SaveKeywordOrder(c *gin.Context) {
	var req []struct {
		ID        uint `json:"id"`
		SortOrder int  `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	for _, item := range req {
		db.Model(&KeywordStat{}).Where("id = ?", item.ID).Update("sort_order", item.SortOrder)
	}
	LoadHomeCategories()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "保存成功"})
}
