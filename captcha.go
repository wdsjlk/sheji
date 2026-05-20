// captcha.go
package main

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// 验证码配置
const (
	captchaWidth       = 300 // 画布宽度
	captchaHeight      = 200 // 画布高度
	blockWidth         = 50  // 滑块宽度
	blockHeight        = 50  // 滑块高度
	captchaExpire      = 300 // 验证码过期时间（秒）
	captchaTolerance   = 3   // 验证容错范围（像素，减小以提高精度）
	captchaMinDistance = 40  // 最小滑动距离
	captchaMaxDistance = 230 // 最大滑动距离
)

// GenerateCaptcha 生成滑块验证码
func GenerateCaptcha(c *gin.Context) (string, string, int, int, error) {
	rand.Seed(time.Now().UnixNano())

	// 随机生成缺口位置
	x := rand.Intn(captchaMaxDistance-captchaMinDistance) + captchaMinDistance
	y := rand.Intn(captchaHeight-blockHeight-20) + 10

	fmt.Printf("生成验证码 - 缺口位置: x=%d, y=%d\n", x, y)

	// 生成背景图
	bgImage := generateBackground(x, y)

	// 生成滑块图（从背景图截取对应位置的图像）
	blockImage := generateBlock(bgImage, x, y)

	// 生成token
	token := generateToken(x, y)

	// 保存验证信息到session
	saveCaptchaToSession(c, token, x, y)

	// 将图片转为base64
	bgBase64, err := imageToBase64(bgImage)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("背景图编码失败: %w", err)
	}

	blockBase64, err := imageToBase64(blockImage)
	if err != nil {
		return "", "", 0, 0, fmt.Errorf("滑块图编码失败: %w", err)
	}

	return bgBase64, blockBase64, x, y, nil
}

// generateBackground 生成带缺口的背景图
func generateBackground(gapX, gapY int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, captchaWidth, captchaHeight))

	// 1. 绘制多彩背景
	bgR := uint8(rand.Intn(100) + 155)
	bgG := uint8(rand.Intn(100) + 155)
	bgB := uint8(rand.Intn(100) + 155)
	bgColor := color.RGBA{bgR, bgG, bgB, 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)

	// 2. 绘制随机圆形装饰
	for i := 0; i < 10; i++ {
		cx := rand.Intn(captchaWidth)
		cy := rand.Intn(captchaHeight)
		radius := rand.Intn(20) + 10
		circleColor := color.RGBA{
			uint8(rand.Intn(100)),
			uint8(rand.Intn(100)),
			uint8(rand.Intn(100)),
			200,
		}
		drawCircle(img, cx, cy, radius, circleColor)
	}

	// 3. 绘制干扰线
	for i := 0; i < 8; i++ {
		x1 := rand.Intn(captchaWidth)
		y1 := rand.Intn(captchaHeight)
		x2 := rand.Intn(captchaWidth)
		y2 := rand.Intn(captchaHeight)
		lineColor := color.RGBA{
			uint8(rand.Intn(150)),
			uint8(rand.Intn(150)),
			uint8(rand.Intn(150)),
			180,
		}
		drawLine(img, x1, y1, x2, y2, lineColor)
	}

	// 4. 绘制噪点
	for i := 0; i < 200; i++ {
		x := rand.Intn(captchaWidth)
		y := rand.Intn(captchaHeight)
		noiseColor := color.RGBA{
			uint8(rand.Intn(255)),
			uint8(rand.Intn(255)),
			uint8(rand.Intn(255)),
			255,
		}
		img.Set(x, y, noiseColor)
	}

	// 5. 绘制文字
	text := fmt.Sprintf("%d", rand.Intn(9000)+1000)
	drawText(img, text, captchaWidth/2-20, captchaHeight/2-10)

	// 6. 绘制缺口（白色边框+暗色填充，让缺口明显可见）
	// 先画暗色填充
	gapFillColor := color.RGBA{
		uint8(255 - bgR),
		uint8(255 - bgG),
		uint8(255 - bgB),
		255,
	}
	for i := gapX; i < gapX+blockWidth; i++ {
		for j := gapY; j < gapY+blockHeight; j++ {
			if i >= 0 && i < captchaWidth && j >= 0 && j < captchaHeight {
				img.Set(i, j, gapFillColor)
			}
		}
	}

	// 再画白色虚线边框
	borderColor := color.RGBA{255, 255, 255, 255}
	for i := gapX; i < gapX+blockWidth; i += 2 {
		if i < captchaWidth {
			img.Set(i, gapY, borderColor)
			img.Set(i, gapY+blockHeight-1, borderColor)
		}
	}
	for j := gapY; j < gapY+blockHeight; j += 2 {
		if j < captchaHeight {
			img.Set(gapX, j, borderColor)
			img.Set(gapX+blockWidth-1, j, borderColor)
		}
	}

	return img
}

