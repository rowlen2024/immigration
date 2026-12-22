//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策知识库列表变更跟踪、引文复用和实时核验隔离
//
//  Date: 2026-12-22
//  Author: mixlinker

package knowledge

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/source"
)

// List 每个服务仅保存最新一份只读列表，事务提交成功才发布。
type List struct {
	// repo 是与该索引一一对应的政策仓储。
	repo *repository.PolicyRepo
	// access 在读事务中取得授权范围。
	access func(*repository.PolicyRepo, bool) (Access, error)
	// current 供未发生变化的请求并发读取。
	current atomic.Pointer[knowledgeSnapshot]
	// refresh 让同一时刻的首次加载和失效重算共用结果，等待可由请求取消。
	refresh chan struct{}
}

// knowledgeSnapshot 只保留列表需要的元数据和摘录，不持有来源原文或政策快照。
type knowledgeSnapshot struct {
	// revision 标识构建列表时的可见政策与来源。
	revision repository.KnowledgeRevision
	// library 保存当次授权、栏目、来源元数据与仍在使用的引文。
	library policyLibrary
	// sources 保留不含正文的投影，单独改政策不再重查来源。
	sources []repository.KnowledgeSourceInfo
	// stamps 供引用关系和上级栏目的变更判断使用。
	stamps map[uint64]string
	// order 保存数据库给出的当前政策顺序。
	order []repository.KnowledgePosition
	// entries 用于逐政策复用未受影响的核验结果。
	entries map[uint64]knowledgeEntry
	// index 支持按状态直接取页。
	index repository.KnowledgeIndex
	// nextSource 是最早的来源开始有效或失效时间。
	nextSource time.Time
	// oldestUpdate 是仍处于近三十天窗口内的最早更新时间。
	oldestUpdate time.Time
}

// knowledgeEntry 绑定一条政策的可变字段、输出和使用的引文。
type knowledgeEntry struct {
	// stamp 对应当前可见内容版和维护记录。
	stamp string
	// item 是未向调用方暴露的只读结果。
	item dto.PolicyKnowledgeItem
	// quotes 用于在下次重建时只保留仍被引用的摘录。
	quotes []quoteKey
}

// quoteKey 以完整 URL 区分同一 PDF 的不同页，原文变化或换源后不能沿用旧定位。
type quoteKey struct {
	// id 是实际命中的登记来源。
	id uint64
	// digest 绑定采集入库时计算的完整原文摘要。
	digest string
	// url 保留引文的页码片段。
	url string
	// text 是政策中登记的原始短引。
	text string
}

// quoteResult 只缓存定位结论和截取后的有限上下文。
type quoteResult struct {
	// status 是唯一命中、歧义或缺失的结论。
	status string
	// excerpt 只保留短引上下文。
	excerpt string
}

// citationKey 使用政策原始引文与对应已采集原件构造定位键。
func citationKey(row *model.PolicySource, src policy.Source) quoteKey {
	return quoteKey{
		id:     row.ID,
		digest: row.Digest,
		url:    src.URL,
		text:   src.Quote,
	}
}

// locate 核验及维护直接在事务内加载的原件中定位，只有列表使用预先批量定位的结果。
func (lib policyLibrary) locate(row *model.PolicySource, src policy.Source) (string, string) {
	if lib.excerpts == nil {
		return evidence.SourceExcerpt(row.Material, src)
	}
	result := lib.excerpts[citationKey(row, src)]
	return result.status, result.excerpt
}

// New 为一个政策库创建独立的列表索引。
func New(repo *repository.PolicyRepo, access func(*repository.PolicyRepo, bool) (Access, error)) *List {
	return &List{
		repo:    repo,
		access:  access,
		refresh: make(chan struct{}, 1),
	}
}

// Page 用同一时刻判定时效、适用日、到期窗口和近三十天统计。
func (cache *List) Page(ctx context.Context, status string, page, size int, now time.Time) (dto.PolicyKnowledge, error) {
	repo := cache.repo.ForRequest(ctx)
	if cache.current.Load() != nil {
		out, hit, err := cache.read(repo, status, page, size, now, false)
		if err != nil || hit {
			return out, err
		}
	}
	// 等待刷新不能占用事务连接。取得刷新权后重读事实，避免旧事务覆盖较新结果。
	select {
	case cache.refresh <- struct{}{}:
		defer func() { <-cache.refresh }()
	case <-ctx.Done():
		return dto.PolicyKnowledge{}, ctx.Err()
	}
	out, _, err := cache.read(repo, status, page, size, now, true)
	return out, err
}

