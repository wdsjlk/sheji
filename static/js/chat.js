// static/js/chat.js

function formatChatTime(timeStr, detailed = false) {
    if (!timeStr) return '';
    const date = new Date(timeStr);

    if (detailed) {
        return date.getFullYear() + '-' +
            String(date.getMonth() + 1).padStart(2, '0') + '-' +
            String(date.getDate()).padStart(2, '0') + ' ' +
            String(date.getHours()).padStart(2, '0') + ':' +
            String(date.getMinutes()).padStart(2, '0') + ':' +
            String(date.getSeconds()).padStart(2, '0');
    }

    const now = new Date();
    const diffMs = now - date;
    const diffMin = Math.floor(diffMs / 60000);
    const diffHour = Math.floor(diffMs / 3600000);
    const diffDay = Math.floor(diffMs / 86400000);

    if (diffMin < 1) return '刚刚';
    if (diffMin < 60) return diffMin + '分钟前';
    if (diffHour < 24) return date.toTimeString().substring(0, 5);
    if (diffDay < 7) return diffDay + '天前';
    if (date.getFullYear() === now.getFullYear()) return (date.getMonth() + 1) + '/' + date.getDate();
    return date.getFullYear() + '/' + (date.getMonth() + 1) + '/' + date.getDate();
}

function toggleTime(el, timeStr) {
    const isDetailed = el.getAttribute('data-detailed') === '1';
    if (isDetailed) {
        el.textContent = formatChatTime(timeStr);
        el.setAttribute('data-detailed', '0');
    } else {
        el.textContent = formatChatTime(timeStr, true);
        el.setAttribute('data-detailed', '1');
    }
}

class ChatWidget {
    constructor() {
        this.activeSession = null;
        this.currentUserId = 0;
        this.ws = null;
        this.sessionListCallback = null;
        this.pendingReconnect = false;
        this.unreadCallback = null;
        this.init();
    }

    async init() {
        try {
            const r = await fetch('/api/user'), d = await r.json();
            if (d.success) this.currentUserId = d.data.id;
        } catch (e) {
        }
        this.connectWS();
    }

    connectWS() {
        if (this.ws && this.ws.readyState === WebSocket.OPEN) return;
        const proto = location.protocol === 'https:' ? 'wss' : 'ws';
        this.ws = new WebSocket(`${proto}://${location.host}/api/chat/ws`);
        this.ws.onopen = () => {
            console.log('WS连接成功');
            if (this.pendingReconnect) {
                this.loadSessions();
                this.pendingReconnect = false;
            }
        };
        this.ws.onmessage = (e) => {
            const msg = JSON.parse(e.data);
            if (msg.type === 'new_message') {
                if (this.activeSession && this.activeSession.id === msg.session_id) {
                    this.loadMessages(msg.session_id, true);
                }
                this.loadSessions();
            } else if (msg.type === 'unread_update') {
                this.loadSessions();
                if (this.unreadCallback) this.unreadCallback(msg.unread);
            }

        };

        this
            .ws
            .onclose = () => {
            console.log('WS断开，3秒后重连');
            setTimeout(() => {
                this.pendingReconnect = true;
                this.connectWS();
            }, 3000);
        };
    }

    async openChat(targetUserId, productUid = '') {
        const res = await fetch('/api/chat/session', {
            method: 'POST', headers: {'Content-Type': 'application/json'},
            body: JSON.stringify({target_user_id: targetUserId, product_uid: productUid})
        });
        const data = await res.json();
        if (!data.success) return;
        this.activeSession = data.session;
        this.showChatWindow(data.session, data.other_name || '聊天');

        this.loadMessages(data.session.id, false);
        setTimeout(() => this.loadSessions(), 500); // 等标记已读后再刷新列表
    }