// generateBlock 生成滑块图（截取背景图对应位置）
func generateBlock(bgImage *image.RGBA, gapX, gapY int) *image.RGBA {
	// 创建滑块图（只包含滑块区域）
	blockImg := image.NewRGBA(image.Rect(0, 0, blockWidth, blockHeight))

	// 从背景图截取缺口位置的图像
	for i := 0; i < blockWidth; i++ {
		for j := 0; j < blockHeight; j++ {
			if gapX+i < captchaWidth && gapY+j < captchaHeight {
				blockImg.Set(i, j, bgImage.At(gapX+i, gapY+j))
			}
		}
	}

	// 添加白色边框
	borderColor := color.RGBA{255, 255, 255, 255}
	for i := 0; i < blockWidth; i++ {
		blockImg.Set(i, 0, borderColor)
		blockImg.Set(i, blockHeight-1, borderColor)
	}
	for j := 0; j < blockHeight; j++ {
		blockImg.Set(0, j, borderColor)
		blockImg.Set(blockWidth-1, j, borderColor)
	}

	// 添加半透明遮罩
	maskColor := color.RGBA{255, 255, 255, 80}
	for i := 0; i < blockWidth; i++ {
		for j := 0; j < blockHeight; j++ {
			origColor := blockImg.At(i, j)
			r, g, b, _ := origColor.RGBA()
			newR := uint8((uint8(r>>8) + maskColor.R) / 2)
			newG := uint8((uint8(g>>8) + maskColor.G) / 2)
			newB := uint8((uint8(b>>8) + maskColor.B) / 2)
			blockImg.Set(i, j, color.RGBA{newR, newG, newB, 255})
		}
	}

	return blockImg
}

// drawCircle 绘制圆形
func drawCircle(img *image.RGBA, cx, cy, radius int, c color.Color) {
	for x := -radius; x <= radius; x++ {
		for y := -radius; y <= radius; y++ {
			if x*x+y*y <= radius*radius {
				px := cx + x
				py := cy + y
				if px >= 0 && px < captchaWidth && py >= 0 && py < captchaHeight {
					img.Set(px, py, c)
				}
			}
		}
	}
}

// drawLine 绘制线条
func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.Color) {
	dx := x2 - x1
	dy := y2 - y1
	steps := int(math.Sqrt(float64(dx*dx + dy*dy)))

	if steps == 0 {
		return
	}

	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		x := x1 + int(float64(dx)*t)
		y := y1 + int(float64(dy)*t)
		if x >= 0 && x < captchaWidth && y >= 0 && y < captchaHeight {
			img.Set(x, y, c)
			// 让线条粗一点
			if x+1 < captchaWidth {
				img.Set(x+1, y, c)
			}
		}
	}
}

// drawText 绘制文字
func drawText(img *image.RGBA, text string, x, y int) {
	// 简单的大号文字实现
	for i, char := range text {
		drawChar(img, string(char), x+i*25, y)
	}
}

