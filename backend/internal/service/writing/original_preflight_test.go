package writing

import (
	"mygo-immigration/backend/internal/dto"
	"testing"
)

func TestRejectArticleCopyMarkersInWriting(t *testing.T) {
	for _, marker := range []string{originalURLMask, originalContactMask, originalEmptyHeader, originalDamageMask} {
		blocks := []dto.WritingBlock{{
			ID:   "B1",
			Kind: "paragraph",
			Text: "请查阅" + marker + "的说明。",
		}}
		w := writingWork{
			in: dto.WritingInput{
				Mode:    "create",
				Subject: "办事说明",
			},
			candidate: blocks,
		}
		if w.safeMaterials() || allowsWritingFields(&Task[writingWork]{Work: w, Flow: Flow{State: "done", Approved: true}}, []string{"body"}) {
			t.Fatal("脱敏副本不能用作编辑稿或被采用")
		}
	}
}

func TestMaskArticleTextDoesNotInventCharacters(t *testing.T) {
	for raw, want := range map[string]string{
		"�取得身份后": "【字符损坏】取得身份后", "占比约 52\x1e54%。": "占比约 52【字符损坏】54%。", "查看 EB\x1e5 申请要求。": "查看 EB【字符损坏】5 申请要求。",
	} {
		if got, ok := MaskArticleText(raw); !ok || got != want {
			t.Errorf("损坏字符未分离或数字发生变化")
		}
	}
}