// read 在同一个只读事务中核对版本并分页，只有持有刷新权的调用才会发布新索引。
func (cache *List) read(repo *repository.PolicyRepo, status string, page, size int, now time.Time, refresh bool) (dto.PolicyKnowledge, bool, error) {
	var out dto.PolicyKnowledge
	var built *knowledgeSnapshot
	var hit bool
	err := repo.ReadKnowledge(func(r *repository.PolicyRepo) error {
		cfg, err := cache.access(r, false)
		if err != nil {
			return err
		}
		pending, err := r.PendingDirectories(false, nil)
		if err != nil {
			return err
		}
		rev, err := r.KnowledgeRevision()
		if err != nil {
			return err
		}
		snapshot := cache.current.Load()
		if !snapshot.matches(rev, cfg, pending, now) {
			if !refresh {
				return nil
			}
			built, err = buildKnowledgeSnapshot(r, snapshot, rev, cfg, pending, now)
			if err != nil {
				return err
			}
			snapshot = built
		}
		hit = true
		out, err = r.KnowledgePage(snapshot.index, status, page, size)
		out.AutoEnabled, out.ModelDailyLimit = cfg.MonitorEnabled && cfg.AutoReview, cfg.ModelDailyLimit
		return err
	})
	if err != nil {
		return dto.PolicyKnowledge{}, false, err
	}
	if built != nil {
		cache.current.Store(built)
	}
	return out, hit, nil
}

// sameAccess 比对实际授权，覆盖尚未写入数据库时由环境配置提供的来源范围。
func (lib policyLibrary) sameAccess(cfg Access) bool {
	return lib.cfg.MonitorEnabled == cfg.MonitorEnabled && slices.Equal(lib.cfg.SourceURLs, cfg.SourceURLs) && slices.Equal(lib.cfg.SourcePrefixes, cfg.SourcePrefixes)
}

// matches 即使没有写库也要识别跨日、来源过期、时钟回拨和三十天滑窗移出。
func (snap *knowledgeSnapshot) matches(rev repository.KnowledgeRevision, cfg Access, pending map[uint64]int, now time.Time) bool {
	return snap != nil && snap.revision == rev && snap.library.sameAccess(cfg) && maps.Equal(snap.library.pending, pending) &&
		!now.Before(snap.library.now) && evidence.Day(now) == evidence.Day(snap.library.now) &&
		(snap.nextSource.IsZero() || now.Before(snap.nextSource)) &&
		(snap.oldestUpdate.IsZero() || !now.AddDate(0, 0, -30).After(snap.oldestUpdate))
}

// buildKnowledgeSnapshot 复用未变化的集合，只有受影响的政策需要重新检查。
func buildKnowledgeSnapshot(r *repository.PolicyRepo, prev *knowledgeSnapshot, rev repository.KnowledgeRevision, cfg Access, pending map[uint64]int, now time.Time) (*knowledgeSnapshot, error) {
	if prev == nil {
		prev = &knowledgeSnapshot{}
	}
	next := &knowledgeSnapshot{
		revision: rev,
		order:    prev.order,
		sources:  prev.sources,
		entries:  make(map[uint64]knowledgeEntry),
		stamps:   make(map[uint64]string),
		library: policyLibrary{
			cfg:       cfg,
			now:       now,
			pending:   pending,
			byID:      make(map[uint64]*model.PolicySource),
			byURL:     make(map[string]*model.PolicySource),
			available: make(map[uint64]bool),
			excerpts:  make(map[quoteKey]quoteResult),
		},
	}
	var err error
	if prev.revision.Policies != rev.Policies {
		next.order, err = r.KnowledgePositions()
		if err != nil {
			return nil, err
		}
	}
	if prev.revision.Sources != rev.Sources {
		next.sources, err = r.KnowledgeSourceInfo(prev.sources)
		if err != nil {
			return nil, err
		}
	}
	next.prepareSources()
	if err := next.refreshPolicies(r, prev); err != nil {
		return nil, err
	}
	rows := make([]dto.PolicyKnowledgeItem, 0, len(next.order))
	since := now.AddDate(0, 0, -30)
	for _, pos := range next.order {
		it := next.entries[pos.PolicyID].item
		rows = append(rows, it)
		if at := it.LastUpdateAt; at != nil && !at.Before(since) && (next.oldestUpdate.IsZero() || at.Before(next.oldestUpdate)) {
			next.oldestUpdate = *at
		}
	}
	lib := next.library
	next.index = repository.NewKnowledgeIndex(rows, evidence.Day(now.AddDate(0, 0, 7)), since, lib.byID, pending, func(row *model.PolicySource) bool {
		return lib.usable(row) && source.Confirmed(*row) && lib.directoryReady(row)
	})
	return next, nil
}

