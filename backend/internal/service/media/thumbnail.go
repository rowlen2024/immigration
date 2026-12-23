//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  图片变体规格、生成和读取
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"mygo-immigration/backend/internal/model"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/webp"
	webpdecode "golang.org/x/image/webp"
)

// 上传 context 常量 — 业务模块与变体规格的绑定关系
const (
	// UploadContextLawyer 指定律师照片的上传用途。
	UploadContextLawyer = "lawyer"
	// UploadContextProject 指定项目封面的上传用途。
	UploadContextProject = "project"
	// UploadContextCase 指定案例配图的上传用途。
	UploadContextCase = "case"
	// UploadContextTestimonial 指定评价头像的上传用途。
	UploadContextTestimonial = "testimonial"
	// UploadContextHomepageSlide 指定首页轮播图的上传用途。
	UploadContextHomepageSlide = "homepage-slide"
	// UploadContextPageCover 指定页面封面的上传用途。
	UploadContextPageCover = "page-cover"
	// UploadContextQRCode 指定二维码的上传用途。
	UploadContextQRCode = "qr-code"
	// UploadContextOGImage 指定社交分享图的上传用途。
	UploadContextOGImage = "og-image"
	// UploadContextFavicon 指定网站图标的上传用途。
	UploadContextFavicon = "favicon"
	// UploadContextGeneral 指定通用图片的上传用途。
	UploadContextGeneral = "general"
)

// VariantSpec 描述单个图片变体的生成规则。
type VariantSpec struct {
	// Name 标识变体规格及文件名后缀。
	Name string
	// MaxW 是目标宽度上限，单位为像素。
	MaxW int
	// MaxH 是目标高度上限，单位为像素。
	MaxH int
	// Mode 是缩放或裁剪模式，取 fit、fill 或 thumb。
	Mode string
	// Lossless 记录是否要求无损 WebP 编码。
	Lossless bool
}

// Filename 保留原图完整文件名，区分同前缀的不同格式和历史独立图片（如 a_sm.webp）。
func (spec VariantSpec) Filename(original string) string {
	return original + "_" + spec.Name + ".webp"
}

// LegacyFilename 按原图主文件名还原历史 JPEG 变体名。
func (spec VariantSpec) LegacyFilename(base string) string {
	return base + "_" + spec.Name + ".jpg"
}

// GetContextSpecs 按上传场景返回可独立使用的变体规格副本。
func GetContextSpecs(context string) ([]VariantSpec, bool) {
	raw, ok := contextSpecs[context]
	return slices.Clone(raw), ok
}

