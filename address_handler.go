// address_handler.go
package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetAddresses 获取收货地址
func GetAddresses(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	var addresses []UserAddress
	db.Where("user_id = ?", user.ID).Order("is_default DESC, created_at DESC").Find(&addresses)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": addresses})
}

// AddAddress 添加收货地址
func AddAddress(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	var req struct {
		Receiver  string `json:"receiver"`
		Phone     string `json:"phone"`
		Address   string `json:"address"`
		IsDefault bool   `json:"is_default"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Receiver == "" || req.Phone == "" || req.Address == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数不完整"})
		return
	}

	if req.IsDefault {
		db.Model(&UserAddress{}).Where("user_id = ?", user.ID).Update("is_default", false)
	}

	addr := UserAddress{
		UserID:    user.ID,
		Receiver:  req.Receiver,
		Phone:     req.Phone,
		Address:   req.Address,
		IsDefault: req.IsDefault,
	}
	db.Create(&addr)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": addr})
}

// UpdateAddress 更新地址
func UpdateAddress(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id, _ := strconv.Atoi(c.Param("id"))

	var req struct {
		Receiver string `json:"receiver"`
		Phone    string `json:"phone"`
		Address  string `json:"address"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}

	db.Model(&UserAddress{}).Where("id = ? AND user_id = ?", id, user.ID).Updates(map[string]interface{}{
		"receiver": req.Receiver,
		"phone":    req.Phone,
		"address":  req.Address,
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "更新成功"})
}

// SetDefaultAddress 设为默认地址
func SetDefaultAddress(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id, _ := strconv.Atoi(c.Param("id"))

	// 取消所有默认
	db.Model(&UserAddress{}).Where("user_id = ?", user.ID).Update("is_default", false)
	// 设置新默认
	db.Model(&UserAddress{}).Where("id = ? AND user_id = ?", id, user.ID).Update("is_default", true)

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已设为默认"})
}

// DeleteAddress 删除收货地址
func DeleteAddress(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	id, _ := strconv.Atoi(c.Param("id"))
	db.Where("id = ? AND user_id = ?", id, user.ID).Delete(&UserAddress{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已删除"})
}

// GetUsers 获取用户列表（分页+筛选+排序）
func GetUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	query := db.Model(&User{})

	// 筛选
	if nickname := c.Query("nickname"); nickname != "" {
		query = query.Where("nickname LIKE ?", "%"+nickname+"%")
	}
	if account := c.Query("account"); account != "" {
		query = query.Where("account LIKE ?", "%"+account+"%")
	}
	if email := c.Query("email"); email != "" {
		query = query.Where("email LIKE ?", "%"+email+"%")
	}
	if idStr := c.Query("id"); idStr != "" {
		query = query.Where("id = ?", idStr)
	}
	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("created_at >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("created_at <= ?", endDate+" 23:59:59")
	}

	// 排序
	sortBy := c.DefaultQuery("sort_by", "id")
	sortDir := c.DefaultQuery("sort_dir", "asc")
	allowedSorts := map[string]bool{"id": true, "nickname": true, "account": true, "email": true, "created_at": true}
	if !allowedSorts[sortBy] {
		sortBy = "id"
	}
	if sortDir != "asc" && sortDir != "desc" {
		sortDir = "asc"
	}

	var total int64
	query.Count(&total)
	var users []User
	query.Order(sortBy + " " + sortDir).Offset((page - 1) * 10).Limit(10).Find(&users)

	type UserItem struct {
		ID        uint   `json:"id"`
		Nickname  string `json:"nickname"`
		Account   string `json:"account"`
		Email     string `json:"email"`
		CreatedAt string `json:"created_at"`
		IsMuted   bool   `json:"is_muted"`
		IsBanBuy  bool   `json:"is_ban_buy"`
		IsBanSell bool   `json:"is_ban_sell"`
		IsFrozen  bool   `json:"is_frozen"`
		Role      string `json:"role"`
	}
	result := make([]UserItem, 0)
	for _, u := range users {
		result = append(result, UserItem{
			ID: u.ID, Nickname: u.Nickname, Account: u.Account, Email: u.Email,
			CreatedAt: u.CreatedAt.Format("2006-01-02 15:04"),
			IsMuted:   u.IsMuted, IsBanBuy: u.IsBanBuy, IsBanSell: u.IsBanSell, IsFrozen: u.IsFrozen,
			Role: u.Role,
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result, "total": total, "total_pages": (int(total) + 9) / 10})
}

// ToggleUserStatus 切换用户状态
func ToggleUserStatus(c *gin.Context) {
	userID := c.Param("id")
	field := c.Query("field") // is_muted / is_ban_buy / is_ban_sell / is_frozen

	allowedFields := map[string]bool{"is_muted": true, "is_ban_buy": true, "is_ban_sell": true, "is_frozen": true}
	if !allowedFields[field] {
		c.JSON(http.StatusBadRequest, gin.H{"success": false})
		return
	}

	var user User
	db.First(&user, userID)
	db.Model(&user).Update(field, !getBoolField(&user, field))

	// 在 ToggleUserStatus 中加
	if field == "role" {
		var newRole string
		if user.Role == "admin" {
			newRole = "user"
		} else {
			newRole = "admin"
		}
		db.Model(&user).Update("role", newRole)
		c.JSON(http.StatusOK, gin.H{"success": true, "status": newRole == "admin"})
		return
	}

	var status bool
	db.First(&user, userID)
	status = getBoolField(&user, field)

	c.JSON(http.StatusOK, gin.H{"success": true, "status": status})
}

func getBoolField(u *User, field string) bool {
	switch field {
	case "is_muted":
		return u.IsMuted
	case "is_ban_buy":
		return u.IsBanBuy
	case "is_ban_sell":
		return u.IsBanSell
	case "is_frozen":
		return u.IsFrozen
	}
	return false
}