// prepareSources 计算各来源当前可用性和下一个不依赖写库的时效变化点。
func (snap *knowledgeSnapshot) prepareSources() {
	lib := snap.library
	for i := range snap.sources {
		info := &snap.sources[i]
		row := &info.PolicySource
		snap.stamps[row.ID] = info.Stamp
		lib.byID[row.ID] = row
		lib.byURL[policyfetch.ResourceURL(row.URL)] = row
		lib.available[row.ID] = lib.sourceUsable(row, info.HasMaterial)
		if row.CheckedAt == nil {
			continue
		}
		boundary := *row.CheckedAt
		if !boundary.After(lib.now) {
			// 截止时刻本身仍可用。
			boundary = source.MaintenanceUntil(*row).Add(time.Nanosecond)
		}
		if boundary.After(lib.now) && (snap.nextSource.IsZero() || boundary.Before(snap.nextSource)) {
			snap.nextSource = boundary
		}
	}
}

// referencesChanged 同时检查新增或移除的直接来源、每级上游栏目和公告待办。
func (snap *knowledgeSnapshot) referencesChanged(prev *knowledgeSnapshot, item dto.PolicyKnowledgeItem) bool {
	lib := snap.library
	for _, ref := range item.Evidence {
		row := lib.byURL[policyfetch.ResourceURL(ref.URL)]
		if row == nil {
			if ref.SourceID != 0 {
				return true
			}
			continue
		}
		if row.ID != ref.SourceID {
			return true
		}
		for depth := 0; row != nil && depth < len(lib.byID); depth++ {
			id := row.ID
			if snap.stamps[id] != prev.stamps[id] || lib.pending[id] != prev.library.pending[id] || lib.available[id] != prev.library.available[id] {
				return true
			}
			if _, wasPresent := prev.stamps[row.ParentID]; wasPresent != (lib.byID[row.ParentID] != nil) {
				return true
			}
			row = lib.byID[row.ParentID]
		}
	}
	return false
}

// refreshPolicies 只重新读取变动的列表字段，撤回或失去授权的引文不会留在新索引里。
func (snap *knowledgeSnapshot) refreshPolicies(r *repository.PolicyRepo, prev *knowledgeSnapshot) error {
	lib := snap.library
	global := !prev.library.sameAccess(lib.cfg) || evidence.Day(prev.library.now) != evidence.Day(lib.now)
	var ids []uint64
	for _, pos := range snap.order {
		entry := prev.entries[pos.PolicyID]
		if global || entry.stamp != pos.Stamp || snap.referencesChanged(prev, entry.item) {
			ids = append(ids, pos.PolicyID)
			snap.entries[pos.PolicyID] = knowledgeEntry{stamp: pos.Stamp}
			continue
		}
		snap.entries[pos.PolicyID] = entry
		for _, key := range entry.quotes {
			lib.excerpts[key] = prev.library.excerpts[key]
		}
	}
	policies, err := r.KnowledgeChanges(ids)
	if err != nil {
		return err
	}
	// 一份原文可能被多条政策、多页引文共享。相同摘要只定位新增的引文。
	missing := make(map[uint64]map[quoteKey]policy.Source)
	var sources []uint64
	for _, p := range policies {
		entry := snap.entries[p.PolicyID]
		for _, src := range p.Snapshot.Sources {
			row := lib.byURL[policyfetch.ResourceURL(src.URL)]
			if !lib.usable(row) {
				continue
			}
			key := citationKey(row, src)
			entry.quotes = append(entry.quotes, key)
			if result, ok := prev.library.excerpts[key]; ok {
				lib.excerpts[key] = result
				continue
			}
			if missing[row.ID] == nil {
				sources = append(sources, row.ID)
				missing[row.ID] = make(map[quoteKey]policy.Source)
			}
			missing[row.ID][key] = src
		}
		snap.entries[p.PolicyID] = entry
	}
	if err := r.KnowledgeMaterials(sources, func(row model.PolicySource) {
		for key, src := range missing[row.ID] {
			status, excerpt := evidence.SourceExcerpt(row.Material, src)
			lib.excerpts[key] = quoteResult{
				status:  status,
				excerpt: excerpt,
			}
		}
	}); err != nil {
		return err
	}
	for _, p := range policies {
		entry := snap.entries[p.PolicyID]
		entry.item = lib.check(p).Item
		snap.entries[p.PolicyID] = entry
	}
	return nil
}
