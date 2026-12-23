//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原图尺寸读取与缓存
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/disintegration/imageorient"
)

// imageSize 是读取图片头并应用方向标记后的展示尺寸。
type imageSize struct {
	// width 是展示宽度，单位为像素。
	width int
	// height 是展示高度，单位为像素。
	height int
	// format 是解码器识别的图片格式。
	format string
}

// cachedSize 把图片尺寸与上次读取时的文件状态绑定。
type cachedSize struct {
	// info 用于确认原文件尚未被替换。
	info os.FileInfo
	// size 保留已读取的图片格式和尺寸。
	size imageSize
}

// 文件在后台上传或由独立的命令行工具替换。只缓存已验证的图片头，
// 每次读取先核对文件状态，避免迁移或删除后仍给浏览器下发旧地址。
var imageSizes = struct {
	sync.Mutex
	entries map[string]cachedSize
}{entries: make(map[string]cachedSize)}

// name 由 ParseUploadImage 校验，或由服务端根据原图名生成。
func uploadImageSize(name string) (imageSize, bool) {
	path := filepath.Join("uploads", name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return imageSize{}, false
	}
	imageSizes.Lock()
	old, found := imageSizes.entries[path]
	imageSizes.Unlock()
	if found && old.info.Size() == info.Size() && old.info.ModTime().Equal(info.ModTime()) && os.SameFile(old.info, info) {
		return old.size, true
	}

	file, err := os.Open(path)
	if err != nil {
		return imageSize{}, false
	}
	defer file.Close()
	// 与生成变体时的 AutoOrientation 保持一致，避免竖拍 JPEG 的宽高颠倒。
	cfg, format, err := imageorient.DecodeConfig(file)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return imageSize{}, false
	}
	size := imageSize{cfg.Width, cfg.Height, format}
	imageSizes.Lock()
	if len(imageSizes.entries) >= 8192 {
		clear(imageSizes.entries)
	}
	imageSizes.entries[path] = cachedSize{info, size}
	imageSizes.Unlock()
	return size, true
}
