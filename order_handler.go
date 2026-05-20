// order_handler.go
package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// CreateOrderRequest 下单请求
type CreateOrderRequest struct {
	ProductUID string `json:"product_uid"`
	Quantity   int    `json:"quantity"`
	Receiver   string `json:"receiver"`
	Phone      string `json:"phone"`
	Address    string `json:"address"`
}

// CreateOrder 创建订单
func CreateOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "请先登录"})
		return
	}

	if user.IsBanBuy {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "您已被禁止购买"})
		return
	}

	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ProductUID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if req.Quantity < 1 {
		req.Quantity = 1
	}

	// 获取商品信息
	var product Product
	if err := db.Where("uid = ? AND status = ?", req.ProductUID, "approved").First(&product).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "商品不存在或已下架"})
		return
	}

	// 不能买自己的商品
	if product.SellerID == user.ID {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "不能购买自己的商品"})
		return
	}

	// 检查库存
	if product.Pingtai == "自营" && product.Stock < req.Quantity {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "库存不足"})
		return
	}
	if req.Quantity < 1 || req.Quantity > 999 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "数量无效"})
		return
	}

	// 生成订单号
	orderNo := fmt.Sprintf("ORD%d%d", time.Now().UnixMilli(), user.ID)

	totalAmount := product.Price * float64(req.Quantity)

	order := &Order{
		OrderNo:     orderNo,
		BuyerID:     user.ID,
		SellerID:    product.SellerID,
		ProductUID:  req.ProductUID,
		ProductName: product.Name,
		Price:       product.Price,
		Quantity:    req.Quantity,
		TotalAmount: totalAmount,
		Status:      "pending",
		Receiver:    req.Receiver,
		Phone:       req.Phone,
		Address:     req.Address,
	}

	if err := db.Create(order).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "下单失败"})
		return
	}

	// 扣库存
	if product.Pingtai == "自营" {
		db.Model(&Product{}).Where("uid = ?", req.ProductUID).UpdateColumn("stock", product.Stock-req.Quantity)
		newStock := product.Stock - req.Quantity
		if newStock <= 0 {
			db.Model(&Product{}).Where("uid = ?", req.ProductUID).Update("status", "sold_out")
		}
	}

	db.Create(&order)
	db.Create(&OrderLog{OrderNo: orderNo, Action: "ordered"})

	// 从购物车移除
	db.Where("user_id = ? AND product_uid = ?", user.ID, req.ProductUID).Delete(&CartItem{})

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "下单成功", "order_no": orderNo})
}

func GetOrderLogs(c *gin.Context) {
	orderNo := c.Param("orderNo")
	var logs []OrderLog
	db.Where("order_no = ?", orderNo).Order("created_at ASC").Find(&logs)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": logs})
}

// GetMySellOrders 获取卖出的订单
func GetMySellOrders(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	strPage := c.DefaultQuery("page", "1")
	strStatus := c.DefaultQuery("status", "")
	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}
	var orders []Order
	query := db.Where("seller_id = ?", user.ID)
	if strStatus == "active" {
		query = query.Where("status NOT IN ?", []string{"completed", "cancelled"})
	} else if strStatus != "" {
		query = query.Where("status = ?", strStatus)
	}
	var total int64
	query.Model(&Order{}).Count(&total)
	query.Order("CASE WHEN status = 'completed' THEN 1 ELSE 0 END, created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&orders)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": orders, "total": total, "total_pages": (int(total) + 9) / 10})
}

func ConfirmSellerOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")
	var order Order
	if err := db.Where("order_no = ? AND seller_id = ? AND status = ?", orderNo, user.ID, "paid").First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "订单不存在"})
		return
	}
	db.Model(&order).Update("status", "confirmed")
	db.Create(&OrderLog{OrderNo: orderNo, Action: "confirmed"})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已确认"})
}

func CompleteSellerOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")
	db.Model(&Order{}).Where("order_no = ? AND seller_id = ? AND status = ?", orderNo, user.ID, "confirmed").Update("status", "shipped")
	db.Create(&OrderLog{OrderNo: orderNo, Action: "shipped"})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已处理完成"})
}

func ConfirmOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")

	var order Order
	if err := db.Where("order_no = ? AND buyer_id = ? AND status = ?", orderNo, user.ID, "shipped").First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "订单不存在"})
		return
	}

	db.Model(&order).Update("status", "completed")
	db.Create(&OrderLog{OrderNo: orderNo, Action: "completed"})

	// 该商品最新价格历史的购买量+1
	var latestPH PriceHistory
	db.Where("uid = ?", order.ProductUID).Order("price_time DESC").First(&latestPH)
	db.Model(&latestPH).UpdateColumn("sales_count", latestPH.SalesCount+1)

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已确认收货"})
}

// PayOrder 支付订单
func PayOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")
	var order Order
	if err := db.Where("order_no = ? AND buyer_id = ?", orderNo, user.ID).First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "订单不存在"})
		return
	}
	if order.Status != "pending" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "订单状态不允许支付"})
		return
	}
	if time.Since(order.CreatedAt) > 30*time.Minute {
		db.Model(&order).Update("status", "cancelled")
		db.Create(&OrderLog{OrderNo: orderNo, Action: "cancelled"})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "订单已超时，已自动取消"})
		return
	}
	db.Model(&order).Update("status", "paid")
	db.Create(&OrderLog{OrderNo: orderNo, Action: "paid"})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "支付成功"})
}

// CancelOrder 取消订单
func CancelOrder(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")
	var order Order
	if err := db.Where("order_no = ? AND buyer_id = ? AND status = ?", orderNo, user.ID, "pending").First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "只能取消未支付订单"})
		return
	}
	db.Model(&order).Update("status", "cancelled")
	db.Create(&OrderLog{OrderNo: orderNo, Action: "cancelled"})
	// 恢复库存
	var product Product
	if db.Where("uid = ?", order.ProductUID).First(&product).Error == nil {
		db.Model(&product).UpdateColumn("stock", product.Stock+order.Quantity)
		if product.Status == "sold_out" {
			db.Model(&product).Update("status", "approved")
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已取消"})
}

func RequestCancel(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")
	var req struct {
		Reason string `json:"reason"`
	}
	c.ShouldBindJSON(&req)

	var order Order
	if err := db.Where("order_no = ? AND (buyer_id = ? OR seller_id = ?) AND status IN ?",
		orderNo, user.ID, user.ID, []string{"paid", "confirmed", "shipped"}).First(&order).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "订单不存在"})
		return
	}

	// 用 cancel_by 判断，不是空字符串说明已发起过
	if order.CancelBy != "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "已发起过撤销"})
		return
	}

	cancelBy := "buyer"
	if user.ID == order.SellerID {
		cancelBy = "seller"
	}

	db.Model(&order).Updates(map[string]interface{}{
		"status":    "pending_cancel",
		"cancel_by": cancelBy,
	})
	db.Create(&OrderLog{OrderNo: orderNo, Action: "pending_cancel"})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已发起撤销"})
}

