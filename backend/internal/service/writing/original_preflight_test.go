package writing

import (
	"testing"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

// TestRejectArticleCopyMarkersInSEO 验证纠错的脱敏标记不能进入 SEO 请求。
func TestRejectArticleCopyMarkersInSEO(t *testing.T) {
	svc := New(writingTestDependencies(&adoptionStore{}))
	for _, marker := range []string{originalURLMask, originalContactMask, originalEmptyHeader, originalDamageMask} {
		_, err := svc.StartWriting(t.Context(), 3, dto.WritingInput{
			ClientRequestID: uuid.NewString(),
			Mode:            "seo",
			Scene:           "seo-page",
			Budget:          1,
			SEO: dto.WritingSEO{
				Body: "请查阅" + marker + "的说明。",
			},
		})
		if err != ai.ErrBlocked {
			t.Fatal("脱敏标记不能发往 SEO 模型", err)
		}
	}
}

// TestMaskArticleTextDoesNotInventCharacters 验证损坏字符只在纠错副本上标记。
func TestMaskArticleTextDoesNotInventCharacters(t *testing.T) {
	for raw, want := range map[string]string{
		"�取得身份后":           "【字符损坏】取得身份后",
		"占比约 52\x1e54%。":   "占比约 52【字符损坏】54%。",
		"查看 EB\x1e5 申请要求。": "查看 EB【字符损坏】5 申请要求。",
	} {
		if got, ok := MaskArticleText(raw); !ok || got != want {
			t.Errorf("损坏字符未分离或数字发生变化")
		}
	}
}
