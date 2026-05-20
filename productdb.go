package main

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ProductAdd 商品表增
func ProductAdd(db *gorm.DB, p *Product) error {
	// 先检查是否存在
	var existing Product
	err := db.Where("uid = ?", p.Uid).First(&existing).Error

	if err == nil {
		// 存在则更新
		updates := map[string]interface{}{
			"name":       p.Name,
			"shop":       p.Shop,
			"image":      p.Image,
			"price":      p.Price,
			"price_time": p.PriceTime,
			"pingtai":    p.Pingtai,
			"url":        p.Url,
			"updated_at": time.Now(),
		}
		if len(p.Images) > 0 {
			updates["images"] = p.Images
		}

		if err := db.Model(&existing).Updates(updates).Error; err != nil {
			return err
		}
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		// 不存在则插入
		if err := db.Create(p).Error; err != nil {
			return err
		}

		// 新商品：确保查看量记录存在
		EnsureViewCountExists(p.Uid)
	} else {
		return err
	}

	// 添加价格历史
	if err := AddPriceHistory(db, p.Uid, p.Price); err != nil {
		return fmt.Errorf("添加价格历史失败: %w", err)
	}

	// 更新缓存
	SetProductToCache(p)

	// 异步更新搜索筛选缓存
	go func() {
		categories, err := GetCategoriesByUID(db, p.Uid)
		if err == nil {
			catNames := make([]string, 0, len(categories))
			for _, c := range categories {
				catNames = append(catNames, c.Fenlei)
			}
			UpdateSearchFilterCache(p.Shop, p.Price, catNames)
		} else {
			UpdateSearchFilterCache(p.Shop, p.Price, nil)
		}
	}()

	// 确保查看量缓存存在
	key := CachePrefixViewCount + p.Uid
	if _, exists := GlobalCache.Get(key); !exists {
		GlobalCache.Set(key, 0, 2*time.Hour, true)
	}

	return nil
}

