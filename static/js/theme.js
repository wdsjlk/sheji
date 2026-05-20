// static/js/theme.js
// 主题管理模块 - 白天/黑夜模式切换

class ThemeManager {
    constructor() {
        this.theme = localStorage.getItem('theme') || 'light';
        this.button = null;
        this.isDragging = false;
        this.dragStartX = 0;
        this.dragStartY = 0;
        this.buttonStartX = 0;
        this.buttonStartY = 0;
        this.wasDragged = false;
        this.isHovering = false;
        this.autoHideTimer = null;

        // 等DOM加载完再初始化按钮
        if (document.readyState === 'loading') {
            document.addEventListener('DOMContentLoaded', () => this.init());
        } else {
            this.init();
        }
    }

    init() {
        this.applyTheme();
        this.createToggleButton();

        window.addEventListener('resize', () => {
            this.keepButtonInBounds();
        });

        console.log('ThemeManager 初始化完成，当前主题:', this.theme);
        console.log('按钮元素:', this.button);
    }

    toggle() {
        if (this.wasDragged) return;

        this.theme = this.theme === 'light' ? 'dark' : 'light';
        localStorage.setItem('theme', this.theme);
        this.applyTheme();
        this.updateButtonIcon();

        window.dispatchEvent(new CustomEvent('themeChange', {
            detail: { theme: this.theme }
        }));

        console.log('主题切换为:', this.theme);
    }

    applyTheme() {
        const root = document.documentElement;

        if (this.theme === 'dark') {
            root.setAttribute('data-theme', 'dark');
            root.style.setProperty('--bg-primary', '#0a0a1a');
            root.style.setProperty('--bg-secondary', '#1a1a2e');
            root.style.setProperty('--bg-card', '#16213e');
            root.style.setProperty('--text-primary', '#e0e0e0');
            root.style.setProperty('--text-secondary', '#a0a0b0');
            root.style.setProperty('--border-color', '#2a2a4e');
            root.style.setProperty('--header-bg', 'linear-gradient(135deg, #0f0c29, #302b63, #24243e)');
            root.style.setProperty('--input-bg', '#1a1a2e');
            root.style.setProperty('--input-border', '#3a3a5e');
            root.style.setProperty('--shadow-color', 'rgba(0, 0, 0, 0.4)');
            root.style.setProperty('--hover-bg', '#2a2a4e');
            document.body.style.backgroundColor = '#0a0a1a';
        } else {
            root.setAttribute('data-theme', 'light');
            root.style.setProperty('--bg-primary', '#f5f5f5');
            root.style.setProperty('--bg-secondary', '#ffffff');
            root.style.setProperty('--bg-card', '#ffffff');
            root.style.setProperty('--text-primary', '#333333');
            root.style.setProperty('--text-secondary', '#666666');
            root.style.setProperty('--border-color', '#e0e0e0');
            root.style.setProperty('--header-bg', 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)');
            root.style.setProperty('--input-bg', '#fafafa');
            root.style.setProperty('--input-border', '#e0e0e0');
            root.style.setProperty('--shadow-color', 'rgba(0, 0, 0, 0.08)');
            root.style.setProperty('--hover-bg', '#f0f0f0');
            document.body.style.backgroundColor = '#f5f5f5';
        }
    }

