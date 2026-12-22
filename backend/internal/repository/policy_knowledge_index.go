//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  知识库列表的一致性读取、变更摘要和筛选索引
//
//  Date: 2026-12-22
//  Author: mixlinker

package repository

import (
	"database/sql"
	"slices"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// ReadKnowledge 把配置、变更摘要、缺证计数和必要的回源查询固定在同一个数据库快照中。
func (r *PolicyRepo) ReadKnowledge(read func(*PolicyRepo) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return read(&PolicyRepo{db: tx})
	}, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
}

// KnowledgeRevision 标识当前可见政策和来源两个独立集合。
type KnowledgeRevision struct {
	// Policies 覆盖发布头、有效版本、维护状态及撤回结果。
	Policies string
	// Sources 覆盖来源版本和采集状态，栏目待办另按来源实时统计。
	Sources string
}

// knowledgeStamp 包含列表使用的全部可变政策字段。内容版只追加，重建时主键不复用。
const knowledgeStamp = `UNHEX(SHA2(JSON_ARRAY(v.policy_id,v.version,p.draft_revision,p.state,p.maintenance_paused,
 m.checked_on,m.review_due_at,m.fingerprint,m.verified_at,m.actor_id,m.last_update_at,
 m.status,m.reason,m.attempts,m.next_attempt_at,m.blocked,m.system_verified,` + replacedQuery + `),256))`

// sourceStamp 采集、确认、配置及父栏目变动均递增修订号，原文与摘要同事务写入。
const sourceStamp = `UNHEX(SHA2(JSON_ARRAY(id,revision,digest,enabled,status,attempted_at,checked_at,
 interval_hours,confirmed_digest,confirmed_at,changed_at,directory,directory_checked,parent_id,failure_count),256))`

// KnowledgeRevision 用带主键的定长二进制摘要做无序集合比较，不拉取正文或政策 JSON。
func (r *PolicyRepo) KnowledgeRevision() (KnowledgeRevision, error) {
	var result KnowledgeRevision
	q := r.knowledgeVersions().Where("p.current_version=v.version")
	if err := q.Select("HEX(BIT_XOR(" + knowledgeStamp + "))").Row().Scan(&result.Policies); err != nil {
		return result, err
	}
	err := r.db.Model(&model.PolicySource{}).Select("HEX(BIT_XOR(" + sourceStamp + "))").Row().Scan(&result.Sources)
	return result, err
}

// KnowledgePosition 保存列表顺序和单个政策的变更标识。
type KnowledgePosition struct {
	// PolicyID 是当前发布头的政策编号。
	PolicyID uint64
	// Stamp 与集合比较使用同一组字段。
	Stamp string
}

// KnowledgePositions 只在政策变更后按有效复核日和政策编号重排。
func (r *PolicyRepo) KnowledgePositions() ([]KnowledgePosition, error) {
	var rows []KnowledgePosition
	err := r.knowledgeVersions().Where("p.current_version=v.version").Select("v.policy_id," + knowledgeStamp + " AS stamp").
		Order(effectivePolicyDue + ",v.policy_id").Find(&rows).Error
	return rows, err
}

// KnowledgeChanges 只加载受影响的当前政策，排除列表不会使用的长段规则正文。
func (r *PolicyRepo) KnowledgeChanges(ids []uint64) ([]KnowledgePolicy, error) {
	var rows []KnowledgePolicy
	fields := effectivePolicyColumns + `, JSON_REMOVE(` + effectivePolicySnapshot + `,
 '$.conditions','$.exceptions','$.example','$.counterexample') AS snapshot,
 p.draft_revision,p.state,p.maintenance_paused paused,m.fingerprint run_fingerprint,
 m.verified_at run_verified_at,m.actor_id run_actor_id,m.last_update_at run_last_update_at,
 m.status run_status,m.reason run_reason,m.attempts run_attempts,m.next_attempt_at run_next_attempt_at`
	for batch := range slices.Chunk(ids, 500) {
		var part []KnowledgePolicy
		if err := r.knowledgeVersions().Where("p.current_version=v.version AND v.policy_id IN ?", batch).
			Select(fields).Find(&part).Error; err != nil {
			return nil, err
		}
		rows = append(rows, part...)
	}
	return rows, nil
}

// KnowledgeSourceInfo 只投影影响来源健康度、栏目和引文显示的字段。
type KnowledgeSourceInfo struct {
	// PolicySource 不含本次原文与确认原文。
	model.PolicySource
	// HasMaterial 区分未抓取与有原文但未读取的来源。
	HasMaterial bool
	// Stamp 与来源集合摘要共用同一份契约。
	Stamp string
}