// ProductUpdate 商品表改
func ProductUpdate(db *gorm.DB, p *Product, fields ...string) error {
	result := db.Model(&Product{}).Where("uid = ?", p.Uid).Select(fields).Updates(p)
	if result.Error != nil {
		return fmt.Errorf("修改商品失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("商品不存在")
	}
	return nil
}

// ProductDelete 商品表删
func ProductDelete(db *gorm.DB, uid string) error {
	result := db.Where("uid = ?", uid).Delete(&Product{})
	if result.Error != nil {
		return fmt.Errorf("删除商品失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("商品不存在")
	}
	return nil
}

// ProductQueryParams 商品查询参数（支持多UID）
type ProductQueryParams struct {
	UIDs       []string `json:"uids,omitempty"`       // 商品UID列表
	UID        string   `json:"uid,omitempty"`        // 单个商品UID
	Start      int      `json:"start,omitempty"`      // 起始位置，默认0
	Limit      int      `json:"limit,omitempty"`      // 返回数量，默认10
	Keyword    string   `json:"keyword,omitempty"`    // 模糊搜索Name字段
	OrderBy    string   `json:"order_by,omitempty"`   // 排序字段
	OrderDir   string   `json:"order_dir,omitempty"`  // 排序方向
	PriceMin   float64  `json:"price_min,omitempty"`  // 价格最小值
	PriceMax   float64  `json:"price_max,omitempty"`  // 价格最大值
	Shops      []string `json:"shops,omitempty"`      // 店铺列表
	Categories []string `json:"categories,omitempty"` // 分类列表
	Pingtai    []string `json:"pingtai,omitempty"`    // 平台
}

// ProductQuery 商品表查（支持分类筛选）
func ProductQuery(db *gorm.DB, params ProductQueryParams) ([]Product, int64, error) {
	var products []Product
	var total int64

	if len(params.UIDs) > 0 {
		result := db.Model(&Product{}).Where("uid IN ?", params.UIDs).Find(&products)
		if result.Error != nil {
			return nil, 0, fmt.Errorf("查询商品失败: %w", result.Error)
		}
		total = result.RowsAffected
		return products, total, nil
	}

	if params.UID != "" {
		result := db.Model(&Product{}).Where("uid = ?", params.UID).Find(&products)
		if result.Error != nil {
			return nil, 0, fmt.Errorf("查询商品失败: %w", result.Error)
		}
		total = result.RowsAffected
		return products, total, nil
	}

	query := db.Model(&Product{})

	if len(params.Categories) > 0 {
		var categories []Category
		if err := db.Model(&Category{}).Where("fenlei IN ?", params.Categories).Find(&categories).Error; err != nil {
			return nil, 0, fmt.Errorf("查询分类失败: %w", err)
		}
		if len(categories) == 0 {
			return []Product{}, 0, nil
		}
		categoryIDs := make([]uint, len(categories))
		for i, cat := range categories {
			categoryIDs[i] = cat.ID
		}
		var productCategories []ProductCategory
		if err := db.Model(&ProductCategory{}).Where("fenlei_id IN ?", categoryIDs).Find(&productCategories).Error; err != nil {
			return nil, 0, fmt.Errorf("查询商品分类关联失败: %w", err)
		}
		if len(productCategories) == 0 {
			return []Product{}, 0, nil
		}
		uidMap := make(map[string]bool)
		for _, pc := range productCategories {
			uidMap[pc.Uid] = true
		}
		uids := make([]string, 0, len(uidMap))
		for uid := range uidMap {
			uids = append(uids, uid)
		}
		query = query.Where("uid IN ?", uids)

		// 记录分类关键词统计
		for _, cat := range params.Categories {
			go recordKeywordCount(cat)
		}
	}

	if params.Keyword != "" {
		query = query.Where("name LIKE ?", "%"+params.Keyword+"%")
		Guanjiancis[params.Keyword] += 1

	}

	if params.PriceMin > 0 {
		query = query.Where("price >= ?", params.PriceMin)
	}
	if params.PriceMax > 0 {
		query = query.Where("price <= ?", params.PriceMax)
	}
	if len(params.Shops) > 0 {
		query = query.Where("shop IN ?", params.Shops)
	}
	if len(params.Pingtai) > 0 {
		query = query.Where("pingtai IN ?", params.Pingtai)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("查询总数失败: %w", err)
	}

	if params.OrderBy != "" {
		orderDir := params.OrderDir
		if orderDir == "" {
			orderDir = "DESC"
		}
		query = query.Order(fmt.Sprintf("%s %s", params.OrderBy, orderDir))
	} else {
		query = query.Order("created_at DESC")
	}

	start := params.Start
	if start < 0 {
		start = 0
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	query = query.Offset(start).Limit(limit)

	if params.Keyword == "" && len(params.Categories) == 0 && len(params.Shops) == 0 && params.PriceMin == 0 && params.PriceMax == 0 {
		query = query.Order("RAND()")
	}

	if err := query.Find(&products).Error; err != nil {
		return nil, 0, fmt.Errorf("查询商品失败: %w", err)
	}

	return products, total, nil
}

// 记录关键词统计（异步）
func recordKeywordCount(keyword string) {
	today := time.Now().Format("2006-01-02")
	var daily KeywordDaily
	db.Where("keyword = ? AND date = ?", keyword, today).First(&daily)
	if daily.ID > 0 {
		db.Model(&daily).Update("count", daily.Count+1)
	} else {
		db.Create(&KeywordDaily{Keyword: keyword, Date: today, Count: 1})
	}
	db.Where("keyword = ?", keyword).FirstOrCreate(&KeywordStat{Keyword: keyword, TotalCount: 0})
	db.Model(&KeywordStat{}).Where("keyword = ?", keyword).UpdateColumn("total_count", gorm.Expr("total_count + 1"))
}

// CheckAndCreateProduct 判断商品是否存在，若不存在则执行
func CheckAndCreateProduct(uid string) (bool, error) {
	var product Product

	result := db.Where("uid = ?", uid).First(&product)

	if result.Error == nil {
		return true, nil
	}

	// 其他数据库错误
	return false, result.Error
}

// Product 商品表
type Product struct {
	ID           uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Uid          string    `gorm:"type:varchar(64);uniqueIndex;not null;comment:商品唯一ID" json:"uid"`
	Name         string    `gorm:"type:varchar(255);not null;comment:商品名称" json:"name"`
	Shop         string    `gorm:"type:varchar(100);comment:店铺名称" json:"shop"`
	Image        string    `gorm:"type:varchar(500);comment:主图" json:"image"`
	Images       []byte    `gorm:"type:json;comment:所有图片" json:"images"`
	Price        float64   `gorm:"type:decimal(10,2);not null;comment:当前价格" json:"price"`
	PriceTime    time.Time `gorm:"type:timestamp;not null;comment:此价格更新时间" json:"priceTime"`
	Pingtai      string    `gorm:"type:varchar(64);comment:平台" json:"pingtai"`
	Url          string    `gorm:"type:varchar(255);comment:商品链接" json:"url"`
	Stock        int       `gorm:"type:int;default:1;comment:库存" json:"stock"`
	Description  string    `gorm:"type:text;comment:商品描述" json:"description"`
	SellerID     uint      `gorm:"index;comment:卖家用户ID" json:"seller_id"`
	Status       string    `gorm:"type:varchar(20);default:pending;comment:审核状态" json:"status"`
	RejectReason string    `gorm:"type:varchar(255);comment:拒绝原因" json:"reject_reason"`
	gorm.Model
}

// TableName 指定表名
func (Product) TableName() string {
	return "products"
}

// AddPriceHistory 添加价格历史记录
// 先查询商品最新价格，如果价格有变化或没有记录，则添加新记录
func AddPriceHistory(db *gorm.DB, uid string, price float64) error {
	var lastHistory PriceHistory
	result := db.Model(&PriceHistory{}).
		Where("uid = ?", uid).
		Order("price_time DESC").
		First(&lastHistory)

	needAdd := false
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			needAdd = true
		} else {
			return fmt.Errorf("查询价格历史失败: %w", result.Error)
		}
	} else {
		if lastHistory.Price != price {
			needAdd = true
		}
	}

	if needAdd {
		priceHistory := &PriceHistory{
			Uid:        uid,
			Price:      price,
			PriceTime:  time.Now(),
			SalesCount: 0,
		}

		if err := db.Create(priceHistory).Error; err != nil {
			return fmt.Errorf("添加价格历史失败: %w", err)
		}
	}
	return nil
}

// GetPriceHistory 查询商品价格历史
// 按时间从新到旧返回最多10条数据
func GetPriceHistory(db *gorm.DB, uid string) ([]PriceHistory, error) {
	var histories []PriceHistory

	result := db.Model(&PriceHistory{}).
		Where("uid = ?", uid).
		Order("price_time ").
		Limit(10).
		Find(&histories)

	if result.Error != nil {
		return nil, fmt.Errorf("查询价格历史失败: %w", result.Error)
	}

	return histories, nil
}

// PriceHistory 价格历史表
type PriceHistory struct {
	ID         uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Uid        string    `gorm:"type:varchar(64);not null;comment:商品ID;index" json:"uid"`
	Price      float64   `gorm:"type:decimal(10,2);not null;comment:历史价格" json:"price"`
	PriceTime  time.Time `gorm:"type:timestamp;not null;comment:价格记录时间" json:"priceTime"`
	SalesCount int       `gorm:"type:int;default:0;comment:该价格时销量" json:"sales_count"`
	gorm.Model
}

// TableName 指定表名
func (PriceHistory) TableName() string {
	return "price_history"
}

// AddReview 添加评论
func AddReview(db *gorm.DB, uid string, pinglun string) error {
	// 参数验证
	if uid == "" {
		return fmt.Errorf("商品UID不能为空")
	}
	if pinglun == "" {
		return fmt.Errorf("评论内容不能为空")
	}

	// 创建评论记录
	review := &Review{
		Uid:         uid,
		Pinglun:     pinglun,
		PinglunTime: time.Now(),
	}

	if err := db.Create(review).Error; err != nil {
		return fmt.Errorf("添加评论失败: %w", err)
	}

	return nil
}

// GetReviews 查询商品评论
// start: 起始位置（从0开始），返回从最新评论的第start条开始的10条数据
func GetReviews(db *gorm.DB, uid string, start int) ([]Review, error) {
	var reviews []Review

	// 参数验证
	if uid == "" {
		return nil, fmt.Errorf("商品UID不能为空")
	}

	// 设置起始位置
	if start < 0 {
		start = 0
	}

	// 查询评论（按时间倒序）
	result := db.Model(&Review{}).
		Where("uid = ?", uid).
		Order("pinglun_time DESC").
		Offset(start).
		Limit(10).
		Find(&reviews)

	if result.Error != nil {
		return nil, fmt.Errorf("查询评论失败: %w", result.Error)
	}

	return reviews, nil
}

// Review 评论表
type Review struct {
	ID          uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Uid         string    `gorm:"type:varchar(64);not null;comment:商品ID;index" json:"uid"`
	Pinglun     string    `gorm:"type:text;not null;comment:评论内容" json:"pinglun"`
	PinglunTime time.Time `gorm:"type:timestamp;not null;comment:评论时间" json:"pinglun_time"`

	// 新增字段
	UserID       uint   `gorm:"index;comment:评论用户ID" json:"user_id"`
	Nickname     string `gorm:"type:varchar(50);comment:评论时昵称" json:"nickname"`
	Images       string `gorm:"type:text;comment:评论图片JSON数组" json:"images"`
	Status       string `gorm:"type:varchar(20);default:approved;comment:审核状态 pending/approved/rejected" json:"status"`
	RejectReason string `gorm:"type:varchar(255);comment:拒绝原因" json:"reject_reason"`
	LikeCount    int    `gorm:"type:int;default:0;comment:点赞数" json:"like_count"`
	gorm.Model
}

// TableName 指定表名
func (Review) TableName() string {
	return "reviews"
}

// AddProductCategories 添加商品分类关联
// uid: 商品UID
// fenleiList: 分类名称列表，如：["电子产品", "手机"]
func AddProductCategories(db *gorm.DB, uid string, fenleiList []string) error {
	// 参数验证
	if uid == "" {
		return fmt.Errorf("商品UID不能为空")
	}
	if len(fenleiList) == 0 {
		return fmt.Errorf("分类列表不能为空")
	}

	// 开始事务
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 1. 先删除该商品的所有旧分类关联（可选，如果需要覆盖更新）
	//效率太低，先不使用
	//if err := tx.Where("uid = ?", uid).Delete(&ProductCategory{}).Error; err != nil {
	//	tx.Rollback()
	//	return fmt.Errorf("删除旧分类关联失败: %w", err)
	//}

	// 2. 查询或创建分类
	var categories []Category
	for _, fenlei := range fenleiList {
		var category Category
		// 查询分类是否存在
		result := tx.Where("fenlei = ?", fenlei).First(&category)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrRecordNotFound) {
				// 分类不存在，创建新分类
				category = Category{Fenlei: fenlei}
				if err := tx.Create(&category).Error; err != nil {
					tx.Rollback()
					return fmt.Errorf("创建分类失败: %w", err)
				}
			} else {
				tx.Rollback()
				return fmt.Errorf("查询分类失败: %w", result.Error)
			}
		}
		categories = append(categories, category)
	}

	// 3. 创建商品分类关联
	for _, category := range categories {
		productCategory := &ProductCategory{
			Uid:      uid,
			FenleiID: category.ID,
		}
		// 根据 uid 和 fenlei_id 查询，不存在才创建
		if err := tx.Where("uid = ? AND fenlei_id = ?", uid, category.ID).
			FirstOrCreate(productCategory).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("创建商品分类关联失败: %w", err)
		}
	}

	// 提交事务
	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}

	return nil
}