func ApproveCancel(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")

	var order Order
	db.Where("order_no = ? AND status = ?", orderNo, "pending_cancel").First(&order)

	// 发起方不能同意
	if (order.CancelBy == "buyer" && user.ID == order.BuyerID) ||
		(order.CancelBy == "seller" && user.ID == order.SellerID) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "不能同意自己发起的撤销"})
		return
	}

	db.Model(&order).Updates(map[string]interface{}{
		"status":    "cancelled",
		"cancel_by": "",
	})
	db.Create(&OrderLog{OrderNo: orderNo, Action: "cancelled"})

	// 恢复库存
	var product Product
	if db.Where("uid = ?", order.ProductUID).First(&product).Error == nil {
		db.Model(&product).UpdateColumn("stock", product.Stock+order.Quantity)
		if product.Status == "sold_out" {
			db.Model(&product).Update("status", "approved")
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已同意撤销"})
}

func GetOrderDetail(c *gin.Context) {
	orderNo := c.Param("orderNo")
	var order Order
	db.Where("order_no = ?", orderNo).First(&order)

	// 查商品图片
	var product Product
	db.Where("uid = ?", order.ProductUID).First(&product)

	c.JSON(http.StatusOK, gin.H{
		"success":       true,
		"data":          order,
		"product_image": product.Image,
	})
}

func CancelRequestCancel(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	orderNo := c.Param("orderNo")

	var order Order
	db.Where("order_no = ? AND status = ?", orderNo, "pending_cancel").First(&order)

	// 只有发起方才能取消
	if (order.CancelBy == "buyer" && user.ID != order.BuyerID) ||
		(order.CancelBy == "seller" && user.ID != order.SellerID) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "只有发起方才能取消撤销"})
		return
	}

	// 恢复到撤销前的状态
	var lastLog OrderLog
	db.Where("order_no = ? AND action != ?", orderNo, "pending_cancel").Order("created_at DESC").First(&lastLog)

	db.Model(&order).Updates(map[string]interface{}{
		"status": lastLog.Action,
		//"cancel_by": "",
	})
	db.Where("order_no = ? AND action = ?", orderNo, "pending_cancel").Delete(&OrderLog{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "已恢复"})
}

// GetMyOrders 获取我的订单
func GetMyOrders(c *gin.Context) {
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

	var orders []Order
	query := db.Where("buyer_id = ?", user.ID)
	if strStatus == "active" {
		query = query.Where("status NOT IN ?", []string{"completed", "cancelled"})
	} else if strStatus != "" {
		query = query.Where("status = ?", strStatus)
	}

	var total int64
	query.Model(&Order{}).Count(&total)
	query.Order("created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&orders)

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        orders,
		"total":       total,
		"total_pages": (int(total) + 9) / 10,
		"page":        page,
	})
}

// AdminGetOrders 管理员获取订单列表
func AdminGetOrders(c *gin.Context) {
	strPage := c.DefaultQuery("page", "1")
	strStatus := c.DefaultQuery("status", "")

	page, _ := strconv.Atoi(strPage)
	if page < 1 {
		page = 1
	}

	var orders []Order
	query := db.Model(&Order{})
	if strStatus != "" {
		query = query.Where("status = ?", strStatus)
	}

	var total int64
	query.Count(&total)
	query.Order("created_at DESC").Offset((page - 1) * 10).Limit(10).Find(&orders)

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"data":        orders,
		"total":       total,
		"total_pages": (int(total) + 9) / 10,
		"page":        page,
	})
}

// AdminOrderStats 管理员订单统计
func AdminOrderStats(c *gin.Context) {
	today := time.Now().Format("2006-01-02")
	thisMonth := time.Now().Format("2006-01")

	var totalOrders, todayOrders, monthOrders int64
	var totalAmount, todayAmount, monthAmount float64

	db.Model(&Order{}).Where("status IN ?", []string{"paid", "shipped", "completed"}).Count(&totalOrders)
	db.Model(&Order{}).Where("status IN ? AND DATE(created_at) = ?", []string{"paid", "shipped", "completed"}, today).Count(&todayOrders)
	db.Model(&Order{}).Where("status IN ? AND created_at LIKE ?", []string{"paid", "shipped", "completed"}, thisMonth+"%").Count(&monthOrders)

	db.Model(&Order{}).Where("status IN ?", []string{"paid", "shipped", "completed"}).Select("COALESCE(SUM(total_amount),0)").Scan(&totalAmount)
	db.Model(&Order{}).Where("status IN ? AND DATE(created_at) = ?", []string{"paid", "shipped", "completed"}, today).Select("COALESCE(SUM(total_amount),0)").Scan(&todayAmount)
	db.Model(&Order{}).Where("status IN ? AND created_at LIKE ?", []string{"paid", "shipped", "completed"}, thisMonth+"%").Select("COALESCE(SUM(total_amount),0)").Scan(&monthAmount)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"total_orders": totalOrders,
			"total_amount": totalAmount,
			"today_orders": todayOrders,
			"today_amount": todayAmount,
			"month_orders": monthOrders,
			"month_amount": monthAmount,
		},
	})
}
