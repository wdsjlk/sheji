package main

import (
	"sort"
	"sync"
	"time"
)

// 定期更新 HotGuanjiancis
func updateHotKeywords() {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()

	// 类型定义
	type kv struct {
		Key   string
		Value int
	}

	// 将 map 转为切片
	kvSlice := make([]kv, 0, len(Guanjiancis))
	for k, v := range Guanjiancis {
		// 过滤掉 key 太长的（超过20个字符）
		if len(k) <= 20 {
			kvSlice = append(kvSlice, kv{Key: k, Value: v})
		}
	}

	// 按 value 降序排序
	sort.Slice(kvSlice, func(i, j int) bool {
		return kvSlice[i].Value > kvSlice[j].Value
	})

	// 取前10个
	HotGuanjiancis = make([]string, 0)
	for i := 0; i < 10 && i < len(kvSlice); i++ {
		HotGuanjiancis = append(HotGuanjiancis, kvSlice[i].Key)
	}
}

// StartHotKeywordsUpdater 启动定时任务
func StartHotKeywordsUpdater() {
	for {
		updateHotKeywords()
		time.Sleep(1 * time.Hour)
	}
}
