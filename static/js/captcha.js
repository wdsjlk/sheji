// static/js/captcha.js
class SliderCaptcha {
    constructor(options = {}) {
        this.options = {
            container: options.container || document.body,
            type: options.type || 'register',
            onSuccess: options.onSuccess || function () {
            },
            onFail: options.onFail || function () {
            },
            onClose: options.onClose || function () {
            },
            apiBase: options.apiBase || '/api/captcha'
        };

        this.isDragging = false;
        this.startX = 0;
        this.currentX = 0;
        this.trail = [];
        this.slideDistance = 0;
        this.token = '';
        this.isVerifying = false;

        this.init();
    }

    init() {
        this.createModal();
        this.bindEvents();
        this.loadCaptcha();
    }

    createModal() {
        this.overlay = document.createElement('div');
        this.overlay.className = 'captcha-overlay';
        this.overlay.style.cssText = `
            position: fixed;
            top: 0;
            left: 0;
            width: 100%;
            height: 100%;
            background: rgba(0, 0, 0, 0.5);
            display: flex;
            justify-content: center;
            align-items: center;
            z-index: 10002;
        `;

        this.container = document.createElement('div');
        this.container.className = 'captcha-container';
        this.container.style.cssText = `
            background: white;
            border-radius: 12px;
            padding: 30px;
            box-shadow: 0 10px 40px rgba(0, 0, 0, 0.3);
            min-width: 360px;
            max-width: 400px;
        `;

        this.container.innerHTML = `
            <div class="captcha-header" style="display:flex;justify-content:space-between;align-items:center;margin-bottom:20px;">
                <h3 style="margin:0;font-size:18px;color:#333;">安全验证</h3>
                <button class="captcha-close" style="background:none;border:none;font-size:24px;cursor:pointer;color:#999;">✕</button>
            </div>
            <div class="captcha-body">
                <!-- 验证码图片区域（背景图+滑块图叠加） -->
                <div class="captcha-image-wrapper" style="position:relative;width:300px;height:200px;margin:0 auto 20px;border-radius:8px;overflow:hidden;">
                    <!-- 背景图 -->
                    <img class="captcha-bg-image" src="" alt="" style="width:100%;height:100%;display:block;position:absolute;top:0;left:0;">
                    <!-- 滑块图（覆盖在背景图上，初始位置在左侧） -->
                    <img class="captcha-block-image" src="" alt="" style="width:50px;height:50px;position:absolute;top:0;left:0;z-index:10;transition:left 0.1s;">
                </div>
                
                <div class="captcha-slider-container" style="margin-bottom:15px;">
                    <div class="captcha-slider-track" style="position:relative;background:#f5f5f5;height:44px;border-radius:22px;overflow:hidden;border:1px solid #e0e0e0;">
                        <div class="captcha-slider-progress" style="position:absolute;top:0;left:0;height:100%;background:linear-gradient(135deg, #667eea80 0%, #764ba280 100%);width:0;transition:width 0.3s;"></div>
                        <div class="captcha-slider-button" style="position:absolute;top:0;left:0;width:44px;height:44px;background:linear-gradient(135deg, #667eea 0%, #764ba2 100%);border-radius:50%;cursor:pointer;display:flex;align-items:center;justify-content:center;color:white;box-shadow:0 2px 5px rgba(0,0,0,0.2);z-index:2;transition:background 0.3s;">
                            <svg viewBox="0 0 24 24" fill="currentColor" style="width:20px;height:20px;">
                                <path d="M9.29,15.88L13.17,12L9.29,8.12c-0.39-0.39-0.39-1.02,0-1.41s1.02-0.39,1.41,0l4.59,4.59c0.39,0.39,0.39,1.02,0,1.41 l-4.59,4.59c-0.39,0.39-1.02,0.39-1.41,0C8.9,16.9,8.9,16.27,9.29,15.88z"/>
                            </svg>
                        </div>
                    </div>
                    <p class="captcha-tip" style="text-align:center;color:#666;font-size:14px;margin:10px 0 0;">向右滑动滑块完成验证</p>
                </div>
            </div>
            <div class="captcha-footer" style="text-align:center;">
                <button class="captcha-refresh-btn" style="background:none;border:1px solid #e0e0e0;padding:8px 20px;border-radius:20px;cursor:pointer;color:#666;font-size:14px;">刷新验证码</button>
            </div>
        `;

        this.overlay.appendChild(this.container);
        document.body.appendChild(this.overlay);

        // 获取元素引用
        this.bgImage = this.container.querySelector('.captcha-bg-image');
        this.blockImage = this.container.querySelector('.captcha-block-image');
        this.sliderButton = this.container.querySelector('.captcha-slider-button');
        this.sliderTrack = this.container.querySelector('.captcha-slider-track');
        this.sliderProgress = this.container.querySelector('.captcha-slider-progress');
        this.captchaTip = this.container.querySelector('.captcha-tip');
        this.closeBtn = this.container.querySelector('.captcha-close');
        this.refreshBtn = this.container.querySelector('.captcha-refresh-btn');
    }

