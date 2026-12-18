package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"gorm.io/gorm"
)

// A single snapshot protects shared files (including soft-deleted records)
// and lets the batch restore existing metadata without per-image lookups.
type variantRecord struct {
	media model.Media
	urls  map[string]string
}

type variantBatch struct {
	records map[string]variantRecord
	owners  map[string]string // lower-case file -> unique original name, empty if shared
	update  func(name string, variants map[string]string) error
	mark    func(refs map[string]bool) error
}

func variantBase(filename string) string {
	return strings.TrimSuffix(filename, filepath.Ext(filename))
}

func loadVariantBatch(repos *repository.Repository) (*variantBatch, error) {
	rows, err := repos.Media.FindAllVariantRecords()
	if err != nil {
		return nil, fmt.Errorf("scan media: %w", err)
	}
	b := &variantBatch{records: make(map[string]variantRecord), owners: make(map[string]string)}
	for _, m := range rows {
		var urls map[string]string
		if len(m.Variants) != 0 {
			if err := json.Unmarshal(m.Variants, &urls); err != nil {
				return nil, fmt.Errorf("decode media %d: %w", m.ID, err)
			}
		}
		// Originals can never be used as output files, even if unreferenced.
		b.owners[strings.ToLower(m.Filename)] = ""
		if _, original := service.ParseUploadImage(m.URL); original != "" {
			b.owners[strings.ToLower(original)] = ""
		}
		for _, raw := range urls {
			_, name := service.ParseUploadImage(raw)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, exists := b.owners[key]; exists || m.DeletedAt.Valid {
				b.owners[key] = ""
			} else {
				b.owners[key] = m.Filename
			}
		}
		if _, duplicate := b.records[m.Filename]; duplicate || m.DeletedAt.Valid {
			b.records[m.Filename] = variantRecord{}
		} else {
			b.records[m.Filename] = variantRecord{media: m, urls: urls}
		}
	}
	return b, nil
}

type uploadInventory struct {
	files map[string]string // lower-case name -> exact name on disk, empty if ambiguous
	bases map[string]string // file stem -> unique source across disk, media and content
	used  map[string]bool   // includes srcset, navigation and embedded settings
}

func claimName(index map[string]string, key, file string) {
	if existing, found := index[key]; found && existing != file {
		index[key] = ""
	} else {
		index[key] = file
	}
}

// a.jpg and A.png share variant names on a case-insensitive volume. Check
// even unregistered files, including WebP originals imported by hand.
func (b *variantBatch) scanUploads(refs imageRefs) (*uploadInventory, error) {
	files, err := os.ReadDir("uploads")
	if err != nil {
		return nil, err
	}
	index := &uploadInventory{files: map[string]string{}, bases: map[string]string{}, used: map[string]bool{}}
	for name := range b.records {
		claimName(index.bases, strings.ToLower(variantBase(name)), name)
	}
	for _, file := range files {
		name := file.Name()
		if service.SupportsImageVariants(name) {
			key := strings.ToLower(name)
			claimName(index.files, key, name)
			claimName(index.bases, strings.ToLower(variantBase(name)), name)
			index.used[key] = false
		}
	}
	for name := range refs {
		claimName(index.bases, strings.ToLower(variantBase(name)), name)
		index.used[strings.ToLower(name)] = true
	}
	if err := b.mark(index.used); err != nil {
		return nil, fmt.Errorf("核对图片引用: %w", err)
	}
	return index, nil
}

// Fail closed if the record changed since the scan. The staging code then
// restores this image's files instead of overwriting newer metadata.
func updateVariantRecord(db *gorm.DB, m model.Media, variants map[string]string) error {
	data, err := json.Marshal(variants)
	if err != nil {
		return err
	}
	query := db.Model(&model.Media{}).Where("id = ? AND CAST(filename AS BINARY) = ? AND CAST(url AS BINARY) = ?", m.ID, m.Filename, m.URL)
	// The JSON scanner can return the literal "null" for a SQL NULL.
	if len(m.Variants) == 0 || string(m.Variants) == "null" {
		query = query.Where("(variants IS NULL OR JSON_TYPE(variants) = 'NULL')")
	} else {
		query = query.Where("variants = CAST(? AS JSON)", string(m.Variants))
	}
	result := query.Update("variants", string(data))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("媒体登记已变更，请重新预演")
	}
	return nil
}

