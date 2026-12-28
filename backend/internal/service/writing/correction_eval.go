//go:build correction_eval

package writing

import "mygo-immigration/backend/internal/seo"

// CorrectionEvalCopy 仅供离线评测进程复用正式原文的脱敏规则。
func CorrectionEvalCopy(text string) (string, bool) {
	if containsOriginalMask(text) || seo.HasCredential(text) {
		return "", false
	}
	clean := originalCopyText(text)
	return clean, seo.ValidMaterialText(clean, 5000)
}
