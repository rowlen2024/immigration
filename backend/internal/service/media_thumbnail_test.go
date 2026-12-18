package service

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"

	"golang.org/x/image/webp"
)

// 所有文件测试只读写各自的临时上传目录。
func prepareImage(t *testing.T, name string, w, h int) []byte {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	src.SetNRGBA(0, 0, color.NRGBA{R: 123, G: 245, B: 1, A: 127})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("uploads", name), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGenerateWebPVariants(t *testing.T) {
	raw := prepareImage(t, "source.png", 513, 171)
	specs, _ := GetContextSpecs(UploadContextGeneral)
	urls, err := GenerateVariantFiles("uploads/source.png", "source", "uploads", specs)
	if err != nil || len(urls) != len(specs) {
		t.Fatalf("generate: %v, %v", urls, err)
	}
	for name, want := range map[string]image.Point{
		"thumb": {X: 171, Y: 171}, "sm": {X: 400, Y: 133}, "md": {X: 513, Y: 171}, "lg": {X: 513, Y: 171},
	} {
		filename := "source.png_" + name + ".webp"
		got, ok := uploadImageSize(filename)
		if !ok || got.format != "webp" || got.width != want.X || got.height != want.Y || urls[name] != "/uploads/"+filename {
			t.Errorf("%s: size %+v, url %s", name, got, urls[name])
		}
	}
	if jpg, _ := filepath.Glob("uploads/*.jpg"); len(jpg) != 0 {
		t.Errorf("unexpected JPEGs: %v", jpg)
	}
	if after, err := os.ReadFile("uploads/source.png"); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("source image changed")
	}
}

func TestGenerateWebPLosslessAndRollback(t *testing.T) {
	prepareImage(t, "qr.png", 9, 9)
	specs, _ := GetContextSpecs(UploadContextQRCode)
	if _, err := GenerateVariantFiles("uploads/qr.png", "qr", "uploads", specs[1:2]); err != nil {
		t.Fatal(err)
	}
	// 第二张文件已存在，不能覆盖，也不能遗留本轮刚生成的第一张。
	if _, err := GenerateVariantFiles("uploads/qr.png", "qr", "uploads", specs); err == nil {
		t.Fatal("expected a name conflict")
	}
	if _, err := os.Stat("uploads/qr.png_thumb.webp"); !os.IsNotExist(err) {
		t.Fatalf("unexpected partial variant: %v", err)
	}
	file, err := os.Open("uploads/qr.png_sm.webp")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := webp.Decode(file)
	if err != nil || img.Bounds().Size() != image.Pt(9, 9) {
		t.Fatalf("decode WebP: %v", err)
	}
	if pixel := color.NRGBAModel.Convert(img.At(0, 0)); pixel != (color.NRGBA{R: 123, G: 245, B: 1, A: 127}) {
		t.Errorf("lossless pixel changed: %v", pixel)
	}
	if src, err := openVariantSource("uploads/qr.png_sm.webp"); err != nil || src.At(0, 0) != img.At(0, 0) {
		t.Errorf("lossless WebP source should retain its color: %v", err)
	}
}

