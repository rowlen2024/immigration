package policy

import (
	"strings"
	"unicode/utf8"
)

// Only search terms are expanded. Never transform a published snapshot,
// the original input used to verify receipts, or the uniqueness index.
var spellings = strings.NewReplacer(
	"受養人", "受养人", "配偶簽證", "配偶签证", "申請人", "申请人", "僱主", "雇主",
	"專才", "专才", "優才", "优才", "進修", "进修", "學生簽證", "学生签证", "續簽", "续签",
	"就業", "就业", "受僱", "受雇", "轉換", "转换", "更換", "更换", "換工作", "换工作", "換僱主", "换雇主",
	"指定帳戶", "指定账户", "指定賬戶", "指定账户", "指定帐户", "指定账户",
	"資助學額", "资助学额", "學費", "学费", "子女簽證", "子女签证",
	"‑", "-", "－", "-", "新 CIES", "新CIES",
)

func SearchText(s string) string { return spellings.Replace(s) }

// An abbreviated program must be a distinct code. "EB-50" is not EB-5.
func ContainsTerm(text, term string) bool {
	if term == "" {
		return false
	}
	text, term = strings.ToUpper(text), strings.ToUpper(term)
	ascii := func(c byte) bool { return c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' }
	for start := 0; start < len(text); {
		i := strings.Index(text[start:], term)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(term)
		if (!ascii(term[0]) || i == 0 || !ascii(text[i-1])) && (!ascii(term[len(term)-1]) || end == len(text) || !ascii(text[end])) {
			return true
		}
		_, w := utf8.DecodeRuneInString(text[i:])
		start = i + w
	}
	return false
}

func ChangeJob(text string) bool {
	for _, term := range []string{"换雇主", "换工作", "转任新工作", "转职", "变更雇主", "换新雇主", "跳槽"} {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}
