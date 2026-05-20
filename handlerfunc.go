package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type ProductContext struct {
	Uid         string    `json:"uid"`
	Name        string    `json:"name"`
	Shop        string    `json:"shop"`
	Image       string    `json:"image"`
	Images      []string  `json:"images"`
	Price       float64   `json:"price"`
	PriceTime   time.Time `json:"priceTime"`
	Pingtai     string    `json:"pingtai"`
	Url         string    `json:"url"`
	Fenlei      []string  `json:"fenlei"`
	Description string    `json:"description"`
	ViewCount   int       `json:"view_count"` // 新增
	Stock       int       `json:"stock"`
	SellerID    uint      `json:"seller_id"`
}

func GetItem(c *gin.Context) {
	var p ProductQueryParams
	p.UID = c.Param("uid")

	product, _, err := ProductQuery(db, p)
	if err != nil {
		fmt.Println("GetItem-->ProductQuery(db, p)")
		c.JSON(500, gin.H{
			"success": false,
			"data":    nil,
		})
		return
	}

	var pc ProductContext
	pc.Uid = product[0].Uid
	pc.Name = product[0].Name
	pc.Shop = product[0].Shop
	pc.Image = product[0].Image
	err = json.Unmarshal(product[0].Images, &pc.Images)
	if err != nil {
		fmt.Println("GetItem-->json.Unmarshal(product[0].Images, &pc.Images),err ", err)
		c.JSON(500, gin.H{
			"success": false,
			"data":    nil,
		})
		return
	}
	pc.Price = product[0].Price
	pc.PriceTime = product[0].PriceTime
	pc.Pingtai = product[0].Pingtai
	pc.Url = product[0].Url
	pc.Description = product[0].Description
	pc.Stock = product[0].Stock
	pc.SellerID = product[0].SellerID

	//获取分类信息
	var category []string
	categories, err := GetCategoriesByUID(db, p.UID)
	if err != nil {
		fmt.Println("GetItem-->GetCategoriesByUID(db,p.UID),err ", err)
		c.JSON(500, gin.H{
			"success": false,
			"data":    nil,
		})
		return
	}
	for _, categorie := range categories {
		category = append(category, categorie.Fenlei)
	}

	pc.Fenlei = category

	// 获取查看量
	pc.ViewCount = GetViewCount(p.UID)

	// 增加查看量（异步）
	go IncrementViewCount(p.UID)

	// 统计分类关键词
	go func() {
		for _, c := range category {
			recordKeywordCount(c)
		}
	}()

	c.JSON(200, gin.H{
		"success": true,
		"data":    pc,
	})
}

func GetPingjia(c *gin.Context) {
	uid := c.Param("uid")
	strpage := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(strpage)
	if err != nil {
		page = 1
	}

	reviews, err := GetReviews(db, uid, (page-1)*10)
	if err != nil {
		c.JSON(500, gin.H{"success": false, "message": err.Error()})
		return
	}

	var review []string
	for _, reviewd := range reviews {
		review = append(review, reviewd.Pinglun)
	}

	// 查询总数
	var total int64
	db.Model(&Review{}).Where("uid = ?", uid).Count(&total)
	totalPages := (int(total) + 9) / 10

	c.JSON(200, gin.H{
		"success":     true,
		"data":        review,
		"total":       total,
		"total_pages": totalPages,
	})
}

func Search(c *gin.Context) {
	var params ProductQueryParams
	if err := c.ShouldBindQuery(&params); err != nil {
		c.JSON(500, gin.H{
			"success": false,
			"data":    nil,
		})
		return
	}
	//if _, ok := KeywordProductid[params.Keyword]; !ok {
	//	go jdsearch(params.Keyword)
	//}

	products, count, err := ProductQuery(db, params)
	if err != nil {
		c.JSON(500, gin.H{
			"success": false,
			"data":    nil,
		})
	} else {
		c.JSON(200, gin.H{
			"success": true,
			"data":    products,
			"count":   count,
		})
	}

}

func Guanjianci(c *gin.Context) {
	c.JSON(200, gin.H{
		"success": true,
		"data":    HotGuanjiancis,
	})
}