// contextSpecs 登记各上传场景使用的变体规格，未指定场景时沿用 general。
var contextSpecs = map[string][]VariantSpec{
	UploadContextLawyer: {
		{
			Name: "thumb",
			MaxW: 150,
			MaxH: 200,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 300,
			MaxH: 400,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 600,
			MaxH: 800,
			Mode: "fill",
		},
	},
	UploadContextProject: {
		{
			Name: "thumb",
			MaxW: 200,
			MaxH: 113,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 400,
			MaxH: 225,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 800,
			MaxH: 450,
			Mode: "fill",
		},
		{
			Name: "lg",
			MaxW: 1920,
			MaxH: 800,
			Mode: "fill",
		},
	},
	UploadContextCase: {
		{
			Name: "thumb",
			MaxW: 200,
			MaxH: 113,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 400,
			MaxH: 225,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 800,
			MaxH: 450,
			Mode: "fill",
		},
	},
	UploadContextTestimonial: {
		{
			Name: "thumb",
			MaxW: 200,
			MaxH: 200,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 400,
			MaxH: 400,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 800,
			MaxH: 800,
			Mode: "fill",
		},
	},
	UploadContextHomepageSlide: {
		{
			Name: "thumb",
			MaxW: 240,
			MaxH: 100,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 480,
			MaxH: 200,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 960,
			MaxH: 400,
			Mode: "fill",
		},
		{
			Name: "lg",
			MaxW: 1920,
			MaxH: 800,
			Mode: "fill",
		},
	},
	UploadContextPageCover: {
		{
			Name: "thumb",
			MaxW: 200,
			MaxH: 133,
			Mode: "fill",
		},
		{
			Name: "sm",
			MaxW: 360,
			MaxH: 240,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 720,
			MaxH: 480,
			Mode: "fill",
		},
	},
	UploadContextQRCode: {
		{
			Name:     "thumb",
			MaxW:     150,
			MaxH:     150,
			Mode:     "fit",
			Lossless: true,
		},
		{
			Name:     "sm",
			MaxW:     300,
			MaxH:     300,
			Mode:     "fit",
			Lossless: true,
		},
		{
			Name:     "md",
			MaxW:     500,
			MaxH:     500,
			Mode:     "fit",
			Lossless: true,
		},
	},
	UploadContextOGImage: {
		{
			Name: "sm",
			MaxW: 600,
			MaxH: 315,
			Mode: "fill",
		},
		{
			Name: "md",
			MaxW: 1200,
			MaxH: 630,
			Mode: "fill",
		},
	},
	UploadContextFavicon: {
		{
			Name:     "thumb",
			MaxW:     32,
			MaxH:     32,
			Mode:     "fill",
			Lossless: true,
		},
	},
	UploadContextGeneral: {
		{
			Name: "thumb",
			MaxW: 200,
			MaxH: 200,
			Mode: "thumb",
		},
		{
			Name: "sm",
			MaxW: 400,
			MaxH: 300,
			Mode: "fit",
		},
		{
			Name: "md",
			MaxW: 800,
			MaxH: 450,
			Mode: "fit",
		},
		{
			Name: "lg",
			MaxW: 1920,
			MaxH: 800,
			Mode: "fit",
		},
	},
}

// 上传与历史回填共用同一份规格、命名和编码逻辑。
func GenerateVariantsForContext(savePath, baseName, context string) (map[string]string, error) {
	return GenerateVariantFiles(savePath, baseName, filepath.Dir(savePath), specsFor(context))
}

// specsFor 选择上传场景规格，未指定时使用通用规格。
func specsFor(context string) []VariantSpec {
	if specs, ok := contextSpecs[context]; ok {
		return specs
	}
	return contextSpecs[UploadContextGeneral]
}

// WebP 编码库默认解码为 4:2:0，彩色细线会损失色度。
// 无损 WebP 源文件沿用 x/image 解码，以保留透明像素和全分辨率颜色。
func openVariantSource(path string) (image.Image, error) {
	if !strings.EqualFold(filepath.Ext(path), ".webp") {
		return imaging.Open(path, imaging.AutoOrientation(true))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return webpdecode.Decode(file)
}

// GenerateVariantFiles 从同一张原图直接生成各规格。失败只清理本次新建的文件。
func GenerateVariantFiles(savePath, baseName, dir string, specs []VariantSpec) (variants map[string]string, err error) {
	img, err := openVariantSource(savePath)
	if err != nil {
		return nil, fmt.Errorf("open source image: %w", err)
	}
	created := make([]string, 0, len(specs))
	defer func() {
		if err != nil {
			for _, path := range created {
				err = errors.Join(err, os.Remove(path))
			}
		}
	}()
	variants = make(map[string]string, len(specs))
	for _, spec := range specs {
		filename := spec.Filename(baseName + filepath.Ext(savePath))
		path := filepath.Join(dir, filename)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return nil, err
		}
		created = append(created, path)
		quality := 85
		if spec.Name == "lg" {
			quality = 90
		}
		opts := webp.Options{
			Quality:  quality,
			Method:   webp.DefaultMethod,
			Lossless: spec.Lossless,
		}
		if err := errors.Join(webp.Encode(file, spec.resize(img), opts), file.Close()); err != nil {
			return nil, fmt.Errorf("encode %s: %w", spec.Name, err)
		}
		variants[spec.Name] = "/uploads/" + url.PathEscape(filename)
	}
	return variants, nil
}