func TestImageSizeTracksReplacementAndRemoval(t *testing.T) {
	prepareImage(t, "replace.png", 50, 35)
	if got, ok := uploadImageSize("replace.png"); !ok || got.width != 50 || got.height != 35 {
		t.Fatalf("expected real dimensions, got %+v", got)
	}
	if err := os.WriteFile("uploads/replace.png", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := uploadImageSize("replace.png"); ok {
		t.Error("stale dimensions after file replacement")
	}
	if err := os.Remove("uploads/replace.png"); err != nil {
		t.Fatal(err)
	}
	if _, ok := uploadImageSize("replace.png"); ok {
		t.Error("stale dimensions after file removal")
	}
}

func writeLegacyImage(t *testing.T, name string, w, h int) {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("uploads", name), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveImageVariants(t *testing.T) {
	prepareImage(t, "photo.png", 640, 498)
	writeLegacyImage(t, "banner.v2.JPG", 640, 498)
	if _, err := GenerateVariantsForContext("uploads/photo.png", "source", UploadContextFavicon); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("uploads/source.png_thumb.webp", "uploads/a b.webp"); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"photo_sm.jpg", "a b_sm.jpg", "banner.v2_sm.jpg"} {
		writeLegacyImage(t, file, 357, 201)
	}
	for _, test := range []struct{ original, small string }{
		{"/uploads/photo.png?v=1.2#hero", "/uploads/photo_sm.jpg?v=1.2#hero"},
		{"https://www.northstarvisa.com/uploads/a%20b.webp?r=1.2#p", "https://www.northstarvisa.com/uploads/a%20b_sm.jpg?r=1.2#p"},
		{"//northstarvisa.com/uploads/banner.v2.JPG", "//northstarvisa.com/uploads/banner.v2_sm.jpg"},
	} {
		got := ResolveImageVariants(test.original, UploadContextCase)
		if got["sm"].Width != 357 || got["sm"].Height != 201 || got["sm"].URL != test.small {
			t.Errorf("case variants for %q = %+v", test.original, got)
		}
	}
	const url = "/uploads/photo.png?v=1.2#hero"
	if _, err := GenerateVariantsForContext("uploads/photo.png", "photo", UploadContextCase); err != nil {
		t.Fatal(err)
	}
	got := ResolveImageVariants(url, UploadContextCase)
	if len(got) != 4 || got["original"].URL != url || got["original"].Height != 498 ||
		got["sm"].URL != "/uploads/photo.png_sm.webp?v=1.2#hero" || got["sm"].Width != 400 || got["sm"].Height != 225 {
		t.Fatalf("expected WebP with measured sizes: %+v", got)
	}
	if err := os.WriteFile("uploads/photo.png_sm.webp", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if sm := ResolveImageVariants(url, UploadContextCase)["sm"]; sm.URL != "/uploads/photo_sm.jpg?v=1.2#hero" {
		t.Fatalf("expected legacy fallback, got %+v", sm)
	}
	if err := os.Remove("uploads/photo_sm.jpg"); err != nil {
		t.Fatal(err)
	}
	if _, ok := ResolveImageVariants(url, UploadContextCase)["sm"]; ok {
		t.Fatal("missing or broken variants must be omitted")
	}
	for _, original := range []string{
		"", "/assets/hero.jpg", "/uploads/logo.svg", "/uploads/.png", "/uploads/a%2Fb.jpg", "/uploads/missing.jpg",
		"/uploads/../private.jpg", "https://northstarvisa.com.example.org/uploads/a.png",
		"ftp://northstarvisa.com/uploads/a.png", "//user@northstarvisa.com/uploads/a.png",
	} {
		if got := ResolveImageVariants(original, UploadContextProject); got != nil {
			t.Errorf("unexpected variants for %q: %v", original, got)
		}
	}
}

func TestPortraitJPEGWithOrientation(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 480, 240)), nil); err != nil {
		t.Fatal(err)
	}
	// JPEG APP1 内嵌一个小端 TIFF，唯一的 IFD 条目是 Orientation=6（顺时针 90°）。
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00II\x2a\x00\x08\x00\x00\x00\x01\x00" +
		"\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	portrait := append([]byte{0xff, 0xd8}, exif...)
	portrait = append(portrait, buf.Bytes()[2:]...)
	if err := os.WriteFile("uploads/camera.jpg", portrait, 0600); err != nil {
		t.Fatal(err)
	}
	svc := &MediaService{repo: &mockMediaRepo{}}
	data, err := svc.Upload(&model.Media{Filename: "camera.jpg", URL: "/uploads/camera.jpg"}, UploadContextGeneral)
	if err != nil || data.Width != 240 || data.Height != 480 {
		t.Fatalf("wrong upload orientation: %+v, %v", data, err)
	}
	got := displayRichText(`<img src="/uploads/camera.jpg">`)
	if !strings.Contains(got, `width="240" height="480"`) || !strings.Contains(got, "camera.jpg_sm.webp 150w") {
		t.Fatalf("wrong portrait size or candidates: %s", got)
	}
}

func TestGIFKeepsAnimationAndOriginalDimensions(t *testing.T) {
	prepareImage(t, "photo.png", 32, 24)
	writeLegacyImage(t, "motion_sm.jpg", 32, 24)
	var buf bytes.Buffer
	movie := &gif.GIF{Delay: []int{10, 10}}
	for _, c := range []color.Color{color.Black, color.White} {
		frame := image.NewPaletted(image.Rect(0, 0, 32, 24), color.Palette{c})
		movie.Image = append(movie.Image, frame)
	}
	if err := gif.EncodeAll(&buf, movie); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("uploads/motion.gif", buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	svc := &MediaService{repo: &mockMediaRepo{}}
	data, err := svc.Upload(&model.Media{Filename: "motion.gif", URL: "/uploads/motion.gif"}, UploadContextGeneral)
	if err != nil || string(data.Variants) != "null" || data.Width != 32 || data.Height != 24 {
		t.Fatalf("unexpected GIF upload: %+v, %v", data, err)
	}
	got := displayRichText(`<img src="/uploads/motion.gif">`)
	if !strings.Contains(got, `width="32" height="24"`) || strings.Contains(got, "srcset") {
		t.Fatalf("animated image was replaced: %s", got)
	}
}

func TestWebPVariantsDoNotShareStems(t *testing.T) {
	prepareImage(t, "photo.png", 64, 32)
	writeLegacyImage(t, "photo.jpg", 32, 16)
	writeLegacyImage(t, "photo_sm.jpg", 32, 16)
	if _, err := GenerateVariantsForContext("uploads/photo.png", "photo", UploadContextCase); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("uploads/photo.png_thumb.webp", "uploads/photo_thumb.webp"); err != nil {
		t.Fatal(err)
	}
	if got := ResolveImageVariants("/uploads/photo.jpg", UploadContextCase); len(got) != 1 || got["original"].Width != 32 {
		t.Fatalf("independent image or another format selected: %v", got)
	}
	if got := ResolveImageVariants("/uploads/photo.jpeg", UploadContextCase); got != nil {
		t.Fatalf("resolved candidates despite missing source: %v", got)
	}
}