    createToggleButton() {
        // 先移除旧按钮
        const oldBtn = document.getElementById('themeToggleBtn');
        if (oldBtn) oldBtn.remove();

        // 创建按钮
        this.button = document.createElement('div');
        this.button.id = 'themeToggleBtn';
        this.button.textContent = this.theme === 'light' ? '🌙' : '☀️';
        this.button.title = this.theme === 'light' ? '切换黑夜模式' : '切换白天模式';

        // 直接设置样式，确保可见
        this.button.style.cssText = `
            position: fixed !important;
            z-index: 99999 !important;
            width: 50px !important;
            height: 50px !important;
            border-radius: 50% !important;
            background: #667eea !important;
            color: white !important;
            font-size: 24px !important;
            display: flex !important;
            align-items: center !important;
            justify-content: center !important;
            cursor: pointer !important;
            user-select: none !important;
            border: 2px solid white !important;
            box-shadow: 0 4px 15px rgba(0,0,0,0.3) !important;
            right: 0px !important;
            top: 50% !important;
            transform: translateX(38px) !important;
            transition: transform 0.3s ease !important;
            pointer-events: auto !important;
        `;

        // 绑定事件
        this.button.addEventListener('mouseenter', () => {
            this.isHovering = true;
            this.button.style.transform = 'translateX(0px)';
            if (this.autoHideTimer) {
                clearTimeout(this.autoHideTimer);
                this.autoHideTimer = null;
            }
        });

        this.button.addEventListener('mouseleave', () => {
            this.isHovering = false;
            this.startAutoHide();
        });

        // 拖动事件
        this.button.addEventListener('mousedown', (e) => {
            this.wasDragged = false;
            this.isDragging = true;
            this.dragStartX = e.clientX;
            this.dragStartY = e.clientY;
            const rect = this.button.getBoundingClientRect();
            this.buttonStartX = rect.left;
            this.buttonStartY = rect.top;
            this.button.style.transition = 'none';
            this.button.style.transform = 'translateX(0px)';
            e.preventDefault();
        });

        document.addEventListener('mousemove', (e) => {
            if (!this.isDragging) return;
            const dx = e.clientX - this.dragStartX;
            const dy = e.clientY - this.dragStartY;
            if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
                this.wasDragged = true;
            }
            let left = this.buttonStartX + dx;
            let top = this.buttonStartY + dy;
            left = Math.max(0, Math.min(left, window.innerWidth - 50));
            top = Math.max(0, Math.min(top, window.innerHeight - 50));
            this.button.style.left = left + 'px';
            this.button.style.top = top + 'px';
            this.button.style.right = 'auto';
        });

        document.addEventListener('mouseup', () => {
            if (!this.isDragging) return;
            this.isDragging = false;
            this.button.style.transition = 'transform 0.3s ease';
            if (!this.wasDragged) {
                this.toggle();
            }
            this.startAutoHide();
        });

        document.body.appendChild(this.button);
        console.log('主题按钮已创建并添加到body');
    }

    startAutoHide() {
        if (this.autoHideTimer) clearTimeout(this.autoHideTimer);
        this.autoHideTimer = setTimeout(() => {
            if (!this.isHovering && !this.isDragging) {
                const rect = this.button.getBoundingClientRect();
                const centerX = rect.left + rect.width / 2;
                const btnSize = 50;

                if (centerX < window.innerWidth / 2) {
                    this.button.style.left = '0px';
                    this.button.style.right = 'auto';
                    this.button.style.transform = 'translateX(-38px)';
                } else {
                    this.button.style.right = '0px';
                    this.button.style.left = 'auto';
                    this.button.style.transform = 'translateX(38px)';
                }
            }
        }, 1000);
    }

    updateButtonIcon() {
        if (this.button) {
            this.button.textContent = this.theme === 'light' ? '🌙' : '☀️';
            this.button.title = this.theme === 'light' ? '切换黑夜模式' : '切换白天模式';
        }
    }

    keepButtonInBounds() {
        if (!this.button) return;
        const rect = this.button.getBoundingClientRect();
        if (rect.left < 0) this.button.style.left = '0px';
        if (rect.top < 0) this.button.style.top = '0px';
        if (rect.right > window.innerWidth) {
            this.button.style.left = (window.innerWidth - 50) + 'px';
            this.button.style.right = 'auto';
        }
        if (rect.bottom > window.innerHeight) {
            this.button.style.top = (window.innerHeight - 50) + 'px';
        }
    }

    getTheme() {
        return this.theme;
    }
}

// 初始化
window.themeManager = new ThemeManager();