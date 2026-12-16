package human

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The body endpoint avoids putting identity information in a URL.
const aliyunIdentityURL = "https://eid.shumaidata.com/eid/checkbody"

var errIdentityProviderUnavailable = errors.New("实名认证服务暂不可用，请稍后重试")

type aliyunIdentityProvider struct {
	appCode  string
	endpoint string
	client   *http.Client
}

func newAliyunIdentityProvider(appCode string) *aliyunIdentityProvider {
	return &aliyunIdentityProvider{appCode: appCode, endpoint: aliyunIdentityURL, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (*aliyunIdentityProvider) Name() string { return "aliyun_shumai" }

func (p *aliyunIdentityProvider) Verify(realName, idNumber string) (string, bool, string, error) {
	if strings.TrimSpace(p.appCode) == "" {
		return "", false, "", ErrIdentityProviderNotConfigured
	}
	form := url.Values{"name": {realName}, "idcard": {idNumber}}
	req, err := http.NewRequest(http.MethodPost, p.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", false, "", errIdentityProviderUnavailable
	}
	req.Header.Set("Authorization", "APPCODE "+p.appCode)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", false, "", errIdentityProviderUnavailable
	}
	defer resp.Body.Close()
	requestID := resp.Header.Get("X-Ca-Request-Id")
	if resp.StatusCode != http.StatusOK {
		return requestID, false, "", errIdentityProviderUnavailable
	}
	var payload struct {
		Code   string `json:"code"`
		Result *struct {
			Res string `json:"res"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil || payload.Code != "0" || payload.Result == nil {
		return requestID, false, "", errIdentityProviderUnavailable
	}
	switch payload.Result.Res {
	case "1":
		return requestID, true, "", nil
	case "2":
		return requestID, false, "姓名与身份证号不一致", nil
	case "3":
		return requestID, false, "未查询到身份记录", nil
	default:
		return requestID, false, "", errIdentityProviderUnavailable
	}
}