func Jiage(c *gin.Context) {
	uid := c.Param("uid")
	if uid == "" {
		c.JSON(400, gin.H{"success": false, "message": "商品UID不能为空"})
		return
	}

	histories, err := GetPriceHistory(db, uid)
	if err != nil {
		c.JSON(500, gin.H{"success": false, "message": err.Error()})
		return
	}

	type HistoryResponse struct {
		Price      float64 `json:"price"`
		PriceTime  int64   `json:"timestamp"`
		SalesCount int     `json:"sales_count"`
	}
	var history []HistoryResponse
	for _, h := range histories {
		history = append(history, HistoryResponse{
			Price:      h.Price,
			PriceTime:  h.PriceTime.Unix(),
			SalesCount: h.SalesCount,
		})
	}
	c.JSON(200, gin.H{
		"success": true,
		"data":    history,
	})
}

// ProductData 商品数据（用于解析 /api/save-product 的 JSON）
type ProductData struct {
	Uid        string   `json:"uid"`
	Name       string   `json:"name"`
	Price      float64  `json:"price"`
	Categories []string `json:"categories"`
	Shop       string   `json:"shop"`
	Images     []string `json:"images"`
	Url        string   `json:"url"`
	Timestamp  int64    `json:"timestamp"`
}

func SaveProduct(c *gin.Context) {
	var productdata ProductData
	var product Product

	// 解析 JSON 到结构体
	if err := c.ShouldBindJSON(&productdata); err != nil {
		c.JSON(400, gin.H{"success": false, "message": "参数错误"})
		return
	}

	// 将图片数组转为 JSON 字节数组
	imagesJSON, err := json.Marshal(productdata.Images)
	if err != nil {
		c.JSON(500, gin.H{"success": false, "message": "图片数据转换失败"})
		return
	}

	// 保存到商品表的数据
	product.Uid = productdata.Uid
	product.Name = productdata.Name
	product.Shop = productdata.Shop
	if len(productdata.Images) > 0 {
		product.Image = productdata.Images[0]
	}
	product.Images = imagesJSON // 存储 JSON 字节数组
	product.Price = productdata.Price
	product.PriceTime = time.Unix(productdata.Timestamp/1000, 0)
	product.Pingtai = "京东"
	product.Url = productdata.Url

	// 保存到商品表
	err = ProductAdd(db, &product)
	if err != nil {
		fmt.Printf("SaveProduct-->ProductAdd: %v\n", err)
		c.JSON(500, gin.H{"success": false, "message": "保存商品失败"})
		return
	}

	// 确保查看量记录存在
	EnsureViewCountExists(productdata.Uid)

	// 保存到分类表
	err = AddProductCategories(db, productdata.Uid, productdata.Categories)
	if err != nil {
		fmt.Printf("SaveProduct-->AddProductCategories: %v\n", err)
		c.JSON(500, gin.H{"success": false, "message": "保存分类失败"})
		return
	}

	// 在 SaveProduct 返回成功前添加
	go UpdateSearchFilterCache(product.Shop, product.Price, productdata.Categories)

	c.JSON(200, gin.H{"success": true, "message": "保存成功"})
}

// PriceHistorys 查询价格历史（增加销量）
func PriceHistorys(c *gin.Context) {
	uid := c.Param("productId")

	if uid == "" {
		c.JSON(400, gin.H{"success": false, "message": "商品UID不能为空"})
		return
	}

	histories, err := GetPriceHistory(db, uid)
	if err != nil {
		c.JSON(500, gin.H{"success": false, "message": err.Error()})
		return
	}

	type HistoryResponse struct {
		ID         uint    `json:"id"`
		Uid        string  `json:"uid"`
		Price      float64 `json:"price"`
		PriceTime  int64   `json:"timestamp"`
		SalesCount int     `json:"sales_count"` // 新增：该价格时的销量
	}

	var response []HistoryResponse
	for _, h := range histories {
		response = append(response, HistoryResponse{
			ID:         h.ID,
			Uid:        h.Uid,
			Price:      h.Price,
			PriceTime:  h.PriceTime.Unix(),
			SalesCount: h.SalesCount,
		})
	}

	c.JSON(200, gin.H{
		"success": true,
		"data": gin.H{
			"uid":     uid,
			"history": response,
		},
	})
}
