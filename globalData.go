// globalData.go
package main

import "sync"

var KeywordProductid = make(map[string][]string)

// 所有关键词
var Guanjiancis = make(map[string]int)

// 热门关键词
var HotGuanjiancis = make([]string, 0)

// 查看量相关全局变量在 viewcount.go 中定义

// 首页关键词列表（从数据库加载）
var HomeCategories []KeywordStat
var HomeCategoriesMu sync.RWMutex
