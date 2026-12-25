package file

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
)

// maxImagePixels 允许解码的最大像素数（约 1600 万像素，约 64MB 解码内存），避免恶意图片导致内存耗尽。
const maxImagePixels = 16_000_000

// InspectAndThumb 解析 JPEG/PNG 尺寸，并对宽 > maxWidth 的图片生成等比双线性缩略图（纯 Go 零外部依赖）。
// 非 JPEG/PNG 图片返回零值且不报错。
func InspectAndThumb(data []byte, mimeType string, maxWidth int) (width, height int, thumbBytes []byte, thumbExt string, err error) {
	if mimeType != "image/jpeg" && mimeType != "image/png" {
		return 0, 0, nil, "", nil
	}
	if maxWidth <= 0 {
		maxWidth = maxThumbWidthPx
	}

	// 先读取图片头校验像素规模，防止小体积大尺寸的“解压炸弹”耗尽内存。
	cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(data))
	if cfgErr != nil {
		return 0, 0, nil, "", cfgErr
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return 0, 0, nil, "", fmt.Errorf("image dimensions too large: %dx%d", cfg.Width, cfg.Height)
	}

	src, format, decErr := image.Decode(bytes.NewReader(data))
	if decErr != nil {
		return 0, 0, nil, "", decErr
	}
	bounds := src.Bounds()
	width = bounds.Dx()
	height = bounds.Dy()
	if width <= maxWidth || width <= 0 || height <= 0 {
		return width, height, nil, "", nil
	}

	dstW := maxWidth
	dstH := int(math.Round(float64(height) * float64(maxWidth) / float64(width)))
	if dstH < 1 {
		dstH = 1
	}

	dst := resizeBilinear(src, dstW, dstH)
	var buf bytes.Buffer
	if format == "png" || mimeType == "image/png" {
		if err := png.Encode(&buf, dst); err != nil {
			return width, height, nil, "", err
		}
		return width, height, buf.Bytes(), ".png", nil
	}
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}); err != nil {
		return width, height, nil, "", err
	}
	return width, height, buf.Bytes(), ".jpg", nil
}

// resizeBilinear 纯 Go 双线性插值缩放，输出 NRGBA 以无损保留 PNG 透明通道。
func resizeBilinear(src image.Image, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	srcW := sb.Dx()
	srcH := sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	// 预先将源图转为 NRGBA，避免内层循环频繁接口派发与预乘 Alpha 误差。
	nrgba := toNRGBA(src)
	xRatio := float64(srcW) / float64(dstW)
	yRatio := float64(srcH) / float64(dstH)

	for dy := 0; dy < dstH; dy++ {
		sy := (float64(dy)+0.5)*yRatio - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y0 >= srcH {
			y0 = srcH - 1
		}
		if y1 >= srcH {
			y1 = srcH - 1
		}
		wy := sy - float64(y0)
		if wy < 0 {
			wy = 0
		}

		for dx := 0; dx < dstW; dx++ {
			sx := (float64(dx)+0.5)*xRatio - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x0 >= srcW {
				x0 = srcW - 1
			}
			if x1 >= srcW {
				x1 = srcW - 1
			}
			wx := sx - float64(x0)
			if wx < 0 {
				wx = 0
			}

			c00 := nrgba.NRGBAAt(x0, y0)
			c10 := nrgba.NRGBAAt(x1, y0)
			c01 := nrgba.NRGBAAt(x0, y1)
			c11 := nrgba.NRGBAAt(x1, y1)

			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, wx, wy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, wx, wy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, wx, wy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, wx, wy),
			})
		}
	}
	return dst
}

func toNRGBA(src image.Image) *image.NRGBA {
	if existing, ok := src.(*image.NRGBA); ok && existing.Bounds().Min == (image.Point{}) {
		return existing
	}
	sb := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, sb.Dx(), sb.Dy()))
	for y := 0; y < sb.Dy(); y++ {
		for x := 0; x < sb.Dx(); x++ {
			out.Set(x, y, color.NRGBAModel.Convert(src.At(sb.Min.X+x, sb.Min.Y+y)))
		}
	}
	return out
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	val := math.Round(top*(1-wy) + bot*wy)
	if val < 0 {
		return 0
	}
	if val > 255 {
		return 255
	}
	return uint8(val)
}