    showChatWindow(session, title) {
        this.isAdminChat = title.includes('管理员');
        const old = document.querySelector('.chat-window');
        if (old) old.remove();
        const w = document.createElement('div');
        w.className = 'chat-window';
        w.style.cssText = 'position:fixed;bottom:0;right:20px;width:400px;height:520px;background:var(--bg-card,white);border-radius:16px 16px 0 0;box-shadow:0 5px 30px rgba(0,0,0,0.2);display:flex;flex-direction:column;z-index:10000;';
        w.innerHTML = `
        <div class="chat-header" style="padding:10px 16px;border-bottom:1px solid var(--border-color,#eee);display:flex;justify-content:space-between;align-items:center;flex-shrink:0;cursor:move;user-select:none;">
            <span style="font-weight:bold;font-size:14px;pointer-events:none;">💬 ${esc(title)}</span>
            <button onclick="event.stopPropagation();this.closest('.chat-window').remove();window.chatWidget.activeSession=null;" style="background:none;border:none;font-size:18px;cursor:pointer;color:var(--text-primary);">✕</button>
        </div>
        <div class="chat-msgs" style="flex:1;overflow-y:auto;padding:10px;background:var(--bg-primary,#f5f5f5);"></div>
        <div style="padding:4px 8px 0;display:flex;gap:4px;">
            <label style="cursor:pointer;font-size:16px;">📷<input type="file" accept="image/*" hidden onchange="window.chatWidget.uploadFile(this,'image')"></label>
            <label style="cursor:pointer;font-size:16px;">🎬<input type="file" accept="video/*" hidden onchange="window.chatWidget.uploadFile(this,'video')"></label>
            <label style="cursor:pointer;font-size:16px;">📎<input type="file" hidden onchange="window.chatWidget.uploadFile(this,'file')"></label>
        </div>
        <div style="padding:8px;border-top:1px solid var(--border-color,#eee);display:flex;gap:8px;flex-shrink:0;">
            <input class="chat-input" placeholder="输入消息..." style="flex:1;padding:8px 12px;border:1px solid var(--border-color,#ddd);border-radius:20px;outline:none;background:var(--input-bg);color:var(--text-primary);font-size:13px;">
            <button class="chat-send-btn" style="padding:8px;background:#667eea;color:#fff;border:none;border-radius:50%;width:36px;height:36px;cursor:pointer;display:flex;align-items:center;justify-content:center;">➤</button>
        </div>`;
        document.body.appendChild(w);

        // 获取消息容器
        const msgContainer = w.querySelector('.chat-msgs');

        // 滚动加载更多
        msgContainer.addEventListener('scroll', () => {
            if (msgContainer.scrollTop < 50) {
                this.loadMessages(session.id, false, true);
            }
        });

        // 拖动逻辑
        const header = w.querySelector('.chat-header');
        let dragging = false, startX, startY, startLeft, startTop;
        header.onmousedown = function (e) {
            dragging = true;
            startX = e.clientX;
            startY = e.clientY;
            startLeft = w.offsetLeft;
            startTop = w.offsetTop;
            document.body.style.userSelect = 'none';
        };
        document.onmousemove = function (e) {
            if (!dragging) return;
            w.style.right = 'auto';
            w.style.bottom = 'auto';
            w.style.left = (startLeft + e.clientX - startX) + 'px';
            w.style.top = (startTop + e.clientY - startY) + 'px';
        };
        document.onmouseup = function () {
            dragging = false;
            document.body.style.userSelect = '';
        };

        // 发送逻辑
        const input = w.querySelector('.chat-input'), btn = w.querySelector('.chat-send-btn');
        const send = () => {
            const c = input.value.trim();
            if (!c) return;
            this.sendMessage(c, this.isAdminChat);
            input.value = '';
        };
        btn.onclick = send;
        input.onkeydown = e => {
            if (e.key === 'Enter') send();
        };
    }

    async loadMessages(sessionId, scrollToBottom, append = false) {
        const url = append && this.oldestMsgId ?
            `/api/chat/messages/${sessionId}?before=${this.oldestMsgId}` :
            `/api/chat/messages/${sessionId}`;

        const res = await fetch(url), data = await res.json();
        if (!data.success) return;

        if (data.data.length > 0 && !append) {
            this.oldestMsgId = data.data[0].id;
        }

        const container = document.querySelector('.chat-msgs');
        if (!container) return;

        const wasAtBottom = container.scrollHeight - container.scrollTop - container.clientHeight < 60;
        const oldHeight = container.scrollHeight;

        // 生成消息HTML
        const msgsHtml = data.data.map(m => {
            const isMine = m.sender_id === this.currentUserId;
            return `<div style="margin-bottom:6px;display:flex;flex-direction:column;align-items:${isMine ? 'flex-end' : 'flex-start'};">
            <div style="max-width:75%;padding:8px 12px;border-radius:${isMine ? '16px 16px 4px 16px' : '16px 16px 16px 4px'};font-size:13px;background:${isMine ? '#667eea' : 'var(--bg-card,white)'};color:${isMine ? '#fff' : 'var(--text-primary)'};box-shadow:0 1px 2px rgba(0,0,0,0.05);word-break:break-word;">${this.renderContent(m.content)}</div>
            <div style="font-size:10px;color:var(--text-secondary,#999);margin-top:2px;">
    <span style="cursor:pointer;" onclick="toggleTime(this,'${m.created_at}')">${formatChatTime(m.created_at)}</span>
    ${isMine ? (m.is_read ? ' ✓✓' : ' ✓') : ''}
</div>
        </div>`;
        }).join('');

        if (append) {
            container.insertAdjacentHTML('afterbegin', msgsHtml);
            container.scrollTop = container.scrollHeight - oldHeight;
        } else {
            container.innerHTML = msgsHtml;
            if (scrollToBottom || wasAtBottom) container.scrollTop = container.scrollHeight;
        }
    }

