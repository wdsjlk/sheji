// review_handler.go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AddReviewRequest 添加评论请求
type AddReviewRequest struct {
	Uid     string   `json:"uid" binding:"required"`
	Pinglun string   `json:"pinglun"` // 去掉 binding:"required"
	Images  []string `json:"images"`
}

// AddReviewHandler 添加评论
func AddReviewHandler(c *gin.Context) {
	var req AddReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}

	if len(req.Pinglun) > 5000 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "评论内容不能超过5000字"})
		return
	}
	if len(req.Pinglun) == 0 && len(req.Images) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请填写评论内容或上传图片"})
		return
	}

	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	if user.IsMuted {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "您已被禁言"})
		return
	}

	// 序列化图片
	imagesJSON, _ := json.Marshal(req.Images)

	review := &Review{
		Uid:         req.Uid,
		Pinglun:     req.Pinglun,
		PinglunTime: time.Now(),
		UserID:      user.ID,
		Nickname:    user.Nickname,
		Images:      string(imagesJSON),
		Status:      "pending", // 暂时默认通过
	}

	if err := db.Create(review).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "评论失败"})
		return
	}

	// 清除验证状态
	session := sessions.Default(c)
	session.Delete("captcha_verified")
	session.Save()

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "评论成功"})
}

func DeleteMyReview(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id := c.Param("id")
	result := db.Where("id = ? AND user_id = ?", id, user.ID).Delete(&Review{})
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "评论不存在或无权操作"})
		return
	}
	db.Where("review_id = ?", id).Delete(&ReviewLike{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}

// GetReviewsHandler 获取评论列表
func GetReviewsHandler(c *gin.Context) {
	fmt.Println("!!!!! GetReviewsHandler 被调用 !!!!!")
	uid := c.Param("uid")
	strPage := c.DefaultQuery("page", "1")

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	start := (page - 1) * 10

	// Count 和 Find 分开用独立的 query
	var total int64
	db.Model(&Review{}).Where("uid = ? AND (status = ? OR status = ?)", uid, "approved", "").Count(&total)

	var reviews []Review
	db.Where("uid = ? AND (status = ? OR status = ?)", uid, "approved", "").
		Order("pinglun_time DESC").
		Offset(start).
		Limit(10).
		Find(&reviews)

	fmt.Printf("查询到 %d 条评论, total=%d\n", len(reviews), total)

	totalPages := (int(total) + 9) / 10

	type ReviewResponse struct {
		ID          uint     `json:"id"`
		Uid         string   `json:"uid"`
		Pinglun     string   `json:"pinglun"`
		PinglunTime string   `json:"pinglun_time"`
		Nickname    string   `json:"nickname"`
		Images      []string `json:"images"`
		LikeCount   int      `json:"like_count"`
		IsLiked     bool     `json:"is_liked"`
	}

	result := make([]ReviewResponse, 0, len(reviews))
	user, _ := GetUserFromSession(c)
	var userID uint
	if user != nil {
		userID = user.ID
	}

	for _, r := range reviews {
		var images []string
		json.Unmarshal([]byte(r.Images), &images)
		if images == nil {
			images = []string{}
		}

		// 检查是否已点赞
		isLiked := false
		if userID > 0 {
			var count int64
			db.Model(&ReviewLike{}).Where("review_id = ? AND user_id = ?", r.ID, userID).Count(&count)
			isLiked = count > 0
		}

		result = append(result, ReviewResponse{
			ID:          r.ID,
			Uid:         r.Uid,
			Pinglun:     r.Pinglun,
			PinglunTime: r.PinglunTime.Format("2006-01-02 15:04:05"),
			Nickname:    r.Nickname,
			Images:      images,
			LikeCount:   r.LikeCount,
			IsLiked:     isLiked,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        result,
		"total":       total,
		"total_pages": totalPages,
		"page":        page,
	})
}

// ToggleLikeHandler 点赞/取消点赞
func ToggleLikeHandler(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	reviewIDStr := c.Param("id")
	reviewID, _ := strconv.Atoi(reviewIDStr)

	var existing ReviewLike
	err := db.Where("review_id = ? AND user_id = ?", reviewID, user.ID).First(&existing).Error

	if err == nil {
		// 取消点赞
		db.Delete(&existing)
		db.Model(&Review{}).Where("id = ?", reviewID).UpdateColumn("like_count", gorm.Expr("like_count - 1"))
		c.JSON(http.StatusOK, gin.H{"success": true, "liked": false, "message": "已取消点赞"})
	} else {
		// 点赞
		db.Create(&ReviewLike{ReviewID: uint(reviewID), UserID: user.ID})
		db.Model(&Review{}).Where("id = ?", reviewID).UpdateColumn("like_count", gorm.Expr("like_count + 1"))
		c.JSON(http.StatusOK, gin.H{"success": true, "liked": true, "message": "点赞成功"})
	}
}

// GetMyReviewsHandler 获取我的评论（个人中心）
func GetMyReviewsHandler(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	fmt.Printf("查询用户%d的评论\n", user.ID)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	strPage := c.DefaultQuery("page", "1")
	keyword := c.Query("keyword")

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	// Count 单独查
	var total int64
	countQuery := db.Model(&Review{}).Where("user_id = ?", user.ID)
	if keyword != "" {
		countQuery = countQuery.Where("pinglun LIKE ?", "%"+keyword+"%")
	}
	countQuery.Count(&total)

	// Find 单独查
	var reviews []Review
	findQuery := db.Where("user_id = ?", user.ID)
	if keyword != "" {
		findQuery = findQuery.Where("pinglun LIKE ?", "%"+keyword+"%")
	}
	findQuery.Order("pinglun_time DESC").Offset((page - 1) * 10).Limit(10).Find(&reviews)

	type MyReviewResponse struct {
		ID           uint     `json:"id"`
		Uid          string   `json:"uid"`
		Pinglun      string   `json:"pinglun"`
		PinglunTime  string   `json:"pinglun_time"`
		Images       []string `json:"images"`
		LikeCount    int      `json:"like_count"`
		Status       string   `json:"status"`
		RejectReason string   `json:"reject_reason"`
	}

	result := make([]MyReviewResponse, 0, len(reviews))
	for _, r := range reviews {
		var images []string
		json.Unmarshal([]byte(r.Images), &images)
		if images == nil {
			images = []string{}
		}

		result = append(result, MyReviewResponse{
			ID:           r.ID,
			Uid:          r.Uid,
			Pinglun:      r.Pinglun,
			PinglunTime:  r.PinglunTime.Format("2006-01-02 15:04"),
			Images:       images,
			LikeCount:    r.LikeCount,
			Status:       r.Status,
			RejectReason: r.RejectReason,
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
