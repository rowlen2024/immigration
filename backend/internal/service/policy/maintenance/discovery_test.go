package maintenance

import (
	"errors"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

func discoveryAuthorization() Authorization {
	return Authorization{Enabled: true, Revision: 3, ModelDailyLimit: 5, TrustedURL: func(raw string) bool { return strings.HasPrefix(raw, policytest.OfficialURL) }, discovery: &discoveryWork{}}
}

func TestDiscoverySeparateChecks(t *testing.T) {
	cfg := discoveryAuthorization()
	src := officialTestSources()
	second := strings.NewReplacer("报名费", "资料费", "1,200", "2,000", "首次报名", "首次领取资料").Replace(policytest.OfficialCreate)
	src[0].Text += "\n首次领取资料每人 2,000 元，补报名免收。"
	first := "{\"items\":[" + policytest.OfficialCreate + "," + policytest.OfficialCreate + "," + second + "]}"
	count := 0
	call := func(system, user string, parse func(string) (string, error)) error {
		count++
		if strings.Contains(user, "https://") || strings.Contains(user, "\"action\"") || !strings.Contains(user, "\"discovery\"") {
			t.Fatal("发现请求混入外链或上一轮决定")
		}
		switch count {
		case 1:
			if system != ExtractInstruction {
				t.Fatal("未执行提取")
			}
			_, err := parse(first)
			return err
		case 2:
			if system != VerifyInstruction || !strings.Contains(user, "\"topic\":\"报名费\"") || strings.Contains(user, "\"topic\":\"资料费\"") {
				t.Fatal("没有按候选独立核验")
			}
			_, err := parse(policytest.OfficialVerify)
			return err
		case 3:
			if system != VerifyInstruction || !strings.Contains(user, "\"topic\":\"资料费\"") {
				t.Fatal("未从剩余事项继续")
			}
			return ai.ErrRateLimited
		case 4:
			if system != VerifyInstruction || !strings.Contains(user, "\"topic\":\"资料费\"") {
				t.Fatal("重复提取")
			}
			_, err := parse(policytest.OfficialVerify)
			return err
		}
		t.Fatal("重复调用")
		return nil
	}
	out, err := cfg.Evaluate(nil, src, policytest.OfficialDay, call)
	if err != nil || out.Rule.Topic != "报名费" || len(cfg.discovery.pending) != 2 {
		t.Fatal(out, err)
	}
	cfg.discovery.pending = cfg.discovery.pending[1:]
	if _, err = cfg.Evaluate(nil, src, policytest.OfficialDay, call); !errors.Is(err, ai.ErrRateLimited) {
		t.Fatal(err)
	}
	raw, err := cfg.discovery.checkpoint(cfg.Revision)
	if err != nil || raw == nil || strings.Contains(*raw, "materials") || strings.Contains(*raw, "action") {
		t.Fatal("未按候选保存进度", err)
	}
	cfg = discoveryAuthorization()
	cfg.discovery.restore(raw, 4)
	if len(cfg.discovery.pending) != 0 {
		t.Fatal("错误继承旧授权")
	}
	cfg.discovery.restore(raw, cfg.Revision)
	out, err = cfg.Evaluate(nil, src, policytest.OfficialDay, call)
	if err != nil || out.Rule.Topic != "资料费" || count != 4 || out.Rule.Sources[0].URL != policytest.OfficialURL+"#page=2" {
		t.Fatal(out, err, count)
	}
}

func TestDiscoveryRestrictions(t *testing.T) {
	cfg := discoveryAuthorization()
	src := officialTestSources()
	items := func(v ...string) string { return "{\"items\":[" + strings.Join(v, ",") + "]}" }
	badQuote := strings.ReplaceAll(policytest.OfficialCreate, "1,200", "2,000")
	conflicting := strings.Replace(policytest.OfficialCreate, "\"conditions\":\"首次报名\"", "\"conditions\":\"全部报名\"", 1)
	var oversized []string
	for range maxDiscoveryItems + 1 {
		oversized = append(oversized, policytest.OfficialCreate)
	}
	for _, raw := range []string{items(), items(oversized...), items(policytest.OfficialCreate, badQuote), items(policytest.OfficialCreate, conflicting), items(policytest.OfficialCreate, "{\"action\":\"irrelevant\"}"), "{\"items\":[],\"items\":[]}", "{\"action\":\"uncertain\"}"} {
		if _, err := cfg.parseDiscovery(raw, src, policytest.OfficialDay); err == nil {
			t.Fatal("错误接受不完整或冲突的提取结果")
		}
	}
	old := officialTestPolicy()
	if err := cfg.discovery.link([]repository.KnowledgePolicy{{PolicyVersion: model.PolicyVersion{Snapshot: *old}}}, policytest.OfficialURL); err != nil {
		t.Fatal(err)
	}
	calls := 0
	verify := strings.NewReplacer("create", "irrelevant", "bounded", "none").Replace(policytest.OfficialVerify)
	out, err := cfg.Evaluate(nil, src, policytest.OfficialDay, func(system, user string, parse func(string) (string, error)) error {
		calls++
		if !strings.Contains(user, "\"existing\":[{") || strings.Contains(user, "https://") {
			t.Fatal("未限定已有事项")
		}
		if system == ExtractInstruction {
			_, err := parse("{\"action\":\"irrelevant\"}")
			return err
		}
		_, err := parse(verify)
		return err
	})
	if calls != 2 || err != nil || out.Action != "irrelevant" {
		t.Fatal("不能未经独立确认就判定无新事实", calls, err)
	}
}

func TestDiscoveryMatterIdentity(t *testing.T) {
	original := policytest.Example()
	next := original
	next.Topic = "工作权"
	if !sameMatter(original, next) {
		t.Fatal("同义事项未归并")
	}
	next.ValidUntil = original.ValidFrom
	if sameMatter(original, next) {
		t.Fatal("相邻适用区间不能当作重叠")
	}
	next = original
	next.EventType = "审批日"
	if sameMatter(original, next) {
		t.Fatal("不同适用事件不能当作同一事项")
	}
}
