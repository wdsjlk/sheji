// viewcount.go
package main

import (
	"fmt"
	"sync"
	"time"
)

// ViewCount 商品查看量表
type ViewCount struct {
	ID        uint      `gorm:"primarykey;autoIncrement" json:"id"`
	Uid       string    `gorm:"type:varchar(64);uniqueIndex;not null;comment:商品UID" json:"uid"`
	Count     int       `gorm:"type:int;default:1;not null;comment:查看次数" json:"count"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 指定表名
func (ViewCount) TableName() string {
	return "view_counts"
}

// 查看量全局缓存
var (
	ViewCountCache   = make(map[string]int)  // key: uid, value: 查看次数
	ViewCountMu      sync.RWMutex            // 读写锁，保证并发安全
	ViewCountDirty   = make(map[string]bool) // 标记哪些uid的数据有更新，需要写回数据库
	ViewCountDirtyMu sync.Mutex
)

// LoadViewCounts 从数据库加载所有查看量到全局缓存
func LoadViewCounts() error {
	var viewCounts []ViewCount
	result := db.Find(&viewCounts)
	if result.Error != nil {
		return fmt.Errorf("加载查看量失败: %w", result.Error)
	}

	ViewCountMu.Lock()
	defer ViewCountMu.Unlock()

	for _, vc := range viewCounts {
		ViewCountCache[vc.Uid] = vc.Count
	}

	fmt.Printf("已加载 %d 条查看量记录\n", len(viewCounts))
	return nil
}

// FlushViewCountsToDB 将脏数据批量写回数据库（定期调用）
func FlushViewCountsToDB() {
	ViewCountDirtyMu.Lock()
	dirtyUids := make([]string, 0, len(ViewCountDirty))
	for uid := range ViewCountDirty {
		dirtyUids = append(dirtyUids, uid)
	}
	ViewCountDirty = make(map[string]bool)
	ViewCountDirtyMu.Unlock()

	if len(dirtyUids) == 0 {
		return
	}

	for _, uid := range dirtyUids {
		ViewCountMu.RLock()
		count := ViewCountCache[uid]
		ViewCountMu.RUnlock()

		// Upsert: 存在则更新，不存在则插入
		vc := ViewCount{
			Uid:   uid,
			Count: count,
		}
		result := db.Where("uid = ?", uid).Assign(ViewCount{Count: count}).FirstOrCreate(&vc)
		if result.Error != nil {
			fmt.Printf("写回查看量失败 uid=%s: %v\n", uid, result.Error)
		}
	}

	fmt.Printf("已写回 %d 条查看量记录\n", len(dirtyUids))
}

// GetTotalViewCountRecords 获取有查看量记录的商品总数
func GetTotalViewCountRecords() int {
	ViewCountMu.RLock()
	defer ViewCountMu.RUnlock()
	return len(ViewCountCache)
}
