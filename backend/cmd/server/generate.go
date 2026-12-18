package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/database"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"github.com/spf13/cobra"
	"golang.org/x/net/html"
)

func init() {
	var force, dryRun, pruneJPEG bool
	cmd := &cobra.Command{
		Use:   "generate-variants",
		Short: "从原图补生成 WebP 变体，或单独清理已替换的 JPEG",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.Load()
			db, err := database.InitMySQL(cfg)
			if err != nil {
				return err
			}
			pool, err := db.DB()
			if err != nil {
				return err
			}
			defer pool.Close()

			repos := repository.New(db)
			batch, err := loadVariantBatch(repos)
			if err != nil {
				return err
			}
			batch.update = func(name string, variants map[string]string) error {
				return updateVariantRecord(db, batch.records[name].media, variants)
			}
			batch.mark = service.New(repos, cfg).Media.MarkReferencedFiles
			if pruneJPEG {
				return batch.pruneJPEG(cmd.OutOrStdout(), dryRun)
			}
			refs, err := collectImageRefs(repos)
			if err != nil {
				return err
			}
			return batch.generateVariants(cmd.OutOrStdout(), refs, force, dryRun)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "重建归属明确的已登记 WebP 变体，默认仅补缺失或已登记的空文件")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只读预演，不写文件或更新数据库")
	cmd.Flags().BoolVar(&pruneJPEG, "prune-jpeg", false, "只清理有有效 WebP 替代且不再引用的已标记 JPEG，请先备份并预演")
	cmd.MarkFlagsMutuallyExclusive("force", "prune-jpeg")
	rootCmd.AddCommand(cmd)
}

// Inline and untyped links only need fallback sizes if no explicit use exists.
const fallbackImageContext = "fallback"

// Multiple uses can share a source.
type imageRefs map[string][]string

func (refs imageRefs) add(raw, context string) {
	_, name := service.ParseUploadImage(raw)
	if name == "" {
		return
	}
	if !slices.Contains(refs[name], context) {
		refs[name] = append(refs[name], context)
	}
}

