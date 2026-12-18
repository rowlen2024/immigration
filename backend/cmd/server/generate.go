package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"github.com/spf13/cobra"
	"golang.org/x/net/html"
	"gorm.io/gorm"
)

func init() {
	var force, dryRun bool
	cmd := &cobra.Command{
		Use:   "generate-variants",
		Short: "按用途补生成引用图片的 JPEG 变体，更新已有媒体记录",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			db, err := database.InitMySQL(config.Load())
			if err != nil {
				return err
			}
			pool, err := db.DB()
			if err != nil {
				return err
			}
			defer pool.Close()

			refs, err := collectImageRefs(repository.New(db))
			if err != nil {
				return err
			}
			return generateVariants(cmd.OutOrStdout(), refs, force, dryRun, func(name string, variants map[string]string) error {
				data, err := json.Marshal(variants)
				if err != nil {
					return err
				}
				// Keep other registered sizes for cleanup. Legacy files may not have a media row.
				return db.Model(&model.Media{}).Where("CAST(filename AS BINARY) = ?", name).
					Update("variants", gorm.Expr("JSON_MERGE_PATCH(COALESCE(variants, JSON_OBJECT()), ?)", string(data))).Error
			})
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "重建整套变体，默认仅补缺失或空文件")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只读预览文件和用途，不生成图片或更新数据库")
	rootCmd.AddCommand(cmd)
}

// Inline and untyped links only need fallback sizes if no explicit use exists.
const fallbackImageContext = "fallback"

// Multiple uses can share a source. A nil list protects a registered original
// with no references, without scheduling it for generation.
type imageRefs map[string][]string

func (refs imageRefs) add(raw, context string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.HasPrefix(u.Path, "/uploads/") {
		return
	}
	if u.Scheme != "" && (u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	if u.Host != "" && !strings.EqualFold(u.Hostname(), "www.northstarvisa.com") && !strings.EqualFold(u.Hostname(), "northstarvisa.com") {
		return
	}
	name := strings.TrimPrefix(u.Path, "/uploads/")
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\?#\x00\r\n") || strings.TrimSuffix(name, filepath.Ext(name)) == "" {
		return
	}
	if !slices.Contains(refs[name], context) {
		refs[name] = append(refs[name], context)
	}
}

func collectImageRefs(repos *repository.Repository) (imageRefs, error) {
	refs := make(imageRefs)
	names, err := repos.Media.FindAllOriginalFilenames()
	if err != nil {
		return nil, fmt.Errorf("scan media.filename: %w", err)
	}
	for _, name := range names {
		refs[name] = nil
	}
	for _, source := range []struct {
		name, context string
		load          func() ([]string, error)
	}{
		{"projects.cover_image", service.UploadContextProject, repos.Project.FindAllCoverImages},
		{"cases.photo_url", service.UploadContextCase, repos.Case.FindAllPhotoURLs},
		{"pages.cover_image", service.UploadContextPageCover, repos.Page.FindAllCoverImages},
		{"lawyers.photo_url", service.UploadContextLawyer, repos.Lawyer.FindAllPhotoURLs},
		{"testimonials.avatar_url", service.UploadContextTestimonial, repos.Testimonial.FindAllAvatarURLs},
		{"cases.content", "", repos.Case.FindAllContents},
		{"pages.content", "", repos.Page.FindAllContents},
	} {
		values, err := source.load()
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", source.name, err)
		}
		for _, value := range values {
			if source.context == "" {
				refs.addHTML(value)
			} else {
				refs.add(value, source.context)
			}
		}
	}
	configs, err := repos.HomeConfig.FindAll()
	if err != nil {
		return nil, fmt.Errorf("scan home_configs: %w", err)
	}
	for _, cfg := range configs {
		if err := refs.addJSON(cfg.ConfigKey, cfg.ConfigValue); err != nil {
			return nil, fmt.Errorf("decode home_configs.%s: %w", cfg.ConfigKey, err)
		}
	}
	return refs, nil
}

func (refs imageRefs) addJSON(section string, data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	refs.addConfig(section, section, value)
	return nil
}

func (refs imageRefs) addHTML(content string) {
	z := html.NewTokenizer(strings.NewReader(content))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return // strings.Reader only returns EOF
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			if token.Data == "img" {
				for _, attr := range token.Attr {
					if attr.Key == "src" {
						refs.add(attr.Val, fallbackImageContext)
					}
				}
			}
		}
	}
}

func (refs imageRefs) addConfig(section, key string, value any) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			refs.addConfig(section, key, item)
		}
	case map[string]any:
		for field, item := range v {
			if field == "variants" || strings.HasSuffix(field, "_variants") {
				continue // derived URLs are not source images
			}
			refs.addConfig(section, field, item)
		}
	case string:
		if strings.Contains(v, "<") {
			refs.addHTML(v)
			return
		}
		refs.add(v, configImageContext(section, key))
	}
}

func configImageContext(section, key string) string {
	switch strings.ToLower(key) {
	case "image", "slide_image", "hero_image", "background_image":
		if section == "advantage_section" {
			return service.UploadContextGeneral
		}
		return service.UploadContextHomepageSlide
	case "og_image":
		return service.UploadContextOGImage
	case "favicon", "site_favicon":
		return service.UploadContextFavicon
	case "qr", "wechat", "contact_wechat", "contact_wechat_mp", "contact_wechat_video":
		return service.UploadContextQRCode
	case "avatar", "avatar_url":
		return service.UploadContextTestimonial
	case "photo", "photo_url":
		return service.UploadContextCase
	case "cover", "cover_image":
		return service.UploadContextProject
	default:
		return fallbackImageContext
	}
}

