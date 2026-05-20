// static/js/background.js
// 动态背景系统 - 白天粒子网络 + 黑夜星空流星

class DynamicBackground {
    constructor() {
        this.canvas = null;
        this.ctx = null;
        this.particles = [];
        this.stars = [];
        this.shootingStars = [];
        this.mouse = {x: -1000, y: -1000};
        this.animationId = null;
        this.theme = window.themeManager ? window.themeManager.getTheme() : 'light';

        // 跟踪被鼠标触碰的星星
        this.touchedStars = new Set();

        this.init();
    }

    init() {
        this.createCanvas();

        window.addEventListener('themeChange', (e) => {
            this.theme = e.detail.theme;
            this.resetParticles();
        });

        document.addEventListener('mousemove', (e) => {
            this.mouse.x = e.clientX;
            this.mouse.y = e.clientY;

            // 检测鼠标是否触碰到星星（黑夜模式）
            if (this.theme === 'dark') {
                this.checkMouseTouchStars();
            }
        });

        window.addEventListener('resize', () => {
            this.resizeCanvas();
        });

        this.animate();
    }

    createCanvas() {
        this.canvas = document.createElement('canvas');
        this.canvas.id = 'dynamicBackground';
        this.canvas.style.cssText = `
            position: fixed;
            top: 0;
            left: 0;
            width: 100%;
            height: 100%;
            z-index: -1;
            pointer-events: none;
        `;
        document.body.insertBefore(this.canvas, document.body.firstChild);
        this.ctx = this.canvas.getContext('2d');
        this.resizeCanvas();
    }

    resizeCanvas() {
        this.canvas.width = window.innerWidth;
        this.canvas.height = window.innerHeight;
        this.resetParticles();
    }

    resetParticles() {
        if (this.theme === 'dark') {
            this.initStars();
        } else {
            this.initParticles();
        }
    }

    // ========== 白天模式：粒子连线网络 ==========
    initParticles() {
        const count = Math.floor((window.innerWidth * window.innerHeight) / 15000);
        this.particles = [];

        for (let i = 0; i < count; i++) {
            this.particles.push({
                x: Math.random() * this.canvas.width,
                y: Math.random() * this.canvas.height,
                vx: (Math.random() - 0.5) * 0.8,
                vy: (Math.random() - 0.5) * 0.8,
                radius: Math.random() * 2.5 + 1.5,
                color: this.getRandomLightColor()
            });
        }
    }

    getRandomLightColor() {
        const colors = [
            'rgba(102, 126, 234, 0.8)',
            'rgba(118, 75, 162, 0.8)',
            'rgba(102, 126, 234, 0.6)',
            'rgba(150, 140, 230, 0.7)',
            'rgba(180, 160, 240, 0.6)',
        ];
        return colors[Math.floor(Math.random() * colors.length)];
    }

    drawParticles() {
        this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);

