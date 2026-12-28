package policyfetch

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 快照只保存排版后的文字。对存量数据也使用同一套严格的组件识别，
// 不按关键词截断整页，不丢弃公告中的通告、表格或日期。PDF 的分页保持原样。
var (
	readerCount = regexp.MustCompile("(?i)^((?:January|February|March|April|May|June|July|August|September|October|November|December) [0-9]{1,2}, [0-9]{4}(?:Updated: ?[A-Za-z]+ [0-9]{1,2}, [0-9]{4})? ?[0-9]{1,3} Mins? Read)(?: ?[0-9][0-9,]* Views?)?$")
	siteDate    = regexp.MustCompile("^(Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday), [A-Z][a-z]+ [0-9]{1,2}$")
)

// PolicyText 供变更检测和自动提取共用。返回值不能替代保存的原始快照。
func PolicyText(text string) string {
	if strings.HasPrefix(text, "【第 ") || !(strings.Contains(text, "Calendar ") || strings.Contains(text, "Min Read") || strings.Contains(text, "Mins Read") || strings.Contains(text, "浏览") || strings.Contains(text, "阅读量") || strings.Contains(text, "View") || strings.Contains(text, "view")) {
		return text
	}
	lines := strings.Split(text, "\n")
	start := newsHeader(lines)
	out := lines[:0]
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "Calendar ") {
			if end := calendarEnd(lines, i); end > i {
				i = end - 1
				continue
			}
		}
		if len(line) < 64 && len(lines) > 1 && viewLabel.MatchString(line) {
			continue
		}
		if strings.HasSuffix(line, " Views") || strings.HasSuffix(line, " View") {
			line = readerCount.ReplaceAllString(line, "$1")
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		return text
	}
	return strings.Join(out, "\n")
}

// newsHeader 仅匹配成套导航：社交链接、站点日期、重复的滚动新闻、标题和阅读信息。
// 任一边界不符，继续保留原文。发布与更新时间都属于文章，不能剔除。
func newsHeader(lines []string) int {
	if len(lines) < 12 || lines[0] != "Close Menu" || lines[1] != "RECENT NEWS" {
		return 0
	}
	for i := 3; i <= 12 && i+5 < len(lines); i++ {
		date := skipSocial(lines, i)
		if date-i < 2 || date >= len(lines) || !siteDate.MatchString(lines[date]) {
			continue
		}
		trending := skipSocial(lines, date+1)
		if trending-date < 3 || trending >= len(lines) || lines[trending] != "Trending" {
			continue
		}
		n := i - 2
		next := trending + 1
		if next+n >= len(lines) || strings.Join(lines[2:i], "\n") != strings.Join(lines[next:next+n], "\n") {
			return 0
		}
		for title := next + n; title <= next+20 && title+2 < len(lines); title++ {
			if lines[title+2] == "Share" && readerCount.MatchString(lines[title+1]) {
				return title
			}
			if strings.ContainsAny(lines[title], "\t。") || len(lines[title]) > 500 || strings.HasSuffix(lines[title], ".") {
				break
			}
		}
	}
	return 0
}

func skipSocial(lines []string, start int) int {
	for i := start; i < len(lines); i++ {
		switch lines[i] {
		case "Facebook", "Instagram", "YouTube", "WhatsApp", "TikTok", "LinkedIn", "Twitter", "X":
			continue
		default:
			return i
		}
	}
	return len(lines)
}

// calendarEnd 要求完整的年月、星期表头和该月从 1 到最后一天的连续网格。
// 带注释、金额、截止日或不完整的表格均不匹配。
func calendarEnd(lines []string, i int) int {
	if len(lines)-i < 13 || strings.Join(lines[i+2:i+9], "") != "SMTWTFS" {
		return i
	}
	month, err := time.Parse("January 2006", lines[i+1])
	if err != nil || lines[i] != "Calendar "+month.Format("2006") {
		return i
	}
	days := month.AddDate(0, 1, -1).Day()
	day := 1
	for row := i + 9; row < len(lines) && row < i+15; row++ {
		nums := strings.Split(lines[row], "\t")
		if len(nums) > 7 || (row > i+9 && len(nums) < 7 && day+len(nums)-1 != days) {
			return i
		}
		for _, v := range nums {
			if v != strconv.Itoa(day) || day > days {
				return i
			}
			day++
		}
		if day == days+1 {
			return row + 1
		}
	}
	return i
}
