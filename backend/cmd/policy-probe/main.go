// 只读核验经服务器批准的来源。既不加载数据库，也不调用模型或写入监测任务。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policyfetch"

	"mygo-immigration/backend/internal/service/policy"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	manifest := flag.String("manifest", "../docs/plans/policy-seeds/current.json", "待核查的政策清单 JSON 文件")
	snapshots := flag.String("snapshots", "", "可选，新建成功原文快照 JSONL 文件，须妥善保管")
	retry := flag.Bool("retry", false, "连接失败、超时或 5xx 时等待后重试一次")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("不支持额外参数")
	}
	f, err := os.Open(*manifest)
	if err != nil {
		return err
	}
	defer f.Close()
	sources, err := readSources(f)
	if err != nil {
		return err
	}
	var save *json.Encoder
	if *snapshots != "" {
		out, err := os.OpenFile(*snapshots, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer out.Close()
		save = json.NewEncoder(out)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	return probe(ctx, sources, *retry, policy.ProbePolicySource, json.NewEncoder(os.Stdout), save)
}

// resource URL -> 引用 URL -> 该地址的全部短引。
type sourceList map[string]map[string][]string

func readSources(r io.Reader) (sourceList, error) {
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	var rows []dto.PolicyCreate
	if err != nil || len(b) > limit || !utf8.Valid(b) || json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
		return nil, errors.New("清单格式或大小无效")
	}
	sources := sourceList{}
	for i, row := range rows {
		if row.Draft == nil || len(row.Draft.Sources) == 0 {
			return nil, fmt.Errorf("第 %d 条缺少来源", i+1)
		}
		for _, s := range row.Draft.Sources {
			target := policyfetch.ResourceURL(s.URL)
			if target == "" || strings.TrimSpace(s.Quote) == "" {
				return nil, fmt.Errorf("第 %d 条来源地址或短引无效", i+1)
			}
			if sources[target] == nil {
				sources[target] = map[string][]string{}
			}
			sources[target][s.URL] = append(sources[target][s.URL], s.Quote)
		}
	}
	return sources, nil
}

type probeFunc func(context.Context, string) (policyfetch.Document, int, error)

func probe(ctx context.Context, sources sourceList, retry bool, fetch probeFunc, log, save *json.Encoder) error {
	count := 0
	for _, target := range slices.Sorted(maps.Keys(sources)) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		doc, status, err := fetch(ctx, target)
		first, initial := status, policyfetch.Failure(err)
		retried := false
		if retry && err != nil && (status >= 500 || status == 0 && !errors.Is(err, policyfetch.Unapproved) || policyfetch.Timeout(err)) {
			select {
			case <-time.After(2 * time.Second):
				doc, status, err = fetch(ctx, target)
				retried = true
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		fetched := time.Now().UTC()
		if err == nil {
			count++
			if save != nil {
				row := map[string]any{"url": target, "resource_url": target, "status": status, "text": doc.Text, "pages": doc.Pages, "digest": fmt.Sprintf("%x", sha256.Sum256([]byte(doc.Text))), "fetched_at": fetched}
				if err := save.Encode(row); err != nil {
					return err
				}
			}
		}
		for _, raw := range slices.Sorted(maps.Keys(sources[target])) {
			refs := sources[target][raw]
			hits, unique := matches(doc, raw, refs)
			// 索引按地址哈希回查输入，不记录正文、敏感片段或外部响应。
			row := map[string]any{"url_sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(raw))), "status": status, "error": policyfetch.Failure(err),
				"first_status": first, "first_error": initial, "retried": retried, "fetched_at": fetched,
				"characters": utf8.RuneCountInString(doc.Text), "pages": len(doc.Pages), "references": len(refs), "hits": hits, "unique": unique}
			if e := log.Encode(row); e != nil {
				return e
			}
		}
	}
	if count != len(sources) {
		return fmt.Errorf("已取得完整正文 %d/%d 个资源，其余请查阅逐地址报告", count, len(sources))
	}
	return ctx.Err()
}

func matches(doc policyfetch.Document, raw string, refs []string) (hits, unique int) {
	text := doc.Text
	if _, page, ok := strings.Cut(raw, "#page="); ok {
		n, err := strconv.Atoi(page)
		if err != nil || n < 1 || n > len(doc.Pages) {
			return 0, 0
		}
		text = doc.Pages[n-1]
	}
	text = strings.Join(strings.Fields(text), " ")
	for _, quote := range refs {
		n := strings.Count(text, strings.Join(strings.Fields(quote), " "))
		if n > 0 {
			hits++
		}
		if n == 1 {
			unique++
		}
	}
	return hits, unique
}
