package message

import "testing"

func TestIsValidWebhookURLBlocksInternalAddresses(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1/hook",
		"http://10.0.0.5/hook",
		"http://192.168.1.10/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/hook",
		"http://100.64.0.1/hook",
		"ftp://example.com/hook",
		"http:///nohost",
	}
	for _, u := range blocked {
		if isValidWebhookURL(u) {
			t.Errorf("expected %q to be rejected", u)
		}
	}
	allowed := []string{
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc",
		"https://oapi.dingtalk.com/robot/send?access_token=abc",
		"https://open.feishu.cn/open-apis/bot/v2/hook/abc",
	}
	for _, u := range allowed {
		if !isValidWebhookURL(u) {
			t.Errorf("expected %q to be allowed", u)
		}
	}
}