func collectImageRefs(repos *repository.Repository) (imageRefs, error) {
	refs := make(imageRefs)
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

func (b *variantBatch) generateVariants(out io.Writer, refs imageRefs, force, dryRun bool) error {
	index, err := b.scanUploads(refs)
	if err != nil {
		return err
	}
	planned, skipped, failed := 0, 0, 0
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		contexts := refs[name]
		if len(contexts) == 0 {
			continue
		}
		if b.owners[strings.ToLower(name)] != "" {
			fmt.Fprintf(out, "SKIP %s 已登记为其他图片的变体\n", name)
			skipped++
			continue
		}
		slices.Sort(contexts)
		label := name + " [" + strings.Join(contexts, ", ") + "]"
		if !service.SupportsImageVariants(name) {
			fmt.Fprintf(out, "SKIP %s 不支持该文件格式\n", label)
			skipped++
			continue
		}
		base := variantBase(name)
		specs, err := mergeSpecs(contexts)
		if index.bases[strings.ToLower(base)] != name {
			err = fmt.Errorf("多个原图共用文件名前缀 %q", base)
		}
		var action string
		if err == nil {
			action, err = b.backfillImage(out, name, base, specs, index, force, dryRun)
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

func (b *variantBatch) backfillImage(out io.Writer, name, base string, specs []service.VariantSpec, index *uploadInventory, force, dryRun bool) (string, error) {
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
	record, registered := b.records[name]
	if _, original := service.ParseUploadImage(record.media.URL); registered && (record.media.ID == 0 || original != name) {
		return "", errors.New("登记记录重复、已软删除或与原图不符")
	}
	next := make(map[string]string)
	maps.Copy(next, record.urls)
	changes := make(map[string]os.FileInfo)
	var needed []service.VariantSpec
	for _, spec := range specs {
		target := spec.Filename(name)
		key := strings.ToLower(target)
		_, existing := service.ParseUploadImage(record.urls[spec.Name])
		if owner, known := b.owners[key]; index.used[key] || (known && (owner != name || existing != target)) {
			return "", fmt.Errorf("%s 已被登记或引用为其他文件", target)
		}
		if actual, found := index.files[key]; found && (actual != target || existing != target) {
			fmt.Fprintf(out, "KEEP %s 现有文件归属不明，跳过该规格\n", target)
			continue
		}
		if err := registerWebP(next, spec, name); err != nil {
			return "", err
		}
		if _, marked := next[legacyPrefix+spec.Name]; marked && b.owners[strings.ToLower(spec.LegacyFilename(base))] != name {
			return "", fmt.Errorf("%s 已被登记为其他文件", spec.LegacyFilename(base))
		}
		info, err := os.Lstat(filepath.Join("uploads", target))
		switch {
		case errors.Is(err, os.ErrNotExist):
			info = nil
		case err != nil:
			return "", err
		case !info.Mode().IsRegular():
			return "", fmt.Errorf("%s 不是普通文件", target)
		case existing != target:
			return "", fmt.Errorf("%s 在扫描后出现，请重新预演", target)
		case !force && info.Size() > 0:
			if _, err := checkImage(target, "webp"); err != nil {
				return "", fmt.Errorf("%s 损坏，核对后使用 --force: %w", target, err)
			}
			continue
		}
		needed = append(needed, spec)
		changes[target] = info
	}
	changed := registered && !maps.Equal(next, record.urls)
	if len(needed) == 0 && !changed {
		return "SKIP", nil
	}
	if dryRun {
		return "PLAN", nil
	}
	save := func() error {
		if !changed {
			return nil
		}
		return b.update(name, next)
	}
	if len(needed) == 0 {
		return "OK", save()
	}
	return "OK", replaceVariants(changes, func(dir string) error {
		_, err := service.GenerateVariantFiles(src, base, dir, needed)
		return err
	}, save)
}

// Stage on the upload volume. If installing any file or recording the URLs
// fails, restore this image's previous files, including missing variants.
func replaceVariants(before map[string]os.FileInfo, generate func(dir string) error, save func() error) (err error) {
	stage, err := os.MkdirTemp("uploads", ".variants-")
	if err != nil {
		return err
	}
	var saved []string
	installed := make(map[string]os.FileInfo)
	committed := false
	defer func() {
		if !committed {
			var restoreErr error
			for filename, expected := range installed {
				dest := filepath.Join("uploads", filename)
				if !sameFile(expected, dest) {
					restoreErr = errors.Join(restoreErr, fmt.Errorf("%s 已变化，未移除", filename))
					continue
				}
				restoreErr = errors.Join(restoreErr, os.Remove(dest))
			}
			for _, filename := range saved {
				dest := filepath.Join("uploads", filename)
				if !sameFile(nil, dest) {
					restoreErr = errors.Join(restoreErr, fmt.Errorf("%s 已占用，未覆盖", filename))
					continue
				}
				restoreErr = errors.Join(restoreErr, os.Rename(filepath.Join(stage, filename+".bak"), dest))
			}
			if restoreErr != nil {
				err = errors.Join(err, fmt.Errorf("还原失败，保留暂存目录 %s: %w", stage, restoreErr))
				return
			}
		}
		err = errors.Join(err, os.RemoveAll(stage))
	}()
	if generate != nil {
		if err := generate(stage); err != nil {
			return err
		}
	}
	for _, filename := range slices.Sorted(maps.Keys(before)) {
		dest := filepath.Join("uploads", filename)
		if !sameFile(before[filename], dest) {
			return fmt.Errorf("%s 在扫描后变化，请重新预演", filename)
		}
		if before[filename] != nil {
			if err := os.Rename(dest, filepath.Join(stage, filename+".bak")); err != nil {
				return err
			}
			saved = append(saved, filename)
		}
		if generate != nil {
			if err := os.Rename(filepath.Join(stage, filename), dest); err != nil {
				return err
			}
			installed[filename], err = os.Lstat(dest)
			if err != nil {
				return err
			}
		}
	}
	err = save()
	committed = err == nil
	return err
}

func sameFile(expected os.FileInfo, path string) bool {
	actual, err := os.Lstat(path)
	if expected == nil {
		return errors.Is(err, os.ErrNotExist)
	}
	return err == nil && actual.Mode().IsRegular() && os.SameFile(expected, actual) &&
		actual.Size() == expected.Size() && actual.ModTime().Equal(expected.ModTime())
}