// GetCategoriesByUID 根据商品UID查询该商品的所有分类
func GetCategoriesByUID(db *gorm.DB, uid string) ([]Category, error) {
	// 参数验证
	if uid == "" {
		return nil, fmt.Errorf("商品UID不能为空")
	}

	var categories []Category

	// 通过关联表查询分类
	result := db.Model(&Category{}).
		Select("categories.*").
		Joins("INNER JOIN product_categories ON product_categories.fenlei_id = categories.id").
		Where("product_categories.uid = ? AND product_categories.deleted_at IS NULL", uid).
		Find(&categories)

	if result.Error != nil {
		return nil, fmt.Errorf("查询商品分类失败: %w", result.Error)
	}

	return categories, nil
}

// GetUIDsByCategory 根据分类名称查询所有拥有该分类的商品UID
// fenlei: 分类名称，如："电子产品"
func GetUIDsByCategory(db *gorm.DB, fenlei string) ([]string, error) {
	// 参数验证
	if fenlei == "" {
		return nil, fmt.Errorf("分类名称不能为空")
	}

	var uids []string

	// 通过分类名称查询商品UID
	result := db.Model(&ProductCategory{}).
		Select("product_categories.uid").
		Joins("INNER JOIN categories ON categories.id = product_categories.fenlei_id").
		Where("categories.fenlei = ?", fenlei).
		Find(&uids)

	if result.Error != nil {
		return nil, fmt.Errorf("查询分类下的商品失败: %w", result.Error)
	}

	return uids, nil
}