    bindEvents() {
        this.closeBtn.addEventListener('click', () => this.close());
        this.refreshBtn.addEventListener('click', () => this.loadCaptcha());

        // 鼠标事件
        this.sliderButton.addEventListener('mousedown', (e) => this.onMouseDown(e));
        document.addEventListener('mousemove', (e) => this.onMouseMove(e));
        document.addEventListener('mouseup', (e) => this.onMouseUp(e));

        // 触摸事件
        this.sliderButton.addEventListener('touchstart', (e) => {
            e.preventDefault();
            this.onMouseDown(e);
        });
        document.addEventListener('touchmove', (e) => {
            if (this.isDragging) e.preventDefault();
            this.onMouseMove(e);
        }, {passive: false});
        document.addEventListener('touchend', (e) => this.onMouseUp(e));
    }

    async loadCaptcha() {
        try {
            const response = await fetch(this.options.apiBase + '/get', {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify({type: this.options.type})
            });

            const data = await response.json();

            if (data.success) {
                this.bgImage.src = data.bg_image;
                this.blockImage.src = data.block_image;
                this.token = data.token;

                // 修改这两行，设置滑块图的垂直位置
                this.blockImage.style.top = data.y + 'px';  // 从服务器获取y坐标
                this.blockImage.style.left = '0px';

                this.resetSlider();
            } else {
                this.showError('加载验证码失败');
            }
        } catch (error) {
            console.error('加载验证码失败:', error);
            this.showError('网络错误');
        }
    }

    onMouseDown(e) {
        if (this.isVerifying) return;

        this.isDragging = true;
        this.startX = e.type === 'touchstart' ? e.touches[0].clientX : e.clientX;
        this.trail = [0];
        this.sliderButton.style.transition = 'none';
        this.sliderProgress.style.transition = 'none';
        this.blockImage.style.transition = 'none';
    }

    onMouseMove(e) {
        if (!this.isDragging) return;

        const clientX = e.type === 'touchmove' ? e.touches[0].clientX : e.clientX;
        let moveX = clientX - this.startX;

        // 获取滑块可移动的最大距离
        const maxMove = this.sliderTrack.offsetWidth - this.sliderButton.offsetWidth;
        moveX = Math.max(0, Math.min(moveX, maxMove));

        // 移动滑块按钮
        this.sliderButton.style.transform = `translateX(${moveX}px)`;
        this.sliderProgress.style.width = `${moveX}px`;

        // 移动滑块图（按比例映射到图片宽度）
        const imageWidth = 300; // 图片显示宽度
        const blockWidth = 50;
        const maxBlockMove = imageWidth - blockWidth;
        const blockMove = (moveX / maxMove) * maxBlockMove;
        this.blockImage.style.left = `${blockMove}px`;

        // 记录轨迹
        this.trail.push(moveX);
        this.slideDistance = Math.round(blockMove);
    }

    async onMouseUp(e) {
        if (!this.isDragging) return;

        this.isDragging = false;
        this.isVerifying = true;

        // 添加回弹动画
        this.sliderButton.style.transition = 'all 0.3s';
        this.sliderProgress.style.transition = 'all 0.3s';
        this.blockImage.style.transition = 'all 0.3s';

        if (this.slideDistance < 5) {
            this.resetSlider();
            this.isVerifying = false;
            return;
        }

        // 发送验证请求
        await this.verify();
    }

    async verify() {
        try {
            console.log('验证参数:', {
                token: this.token,
                distance: this.slideDistance,
                trail: this.trail,
                type: this.options.type
            });

            const response = await fetch(this.options.apiBase + '/verify', {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify({
                    token: this.token,
                    distance: this.slideDistance,
                    trail: this.trail,
                    type: this.options.type
                })
            });

            const data = await response.json();
            console.log('验证结果:', data);

            if (data.success) {
                this.showSuccess();
            } else {
                this.showFailure();
            }
        } catch (error) {
            console.error('验证失败:', error);
            this.showFailure();
        }
    }

