package message

import (
	"net/url"
	"os"
	"strings"
	"testing"

	msgapi "base-admin/modules/platform/api"
	"base-admin/modules/platform/message/locales"
	"base-admin/pkg/appkit/i18n"
)

func TestSeedSQLConsistency(t *testing.T) {
	raw, err := os.ReadFile("../sql/seed.sql")
	if err != nil {
		t.Fatalf("read seed.sql failed: %v", err)
	}
	content := string(raw)
	for _, p := range New(nil).Perms() {
		if !strings.Contains(content, "'"+p.Code+"'") {
			t.Errorf("seed.sql 缺少权限码: %s", p.Code)
		}
	}
}

func TestLocalesParity(t *testing.T) {
	if err := i18n.ValidateParity("message", locales.FS, []string{"zh-CN", "en-US"}); err != nil {
		t.Fatal(err)
	}
}

func TestLevelOrderAndMatch(t *testing.T) {
	if !(levelRank(msgapi.LevelInfo) < levelRank(msgapi.LevelWarn) && levelRank(msgapi.LevelWarn) < levelRank(msgapi.LevelUrgent)) {
		t.Fatalf("levelRank order invalid: info=%d warn=%d urgent=%d",
			levelRank(msgapi.LevelInfo), levelRank(msgapi.LevelWarn), levelRank(msgapi.LevelUrgent))
	}

	ch := ChannelConfig{
		Status:     1,
		MinLevel:   msgapi.LevelWarn,
		Categories: StringSlice{msgapi.CategoryAlert, msgapi.CategoryShortage},
	}

	if channelMatches(ch, msgapi.CategoryAlert, msgapi.LevelInfo) {
		t.Errorf("expected info level not to match warn min_level")
	}
	if !channelMatches(ch, msgapi.CategoryAlert, msgapi.LevelWarn) {
		t.Errorf("expected alert/warn to match")
	}
	if !channelMatches(ch, msgapi.CategoryShortage, msgapi.LevelUrgent) {
		t.Errorf("expected shortage/urgent to match")
	}
	if channelMatches(ch, msgapi.CategorySystem, msgapi.LevelUrgent) {
		t.Errorf("expected unmatched category system not to match")
	}

	// 空 categories 表示全部分类匹配
	chAllCat := ChannelConfig{Status: 1, MinLevel: msgapi.LevelInfo, Categories: nil}
	if !channelMatches(chAllCat, msgapi.CategoryApproval, msgapi.LevelInfo) {
		t.Errorf("expected empty categories to match all categories")
	}

	// 停用渠道不匹配
	chDisabled := ChannelConfig{Status: 0, MinLevel: msgapi.LevelInfo}
	if channelMatches(chDisabled, msgapi.CategoryAlert, msgapi.LevelUrgent) {
		t.Errorf("expected disabled channel not to match")
	}
}

func TestWebhookPayloadBuilders(t *testing.T) {
	wecom := buildWeComPayload("库存预警", "SKU-001 低于安全库存", msgapi.CategoryShortage, msgapi.LevelWarn, "/inv/stock")
	if wecom["msgtype"] != "markdown" {
		t.Fatalf("unexpected wecom msgtype: %v", wecom["msgtype"])
	}
	wecomMD, ok := wecom["markdown"].(map[string]any)
	if !ok || !strings.Contains(wecomMD["content"].(string), "SKU-001") {
		t.Fatalf("unexpected wecom markdown content: %+v", wecom)
	}

	ding := buildDingTalkPayload("审批待办", "采购单 PO-001 待审批", msgapi.CategoryApproval, msgapi.LevelUrgent, "/pur/order")
	if ding["msgtype"] != "markdown" {
		t.Fatalf("unexpected dingtalk msgtype: %v", ding["msgtype"])
	}
	dingMD, ok := ding["markdown"].(map[string]any)
	if !ok || dingMD["title"] != "审批待办" || !strings.Contains(dingMD["text"].(string), "PO-001") {
		t.Fatalf("unexpected dingtalk markdown payload: %+v", ding)
	}

	feishu := buildFeishuPayload("系统提醒", "夜间任务完成", msgapi.CategorySystem, msgapi.LevelInfo, "")
	if feishu["msg_type"] != "text" {
		t.Fatalf("unexpected feishu msg_type: %v", feishu["msg_type"])
	}
	feishuContent, ok := feishu["content"].(map[string]any)
	if !ok || !strings.Contains(feishuContent["text"].(string), "夜间任务完成") {
		t.Fatalf("unexpected feishu content: %+v", feishu)
	}

	// 验证钉钉加签
	baseURL := "https://oapi.dingtalk.com/robot/send?access_token=testtoken"
	unsigned, err := signDingTalkURL(baseURL, "", 1700000000000)
	if err != nil || unsigned != baseURL {
		t.Fatalf("empty secret should keep url unchanged, got %q err=%v", unsigned, err)
	}
	signed, err := signDingTalkURL(baseURL, "SECtestsecret", 1700000000000)
	if err != nil {
		t.Fatalf("signDingTalkURL failed: %v", err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("parse signed url failed: %v", err)
	}
	q := parsed.Query()
	if q.Get("access_token") != "testtoken" || q.Get("timestamp") != "1700000000000" || q.Get("sign") == "" {
		t.Fatalf("unexpected signed query params: %v", q)
	}
}