// GetUIDsByCategories 根据多个分类名称查询所有拥有这些分类的商品UID
// fenleiList: 分类名称列表，如：["电子产品", "服装"]
func GetUIDsByCategories(db *gorm.DB, fenleiList []string) ([]string, error) {
	// 参数验证
	if len(fenleiList) == 0 {
		return nil, fmt.Errorf("分类列表不能为空")
	}

	var uids []string

	// 查询拥有任意一个分类的商品
	result := db.Model(&ProductCategory{}).
		Select("DISTINCT product_categories.uid").
		Joins("INNER JOIN categories ON categories.id = product_categories.fenlei_id").
		Where("categories.fenlei IN ?", fenleiList).
		Find(&uids)

	if result.Error != nil {
		return nil, fmt.Errorf("查询分类下的商品失败: %w", result.Error)
	}

	return uids, nil
}

// Category 分类表
type Category struct {
	ID     uint   `gorm:"primarykey;autoIncrement" json:"id"`
	Fenlei string `gorm:"type:varchar(100);not null;comment:分类名称;index" json:"fenlei"`
	gorm.Model
}

// TableName 指定表名
func (Category) TableName() string {
	return "categories"
}

// ProductCategory 分类关联表
type ProductCategory struct {
	ID       uint   `gorm:"primarykey;autoIncrement" json:"id"`
	Uid      string `gorm:"type:varchar(64);not null;comment:商品ID;index" json:"uid"`
	FenleiID uint   `gorm:"not null;comment:分类ID;index" json:"fenlei_id"`
	gorm.Model
}