    showSuccess() {
        this.captchaTip.textContent = '✓ 验证成功';
        this.captchaTip.style.color = '#4caf50';
        this.sliderButton.style.background = '#4caf50';

        setTimeout(() => {
            this.options.onSuccess();
            this.close();
        }, 300);
    }

    showFailure() {
        this.captchaTip.textContent = '✗ 验证失败，请重试';
        this.captchaTip.style.color = '#f44336';
        this.sliderButton.style.background = '#f44336';

        setTimeout(() => {
            this.resetSlider();
            this.loadCaptcha();
            this.isVerifying = false;
        }, 1000);
    }

    resetSlider() {
        this.sliderButton.style.transform = 'translateX(0)';
        this.sliderProgress.style.width = '0';
        this.blockImage.style.left = '0px';
        // 不需要重置 top，保持原来的y坐标
        this.captchaTip.textContent = '向右滑动滑块完成验证';
        this.captchaTip.style.color = '#666';
        this.sliderButton.style.background = 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)';
        this.slideDistance = 0;
        this.trail = [];
        this.isVerifying = false;
    }

    showError(message) {
        this.captchaTip.textContent = message;
        this.captchaTip.style.color = '#f44336';
    }

    close() {
        this.overlay.remove();
        this.options.onClose();
    }
}

// 添加动画样式
const style = document.createElement('style');
style.textContent = `
    @keyframes slideDown {
        from {
            opacity: 0;
            transform: translateY(-30px);
        }
        to {
            opacity: 1;
            transform: translateY(0);
        }
    }
    
    .captcha-header {
        display: flex;
        justify-content: space-between;
        align-items: center;
        margin-bottom: 20px;
    }
    
    .captcha-header h3 {
        margin: 0;
        font-size: 18px;
        color: #333;
    }
    
    .captcha-close {
        background: none;
        border: none;
        font-size: 24px;
        cursor: pointer;
        color: #999;
        padding: 0;
        width: 30px;
        height: 30px;
        display: flex;
        align-items: center;
        justify-content: center;
        border-radius: 50%;
        transition: all 0.3s;
    }
    
    .captcha-close:hover {
        background: #f0f0f0;
        color: #333;
    }
    
    .captcha-image-container {
        position: relative;
        width: 300px;
        height: 200px;
        margin: 0 auto 20px;
        border-radius: 8px;
        overflow: hidden;
        border: 1px solid #e0e0e0;
    }
    
    .captcha-bg-image {
        width: 100%;
        height: 100%;
        display: block;
    }
    
    .captcha-slider-container {
        margin-bottom: 15px;
    }
    
    .captcha-slider-track {
        position: relative;
        background: #f5f5f5;
        height: 40px;
        border-radius: 20px;
        overflow: hidden;
        border: 1px solid #e0e0e0;
    }
    
    .captcha-slider-progress {
        position: absolute;
        top: 0;
        left: 0;
        height: 100%;
        background: linear-gradient(135deg, #667eea80 0%, #764ba280 100%);
        width: 0;
        transition: width 0.3s;
    }
    
    .captcha-slider-button {
        position: absolute;
        top: 0;
        left: 0;
        width: 40px;
        height: 40px;
        background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
        border-radius: 50%;
        cursor: pointer;
        display: flex;
        align-items: center;
        justify-content: center;
        color: white;
        box-shadow: 0 2px 5px rgba(0, 0, 0, 0.2);
        transition: transform 0.3s;
        user-select: none;
        z-index: 2;
    }
    
    .captcha-slider-button svg {
        width: 20px;
        height: 20px;
    }
    
    .captcha-tip {
        text-align: center;
        color: #666;
        font-size: 14px;
        margin: 10px 0 0;
        transition: color 0.3s;
    }
    
    .captcha-footer {
        text-align: center;
    }
    
    .captcha-refresh-btn {
        background: none;
        border: 1px solid #e0e0e0;
        padding: 8px 20px;
        border-radius: 20px;
        cursor: pointer;
        color: #666;
        font-size: 14px;
        transition: all 0.3s;
    }
    
    .captcha-refresh-btn:hover {
        background: #f5f5f5;
        border-color: #667eea;
        color: #667eea;
    }
`;
document.head.appendChild(style);