const legacyPrefix = "legacy_"

// Only mark a JPEG for later retirement when this exact URL belonged to
// the matching size. Never adopt an unregistered file merely by its suffix.
func registerWebP(urls map[string]string, spec service.VariantSpec, original string) error {
	key := legacyPrefix + spec.Name
	webp, jpg := spec.Filename(original), spec.LegacyFilename(variantBase(original))
	if raw, ok := urls[key]; ok {
		if _, file := service.ParseUploadImage(raw); file != jpg {
			return fmt.Errorf("旧变体标记 %s 指向其他文件", key)
		}
	}
	if current := urls[spec.Name]; current != "" {
		_, file := service.ParseUploadImage(current)
		switch file {
		case jpg:
			urls[key] = "/uploads/" + url.PathEscape(jpg)
		case webp:
			return nil
		default:
			return fmt.Errorf("已登记的 %s 指向其他文件", spec.Name)
		}
	}
	urls[spec.Name] = "/uploads/" + url.PathEscape(webp)
	return nil
}

func checkImage(name, format string) (os.FileInfo, error) {
	path := filepath.Join("uploads", name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s 不是普通文件", name)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	_, actual, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	if format != actual {
		return nil, fmt.Errorf("%s 实际格式为 %s", name, actual)
	}
	return info, nil
}

// Pruning is a separate pass after the deployment/cache grace period.
// Read every source before moving any file, including inline and navigation links.
func (b *variantBatch) pruneJPEG(out io.Writer, dryRun bool) error {
	index, err := b.scanUploads(nil)
	if err != nil {
		return err
	}
	specs, _ := service.GetContextSpecs(service.UploadContextGeneral)
	processed, failed := 0, 0
	for _, name := range slices.Sorted(maps.Keys(b.records)) {
		row := b.records[name]
		retire := make(map[string]os.FileInfo)
		next := maps.Clone(row.urls)
		for _, spec := range specs {
			key := legacyPrefix + spec.Name
			if _, ok := row.urls[key]; !ok {
				continue
			}
			file, err := b.retirableFile(row, spec, index)
			if err != nil {
				fmt.Fprintf(out, "KEEP %s %s %v\n", name, key, err)
				continue
			}
			retire[file.Name()] = file
			delete(next, key)
		}
		if len(retire) == 0 {
			continue
		}
		if !dryRun {
			err := replaceVariants(retire, nil, func() error { return b.update(name, next) })
			if err != nil {
				fmt.Fprintf(out, "FAIL %s %v\n", name, err)
				failed++
				continue
			}
		}
		action := "PLAN"
		if !dryRun {
			action = "PRUNED"
		}
		fmt.Fprintf(out, "%s %s %q\n", action, name, slices.Sorted(maps.Keys(retire)))
		processed += len(retire)
	}
	fmt.Fprintf(out, "dry-run=%t 清理 %d 张 JPEG，失败 %d 组\n", dryRun, processed, failed)
	if failed != 0 {
		return fmt.Errorf("%d 组 JPEG 清理失败", failed)
	}
	return nil
}

func (b *variantBatch) retirableFile(row variantRecord, spec service.VariantSpec, index *uploadInventory) (os.FileInfo, error) {
	_, original := service.ParseUploadImage(row.media.URL)
	_, old := service.ParseUploadImage(row.urls[legacyPrefix+spec.Name])
	_, current := service.ParseUploadImage(row.urls[spec.Name])
	base := variantBase(original)
	if original == "" || original != row.media.Filename || index.files[strings.ToLower(original)] != original ||
		index.bases[strings.ToLower(base)] != original ||
		old != spec.LegacyFilename(base) || current != spec.Filename(original) {
		return nil, errors.New("文件名与登记不符或原图有同名前缀冲突")
	}
	for _, file := range []string{old, current} {
		key := strings.ToLower(file)
		if b.owners[key] != original || index.files[key] != file {
			return nil, fmt.Errorf("无法确定 %s 的归属", file)
		}
	}
	if index.used[strings.ToLower(old)] {
		return nil, errors.New("旧图仍在使用")
	}
	if info, err := os.Lstat(filepath.Join("uploads", original)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("无法核实原图")
	}
	if _, err := checkImage(current, "webp"); err != nil {
		return nil, fmt.Errorf("无法核实替代图 %s: %w", current, err)
	}
	return checkImage(old, "jpeg")
}
