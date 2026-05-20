// userhandler.go
package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// RegisterRequest 注册请求结构
type RegisterRequest struct {
	Nickname        string `json:"nickname" binding:"required"`
	Account         string `json:"account" binding:"required"`
	Email           string `json:"email" binding:"required,email"`
	Password        string `json:"password" binding:"required,min=6"`
	ConfirmPassword string `json:"confirmPassword" binding:"required"`
}

// LoginRequest 登录请求结构
type LoginRequest struct {
	Account  string `json:"account"`
	Email    string `json:"email"`
	Password string `json:"password" binding:"required"`
}

// 验证函数：只允许大小写英文字母和数字
func isValidAlphanumeric(s string) bool {
	// 正则表达式：只允许大小写英文字母和数字
	pattern := regexp.MustCompile(`^[a-zA-Z0-9]+$`)
	return pattern.MatchString(s)
}

// 验证邮箱格式
func isValidEmail(email string) bool {
	// 邮箱正则表达式
	pattern := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	return pattern.MatchString(email)
}

// ShowLoginPage 显示登录页面
func ShowLoginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{
		"title": "用户登录",
	})
}

// ShowRegisterPage 显示注册页面
func ShowRegisterPage(c *gin.Context) {
	c.HTML(http.StatusOK, "register.html", gin.H{
		"title": "用户注册",
	})
}

// ShowIndexPage 显示首页
func ShowIndexPage(c *gin.Context) {
	// 从session获取用户信息
	user, _ := GetUserFromSession(c)

	c.HTML(http.StatusOK, "index.html", gin.H{
		"title": "购物系统",
		"user":  user,
	})
}

// HandleRegister 处理注册请求
func HandleRegister(c *gin.Context) {
	var req RegisterRequest

	fmt.Println("注册开始")
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "参数错误: " + err.Error(),
		})
		return
	}

	// 验证昵称
	if len(req.Nickname) < 2 || len(req.Nickname) > 20 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "昵称长度应在2-20个字符之间",
		})
		return
	}

	// 验证账号格式：只允许大小写英文字母和数字
	if !isValidAlphanumeric(req.Account) {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "账号只能包含大小写英文字母和数字",
		})
		return
	}

	// 验证账号长度
	if len(req.Account) < 4 || len(req.Account) > 20 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "账号长度应在4-20个字符之间",
		})
		return
	}

	// 验证邮箱格式
	if !isValidEmail(req.Email) {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "邮箱格式不正确",
		})
		return
	}

	// 提取邮箱用户名部分并验证
	emailParts := strings.Split(req.Email, "@")
	if len(emailParts) == 2 {
		if !isValidAlphanumeric(emailParts[0]) {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "邮箱用户名部分只能包含大小写英文字母和数字",
			})
			return
		}
	}

	// 验证密码格式：只允许大小写英文字母和数字
	if !isValidAlphanumeric(req.Password) {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "密码只能包含大小写英文字母和数字",
		})
		return
	}

	// 验证密码长度
	if len(req.Password) < 6 || len(req.Password) > 30 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "密码长度应在6-30个字符之间",
		})
		return
	}

	// 验证两次密码是否一致
	if req.Password != req.ConfirmPassword {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "两次密码不一致",
		})
		return
	}

	// 注册用户
	err := Register(db, req.Nickname, req.Account, req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "注册成功",
	})
}

// HandleLogin 处理登录请求
func HandleLogin(c *gin.Context) {
	var req LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "参数错误: " + err.Error(),
		})
		return
	}

	var user *User
	var err error

	if req.Account != "" {
		user, err = LoginByAccount(db, req.Account, req.Password)
	} else if req.Email != "" {
		user, err = LoginByEmail(db, req.Email, req.Password)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "请输入账号或邮箱",
		})
		return
	}

	if err != nil {
		fmt.Printf("登录错误: %v\n", err)
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	if user.IsFrozen {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "账号已被冻结，请联系管理员"})
		return
	}

	// 设置session
	SetUserSession(c, user)

	// 根据角色返回跳转地址
	redirectUrl := "/"
	if user.Role == "admin" {
		redirectUrl = "/admin"
	}

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"message":  "登录成功",
		"redirect": redirectUrl,
		"data": gin.H{
			"nickname": user.Nickname,
			"account":  user.Account,
			"email":    user.Email,
		},
	})
}

// HandleLogout 处理登出请求
func HandleLogout(c *gin.Context) {
	ClearUserSession(c)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已退出登录",
	})
}

// GetCurrentUser 获取当前登录用户信息
func GetCurrentUser(c *gin.Context) {
	user, ok := GetUserFromSession(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "未登录",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"id":       user.ID,
			"nickname": user.Nickname,
			"account":  user.Account,
			"email":    user.Email,
		},
	})
}