// resize 根据变体规格缩放图片，填充模式会居中裁剪。
func (spec VariantSpec) resize(img image.Image) image.Image {
	if spec.Mode == "fit" {
		return imaging.Fit(img, spec.MaxW, spec.MaxH, imaging.Lanczos)
	}
	// thumb 与 fill 均居中裁剪。小图保持目标比例，避免把低分辨率强行放大。
	size := img.Bounds().Size()
	scale := min(1.0, float64(size.X)/float64(spec.MaxW), float64(size.Y)/float64(spec.MaxH))
	w := max(1, int(float64(spec.MaxW)*scale+0.5))
	h := max(1, int(float64(spec.MaxH)*scale+0.5))
	return imaging.Fill(img, w, h, imaging.Center, imaging.Lanczos)
}

// IsValidContext 判断是否为已知上传场景。
func IsValidContext(context string) bool {
	if context == "" {
		return true // 空场景沿用通用规格。
	}
	_, ok := contextSpecs[context]
	return ok
}

// ParseUploadImage 让回填和响应使用同一套本地原图判定。外链和非平铺路径不推算变体。
func ParseUploadImage(raw string) (*url.URL, string) {
	u, name, err := parseUploadURL(raw)
	if err != nil || u.User != nil {
		return nil, ""
	}
	if u.Scheme != "" && (u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
		return nil, ""
	}
	if u.Host != "" && !strings.EqualFold(u.Hostname(), "www.northstarvisa.com") && !strings.EqualFold(u.Hostname(), "northstarvisa.com") {
		return nil, ""
	}
	if strings.ContainsAny(name, "?#\x00\r\n") || strings.TrimSuffix(name, filepath.Ext(name)) == "" {
		return nil, ""
	}
	return u, name
}

// GIF 只取尺寸。静态编码会丢失后续帧，上传和回填均沿用原件。
func supportsImageSize(name string) bool {
	return SupportsImageVariants(name) || strings.EqualFold(filepath.Ext(name), ".gif")
}

// variantExtensions 列出支持生成静态变体的原图扩展名。
var variantExtensions = []string{".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".bmp", ".tif", ".tiff", ".webp"}

// SupportsImageVariants 仅接受回填工具支持解码的静态图片格式。
func SupportsImageVariants(name string) bool {
	return slices.Contains(variantExtensions, strings.ToLower(filepath.Ext(name)))
}

// 老版 JPEG 文件名不含原图扩展名。只有确实要用旧变体时才检查同名原图。
func legacyStemIsUnique(name, base string) bool {
	for _, ext := range variantExtensions {
		if strings.EqualFold(filepath.Ext(name), ext) {
			continue
		}
		if _, err := os.Lstat(filepath.Join("uploads", base+ext)); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}

// ResolveImageVariants 只提供本地可读的图片，同一规格优先使用 WebP。
// 保留原有域名、查询参数和片段，原图尺寸供前端在加载失败时恢复布局。
func ResolveImageVariants(baseURL string, context string) map[string]model.ImageVariantInfo {
	u, name := ParseUploadImage(baseURL)
	if u == nil || !supportsImageSize(name) {
		return nil
	}
	original, ok := uploadImageSize(name)
	if !ok {
		return nil
	}
	specs := specsFor(context)
	result := make(map[string]model.ImageVariantInfo, len(specs)+1)
	result["original"] = model.ImageVariantInfo{
		URL:    u.String(),
		Width:  original.width,
		Height: original.height,
	}
	if original.format == "gif" || !SupportsImageVariants(name) {
		return result
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	unique := sync.OnceValue(func() bool { return legacyStemIsUnique(name, base) })
	for _, spec := range specs {
		file := spec.Filename(name)
		size, ok := uploadImageSize(file)
		if !ok || size.format != "webp" {
			file = spec.LegacyFilename(base)
			size, ok = uploadImageSize(file)
			if !ok || size.format != "jpeg" || !unique() {
				continue
			}
		}
		u.Path = "/uploads/" + file
		result[spec.Name] = model.ImageVariantInfo{
			URL:    u.String(),
			Width:  size.width,
			Height: size.height,
		}
	}
	return result
}
