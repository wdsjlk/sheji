// userdb.go
package main

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type User struct {
	ID        uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Nickname  string    `gorm:"type:varchar(50);not null;comment:昵称" json:"nickname"`
	Account   string    `gorm:"type:varchar(50);uniqueIndex;not null;comment:账号" json:"account"`
	Email     string    `gorm:"type:varchar(100);uniqueIndex;not null;comment:邮箱" json:"email"`
	Password  string    `gorm:"type:varchar(255);not null;comment:密码" json:"-"`
	Role      string    `gorm:"type:varchar(20);default:user;comment:角色 user/seller/admin" json:"role"`
	IsMuted   bool      `gorm:"default:false;comment:是否禁言" json:"is_muted"`
	IsBanSell bool      `gorm:"default:false;comment:是否禁止卖东西" json:"is_ban_sell"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	IsBanBuy  bool      `gorm:"default:false" json:"is_ban_buy"` // 新增
	IsFrozen  bool      `gorm:"default:false" json:"is_frozen"`
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

// Register 用户注册
func Register(db *gorm.DB, nickname, account, email, password string) error {
	// 检查账号是否已存在
	var existingUser User
	if err := db.Where("account = ?", account).First(&existingUser).Error; err == nil {
		return fmt.Errorf("账号已存在")
	}

	// 检查邮箱是否已存在
	if err := db.Where("email = ?", email).First(&existingUser).Error; err == nil {
		return fmt.Errorf("邮箱已被注册")
	}

	// 密码加密
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败")
	}

	// 创建用户
	user := User{
		Nickname:  nickname,
		Account:   account,
		Email:     email,
		Password:  string(hashedPassword),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	return db.Create(&user).Error
}

// LoginByAccount 通过账号密码登录
func LoginByAccount(db *gorm.DB, account, password string) (*User, error) {
	var user User
	if err := db.Where("account = ?", account).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("账号不存在")
		}
		return nil, err
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, fmt.Errorf("密码错误")
	}

	return &user, nil
}

// LoginByEmail 通过邮箱密码登录
func LoginByEmail(db *gorm.DB, email, password string) (*User, error) {
	var user User
	if err := db.Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("邮箱不存在")
		}
		return nil, err
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, fmt.Errorf("密码错误")
	}

	return &user, nil
}

// GetUserByID 根据ID获取用户信息
func GetUserByID(db *gorm.DB, id uint) (*User, error) {
	var user User
	if err := db.First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}