// Filenames do not contain a context. Compatible uses (e.g. case and project)
// can share files, but different crops of the same size key must not overwrite
// each other. An explicit general use still requires all four of its sizes.
func mergeSpecs(contexts []string) ([]service.VariantSpec, error) {
	byName := make(map[string]service.VariantSpec)
	for _, context := range contexts {
		if context == fallbackImageContext {
			if len(contexts) > 1 {
				continue
			}
			context = service.UploadContextGeneral
		}
		specs, ok := service.GetContextSpecs(context)
		if !ok {
			return nil, fmt.Errorf("未知图片用途 %q", context)
		}
		for _, spec := range specs {
			if old, ok := byName[spec.Name]; ok && old != spec {
				return nil, fmt.Errorf("同名规格 %s 的裁剪规则冲突，请分开使用原图", spec.Name)
			}
			byName[spec.Name] = spec
		}
	}
	specs := make([]service.VariantSpec, 0, len(byName))
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		specs = append(specs, byName[name])
	}
	return specs, nil
}

type updateVariants func(name string, variants map[string]string) error

// Only try formats decoded by imaging and the registered WebP decoder.
func supportedSource(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".bmp", ".tif", ".tiff", ".webp":
		return true
	}
	return false
}

func generateVariants(out io.Writer, refs imageRefs, force, dryRun bool, update updateVariants) error {
	baseCount := make(map[string]int)
	originals := make(map[string]bool)
	for name := range refs {
		originals[strings.ToLower(name)] = true
		baseCount[strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))]++
	}
	planned, skipped, failed := 0, 0, 0
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		contexts := refs[name]
		if len(contexts) == 0 {
			continue
		}
		slices.Sort(contexts)
		label := name + " [" + strings.Join(contexts, ", ") + "]"
		if !supportedSource(name) {
			fmt.Fprintf(out, "SKIP %s 不支持该文件格式\n", label)
			skipped++
			continue
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		specs, err := mergeSpecs(contexts)
		if baseCount[strings.ToLower(base)] > 1 {
			err = fmt.Errorf("多个原图共用文件名前缀 %q", base)
		}
		var action string
		if err == nil {
			action, err = backfillImage(name, base, specs, originals, force, dryRun, update)
		}
		if err != nil {
			fmt.Fprintf(out, "FAIL %s %v\n", label, err)
			failed++
			continue
		}
		fmt.Fprintf(out, "%s %s\n", action, label)
		if action == "SKIP" || action == "MISSING" {
			skipped++
		} else {
			planned++
		}
	}
	fmt.Fprintf(out, "dry-run=%t 处理 %d，跳过 %d，失败 %d\n", dryRun, planned, skipped, failed)
	if failed != 0 {
		return fmt.Errorf("%d 个文件未能完成变体处理", failed)
	}
	return nil
}

func backfillImage(name, base string, specs []service.VariantSpec, originals map[string]bool, force, dryRun bool, update updateVariants) (string, error) {
	src := filepath.Join("uploads", name)
	info, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return "MISSING", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("原图必须是普通文件")
	}
	var needed []service.VariantSpec
	kept := make(map[string]string)
	for _, spec := range specs {
		target := base + "_" + spec.Name + ".jpg"
		if originals[strings.ToLower(target)] {
			return "", fmt.Errorf("%s 已被登记或引用为原图", target)
		}
		info, err := os.Lstat(filepath.Join("uploads", target))
		switch {
		case errors.Is(err, os.ErrNotExist):
			needed = append(needed, spec)
		case err != nil:
			return "", err
		case !info.Mode().IsRegular():
			return "", fmt.Errorf("%s 不是普通文件", target)
		case force || info.Size() == 0:
			needed = append(needed, spec)
		default:
			kept[spec.Name] = "/uploads/" + target
		}
	}
	if len(needed) == 0 {
		return "SKIP", nil
	}
	if dryRun {
		return "PLAN", nil
	}
	return "OK", replaceVariants(src, base, needed, func(name string, generated map[string]string) error {
		maps.Copy(generated, kept)
		return update(name, generated)
	})
}

// Stage on the upload volume. If installing any file or recording the URLs
// fails, restore this image's previous files, including missing variants.
func replaceVariants(src, base string, specs []service.VariantSpec, update updateVariants) (err error) {
	stage, err := os.MkdirTemp("uploads", ".variants-")
	if err != nil {
		return err
	}
	var installed, saved []string
	defer func() {
		if err != nil {
			var restoreErr error
			for _, filename := range installed {
				restoreErr = errors.Join(restoreErr, os.Remove(filepath.Join("uploads", filename)))
			}
			for _, filename := range saved {
				restoreErr = errors.Join(restoreErr, os.Rename(filepath.Join(stage, filename+".bak"), filepath.Join("uploads", filename)))
			}
			if restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("还原失败，保留暂存目录 %s: %w", stage, restoreErr))
				return
			}
		}
		err = errors.Join(err, os.RemoveAll(stage))
	}()
	variants, err := service.GenerateVariantFiles(src, base, stage, specs)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		filename := base + "_" + spec.Name + ".jpg"
		dest := filepath.Join("uploads", filename)
		if err := os.Rename(dest, filepath.Join(stage, filename+".bak")); err == nil {
			saved = append(saved, filename)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(filepath.Join(stage, filename), dest); err != nil {
			return err
		}
		installed = append(installed, filename)
	}
	return update(filepath.Base(src), variants)
}