// HandleRegisterPage 处理注册页面表单提交
func HandleRegisterPage(c *gin.Context) {
	var req RegisterRequest

	// 接收表单数据
	req.Nickname = c.PostForm("nickname")
	req.Account = c.PostForm("account")
	req.Email = c.PostForm("email")
	req.Password = c.PostForm("password")
	req.ConfirmPassword = c.PostForm("confirmPassword")

	// 验证
	if req.Nickname == "" || req.Account == "" || req.Email == "" ||
		req.Password == "" || req.ConfirmPassword == "" {
		c.HTML(http.StatusBadRequest, "register.html", gin.H{
			"title": "用户注册",
			"error": "请填写所有字段",
		})
		return
	}

	// 验证账号格式
	if !isValidAlphanumeric(req.Account) {
		c.HTML(http.StatusBadRequest, "register.html", gin.H{
			"title": "用户注册",
			"error": "账号只能包含大小写英文字母和数字",
		})
		return
	}

	// 验证密码格式
	if !isValidAlphanumeric(req.Password) {
		c.HTML(http.StatusBadRequest, "register.html", gin.H{
			"title": "用户注册",
			"error": "密码只能包含大小写英文字母和数字",
		})
		return
	}

	if req.Password != req.ConfirmPassword {
		c.HTML(http.StatusBadRequest, "register.html", gin.H{
			"title": "用户注册",
			"error": "两次密码不一致",
		})
		return
	}

	// 注册
	err := Register(db, req.Nickname, req.Account, req.Email, req.Password)
	if err != nil {
		c.HTML(http.StatusBadRequest, "register.html", gin.H{
			"title": "用户注册",
			"error": err.Error(),
		})
		return
	}

	// 注册成功后重定向到登录页
	c.Redirect(http.StatusFound, "/login?registered=true")
}

// HandleLoginPage 处理登录页面表单提交
func HandleLoginPage(c *gin.Context) {
	account := c.PostForm("account")
	password := c.PostForm("password")

	if account == "" || password == "" {
		c.HTML(http.StatusBadRequest, "login.html", gin.H{
			"title": "用户登录",
			"error": "请填写账号/邮箱和密码",
		})
		return
	}

	var user *User
	var err error

	// 判断是邮箱还是账号
	isEmail := false
	for _, c := range account {
		if c == '@' {
			isEmail = true
			break
		}
	}

	if isEmail {
		user, err = LoginByEmail(db, account, password)
	} else {
		user, err = LoginByAccount(db, account, password)
	}

	if err != nil {
		c.HTML(http.StatusUnauthorized, "login.html", gin.H{
			"title": "用户登录",
			"error": err.Error(),
		})
		return
	}

	// 设置session
	SetUserSession(c, user)

	// 登录成功后重定向到首页
	c.Redirect(http.StatusFound, "/")
}

// ShowSearchPage 显示搜索页面
func ShowSearchPage(c *gin.Context) {
	keyword := c.Query("keyword")
	c.HTML(http.StatusOK, "search.html", gin.H{
		"title":   "搜索结果",
		"keyword": keyword,
	})
}

// ShowItemPage 显示商品详情页
func ShowItemPage(c *gin.Context) {
	c.HTML(http.StatusOK, "item.html", gin.H{
		"title": "商品详情",
	})
}

// ShowUserCenter 显示用户中心页面
func ShowUserCenter(c *gin.Context) {
	c.HTML(http.StatusOK, "user_center.html", gin.H{
		"title": "个人中心",
	})
}

// GetUserInfo 获取当前用户信息
func GetUserInfo(c *gin.Context) {
	user, ok := GetUserFromSession(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "未登录"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"id":         user.ID,
			"nickname":   user.Nickname,
			"account":    user.Account,
			"email":      user.Email,
			"created_at": user.CreatedAt.Format("2006-01-02 15:04"),
		},
	})
}

// UpdateProfile 修改个人信息
func UpdateProfile(c *gin.Context) {
	user, ok := GetUserFromSession(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "未登录"})
		return
	}

	nickname := c.PostForm("nickname")
	email := c.PostForm("email")

	if nickname == "" || email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数不能为空"})
		return
	}

	// 检查邮箱格式
	if !isValidEmail(email) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "邮箱格式不正确"})
		return
	}

	// 更新数据库
	if err := db.Model(&User{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
		"nickname": nickname,
		"email":    email,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "更新失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "修改成功"})
}

// ChangePassword 修改密码
func ChangePassword(c *gin.Context) {
	user, ok := GetUserFromSession(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "未登录"})
		return
	}

	oldPassword := c.PostForm("old_password")
	newPassword := c.PostForm("new_password")
	confirmPassword := c.PostForm("confirm_password")

	if oldPassword == "" || newPassword == "" || confirmPassword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数不能为空"})
		return
	}

	if newPassword != confirmPassword {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "两次密码不一致"})
		return
	}

	if len(newPassword) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "密码至少6位"})
		return
	}

	if !isValidAlphanumeric(newPassword) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "密码只能包含字母和数字"})
		return
	}

	// 验证旧密码
	var u User
	if err := db.Where("id = ?", user.ID).First(&u).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "用户不存在"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(oldPassword)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "原密码错误"})
		return
	}

	// 加密新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "加密失败"})
		return
	}

	// 更新密码
	if err := db.Model(&User{}).Where("id = ?", user.ID).Update("password", string(hashedPassword)).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "修改失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "密码修改成功"})
}