// drawChar 绘制单个字符
func drawChar(img *image.RGBA, char string, x, y int) {
	if x < 0 || x+20 >= captchaWidth || y < 0 || y+24 >= captchaHeight {
		return
	}

	charColor := color.RGBA{255, 255, 255, 200}

	// 绘制简单的7段数码管样式
	for i := 0; i < 20; i++ {
		for j := 0; j < 24; j++ {
			// 简单的边框效果
			if i == 0 || i == 19 || j == 0 || j == 23 {
				img.Set(x+i, y+j, charColor)
			}
		}
	}

	// 在中心写数字
	centerColor := color.RGBA{255, 255, 255, 255}
	for i := 5; i < 15; i++ {
		for j := 8; j < 16; j++ {
			// 简单的网格填充
			if (i+j)%2 == 0 {
				img.Set(x+i, y+j, centerColor)
			}
		}
	}
}

// VerifyCaptcha 验证滑块验证码
func VerifyCaptcha(c *gin.Context, token string, slideDistance int, trail []int) bool {
	// 从session获取验证参数
	session := sessions.Default(c)

	captchaToken := session.Get("captcha_token")
	captchaX := session.Get("captcha_x")
	captchaExpire := session.Get("captcha_expire")

	if captchaToken == nil || captchaX == nil || captchaExpire == nil {
		fmt.Println("验证失败: session数据不完整")
		return false
	}

	// 验证token
	if captchaToken.(string) != token {
		fmt.Printf("验证失败: token不匹配, 期望=%s, 实际=%s\n", captchaToken.(string), token)
		return false
	}

	// 验证过期时间
	if time.Now().Unix() > captchaExpire.(int64) {
		fmt.Println("验证失败: 验证码已过期")
		return false
	}

	// 验证滑动距离
	expectedX := captchaX.(int)
	distanceDiff := math.Abs(float64(slideDistance - expectedX))

	fmt.Printf("验证距离: 期望=%d, 实际=%d, 差值=%.2f, 容错=%d\n",
		expectedX, slideDistance, distanceDiff, captchaTolerance)

	if distanceDiff > float64(captchaTolerance) {
		fmt.Printf("验证失败: 距离不匹配\n")
		return false
	}

	// 验证滑动轨迹
	if len(trail) > 0 {
		if !validateTrail(trail) {
			fmt.Println("验证失败: 轨迹验证不通过")
			return false
		}
	}

	// 验证成功后清除session
	session.Delete("captcha_token")
	session.Delete("captcha_x")
	session.Delete("captcha_y")
	session.Delete("captcha_expire")
	session.Save()

	fmt.Println("验证成功!")
	return true
}

// validateTrail 验证滑动轨迹
func validateTrail(trail []int) bool {
	if len(trail) < 3 {
		return false
	}

	// 简单检查：不能是匀速滑动
	differences := make([]int, 0)
	for i := 1; i < len(trail); i++ {
		differences = append(differences, trail[i]-trail[i-1])
	}

	// 检查是否有不同的速度变化
	differentSpeeds := 0
	for i := 1; i < len(differences); i++ {
		if math.Abs(float64(differences[i]-differences[i-1])) > 1 {
			differentSpeeds++
		}
	}

	// 至少要有一些速度变化
	return differentSpeeds > 0 || len(trail) > 5
}

// generateToken 生成验证token
func generateToken(x, y int) string {
	data := fmt.Sprintf("%d%d%d", x, y, time.Now().UnixNano())
	hash := md5.Sum([]byte(data))
	return hex.EncodeToString(hash[:])
}

// saveCaptchaToSession 保存验证信息到session
func saveCaptchaToSession(c *gin.Context, token string, x, y int) {
	session := sessions.Default(c)
	session.Set("captcha_token", token)
	session.Set("captcha_x", x)
	session.Set("captcha_y", y)
	session.Set("captcha_expire", time.Now().Unix()+captchaExpire)
	session.Save()

	// 添加日志
	fmt.Printf("保存session: token=%s, x=%d, y=%d\n", token, x, y)
}

// imageToBase64 将图片转为base64
func imageToBase64(img image.Image) (string, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	if err != nil {
		return "", err
	}
	base64Str := base64.StdEncoding.EncodeToString(buf.Bytes())
	return "data:image/png;base64," + base64Str, nil
}