        for (let i = 0; i < this.particles.length; i++) {
            const p = this.particles[i];

            p.x += p.vx;
            p.y += p.vy;

            if (p.x < 0 || p.x > this.canvas.width) p.vx *= -1;
            if (p.y < 0 || p.y > this.canvas.height) p.vy *= -1;

            const dx = this.mouse.x - p.x;
            const dy = this.mouse.y - p.y;
            const dist = Math.sqrt(dx * dx + dy * dy);

            if (dist < 150) {
                const force = (150 - dist) / 150;
                p.x += dx * force * 0.03;
                p.y += dy * force * 0.03;
            }

            this.ctx.beginPath();
            this.ctx.arc(p.x, p.y, p.radius, 0, Math.PI * 2);
            this.ctx.fillStyle = p.color;
            this.ctx.fill();

            for (let j = i + 1; j < this.particles.length; j++) {
                const p2 = this.particles[j];
                const dx2 = p.x - p2.x;
                const dy2 = p.y - p2.y;
                const dist2 = Math.sqrt(dx2 * dx2 + dy2 * dy2);

                if (dist2 < 120) {
                    const opacity = (120 - dist2) / 120 * 0.4;
                    this.ctx.beginPath();
                    this.ctx.moveTo(p.x, p.y);
                    this.ctx.lineTo(p2.x, p2.y);
                    this.ctx.strokeStyle = `rgba(102, 126, 234, ${opacity})`;
                    this.ctx.lineWidth = 0.8;
                    this.ctx.stroke();
                }
            }

            const mouseDist = Math.sqrt(
                Math.pow(this.mouse.x - p.x, 2) +
                Math.pow(this.mouse.y - p.y, 2)
            );

            if (mouseDist < 150) {
                const opacity = (150 - mouseDist) / 150 * 0.6;
                this.ctx.beginPath();
                this.ctx.moveTo(p.x, p.y);
                this.ctx.lineTo(this.mouse.x, this.mouse.y);
                this.ctx.strokeStyle = `rgba(102, 126, 234, ${opacity})`;
                this.ctx.lineWidth = 1;
                this.ctx.stroke();
            }
        }
    }

    // ========== 黑夜模式：星空闪烁 + 鼠标交互流星 ==========
    initStars() {
        const count = Math.floor((window.innerWidth * window.innerHeight) / 8000);
        this.stars = [];
        this.shootingStars = [];
        this.touchedStars = new Set();

        for (let i = 0; i < count; i++) {
            this.stars.push({
                id: i,
                x: Math.random() * this.canvas.width,
                y: Math.random() * this.canvas.height,
                radius: Math.random() * 2 + 0.8,
                baseRadius: 0,
                brightness: Math.random() * Math.PI * 2, // 初始相位随机
                twinkleSpeed: Math.random() * 0.02 + 0.008, // 闪烁速度
                twinklePhase: Math.random() * Math.PI * 2,

                // 新增：生命周期状态
                state: 'alive',              // 'alive' | 'dying' | 'dead'
                lifeTime: 0,                 // 当前生命周期计时
                maxLifeTime: 300 + Math.random() * 700, // 最大生命周期（帧数，约5-16秒）
                dyingTimer: 0,               // 死亡动画计时
                dyingDuration: 30 + Math.random() * 40, // 死亡动画持续帧数（约0.5-1.2秒）
                deadTimer: 0,                // 死亡后等待重生计时
                rebornDelay: 60 + Math.random() * 180, // 重生延迟（约1-3秒）

                // 交互状态
                isFlashing: false,
                flashIntensity: 0,
                flashDecay: 0,
                isTouched: false,
                willBeDestroyed: false,
                destroyTimer: 0
            });
        }
    }

    // 检测鼠标是否触碰到星星
    checkMouseTouchStars() {
        const mouseRadius = 30;

        for (const star of this.stars) {
            // 只检测活着的星星
            if (star.state !== 'alive' || star.willBeDestroyed) continue;

            const dx = this.mouse.x - star.x;
            const dy = this.mouse.y - star.y;
            const dist = Math.sqrt(dx * dx + dy * dy);

            if (dist < mouseRadius + star.radius && !star.isTouched) {
                star.isTouched = true;
                star.isFlashing = true;
                star.flashIntensity = 1.0;
                star.flashDecay = 0.03 + Math.random() * 0.02;
                star.baseRadius = star.radius;

                // 生成经过这颗星星的流星
                this.createMeteorToStar(star);
            }
        }
    }

    // 创建一颗经过目标星星的流星（从屏幕边缘飞出）
    createMeteorToStar(targetStar) {
        // 固定流星方向：从左上到右下
        const angle = -(5 + Math.random() * 5) * Math.PI / 180;

        // 流星速度
        const speed = 2 + Math.random() * 3;
        const vx = Math.cos(angle) * speed;
        const vy = -Math.sin(angle) * speed;

        // 计算从星星位置反向延伸到屏幕边缘的起始点
        // 方向向量（反向）
        const dirX = -Math.cos(angle);
        const dirY = Math.sin(angle);

        // 计算到屏幕四边的距离（沿着反向方向）
        let t = 0;

        if (dirX > 0) {
            // 向右延伸，计算到右边界的距离
            t = (this.canvas.width - targetStar.x) / dirX;
        } else if (dirX < 0) {
            // 向左延伸，计算到左边界的距离
            t = -targetStar.x / dirX;
        }

        if (dirY > 0) {
            // 向下延伸
            const tY = (this.canvas.height - targetStar.y) / dirY;
            t = t > 0 ? Math.min(t, tY) : tY;
        } else if (dirY < 0) {
            // 向上延伸
            const tY = -targetStar.y / dirY;
            t = t > 0 ? Math.min(t, tY) : tY;
        }

        // 稍微超出屏幕边缘
        t += 50;

        const startX = targetStar.x + dirX * t;
        const startY = targetStar.y + dirY * t;

        // 流星尾巴长度
        const tailLength = 60 + Math.random() * 100;

        // 流星颜色
        const colors = [
            {r: 255, g: 255, b: 255},
            {r: 200, g: 220, b: 255},
            {r: 255, g: 240, b: 200},
            {r: 180, g: 200, b: 255},
            {r: 255, g: 255, b: 220},
        ];
        const color = colors[Math.floor(Math.random() * colors.length)];

        this.shootingStars.push({
            x: startX,
            y: startY,
            vx: vx,
            vy: vy,
            life: 1.0,
            length: tailLength,
            targetStar: targetStar,
            hasReachedTarget: false,
            color: color
        });
    }

    drawStars() {
        this.ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);

        // 深空背景渐变
        const gradient = this.ctx.createLinearGradient(0, 0, 0, this.canvas.height);
        gradient.addColorStop(0, '#0a0a2e');
        gradient.addColorStop(0.5, '#1a1a3e');
        gradient.addColorStop(1, '#0a0a1e');
        this.ctx.fillStyle = gradient;
        this.ctx.fillRect(0, 0, this.canvas.width, this.canvas.height);

        // 绘制星星
        for (let i = this.stars.length - 1; i >= 0; i--) {
            const star = this.stars[i];

            // ========== 生命周期管理 ==========
            if (star.willBeDestroyed) {
                // 被流星摧毁的特殊处理
                star.destroyTimer--;
                if (star.destroyTimer <= 0) {
                    this.respawnStar(star);
                }
                continue;
            }

            switch (star.state) {
                case 'alive':
                    // 正常生命，计时
                    star.lifeTime++;
                    // 到时间后进入死亡状态
                    if (star.lifeTime >= star.maxLifeTime) {
                        star.state = 'dying';
                        star.dyingTimer = star.dyingDuration;
                    }
                    break;

                case 'dying':
                    // 死亡动画
                    star.dyingTimer--;
                    if (star.dyingTimer <= 0) {
                        star.state = 'dead';
                        star.deadTimer = star.rebornDelay;
                    }
                    break;

                case 'dead':
                    // 等待重生
                    star.deadTimer--;
                    if (star.deadTimer <= 0) {
                        this.respawnStar(star);
                    }
                    break;
            }

            // ========== 跳过死亡等待状态的星星（不渲染） ==========
            if (star.state === 'dead') continue;

            // ========== 更新闪烁状态（交互） ==========
            if (star.isFlashing) {
                star.flashIntensity -= star.flashDecay;
                if (star.flashIntensity <= 0) {
                    star.flashIntensity = 0;
                    star.isFlashing = false;
                }
            }

            // ========== 计算透明度 ==========
            let alpha;
            let displayRadius;

            if (star.state === 'dying') {
                // 死亡动画：逐渐变暗变小
                const dyingProgress = star.dyingTimer / star.dyingDuration; // 1→0
                alpha = dyingProgress * 0.5; // 最大0.5，逐渐到0
                displayRadius = star.radius * dyingProgress; // 从正常大小缩小到0

                // 死亡时微微闪烁
                if (Math.random() < 0.3) {
                    alpha += 0.2;
                }
            } else {
                // 正常闪烁效果
                star.brightness += star.twinkleSpeed;
                const baseAlpha = 0.3 + Math.abs(Math.sin(star.brightness)) * 0.7;

                // 鼠标附近的星星更亮
                const mouseDist = Math.sqrt(
                    Math.pow(this.mouse.x - star.x, 2) +
                    Math.pow(this.mouse.y - star.y, 2)
                );
                const mouseBoost = mouseDist < 80 ? (80 - mouseDist) / 80 * 0.4 : 0;

                // 闪烁强度加成
                const flashBoost = star.isFlashing ? star.flashIntensity * 0.6 : 0;

                alpha = Math.min(baseAlpha + mouseBoost + flashBoost, 1);

                // 闪烁时星星变大
                displayRadius = star.isFlashing
                    ? star.radius + star.flashIntensity * 4
                    : star.radius + mouseBoost * 2;
            }

            // ========== 绘制星星主体 ==========
            this.ctx.beginPath();
            this.ctx.arc(star.x, star.y, displayRadius, 0, Math.PI * 2);
            this.ctx.fillStyle = `rgba(255, 255, 255, ${alpha})`;
            this.ctx.fill();

            // ========== 光晕效果 ==========
            if ((displayRadius > 1.5 && alpha > 0.5) || star.isFlashing) {
                const glowAlpha = star.isFlashing
                    ? star.flashIntensity * 0.5
                    : (alpha - 0.3) * 0.3;

                if (glowAlpha > 0) {
                    const glowGradient = this.ctx.createRadialGradient(
                        star.x, star.y, displayRadius * 0.5,
                        star.x, star.y, displayRadius * 3
                    );
                    glowGradient.addColorStop(0, `rgba(255, 255, 200, ${glowAlpha})`);
                    glowGradient.addColorStop(0.5, `rgba(255, 255, 255, ${glowAlpha * 0.5})`);
                    glowGradient.addColorStop(1, 'rgba(255, 255, 255, 0)');

                    this.ctx.beginPath();
                    this.ctx.arc(star.x, star.y, displayRadius * 3, 0, Math.PI * 2);
                    this.ctx.fillStyle = glowGradient;
                    this.ctx.fill();
                }
            }
        }

        // 绘制流星
        this.drawShootingStars();
    }

    // 星星重生（在随机新位置）
    respawnStar(star) {
        star.x = Math.random() * this.canvas.width;
        star.y = Math.random() * this.canvas.height;
        star.radius = Math.random() * 2 + 0.8;
        star.baseRadius = 0;
        star.brightness = Math.random() * Math.PI * 2;
        star.twinkleSpeed = Math.random() * 0.02 + 0.008;

        // 重置生命周期
        star.state = 'alive';
        star.lifeTime = 0;
        star.maxLifeTime = 300 + Math.random() * 700;
        star.dyingTimer = 0;
        star.dyingDuration = 30 + Math.random() * 40;
        star.deadTimer = 0;
        star.rebornDelay = 60 + Math.random() * 180;

        // 重置交互状态
        star.isFlashing = false;
        star.flashIntensity = 0;
        star.flashDecay = 0;
        star.isTouched = false;
        star.willBeDestroyed = false;
        star.destroyTimer = 0;
    }

    drawShootingStars() {
        // 随机生成普通流星（左上到右下方向，不针对特定星星）
        if (Math.random() < 0.005 && this.shootingStars.length < 2000) {
            const angle = -(5 + Math.random() * 5) * Math.PI / 180;
            const speed = 4 + Math.random() * 6;
            const vx = Math.cos(angle) * speed;
            const vy = -Math.sin(angle) * speed;

            const startX = Math.random() * this.canvas.width * 0.1;
            const startY = Math.random() * this.canvas.height * 0.3;

            const colors = [
                {r: 255, g: 255, b: 255},
                {r: 200, g: 220, b: 255},
                {r: 255, g: 240, b: 200},
            ];
            const color = colors[Math.floor(Math.random() * colors.length)];

            this.shootingStars.push({
                x: startX,
                y: startY,
                vx: vx,
                vy: vy,
                life: 1.0,
                length: 80 + Math.random() * 120,
                targetStar: null,        // 没有目标星星
                hasReachedTarget: false,
                color: color
            });
        }

        for (let i = this.shootingStars.length - 1; i >= 0; i--) {
            const meteor = this.shootingStars[i];

            // 移动流星
            meteor.x += meteor.vx;
            meteor.y += meteor.vy;
            meteor.life -= 0.001;

            // 检查是否到达目标星星
            if (meteor.targetStar && !meteor.hasReachedTarget) {
                const dx = meteor.x - meteor.targetStar.x;
                const dy = meteor.y - meteor.targetStar.y;
                const distToTarget = Math.sqrt(dx * dx + dy * dy);

                // 流星到达星星附近（距离小于5px）
                if (distToTarget < 5) {
                    meteor.hasReachedTarget = true;

                    // 触发星星的闪光效果
                    if (!meteor.targetStar.willBeDestroyed) {
                        meteor.targetStar.isFlashing = true;
                        meteor.targetStar.flashIntensity = 1.5; // 更亮的闪光
                        meteor.targetStar.flashDecay = 0.05;
                        meteor.targetStar.willBeDestroyed = true;
                        meteor.targetStar.destroyTimer = 20; // 20帧后重生（约0.3秒）
                    }

                    // 流星在碰撞后快速衰减
                    meteor.life = Math.min(meteor.life, 0.85);
                }
            }

            // 流星生命周期结束
            if (meteor.life <= 0) {
                this.shootingStars.splice(i, 1);
                continue;
            }

            // 流星颜色
            const c = meteor.color;

            // 绘制流星头部（亮点）
            const headGradient = this.ctx.createRadialGradient(
                meteor.x, meteor.y, 0,
                meteor.x, meteor.y, 3
            );
            headGradient.addColorStop(0, `rgba(255, 255, 255, ${meteor.life})`);
            headGradient.addColorStop(1, `rgba(${c.r}, ${c.g}, ${c.b}, 0)`);

            this.ctx.beginPath();
            this.ctx.arc(meteor.x, meteor.y, 3, 0, Math.PI * 2);
            this.ctx.fillStyle = headGradient;
            this.ctx.fill();

            // 绘制流星尾巴
            const tailGradient = this.ctx.createLinearGradient(
                meteor.x, meteor.y,
                meteor.x - meteor.vx * meteor.length,
                meteor.y - meteor.vy * meteor.length
            );
            tailGradient.addColorStop(0, `rgba(${c.r}, ${c.g}, ${c.b}, ${meteor.life})`);
            tailGradient.addColorStop(1, `rgba(${c.r}, ${c.g}, ${c.b}, 0)`);

            this.ctx.beginPath();
            this.ctx.moveTo(meteor.x, meteor.y);
            this.ctx.lineTo(
                meteor.x - meteor.vx * meteor.length * meteor.life,
                meteor.y - meteor.vy * meteor.length * meteor.life
            );
            this.ctx.strokeStyle = tailGradient;
            this.ctx.lineWidth = 1.5;
            this.ctx.lineCap = 'round';
            this.ctx.stroke();
        }
    }

    // ========== 动画循环 ==========
    animate() {
        if (this.theme === 'dark') {
            this.drawStars();
        } else {
            this.drawParticles();
        }

        this.animationId = requestAnimationFrame(() => this.animate());
    }

    destroy() {
        if (this.animationId) {
            cancelAnimationFrame(this.animationId);
        }
        if (this.canvas) {
            this.canvas.remove();
        }
    }


}

// 页面加载时初始化背景
window.addEventListener('load', () => {
    window.dynamicBackground = new DynamicBackground();
});