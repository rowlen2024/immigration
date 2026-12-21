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

func classifyPolicyPages(today string, pages []model.Page, refs []model.PagePolicyRef, versions []repository.VersionState) []dto.PolicyPageReview {
	grouped := map[uint64][]model.PagePolicyRef{}
	for _, r := range refs {
		grouped[r.PageID] = append(grouped[r.PageID], r)
	}
	rank := map[string]int{writingReview: 4, writingRevise: 3, writingHistorical: 2, writingUnchanged: 1}
	out := make([]dto.PolicyPageReview, 0, len(pages))
	for _, p := range pages {
		view := dto.PolicyPageReview{PageID: p.ID, Title: p.Title, PageType: p.PageType, UpdatedAt: p.UpdatedAt, Status: "untracked", Reason: "尚无完整审核记录，需先补查，不能判定为无需修改。"}
		digest := writingPageDigest(&p)
		for _, r := range grouped[p.ID] {
			ref := writingPolicyReference{policyID: r.PolicyID, version: r.Version, scope: r.Scope, eventDate: r.EventDate, historical: r.Historical}
			raw, err := hex.DecodeString(r.SavedDigest)
			if err == nil && len(raw) == len(ref.savedDigest) {
				copy(ref.savedDigest[:], raw)
			}
			var status, reason, suggestion string
			switch {
			case r.Stale && r.PolicyID == 0 && r.SavedDigest == "":
				status, reason = writingReview, "知识库已重建，需要按新的政策依据重新审核。"
			case r.Stale || ref.savedDigest != digest:
				status, reason = writingReview, "页面已经改动，原记录与当前保存稿不一致。"
			case r.PolicyID == 0 && r.Version == 0:
				status, reason = writingUnchanged, "上次完整审核未发现政策主张。"
			default:
				status, reason, suggestion = writingPolicyImpact(ref, digest, r.Quote, today, writingPolicySet{versions: versions, complete: true})
			}
			if rank[status] > rank[view.Status] {
				view.Status, view.Reason, view.Suggestion = status, reason, suggestion
				view.EventDate, view.Version = r.EventDate, r.Version
			} else if status == writingRevise && view.Status == writingRevise {
				view.Suggestion += "\n\n" + suggestion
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
			return classifyPolicyPages(q.Today, rows, refs, versions)
		})
		return err
	})
	return out, err
}
