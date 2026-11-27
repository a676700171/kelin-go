package httpapp

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
)

func licenseHost(r *http.Request) string {
	return licensing.HostDomain(r.Host)
}

func (f LegacyFlow) selfLicenseAction(r *http.Request, values legacy.RequestValues, p *render.LicensePage) error {
	if f.SelfLicenses == nil {
		return licensing.ErrReadOnly
	}
	siteID, err := strconv.ParseInt(p.SiteID, 10, 64)
	if err != nil || siteID <= 0 {
		return licensing.ErrSelfInput
	}
	now := f.clock()
	switch values.RawValue("action").String() {
	case "issue-self":
		issueSite, err := strconv.ParseInt(values.RawValue("issue_site").String(), 10, 64)
		if err != nil {
			return licensing.ErrSelfInput
		}
		expires, err := selfExpiry(values.RawValue("issue_date").String(), values.RawValue("permanent").String() == "yes", now)
		if err != nil {
			return err
		}
		features := strings.FieldsFunc(values.RawValue("issue_features").String(), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' })
		_, _, err = f.SelfLicenses.Issue(licensing.IssueInput{
			Domain: values.RawValue("issue_domain").String(), SiteID: issueSite,
			Version: values.RawValue("issue_version").String(), Features: features, ExpiresAt: expires,
			Note: values.RawValue("issue_note").String(), RequestID: values.RawValue("request_id").String(),
		}, now)
		if err == nil {
			p.Message = "自有授权码已签发并保存，可在签发记录中复制分发；尚未自动激活。"
		}
		return err
	case "activate-self":
		err := f.SelfLicenses.Activate(values.RawValue("self_code").String(), licenseHost(r), siteID, now)
		if err == nil {
			p.Message = "自有授权已校验并激活，立即生效。"
		}
		return err
	case "deactivate-self":
		if values.RawValue("confirm").String() != "yes" {
			p.Error = "请先勾选停用确认。"
			return nil
		}
		err := f.SelfLicenses.Deactivate()
		if err == nil {
			p.Message = "本站自有授权已停用，签发记录保持不变。"
		}
		return err
	case "revoke-self":
		if values.RawValue("confirm").String() != "yes" {
			p.Error = "请先勾选撤销确认。"
			return nil
		}
		err := f.SelfLicenses.Revoke(values.RawValue("license_id").String(), now)
		if err == nil {
			p.Message = "授权已撤销，本发行中心立即拒绝该码。离线接收站点需另外通知并停用。"
		}
		return err
	}
	return licensing.ErrSelfInput
}

// A chosen date includes the whole business day; the next midnight is exclusive.
func selfExpiry(date string, permanent bool, now time.Time) (int64, error) {
	if permanent {
		return 0, nil
	}
	d, err := time.ParseInLocation("2006-01-02", date, legacy.Shanghai())
	if err != nil {
		return 0, licensing.ErrSelfInput
	}
	expires := d.AddDate(0, 0, 1).Unix()
	if expires <= now.Unix() {
		return 0, licensing.ErrSelfInput
	}
	return expires, nil
}

func selfLicenseError(err error) string {
	switch {
	case errors.Is(err, licensing.ErrSelfInput):
		return "自有授权字段无效：请检查域名、站点 ID、版本、功能标识及到期日期。"
	case errors.Is(err, licensing.ErrSelfSignature):
		return "自有授权验签失败：码已修改或并非由当前可信发行中心签发。现有配置未更改。"
	case errors.Is(err, licensing.ErrSelfBinding):
		return "自有授权的域名或站点 ID 与当前访问地址不匹配。现有配置未更改。"
	case errors.Is(err, licensing.ErrSelfExpired):
		return "自有授权已到期或尚未生效。"
	case errors.Is(err, licensing.ErrSelfRevoked):
		return "自有授权已撤销，不能激活。"
	case errors.Is(err, licensing.ErrSelfUnknown):
		return "未激活自有授权，或找不到对应签发记录。"
	case errors.Is(err, licensing.ErrSelfReplay):
		return "此签发表单已提交，请刷新页面后重新签发。"
	case errors.Is(err, licensing.ErrReadOnly):
		return "当前部署未启用此自有授权管理操作。"
	default:
		return "自有授权保存失败，请检查配置文件写入权限；现有配置未更改。"
	}
}

func (f LegacyFlow) populateSelfLicense(r *http.Request, values legacy.RequestValues, p *render.LicensePage) error {
	if f.SelfLicenses == nil {
		return nil
	}
	now := f.clock()
	s := &p.Self
	s.KeyID, s.PublicKey, s.CanIssue = f.SelfLicenses.KeyInfo()
	s.Enabled = s.PublicKey != ""
	s.Host = licenseHost(r)
	siteID, _ := strconv.ParseInt(p.SiteID, 10, 64)
	claims, err := f.SelfLicenses.Active(s.Host, siteID, now)
	s.Active, s.Claims = err == nil, claims
	if err == nil {
		s.Status = "自有授权有效"
	} else {
		s.Status = selfLicenseError(err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	s.RequestID = hex.EncodeToString(random[:])
	s.IssueDomain, s.IssueSite, s.IssueVersion = s.Host, p.SiteID, "3"
	s.IssueFeatures = "website,admin_pc,admin_mobile"
	s.IssueDate = now.In(legacy.Shanghai()).AddDate(1, 0, 0).Format("2006-01-02")
	if p.Error != "" && values.RawValue("action").String() == "issue-self" {
		s.IssueDomain = values.RawValue("issue_domain").String()
		s.IssueSite = values.RawValue("issue_site").String()
		s.IssueVersion = values.RawValue("issue_version").String()
		s.IssueFeatures = values.RawValue("issue_features").String()
		s.IssueDate = values.RawValue("issue_date").String()
		s.IssueNote = values.RawValue("issue_note").String()
		s.Permanent = values.RawValue("permanent").String() == "yes"
	}
	page, _ := strconv.Atoi(values.RawValue("license_page").String())
	_, total := f.SelfLicenses.Records(now, 0, 0)
	page = max(1, min(page, max(1, (total+29)/30)))
	s.Records, s.Total = f.SelfLicenses.Records(now, (page-1)*30, 30)
	s.Page = page
	pageURL := func(n int) string {
		q := url.Values{"license_page": {strconv.Itoa(n)}}
		if p.Mobile {
			q.Set("siteid", p.SiteID)
			q.Set("sid", p.SID)
		}
		return p.ActionURL + "?" + q.Encode() + "#self-records"
	}
	if page > 1 {
		s.PreviousURL = pageURL(page - 1)
	}
	if page*30 < total {
		s.NextURL = pageURL(page + 1)
	}
	return nil
}
