// session.go
package main

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

// InitSession 初始化session中间件
func InitSession(r *gin.Engine) {
	// 创建基于cookie的session存储
	store := cookie.NewStore([]byte("your-secret-key-change-in-production"))

	// 配置session
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 7, // 7天过期
		HttpOnly: true,
		Secure:   false, // 开发环境设为false，生产环境设为true
		SameSite: http.SameSiteLaxMode,
	})

	// 使用session中间件
	r.Use(sessions.Sessions("shopping_session", store))
}

// SetUserSession 设置用户session
func SetUserSession(c *gin.Context, user *User) {
	session := sessions.Default(c)
	session.Set("user_id", user.ID)
	session.Set("user_nickname", user.Nickname)
	session.Set("user_account", user.Account)
	session.Set("user_email", user.Email)
	session.Save()
}

// ClearUserSession 清除用户session
func ClearUserSession(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	session.Save()
}

// GetUserIDFromSession 从session获取用户ID
func GetUserIDFromSession(c *gin.Context) (uint, bool) {
	session := sessions.Default(c)
	userID := session.Get("user_id")
	if userID == nil {
		return 0, false
	}
	return userID.(uint), true
}

// GetUserFromSession 从session获取用户信息
func GetUserFromSession(c *gin.Context) (*User, bool) {
	userID, ok := GetUserIDFromSession(c)
	if !ok {
		return nil, false
	}

	user, err := GetUserByID(db, userID)
	if err != nil {
		return nil, false
	}

	return user, true
}

// AuthMiddleware 登录验证中间件
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		userID, ok := GetUserIDFromSession(c)
		if !ok {
			// API请求返回JSON
			if strings.HasPrefix(path, "/api") || strings.HasPrefix(path, "/v1") {
				c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
				c.Abort()
				return
			}
			// 页面请求跳转登录
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		user, err := GetUserByID(db, userID)
		if err != nil || user == nil {
			ClearUserSession(c)
			if strings.HasPrefix(path, "/api") || strings.HasPrefix(path, "/v1") {
				c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "用户不存在"})
				c.Abort()
				return
			}
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		if user.IsFrozen {
			ClearUserSession(c)
			c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "账号已被冻结"})
			c.Abort()
			return
		}

		c.Set("user", user)
		c.Next()
	}
}

// AdminMiddleware 管理员验证中间件
func AdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := GetUserFromSession(c)
		if !ok || user.Role != "admin" {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "无权限"})
			c.Abort()
			return
		}
		c.Next()
	}
}
