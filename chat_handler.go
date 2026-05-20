// chat_handler.go
package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type ChatSession struct {
	ID         uint       `gorm:"primarykey" json:"id"`
	User1ID    uint       `gorm:"index" json:"user1_id"`
	User2ID    uint       `gorm:"index" json:"user2_id"`
	ProductUID string     `json:"product_uid"`
	IsPinned   bool       `gorm:"default:false" json:"is_pinned"`
	PinnedAt   *time.Time `json:"pinned_at"`
	LastMsgAt  time.Time  `json:"last_msg_at"`
	LastMsg    string     `gorm:"type:varchar(200)" json:"last_msg"`
	CreatedAt  time.Time  `json:"created_at"`
}
type ChatMessage struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	SessionID uint      `gorm:"index" json:"session_id"`
	SenderID  uint      `json:"sender_id"`
	Content   string    `gorm:"type:text" json:"content"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

func (ChatSession) TableName() string { return "chat_sessions" }
func (ChatMessage) TableName() string { return "chat_messages" }

// WebSocket 连接管理
var wsConns = make(map[uint]*websocket.Conn)
var wsMu sync.RWMutex

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

func ChatWebSocket(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	if user == nil {
		return
	}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	wsMu.Lock()
	wsConns[user.ID] = conn
	wsMu.Unlock()

	defer func() {
		wsMu.Lock()
		delete(wsConns, user.ID)
		wsMu.Unlock()
		conn.Close()
	}()

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

func pushToUser(userID uint, msg interface{}) {
	wsMu.RLock()
	conn, ok := wsConns[userID]
	wsMu.RUnlock()
	if !ok {
		return
	}
	data, _ := json.Marshal(msg)
	conn.WriteMessage(websocket.TextMessage, data)
}

// 会话列表
func GetChatSessions(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	var sessions []ChatSession
	db.Where("user1_id = ? OR user2_id = ?", user.ID, user.ID).Order("is_pinned DESC, last_msg_at DESC").Find(&sessions)

	type SessionResp struct {
		ChatSession
		OtherUserID   uint   `json:"other_user_id"`
		OtherUserName string `json:"other_user_name"`
		OtherAccount  string `json:"other_account"`
		UnreadCount   int    `json:"unread_count"`
	}
	result := make([]SessionResp, 0, len(sessions))
	for _, s := range sessions {
		otherID := s.User1ID
		if otherID == user.ID {
			otherID = s.User2ID
		}
		var otherUser User
		if otherID == 0 {
			otherUser = User{Nickname: "管理员", Account: "admin"}
		} else {
			db.First(&otherUser, otherID)
		}
		var unread int64
		db.Model(&ChatMessage{}).Where("session_id = ? AND sender_id != ? AND is_read = ?", s.ID, user.ID, false).Count(&unread)
		result = append(result, SessionResp{ChatSession: s, OtherUserID: otherID, OtherUserName: otherUser.Nickname, OtherAccount: otherUser.Account, UnreadCount: 0})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func CreateChatSession(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	var req struct {
		TargetUserID uint   `json:"target_user_id"`
		ProductUID   string `json:"product_uid"`
		AsAdmin      bool   `json:"as_admin"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false})
		return
	}

	user1ID := user.ID
	if req.AsAdmin {
		user1ID = 0
	}

	var session ChatSession
	db.Where("(user1_id = ? AND user2_id = ?) OR (user1_id = ? AND user2_id = ?)", user1ID, req.TargetUserID, req.TargetUserID, user1ID).First(&session)
	if session.ID == 0 {
		session = ChatSession{User1ID: user1ID, User2ID: req.TargetUserID, ProductUID: req.ProductUID, LastMsgAt: time.Now()}
		db.Create(&session)
	}

	var otherUser User
	if session.User1ID == user1ID {
		db.First(&otherUser, session.User2ID)
	} else {
		db.First(&otherUser, session.User1ID)
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "session": session, "other_name": otherUser.Nickname})
}

