// main.go
package main

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var db *gorm.DB

func main() {
	r := gin.Default()

	// 加载HTML模板
	r.LoadHTMLGlob("template/*")

	// 添加静态文件服务
	r.Static("/static", "./static")

	r.NoRoute(func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/")
	})

	Router(r)

	// 初始化数据库
	var err error
	db, err = InitDB()
	if err != nil {
		log.Fatal("数据库连接失败:", err)
	}

	// 自动建表
	if err := AutoMigrate(db); err != nil {
		log.Fatal("建表失败:", err)
	}

	houtai()

	err = r.Run("127.0.0.1:8080")
	if err != nil {
		return
	}
}

func houtai() {
	// 初始化缓存系统
	if err := InitCacheSystem(); err != nil {
		log.Printf("初始化缓存失败: %v", err)
	}

	// 初始化查看量
	InitViewCountCache()

	// 启动排行榜定时重建
	StartViewOrderRebuilder()

	// 启动查看量定时写回
	StartViewCountFlusher()

	LoadHomeCategories()

	go StartHotKeywordsUpdater()
}
