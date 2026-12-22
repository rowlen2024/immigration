//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  按保存时的引用和页面摘要复核政策影响
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"encoding/hex"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// policyPageDigest 在读取历史记录时识别缺失或损坏的摘要，无法确认的记录不得沿用审核结果。
func policyPageDigest(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return [32]byte{}
	}
	return [32]byte(raw)
}

// ClassifyPages 按查询范围复查实际引用，单项政策的结论不覆盖同页其他引用。
func ClassifyPages(q repository.PolicyReviewsQuery, pages []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
	grouped := map[uint64][]model.PagePolicyRef{}
	for _, r := range refs {
		grouped[r.PageID] = append(grouped[r.PageID], r)
	}
	rank := map[string]int{
		Review:     4,
		Revise:     3,
		Historical: 2,
		Unchanged:  1,
	}
	out := make([]dto.PolicyPageReview, 0, len(pages))
	for _, p := range pages {
		view := dto.PolicyPageReview{
			PageID:    p.ID,
			Title:     p.Title,
			PageType:  p.PageType,
			UpdatedAt: p.UpdatedAt,
			Status:    "untracked",
			Reason:    "尚无完整审核记录，需先补查，不能判定为无需修改。",
		}
		digest := p.ReviewDigest()
		var body [32]byte
		seoPending := false
		for _, r := range grouped[p.ID] {
			ref := reference{
				policyID:   r.PolicyID,
				version:    r.Version,
				scope:      r.Scope,
				eventDate:  r.EventDate,
				historical: r.Historical,
			}
			// 首先确认正文依据能否复用，再核对每条政策。仅 SEO 待核的提示在汇总后决定。
			current := digest
			ref.savedDigest = policyPageDigest(r.SavedDigest)
			bodyMatches := false
			if r.Stale && ref.savedDigest != [32]byte{} && r.BodyDigest != "" {
				// 旧数据可能已恢复原稿但仍标为失效。仅在正文摘要也匹配时区分恢复与 SEO 变更。
				if body == [32]byte{} {
					body = p.BodyDigest()
				}
				changed := ref.savedDigest != digest
				current, ref.savedDigest = body, policyPageDigest(r.BodyDigest)
				bodyMatches = current == ref.savedDigest
				seoPending = seoPending || bodyMatches && changed
			}
			var status, reason, suggestion string
			switch {
			case r.Stale && r.PolicyID == 0 && r.SavedDigest == "":
				status, reason = Review, "知识库已重建，需要按新的政策依据重新审核。"
			case !bodyMatches && (r.Stale || ref.savedDigest != digest):
				status, reason = Review, "页面已经改动，原记录与当前保存稿不一致。"
			case r.PolicyID == 0 && r.Version == 0:
				status, reason = Unchanged, "上次完整审核未发现政策主张。"
			default:
				status, reason, suggestion = impact(ref, current, r.Quote, q.Today, Set{
					Versions: versions,
					Complete: true,
				})
			}
			if rank[status] > rank[view.Status] {
				view.Status, view.Reason, view.Suggestion = status, reason, suggestion
				view.EventDate, view.Version = r.EventDate, r.Version
			} else if status == Revise && view.Status == Revise {
				view.Suggestion += "\n\n" + suggestion
			}
		}
		if seoPending {
			switch view.Status {
			case Unchanged, Historical:
				view.Status = Review
				view.Reason = "仅 SEO 待核。文章标题和正文未变，请核对搜索标题和描述。"
				if q.PolicyID != 0 {
					view.Reason = "就本次查询的政策引用而言，仅 SEO 待核。请核对搜索标题和描述，其他引用请查看整页复核结果。"
				} else {
					view.SEOReview = &dto.PolicySEOReview{
						BaseRevision: snapshot.Page(p),
						Title:        p.MetaTitle,
						Description:  p.MetaDescription,
					}
				}
			case Review, Revise:
				view.Reason += " 搜索标题或描述也已变更，请一并核对。"
			}
		}
		out = append(out, view)
	}
	return out
}
