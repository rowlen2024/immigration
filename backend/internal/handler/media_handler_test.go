package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/media"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 落盘和图片处理走真实上传路径，数据库仅生成 SQL。
func uploadTestImage(t *testing.T, context string, padding int) *dto.MediaUploadResponse {
	t.Helper()
	t.Chdir(t.TempDir())
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN: "unused:unused@tcp(localhost:9910)/unused", SkipInitializeWithVersion: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	defer repository.SetDefaultDB(nil)
	h := New(db, &config.Config{})
	var raw, body bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 320, 240))); err != nil {
		t.Fatal(err)
	}
	raw.Write(make([]byte, padding))
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("context", "general"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/media/upload?context="+context, &body)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	h.UploadMedia(c)
	if context == "invalid" {
		if _, err := os.Stat(uploadDir); w.Code != http.StatusBadRequest || !os.IsNotExist(err) {
			t.Fatalf("invalid context wrote files or returned wrong status: %d, %v", w.Code, err)
		}
		return nil
	}
	var resp struct {
		Data dto.MediaUploadResponse
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || w.Code != http.StatusCreated || resp.Data.Media == nil {
		t.Fatalf("upload failed: %v, %d, %s", err, w.Code, w.Body.String())
	}
	data := resp.Data
	saved, err := os.ReadFile(filepath.Join(uploadDir, data.Filename))
	if err != nil || !bytes.Equal(raw.Bytes(), saved) || data.SizeBytes != uint64(raw.Len()) ||
		data.Width != 320 || data.Height != 240 || data.URL != "/uploads/"+data.Filename {
		t.Fatalf("original file or metadata changed: %v, %s", err, w.Body.String())
	}
	return &data
}

func TestUploadMediaPreservesLargeOriginal(t *testing.T) {
	data := uploadTestImage(t, media.UploadContextCase, 5<<20)
	var files map[string]string
	if err := json.Unmarshal(data.Variants, &files); err != nil || len(files) != 3 {
		t.Fatalf("unexpected variants: %v, %s", err, data.Variants)
	}
	public := media.ResolveImageVariants(data.URL, media.UploadContextCase)
	for _, name := range []string{"thumb", "sm", "md"} {
		if !strings.HasSuffix(files[name], "_"+name+".webp") || files[name] != public[name].URL {
			t.Fatalf("missing or inconsistent %s: %s, %+v", name, data.Variants, public)
		}
	}
	if entries, err := os.ReadDir(uploadDir); err != nil || len(entries) != 4 || public["md"].Width != 320 || public["md"].Height != 180 {
		t.Fatalf("unexpected output: %v, %v, %+v", err, entries, public)
	}
}

func TestUploadMediaRejectsUnknownContextBeforeSaving(t *testing.T) {
	uploadTestImage(t, "invalid", 0)
}
