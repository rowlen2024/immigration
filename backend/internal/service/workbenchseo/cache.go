package workbenchseo

import (
	"crypto/sha256"
	"encoding/binary"
	"io"
	"sync"

	"mygo-immigration/backend/internal/model"
)

// Cache 只保留最近一次的只读检查结果。零值可用，不保存原稿、复查状态或查询条件。
type Cache struct {
	mu   sync.Mutex
	site Site
	key  [sha256.Size]byte
	rows map[uint64]Result
}

// Analyze 在来源、顺序、文案或品牌变化后重算。调用方不得直接修改返回值或其切片。
func (c *Cache) Analyze(site Site, pages []model.Page, refresh bool) map[uint64]Result {
	key := digest(pages)
	c.mu.Lock()
	defer c.mu.Unlock()
	if refresh || c.rows == nil || c.site != site || c.key != key {
		c.rows = Analyze(site, pages)
		c.site = site
		c.key = key
	}
	return c.rows
}

// 同秒更新也可能改变结果，按实际参与展示的字段及长度生成摘要。
func digest(pages []model.Page) [sha256.Size]byte {
	h := sha256.New()
	var buf [8]byte
	number := func(n uint64) {
		binary.LittleEndian.PutUint64(buf[:], n)
		h.Write(buf[:])
	}
	field := func(s string) {
		number(uint64(len(s)))
		io.WriteString(h, s)
	}
	for i := range pages {
		p := &pages[i]
		number(p.ID)
		field(p.Slug)
		field(p.Title)
		field(p.MetaTitle)
		field(p.MetaDescription)
		if trim(p.MetaDescription) == "" {
			field(p.Content)
		}
	}
	var key [sha256.Size]byte
	h.Sum(key[:0])
	return key
}