// KnowledgeSourceInfo 仅在来源集合变化时读取修订清单，避免为无变化的来源反复计算原文长度。
func (r *PolicyRepo) KnowledgeSourceInfo(previous []KnowledgeSourceInfo) ([]KnowledgeSourceInfo, error) {
	var rows []KnowledgeSourceInfo
	if err := r.db.Model(&model.PolicySource{}).Select("id," + sourceStamp + " AS stamp").Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	old := make(map[uint64]*KnowledgeSourceInfo, len(previous))
	for i := range previous {
		old[previous[i].ID] = &previous[i]
	}
	var ids []uint64
	positions := make(map[uint64]int)
	for i, row := range rows {
		if before := old[row.ID]; before != nil && before.Stamp == row.Stamp {
			rows[i] = *before
			continue
		}
		positions[row.ID] = i
		ids = append(ids, row.ID)
	}
	for batch := range slices.Chunk(ids, 500) {
		var changed []KnowledgeSourceInfo
		if err := r.db.Model(&model.PolicySource{}).Select(`id,title,url,interval_hours,enabled,revision,status,digest,difference,
 attempted_at,checked_at,changed_at,confirmed_digest,confirmed_at,failure_count,last_error,directory,directory_checked,parent_id,
 OCTET_LENGTH(material)>0 AS has_material`).Where("id IN ?", batch).Find(&changed).Error; err != nil {
			return nil, err
		}
		for _, row := range changed {
			i := positions[row.ID]
			row.Stamp = rows[i].Stamp
			rows[i] = row
		}
	}
	return rows, nil
}

// KnowledgeMaterials 按已经去重的来源编号分批读取引文缺失的原文，处理后立即释放。
func (r *PolicyRepo) KnowledgeMaterials(ids []uint64, visit func(model.PolicySource)) error {
	for batch := range slices.Chunk(ids, 32) {
		var rows []model.PolicySource
		if err := r.db.Select("id", "material").Where("id IN ?", batch).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			visit(row)
		}
	}
	return nil
}

// KnowledgeIndex 将同一份不可变条目按各筛选条件建立位置索引。
type KnowledgeIndex struct {
	// totals 保存与筛选条件无关的统计。
	totals dto.PolicyKnowledge
	// rows 按复核日期和政策编号排列。
	rows []dto.PolicyKnowledgeItem
	// positions 只存下标，避免复制多份证据。
	positions map[string][]int
}

// NewKnowledgeIndex 按当前业务日和近三十天窗口重建筛选位置与全局统计。
func NewKnowledgeIndex(rows []dto.PolicyKnowledgeItem, deadline string, since time.Time, sources map[uint64]*model.PolicySource, pending map[uint64]int, healthy func(*model.PolicySource) bool) KnowledgeIndex {
	idx := KnowledgeIndex{
		rows:      rows,
		positions: make(map[string][]int),
	}
	out := &idx.totals
	out.Published = len(rows)
	out.Sources = len(sources)
	for id, row := range sources {
		if healthy(row) {
			out.Healthy++
		}
		if row.Status == "failed" {
			out.Failed++
		}
		if row.Difference != "" {
			out.Changed++
		}
		out.Discovered += pending[id]
	}
	pos := idx.positions
	for i, it := range rows {
		covered := len(it.Evidence) > 0
		for _, e := range it.Evidence {
			if e.Status != "ok" {
				covered = false
				break
			}
		}
		if covered {
			out.Covered++
		}
		pos[""] = append(pos[""], i)
		pos[it.Status] = append(pos[it.Status], i)
		if it.Eligible {
			pos["ready"] = append(pos["ready"], i)
		}
		if it.ReviewDueAt <= deadline {
			pos["due"] = append(pos["due"], i)
		}
		if it.LastUpdateAt != nil && !it.LastUpdateAt.Before(since) {
			pos["updated"] = append(pos["updated"], i)
		}
	}
	out.Ready, out.Due, out.Updated = len(pos["ready"]), len(pos["due"]), len(pos["updated"])
	out.Normal, out.Attention, out.Retrying = len(pos["normal"]), len(pos["attention"]), len(pos["retrying"])
	out.Future, out.Historical, out.Paused = len(pos["future"]), len(pos["historical"]), len(pos["paused"])
	return idx
}

// KnowledgePage 只复制命中页，避免调用方修改证据和时间指针后影响后续请求。
func (r *PolicyRepo) KnowledgePage(idx KnowledgeIndex, status string, page, size int) (dto.PolicyKnowledge, error) {
	out := idx.totals
	var missing int64
	if err := r.unresolvedResearch().Count(&missing).Error; err != nil {
		return out, err
	}
	out.Missing = int(missing)
	positions := idx.positions[status]
	out.Total = int64(len(positions))
	start := min(int64(page-1)*int64(size), out.Total)
	end := min(start+int64(size), out.Total)
	out.Items = make([]dto.PolicyKnowledgeItem, 0, end-start)
	for _, i := range positions[start:end] {
		item := idx.rows[i]
		item.Evidence = slices.Clone(item.Evidence)
		if item.NextAttemptAt != nil {
			at := *item.NextAttemptAt
			item.NextAttemptAt = &at
		}
		if item.LastUpdateAt != nil {
			at := *item.LastUpdateAt
			item.LastUpdateAt = &at
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
