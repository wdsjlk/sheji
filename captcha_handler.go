// captcha_handler.go
package main

import (
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// CaptchaRequest 获取验证码请求
type CaptchaRequest struct {
	Type string `json:"type" binding:"required"` // "register" 或 "login"
}

// CaptchaResponse 验证码响应
type CaptchaResponse struct {
	Success    bool   `json:"success"`
	BgImage    string `json:"bg_image,omitempty"`
	BlockImage string `json:"block_image,omitempty"`
	Token      string `json:"token,omitempty"`
	Y          int    `json:"y,omitempty"` // 添加这一行
	Message    string `json:"message,omitempty"`
}

// VerifyCaptchaRequest 验证请求
type VerifyCaptchaRequest struct {
	Token    string `json:"token" binding:"required"`
	Distance int    `json:"distance" binding:"required"`
	Trail    []int  `json:"trail" binding:"required"`
	Type     string `json:"type" binding:"required"` // "register" 或 "login"
}

// GetCaptcha 获取滑块验证码
func GetCaptcha(c *gin.Context) {
	var req CaptchaRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, CaptchaResponse{
			Success: false,
			Message: "参数错误",
		})
		return
	}

	// 生成验证码
	bgImage, blockImage, _, y, err := GenerateCaptcha(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, CaptchaResponse{
			Success: false,
			Message: "生成验证码失败",
		})
		return
	}

	// 获取token
	session := sessions.Default(c)
	token := session.Get("captcha_token")

	c.JSON(http.StatusOK, CaptchaResponse{
		Success:    true,
		BgImage:    bgImage,
		BlockImage: blockImage,
		Token:      token.(string),
		Y:          y, // 添加这一行，返回y坐标
	})
}

// VerifyCaptchaAPI 验证滑块验证码
func VerifyCaptchaAPI(c *gin.Context) {
	var req VerifyCaptchaRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}

	// 验证滑块
	if VerifyCaptcha(c, req.Token, req.Distance, req.Trail) {
		// 验证成功，设置验证通过标记
		session := sessions.Default(c)
		session.Set("captcha_verified", true)
		session.Set("captcha_verified_type", req.Type)
		session.Save()

		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "验证成功",
		})
	} else {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "验证失败，请重试",
		})
	}
}

// CheckCaptchaVerified 检查是否已经通过验证码验证
func CheckCaptchaVerified(c *gin.Context) bool {
	session := sessions.Default(c)
	verified := session.Get("captcha_verified")
	if verified == nil {
		return false
	}
	return verified.(bool)
}
