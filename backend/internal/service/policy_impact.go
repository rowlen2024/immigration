package service

import (
	"context"
	"encoding/hex"
	"slices"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// policyPageDigest 在读取历史记录时识别缺失或损坏的摘要，无法确认的记录不得沿用审核结果。
func policyPageDigest(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return [32]byte{}
	}
	return [32]byte(raw)
}

// classifyPolicyPages 按查询范围复查实际引用，单项政策的结论不覆盖同页其他引用。
func classifyPolicyPages(q repository.PolicyReviewsQuery, pages []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
	grouped := map[uint64][]model.PagePolicyRef{}
	for _, r := range refs {
		grouped[r.PageID] = append(grouped[r.PageID], r)
	}
	rank := map[string]int{
		writingReview:     4,
		writingRevise:     3,
		writingHistorical: 2,
		writingUnchanged:  1,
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
			ref := writingPolicyReference{
				policyID:   r.PolicyID,
				version:    r.Version,
				scope:      r.Scope,
				eventDate:  r.EventDate,
				historical: r.Historical,
			}
			// 首先确认正文依据能否复用，再核对每条政策。仅 SEO 待核的提示在汇总后决定。
			current := digest
			ref.savedDigest = policyPageDigest(r.SavedDigest)
			seoOnly := false
			if r.Stale && ref.savedDigest != [32]byte{} && ref.savedDigest != digest && r.BodyDigest != "" {
				// 仅在整稿确有变化时计算正文摘要，同一页的多条引用共用一次结果。
				if body == [32]byte{} {
					body = p.BodyDigest()
				}
				current, ref.savedDigest = body, policyPageDigest(r.BodyDigest)
				seoOnly = current == ref.savedDigest
				seoPending = seoPending || seoOnly
			}
			var status, reason, suggestion string
			switch {
			case r.Stale && r.PolicyID == 0 && r.SavedDigest == "":
				status, reason = writingReview, "知识库已重建，需要按新的政策依据重新审核。"
			case !seoOnly && (r.Stale || ref.savedDigest != digest):
				status, reason = writingReview, "页面已经改动，原记录与当前保存稿不一致。"
			case r.PolicyID == 0 && r.Version == 0:
				status, reason = writingUnchanged, "上次完整审核未发现政策主张。"
			default:
				status, reason, suggestion = writingPolicyImpact(ref, current, r.Quote, q.Today, writingPolicySet{
					versions: versions,
					complete: true,
				})
			}
			if rank[status] > rank[view.Status] {
				view.Status, view.Reason, view.Suggestion = status, reason, suggestion
				view.EventDate, view.Version = r.EventDate, r.Version
			} else if status == writingRevise && view.Status == writingRevise {
				view.Suggestion += "\n\n" + suggestion
			}
		}
		if seoPending {
			switch view.Status {
			case writingUnchanged, writingHistorical:
				view.Status = writingReview
				view.Reason = "仅 SEO 待核。文章标题和正文未变，请核对搜索标题和描述。"
				if q.PolicyID != 0 {
					view.Reason = "就本次查询的政策引用而言，仅 SEO 待核。请核对搜索标题和描述，其他引用请查看整页复核结果。"
				}
			case writingReview, writingRevise:
				view.Reason += " 搜索标题或描述也已变更，请一并核对。"
			}
		}
		out = append(out, view)
	}
	return out
}

func (s *PolicyService) ReviewPages(ctx context.Context, id, version uint64, status string, page, size int) (dto.PolicyList[dto.PolicyPageReview], error) {
	var out dto.PolicyList[dto.PolicyPageReview]
	if id > 0 && status != "" || id == 0 && version > 0 || !slices.Contains([]string{"", "untracked", writingReview, writingRevise}, status) {
		return out, aiBadRequest
	}
	q := repository.PolicyReviewsQuery{PolicyID: id, Version: version, Today: policyDay(time.Now()), Page: page, Size: size, Status: status}
	err := s.repo.ForRequest(ctx).Transaction(func(r *repository.PolicyRepo) error {
		if version != 0 {
			if _, err := r.Version(id, version); err != nil {
				return policyError(err)
			}
		} else if id != 0 {
			if _, err := r.Get(id, false); err != nil {
				return policyError(err)
			}
		}
		var err error
		out, err = r.ReviewPages(q, func(rows []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
			return classifyPolicyPages(q, rows, refs, versions)
		})
		return err
	})
	return out, err
}
