// router.go
package main

import "github.com/gin-gonic/gin"

func Router(r *gin.Engine) {

	InitSession(r)

	// ========== 无需登录 ==========
	// 页面
	r.GET("/login", ShowLoginPage)
	r.GET("/register", ShowRegisterPage)

	// 注册登录API
	r.POST("/api/register", HandleRegister)
	r.POST("/api/login", HandleLogin)
	r.POST("/register", HandleRegisterPage)
	r.POST("/login", HandleLoginPage)

	// 验证码
	captchaGroup := r.Group("/api/captcha")
	{
		captchaGroup.POST("/get", GetCaptcha)
		captchaGroup.POST("/verify", VerifyCaptchaAPI)
	}

	// 油猴脚本接口（无需登录）
	api := r.Group("/api")
	{
		api.POST("/save-product", SaveProduct)
		api.GET("/price-history/:productId", PriceHistorys)
	}

	// ========== 需要登录 ==========
	auth := r.Group("")
	auth.Use(AuthMiddleware())
	{
		// 页面
		auth.GET("/", ShowIndexPage)
		auth.GET("/search", ShowSearchPage)
		auth.GET("/item/:uid", ShowItemPage)

		// 用户
		auth.GET("/api/user", GetCurrentUser)
		auth.POST("/api/logout", HandleLogout)
		auth.GET("/logout", HandleLogout)

		// 用户中心
		auth.GET("/user/center", ShowUserCenter)
		auth.GET("/user/api/info", GetUserInfo)
		auth.POST("/user/api/update-profile", UpdateProfile)
		auth.POST("/user/api/change-password", ChangePassword)

		// 首页商品
		auth.GET("/api/home/products", GetHomeProducts)
		auth.POST("/api/product/:uid/view", IncrementProductView)

		// 搜索
		auth.GET("/api/search/filters", GetSearchFilters)
		auth.GET("/api/search/products", SearchProducts)

		// 评论
		auth.POST("/api/review", AddReviewHandler)
		auth.GET("/api/reviews/:uid", GetReviewsHandler)
		auth.POST("/api/review/:id/like", ToggleLikeHandler)
		auth.GET("/api/my-reviews", GetMyReviewsHandler)

		// 上传
		auth.POST("/api/upload/image", UploadImage)
		auth.POST("/api/upload/video", UploadVideo)

		// 首页分类关键词
		auth.GET("/api/active-keywords", GetActiveKeywords)

		// 购物系统接口
		v1 := auth.Group("/v1")
		{
			v1.GET("/item/:uid", GetItem)
			v1.GET("/pingjia/:uid", GetPingjia)
			v1.GET("/jiege/:uid", Jiage)
			v1.POST("/search", Search)
			v1.GET("/guanjianci", Guanjianci)
		}

		// 卖家相关
		auth.POST("/api/seller/publish", PublishProduct)
		auth.GET("/api/seller/products", GetSellProducts)
		auth.DELETE("/api/seller/product/:uid", DeleteSellProduct)

		auth.PUT("/api/seller/product/:uid", UpdateSellProduct)
		auth.GET("/api/seller/product/:uid", GetSellProduct)

		// 购物车
		auth.POST("/api/cart/add", AddToCart)
		auth.GET("/api/cart", GetCart)
		auth.DELETE("/api/cart/:id", RemoveFromCart)

		// 订单
		auth.POST("/api/order/create", CreateOrder)
		auth.POST("/api/order/:orderNo/pay", PayOrder)
		auth.POST("/api/order/:orderNo/cancel", CancelOrder)
		auth.GET("/api/orders", GetMyOrders)

		auth.POST("/api/order/:orderNo/confirm", ConfirmOrder)

		auth.GET("/api/addresses", GetAddresses)
		auth.POST("/api/address", AddAddress)
		auth.DELETE("/api/address/:id", DeleteAddress)

		auth.PUT("/api/address/:id", UpdateAddress)
		auth.POST("/api/address/:id/default", SetDefaultAddress)

		auth.DELETE("/api/review/:id", DeleteMyReview)

		auth.PUT("/api/cart/:id", UpdateCartQty)

		// 卖出订单
		auth.GET("/api/sell-orders", GetMySellOrders)
		auth.POST("/api/order/:orderNo/seller-confirm", ConfirmSellerOrder)
		auth.POST("/api/order/:orderNo/seller-complete", CompleteSellerOrder)

		// 聊天
		auth.GET("/api/chat/ws", ChatWebSocket)
		auth.GET("/api/chat/sessions", GetChatSessions)
		auth.POST("/api/chat/session", CreateChatSession)
		auth.GET("/api/chat/messages/:id", GetChatMessages)
		auth.POST("/api/chat/send", SendChatMessage)
		auth.POST("/api/chat/session/:id/pin", TogglePinSession)
		auth.DELETE("/api/chat/session/:id", DeleteChatSession)
		auth.GET("/api/admin/id", GetAdminID)

		auth.GET("/api/order/:orderNo/logs", GetOrderLogs)

		auth.POST("/api/order/:orderNo/request-cancel", RequestCancel)
		auth.POST("/api/order/:orderNo/approve-cancel", ApproveCancel)
		auth.POST("/api/order/:orderNo/cancel-request", CancelRequestCancel)

		auth.GET("/api/order/detail/:orderNo", GetOrderDetail)

		auth.GET("/api/seller/audits", GetMyAuditProducts)

		auth.DELETE("/api/seller/audit/:id", DeleteAuditProduct)

		auth.GET("/api/seller/audit/:id", GetAuditProduct)
		auth.PUT("/api/seller/audit/:id", UpdateAuditProduct)

		// 管理员页面入口
		auth.GET("/admin", ShowAdminPage)
	}

	// ========== 管理员权限 ==========
	adminAPI := r.Group("/admin/api")
	adminAPI.Use(AuthMiddleware(), AdminMiddleware())
	{
		adminAPI.GET("/reviews", GetPendingReviews)
		adminAPI.POST("/review/:id/approve", ApproveReview)
		adminAPI.POST("/review/:id/reject", RejectReview)
		adminAPI.DELETE("/review/:id", DeleteReview)
		adminAPI.GET("/keywords", GetAdminKeywords)
		adminAPI.POST("/keyword", AddKeyword)
		adminAPI.POST("/keyword/:id/remove", RemoveKeyword)
		adminAPI.POST("/keyword/:id/style", UpdateKeywordStyle)
		adminAPI.POST("/keyword/:id/reset-count", ResetKeywordCount)
		adminAPI.POST("/keywords/order", SaveKeywordOrder)
		adminAPI.GET("/active-keywords", GetActiveKeywords)
		adminAPI.DELETE("/keyword/:id/delete", DeleteKeyword)
		adminAPI.POST("/keyword/:id/enable", EnableKeyword)
		adminAPI.GET("/products", GetPendingProducts)
		adminAPI.POST("/product/:id/approve", ApproveProduct)
		adminAPI.POST("/product/:id/reject", RejectProduct)
		adminAPI.DELETE("/product/:uid", DeleteProductAdmin)
		// 管理员订单
		adminAPI.GET("/orders", AdminGetOrders)
		adminAPI.GET("/order-stats", AdminOrderStats)

		adminAPI.GET("/chat/sessions", GetAdminChatSessions)

		adminAPI.GET("/product/:id", GetAdminAuditProduct)

		adminAPI.GET("/users", GetUsers)
		adminAPI.POST("/user/:id/toggle", ToggleUserStatus)
	}
}