    renderContent(content) {
        if (!content) return '';
        if (content.startsWith('[图片]')) return `<img src="${content.substring(4)}" style="max-width:200px;border-radius:8px;cursor:pointer;" onclick="window.open('${content.substring(4)}','_blank')">`;
        if (content.startsWith('[视频]')) {
            return `<div onclick="openVideoModal('${content.substring(4)}')" style="width:200px;height:120px;background:#1a1a2e;border-radius:8px;display:flex;align-items:center;justify-content:center;cursor:pointer;">
        <div style="width:44px;height:44px;background:rgba(255,255,255,0.9);border-radius:50%;display:flex;align-items:center;justify-content:center;">▶</div>
    </div>`;
        }
        if (content.startsWith('[文件]')) {
            const parts = content.substring(4).split('|');
            const name = parts[0] || '文件';
            const fileUrl = parts[1] || '#';
            return `<a href="${fileUrl}" download="${esc(name)}" style="display:flex;align-items:center;gap:6px;color:#667eea;text-decoration:none;">
        <span>📎 ${esc(name)}</span>
    </a>`;
        }
        return esc(content);
    }

    async sendMessage(content, asAdmin = false) {
        if (!this.activeSession) return;
        const res = await fetch('/api/chat/send', {
            method: 'POST',
            headers: {'Content-Type': 'application/json'},
            body: JSON.stringify({session_id: this.activeSession.id, content, as_admin: asAdmin})
        });
        const data = await res.json();
        if (!data.success) {
            showToast(data.message || '发送失败');
            return;
        }
        this.loadMessages(this.activeSession.id, true);
    }

    async uploadFile(input, type) {
        const file = input.files[0];
        if (!file) return;
        const fd = new FormData();
        if (type === 'video') fd.append('video', file);
        else fd.append('image', file);
        const url = type === 'video' ? '/api/upload/video' : '/api/upload/image';
        const res = await fetch(url, {method: 'POST', body: fd}), data = await res.json();
        if (data.success) {
            if (type === 'image') this.sendMessage('[图片]' + data.url);
            else if (type === 'video') this.sendMessage('[视频]' + data.url);
            else this.sendMessage('[文件]' + file.name + '|' + data.url);
        }
        input.value = '';
    }

    async loadSessions() {
        if (!this.sessionListCallback) return;
        const res = await fetch('/api/chat/sessions'), data = await res.json();
        if (data.success) this.sessionListCallback(data.data);
    }

    async pinSession(id) {
        await fetch(`/api/chat/session/${id}/pin`, {method: 'POST'});
        this.loadSessions();
    }

    async deleteSession(id) {
        await fetch(`/api/chat/session/${id}`, {method: 'DELETE'});
        this.loadSessions();
    }

    onSessionsLoaded(cb) {
        this.sessionListCallback = cb;
    }
}

window.chatWidget = new ChatWidget();

function openChatWithUser(userId, productUid) {
    window.chatWidget.openChat(userId, productUid);
}


function openVideoModal(url) {
    const o = document.createElement('div');
    o.style.cssText = 'position:fixed;top:0;left:0;width:100%;height:100%;background:rgba(0,0,0,0.85);display:flex;justify-content:center;align-items:center;z-index:10010;';
    o.innerHTML = `<div style="position:relative;max-width:90%;max-height:90%;">
        <video src="${url}" controls autoplay style="max-width:100%;max-height:90vh;border-radius:8px;"></video>
        <button onclick="this.closest('div[style*=fixed]').remove()" style="position:absolute;top:-36px;right:0;background:none;border:none;color:#fff;font-size:24px;cursor:pointer;">✕</button>
    </div>`;
    o.addEventListener('click', e => {
        if (e.target === o) o.remove();
    });
    document.body.appendChild(o);
}