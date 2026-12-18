package service

import (
	"fmt"
	"image"
	"image/jpeg"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"mygo-immigration/backend/internal/model"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

// 上传 context 常量 — 业务模块与变体规格的绑定关系
const (
	UploadContextLawyer        = "lawyer"
	UploadContextProject       = "project"
	UploadContextCase          = "case"
	UploadContextTestimonial   = "testimonial"
	UploadContextHomepageSlide = "homepage-slide"
	UploadContextPageCover     = "page-cover"
	UploadContextQRCode        = "qr-code"
	UploadContextOGImage       = "og-image"
	UploadContextFavicon       = "favicon"
	UploadContextGeneral       = "general"
)

// VariantSpec describes a single image variant to generate.
type VariantSpec struct {
	Name string
	MaxW int
	MaxH int
	Mode string // "fit", "fill", or "thumb"
}

// Filename 统一上传、回填和公开 URL 的命名规则，base 不含扩展名。
func (spec VariantSpec) Filename(base string) string {
	return base + "_" + spec.Name + ".jpg"
}

// GetContextSpecs returns the variant specs for a given context.
func GetContextSpecs(context string) ([]VariantSpec, bool) {
	raw, ok := contextSpecs[context]
	if !ok {
		return nil, false
	}
	specs := make([]VariantSpec, len(raw))
	for i, s := range raw {
		specs[i] = VariantSpec{Name: s.Name, MaxW: s.MaxW, MaxH: s.MaxH, Mode: s.Mode}
	}
	return specs, true
}

// contextSpecs maps upload contexts to their variant specifications.
// "general" is the default for backward compatibility.
var contextSpecs = map[string][]VariantSpec{
	UploadContextLawyer: {
		{Name: "thumb", MaxW: 150, MaxH: 200, Mode: "fill"},
		{Name: "sm", MaxW: 300, MaxH: 400, Mode: "fill"},
		{Name: "md", MaxW: 600, MaxH: 800, Mode: "fill"},
	},
	UploadContextProject: {
		{Name: "thumb", MaxW: 200, MaxH: 113, Mode: "fill"},
		{Name: "sm", MaxW: 400, MaxH: 225, Mode: "fill"},
		{Name: "md", MaxW: 800, MaxH: 450, Mode: "fill"},
		{Name: "lg", MaxW: 1920, MaxH: 800, Mode: "fill"},
	},
	UploadContextCase: {
		{Name: "thumb", MaxW: 200, MaxH: 113, Mode: "fill"},
		{Name: "sm", MaxW: 400, MaxH: 225, Mode: "fill"},
		{Name: "md", MaxW: 800, MaxH: 450, Mode: "fill"},
	},
	UploadContextTestimonial: {
		{Name: "thumb", MaxW: 200, MaxH: 200, Mode: "fill"},
		{Name: "sm", MaxW: 400, MaxH: 400, Mode: "fill"},
		{Name: "md", MaxW: 800, MaxH: 800, Mode: "fill"},
	},
	UploadContextHomepageSlide: {
		{Name: "thumb", MaxW: 240, MaxH: 100, Mode: "fill"},
		{Name: "sm", MaxW: 480, MaxH: 200, Mode: "fill"},
		{Name: "md", MaxW: 960, MaxH: 400, Mode: "fill"},
		{Name: "lg", MaxW: 1920, MaxH: 800, Mode: "fill"},
	},
	UploadContextPageCover: {
		{Name: "thumb", MaxW: 200, MaxH: 133, Mode: "fill"},
		{Name: "sm", MaxW: 360, MaxH: 240, Mode: "fill"},
		{Name: "md", MaxW: 720, MaxH: 480, Mode: "fill"},
	},
	UploadContextQRCode: {
		{Name: "thumb", MaxW: 150, MaxH: 150, Mode: "fit"},
		{Name: "sm", MaxW: 300, MaxH: 300, Mode: "fit"},
		{Name: "md", MaxW: 500, MaxH: 500, Mode: "fit"},
	},
	UploadContextOGImage: {
		{Name: "sm", MaxW: 600, MaxH: 315, Mode: "fill"},
		{Name: "md", MaxW: 1200, MaxH: 630, Mode: "fill"},
	},
	UploadContextFavicon: {
		{Name: "thumb", MaxW: 32, MaxH: 32, Mode: "fill"},
	},
	UploadContextGeneral: {
		{Name: "thumb", MaxW: 200, MaxH: 200, Mode: "thumb"},
		{Name: "sm", MaxW: 400, MaxH: 300, Mode: "fit"},
		{Name: "md", MaxW: 800, MaxH: 450, Mode: "fit"},
		{Name: "lg", MaxW: 1920, MaxH: 800, Mode: "fit"},
	},
}

var validContexts = func() map[string]bool {
	m := make(map[string]bool, len(contextSpecs))
	for k := range contextSpecs {
		m[k] = true
	}
	return m
}()

const compressThreshold = 5 * 1024 * 1024 // 5MB

// GenerateVariants creates JPEG variants using the "general" context (backward compatible).
func (s *MediaService) GenerateVariants(savePath, baseName string) (map[string]string, error) {
	return GenerateVariantsForContext(savePath, baseName, UploadContextGeneral)
}

// GenerateVariantsForContext creates JPEG variants according to the context's spec.
func GenerateVariantsForContext(savePath, baseName, context string) (map[string]string, error) {
	specs, ok := contextSpecs[context]
	if !ok {
		specs = contextSpecs[UploadContextGeneral]
	}
	return GenerateVariantFiles(savePath, baseName, "./uploads", specs)
}

// GenerateVariantFiles lets the backfill command stage a complete set of
// variants before replacing any files served from /uploads.
func GenerateVariantFiles(savePath, baseName, dir string, specs []VariantSpec) (map[string]string, error) {
	img, err := imaging.Open(savePath, imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("GenerateVariantsForContext: open: %w", err)
	}

	variants := make(map[string]string)
	for _, spec := range specs {
		var processed image.Image
		switch spec.Mode {
		case "thumb":
			processed = imaging.Thumbnail(img, spec.MaxW, spec.MaxH, imaging.Lanczos)
		case "fill":
			processed = imaging.Fill(img, spec.MaxW, spec.MaxH, imaging.Center, imaging.Lanczos)
		default:
			processed = imaging.Fit(img, spec.MaxW, spec.MaxH, imaging.Lanczos)
		}

		filename := spec.Filename(baseName)
		variantPath := filepath.Join(dir, filename)

		f, err := os.Create(variantPath)
		if err != nil {
			return nil, fmt.Errorf("GenerateVariantsForContext: create %s: %w", spec.Name, err)
		}
		if err := jpeg.Encode(f, processed, &jpeg.Options{Quality: 80}); err != nil {
			f.Close()
			return nil, fmt.Errorf("GenerateVariantsForContext: encode %s: %w", spec.Name, err)
		}
		if err := f.Close(); err != nil {
			return nil, fmt.Errorf("GenerateVariantFiles: close %s: %w", spec.Name, err)
		}

		variants[spec.Name] = "/uploads/" + filename
	}
	return variants, nil
}

// IsValidContext returns whether the context string is a known upload context.
func IsValidContext(context string) bool {
	if context == "" {
		return true // empty means general
	}
	return validContexts[context]
}

// CompressIfLarge re-encodes images over 5MB at lower quality to reduce file size.
func (s *MediaService) CompressIfLarge(savePath string, fileSize int64) (string, int64, error) {
	if fileSize <= compressThreshold {
		return savePath, fileSize, nil
	}

	img, err := imaging.Open(savePath, imaging.AutoOrientation(true))
	if err != nil {
		return "", 0, fmt.Errorf("CompressIfLarge: open: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(savePath))
	basePath := savePath[:len(savePath)-len(ext)]
	newPath := basePath + ".jpg"

	f, err := os.Create(newPath)
	if err != nil {
		return "", 0, fmt.Errorf("CompressIfLarge: create: %w", err)
	}
	defer f.Close()

	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		return "", 0, fmt.Errorf("CompressIfLarge: encode: %w", err)
	}

	if newPath != savePath {
		os.Remove(savePath)
	}

	info, err := os.Stat(newPath)
	if err != nil {
		return newPath, 0, nil
	}

	return newPath, info.Size(), nil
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

// SupportsImageVariants 仅接受回填工具支持解码的文件格式。
func SupportsImageVariants(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".bmp", ".tif", ".tiff", ".webp":
		return true
	}
	return false
}

// ResolveImageVariants 根据原图 URL 和 context 计算出所有可用变体的 URL 和宽度。
// 纯计算函数，不访问数据库，不检查文件是否存在。
func ResolveImageVariants(baseURL string, context string) map[string]model.ImageVariantInfo {
	u, name := ParseUploadImage(baseURL)
	if u == nil || !SupportsImageVariants(name) {
		return nil
	}
	specs, ok := contextSpecs[context]
	if !ok {
		specs = contextSpecs[UploadContextGeneral]
	}

	base := strings.TrimSuffix(u.Path, filepath.Ext(name))
	result := make(map[string]model.ImageVariantInfo, len(specs))
	for _, spec := range specs {
		u.Path = spec.Filename(base)
		result[spec.Name] = model.ImageVariantInfo{
			URL:   u.String(),
			Width: spec.MaxW,
		}
	}
	return result
}
