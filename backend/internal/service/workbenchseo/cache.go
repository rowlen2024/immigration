package workbenchseo

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// Cache 只保留最近一次的只读检查结果，不保留原稿、复查状态或查询条件。
type Cache struct {
	// mu 保护快照替换，读者在锁外使用已经完成的不可变索引。
	mu sync.Mutex
	// scope 将不同读取范围隔离，即使某个来源尚无记录。
	scope repository.WorkbenchScope
	// site 记录影响所有条目展示的站点配置。
	site Site
	// key 按来源顺序绑定类型、编号和实际检查输入。
	key [sha256.Size]byte
	// index 保存已完成查重和统计的快照。
	index *repository.WorkbenchIndex
}

// check 在筛选和翻页时复用同一份结果，强制刷新或输入发生变化时整体替换。
func (c *Cache) check(site Site, scope repository.WorkbenchScope, sources []repository.WorkbenchSource, refresh bool) *repository.WorkbenchIndex {
	revisions := make([][sha256.Size]byte, len(sources))
	h := sha256.New()
	for i := range sources {
		// 按实际字段计算，避免同一秒内多次修改或类目最后一个公开项目下架后继续命中。
		revisions[i] = snapshot.Digest(sources[i])
		h.Write(revisions[i][:])
	}
	var key [sha256.Size]byte
	h.Sum(key[:0])
	c.mu.Lock()
	defer c.mu.Unlock()
	if !refresh && c.index != nil && c.site == site && c.scope == scope && c.key == key {
		return c.index
	}
	d := newDisplay(site)
	rows := make([]repository.WorkbenchRow, len(sources))
	for i := range sources {
		rows[i].Item = d.render(&sources[i])
		rows[i].Item.Revision = hex.EncodeToString(revisions[i][:])
	}
	d.markConflicts(rows)
	c.scope, c.site, c.key = scope, site, key
	c.index = repository.NewWorkbenchIndex(rows, sources)
	return c.index
}
