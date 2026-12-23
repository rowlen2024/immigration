//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  上传目录测试图片的准备与文件核对
//
//  Date: 2026-12-23
//  Author: mixlinker

// Package testimage 在单个测试专用的临时目录中生成和检查媒体文件。
package testimage

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Prepare 切换到临时目录，在 uploads 下生成指定尺寸的 PNG 文件并返回内容。
func Prepare(t *testing.T, name string, w, h int) []byte {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	src.SetNRGBA(0, 0, color.NRGBA{
		R: 123,
		G: 245,
		B: 1,
		A: 127,
	})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("uploads", name), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// WriteLegacy 在当前测试的上传目录中写入一张旧格式的 JPEG 变体。
func WriteLegacy(t *testing.T, name string, w, h int) {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("uploads", name), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

// AssertCleanupFiles 核对上传目录仅保留指定文件及其原始内容。
func AssertCleanupFiles(t *testing.T, names ...string) {
	t.Helper()
	entries, err := os.ReadDir("uploads")
	if err != nil || len(entries) != len(names) {
		t.Fatalf("uploads = %v, err = %v, want %v", entries, err, names)
	}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("uploads", name))
		if err != nil || string(data) != name {
			t.Errorf("expected original %s, got %q, err = %v", name, data, err)
		}
	}
}
