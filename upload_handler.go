// upload_handler.go
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 生成安全的随机字符串
func randomStr(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

// UploadImage 上传图片
func UploadImage(c *gin.Context) {
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请选择图片"})
		return
	}
	defer file.Close()

	// 限制大小 10MB
	if header.Size > 10*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "图片不能超过10MB"})
		return
	}

	// 只允许图片格式
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
	if !allowedExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "不支持的图片格式"})
		return
	}

	// 安全文件名：时间戳 + 16位随机hex + 扩展名
	fileName := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), randomStr(16), ext)

	// 保存目录
	uploadDir := "./static/uploads"
	os.MkdirAll(uploadDir, 0755)

	fullPath := filepath.Join(uploadDir, fileName)

	// 保存文件
	dst, err := os.Create(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "保存失败"})
		return
	}
	defer dst.Close()

	io.Copy(dst, file)

	// 返回访问链接
	url := "/static/uploads/" + fileName
	c.JSON(http.StatusOK, gin.H{"success": true, "url": url})
}

// UploadVideo 上传视频
func UploadVideo(c *gin.Context) {
	file, header, err := c.Request.FormFile("video")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "请选择视频"})
		return
	}
	defer file.Close()

	// 限制大小 50MB
	if header.Size > 50*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "视频不能超过50MB"})
		return
	}

	// 只允许视频格式
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts := map[string]bool{".mp4": true, ".webm": true, ".mov": true, ".avi": true}
	if !allowedExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "不支持的视频格式"})
		return
	}

	fileName := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), randomStr(16), ext)

	uploadDir := "./static/uploads"
	os.MkdirAll(uploadDir, 0755)

	dst, err := os.Create(filepath.Join(uploadDir, fileName))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "保存失败"})
		return
	}
	defer dst.Close()

	io.Copy(dst, file)

	url := "/static/uploads/" + fileName
	c.JSON(http.StatusOK, gin.H{"success": true, "url": url})
}