func GetChatMessages(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	sessionID := c.Param("id")

	type MsgResp struct {
		ChatMessage
		IsMine bool `json:"is_mine"`
	}

	// 检查权限
	var session ChatSession
	db.Where("id = ? AND (user1_id = ? OR user2_id = ?)", sessionID, user.ID, user.ID).First(&session)
	if session.ID == 0 && user.Role == "admin" {
		db.Where("id = ? AND (user1_id = 0 OR user2_id = 0)", sessionID).First(&session)
	}
	if session.ID == 0 {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": []MsgResp{}})
		return
	}

	// 分页参数：每次取50条，before为0表示最新
	beforeID := c.DefaultQuery("before", "0")
	limit := 50

	var messages []ChatMessage
	query := db.Where("session_id = ?", sessionID).Order("created_at DESC").Limit(limit)
	if beforeID != "0" {
		query = query.Where("id < ?", beforeID)
	}
	query.Find(&messages)

	// 反转回正序
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}

	// 标记已读
	db.Model(&ChatMessage{}).Where("session_id = ? AND sender_id != ? AND is_read = ?", sessionID, user.ID, false).Update("is_read", true)

	// 判断是否还有更多
	hasMore := len(messages) == limit

	result := make([]MsgResp, 0, len(messages))
	for _, m := range messages {
		result = append(result, MsgResp{ChatMessage: m, IsMine: m.SenderID == user.ID})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result, "has_more": hasMore})
}

func GetAdminChatSessions(c *gin.Context) {
	var sessions []ChatSession
	db.Where("user1_id = 0 OR user2_id = 0").Order("is_pinned DESC, last_msg_at DESC").Find(&sessions)

	type SessionResp struct {
		ChatSession
		OtherUserID   uint   `json:"other_user_id"`
		OtherUserName string `json:"other_user_name"`
		OtherAccount  string `json:"other_account"`
		UnreadCount   int    `json:"unread_count"`
	}
	result := make([]SessionResp, 0, len(sessions))
	for _, s := range sessions {
		otherID := s.User1ID
		if otherID == 0 {
			otherID = s.User2ID
		}
		var otherUser User
		if otherID == 0 {
			otherUser = User{Nickname: "管理员", Account: "admin"}
		} else {
			db.First(&otherUser, otherID)
		}
		var unread int64
		db.Model(&ChatMessage{}).Where("session_id = ? AND sender_id != 0 AND is_read = ?", s.ID, false).Count(&unread)
		result = append(result, SessionResp{ChatSession: s, OtherUserID: otherID, OtherUserName: otherUser.Nickname, OtherAccount: otherUser.Account, UnreadCount: 0})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func SendChatMessage(c *gin.Context) {
	user, _ := GetUserFromSession(c)

	if user.IsMuted {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "您已被禁言"})
		return
	}

	var req struct {
		SessionID uint   `json:"session_id"`
		Content   string `json:"content"`
		AsAdmin   bool   `json:"as_admin"` // 加这行
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false})
		return
	}
	senderID := user.ID
	if req.AsAdmin {
		senderID = 0
	}
	msg := ChatMessage{SessionID: req.SessionID, SenderID: senderID, Content: req.Content}
	db.Create(&msg)

	// 更新会话
	summary := req.Content
	if strings.HasPrefix(summary, "[图片]") {
		summary = "📷 图片"
	} else if strings.HasPrefix(summary, "[视频]") {
		summary = "🎬 视频"
	} else if strings.HasPrefix(summary, "[文件]") {
		summary = "📎 文件"
	}
	if len(summary) > 100 {
		summary = summary[:100]
	}
	db.Model(&ChatSession{}).Where("id = ?", req.SessionID).Updates(map[string]interface{}{"last_msg": summary, "last_msg_at": time.Now()})

	// 推送给对方
	var session ChatSession
	db.First(&session, req.SessionID)
	otherID := session.User1ID
	if otherID == user.ID {
		otherID = session.User2ID
	}
	// 推送给对方新消息
	pushToUser(otherID, map[string]interface{}{"type": "new_message", "session_id": req.SessionID})

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func TogglePinSession(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	sessionID := c.Param("id")
	var s ChatSession
	if err := db.Where("id = ? AND (user1_id = ? OR user2_id = ?)", sessionID, user.ID, user.ID).First(&s).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false})
		return
	}
	now := time.Now()
	if s.IsPinned {
		db.Model(&s).Updates(map[string]interface{}{"is_pinned": false, "pinned_at": nil})
	} else {
		db.Model(&s).Updates(map[string]interface{}{"is_pinned": true, "pinned_at": now})
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func DeleteChatSession(c *gin.Context) {
	user, _ := GetUserFromSession(c)
	sessionID := c.Param("id")
	db.Where("id = ? AND (user1_id = ? OR user2_id = ?)", sessionID, user.ID, user.ID).Delete(&ChatSession{})
	db.Where("session_id = ?", sessionID).Delete(&ChatMessage{})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func GetAdminID(c *gin.Context) {
	var admin User
	db.Where("role = ?", "admin").First(&admin)
	c.JSON(http.StatusOK, gin.H{"admin_id": admin.ID})
}