// TableName 指定表名
func (ProductCategory) TableName() string {
	return "product_categories"
}

// ReviewLike 评论点赞表
type ReviewLike struct {
	ID        uint `gorm:"primarykey;autoIncrement" json:"id"`
	ReviewID  uint `gorm:"index;not null" json:"review_id"`
	UserID    uint `gorm:"index;not null" json:"user_id"`
	CreatedAt time.Time
}

func (ReviewLike) TableName() string {
	return "review_likes"
}

// KeywordStat 首页关键词表
type KeywordStat struct {
	ID         uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Keyword    string    `gorm:"type:varchar(50);uniqueIndex;not null" json:"keyword"`
	TotalCount int       `gorm:"default:0" json:"total_count"`
	ColorStyle string    `gorm:"type:varchar(20);default:default" json:"color_style"`
	SortOrder  int       `gorm:"default:0" json:"sort_order"`
	IsActive   bool      `gorm:"default:false" json:"is_active"`
	SetAt      time.Time `json:"set_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (KeywordStat) TableName() string {
	return "keyword_stats"
}

// KeywordDaily 关键词每日统计
type KeywordDaily struct {
	ID      uint   `gorm:"primarykey;autoIncrement" json:"id"`
	Keyword string `gorm:"type:varchar(50);index;not null" json:"keyword"`
	Date    string `gorm:"type:varchar(10);index;not null" json:"date"` // 2026-05-04
	Count   int    `gorm:"default:0" json:"count"`
}

func (KeywordDaily) TableName() string {
	return "keyword_daily"
}

type ProductAudit struct {
	ID           uint   `gorm:"primarykey"`
	Uid          string `gorm:"index"` // 如果是编辑，存原商品uid；如果是新发布，为空
	Name         string
	Price        float64
	Pingtai      string
	Images       string
	Image        string
	Description  string
	Stock        int
	Url          string
	Categories   string `gorm:"type:text"` // JSON数组
	SellerID     uint
	Status       string `gorm:"default:pending"` // pending/approved/rejected
	RejectReason string
	IsNew        bool // true=新发布, false=编辑
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (ProductAudit) TableName() string {
	return "product_audits"
}

// CartItem 购物车
type CartItem struct {
	ID         uint      `gorm:"primarykey;autoIncrement" json:"id"`
	UserID     uint      `gorm:"index;not null" json:"user_id"`
	ProductUID string    `gorm:"type:varchar(64);not null" json:"product_uid"`
	Quantity   int       `gorm:"default:1" json:"quantity"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (CartItem) TableName() string { return "cart_items" }

// Order 订单
type Order struct {
	ID          uint      `gorm:"primarykey;autoIncrement" json:"id"`
	OrderNo     string    `gorm:"type:varchar(32);uniqueIndex;not null" json:"order_no"`
	BuyerID     uint      `gorm:"index;not null" json:"buyer_id"`
	SellerID    uint      `gorm:"index;not null" json:"seller_id"`
	ProductUID  string    `gorm:"type:varchar(64);not null" json:"product_uid"`
	ProductName string    `gorm:"type:varchar(255)" json:"product_name"`
	Price       float64   `gorm:"type:decimal(10,2)" json:"price"`
	Quantity    int       `gorm:"default:1" json:"quantity"`
	TotalAmount float64   `gorm:"type:decimal(10,2)" json:"total_amount"`
	Status      string    `gorm:"type:varchar(20);default:pending" json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Receiver    string    `gorm:"type:varchar(50)" json:"receiver"`
	Phone       string    `gorm:"type:varchar(20)" json:"phone"`
	Address     string    `gorm:"type:varchar(255)" json:"address"`
	CancelBy    string    `gorm:"type:varchar(10)" json:"cancel_by"`
}

func (Order) TableName() string { return "orders" }

// UserAddress 收货地址
type UserAddress struct {
	ID        uint      `gorm:"primarykey;autoIncrement" json:"id"`
	UserID    uint      `gorm:"index;not null" json:"user_id"`
	Receiver  string    `gorm:"type:varchar(50);not null" json:"receiver"`
	Phone     string    `gorm:"type:varchar(20);not null" json:"phone"`
	Address   string    `gorm:"type:varchar(255);not null" json:"address"`
	IsDefault bool      `gorm:"default:false" json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (UserAddress) TableName() string { return "user_addresses" }

type OrderLog struct {
	ID        uint   `gorm:"primarykey"`
	OrderNo   string `gorm:"index"`
	Action    string // ordered/paid/confirmed/shipped/completed/cancelled
	CreatedAt time.Time
}

func (OrderLog) TableName() string { return "order_logs" }

// InitDB 初始化数据库连接
func InitDB() (*gorm.DB, error) {
	// 数据库连接信息
	dsn := "root:123456@tcp(127.0.0.1:3306)/sheji?charset=utf8mb4&parseTime=True&loc=Local"

	// 连接数据库
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info), // 打印SQL日志
	})
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	return db, nil
}

// AutoMigrate 自动建表
func AutoMigrate(db *gorm.DB) error {
	// 自动迁移所有表
	err := db.AutoMigrate(
		&Product{},
		&PriceHistory{},
		&Review{},
		&Category{},
		&ProductCategory{},
		&User{},
		&ViewCount{},
		&ReviewLike{},
		&KeywordStat{},
		&KeywordDaily{},
		&CartItem{},
		&Order{},
		&UserAddress{},
		&ChatSession{},
		&ChatMessage{},
		&OrderLog{},
		&ProductAudit{},
	)
	if err != nil {
		return fmt.Errorf("建表失败: %w", err)
	}

	fmt.Println("所有表创建成功！")
	return nil
}
