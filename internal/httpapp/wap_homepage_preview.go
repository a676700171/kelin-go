package httpapp

import (
	"context"
	"errors"
	"html"
	"net"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var errHomepagePreviewWrite = errors.New("read-only homepage preview stops before business writes")

// Explicit local development preview requested by the user. This runs the
// existing original page renderer against real MySQL data, not the unfinished
// base Load/authentication lifecycle. It never authenticates or records a visit.
func (f LegacyFlow) ServeHomepagePreview(ctx context.Context, r *http.Request) (Response, error) {
	if r == nil || r.URL == nil {
		return Response{}, ErrCompatibilityPending
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() || r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	if f.WAPBLL == nil || f.WAPCache == nil || f.Culture == nil || f.WAPStatics == nil || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return Response{}, ErrCompatibilityPending
	}
	site := r.URL.Query().Get("siteid")
	if site == "" {
		site = "1000"
	}
	id, err := strconv.ParseInt(site, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != site {
		return Response{}, ErrCompatibilityPending
	}
	// A preview must not bypass a module's real permission/charging flow.
	if class := r.URL.Query().Get("classid"); class != "" && class != "0" {
		return homepagePreviewMessage(http.StatusServiceUnavailable, "该栏目业务尚未开放，请先查看首页。"), nil
	}
	text := legacy.TextFromString
	steps := f.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	bll, err := steps.Bootstrap.NewBLL(text("kelinkWAP_Check"))
	if err != nil {
		return Response{}, err
	}
	model, err := steps.Defaults.LookupSite(bll, text(site))
	if err != nil || model == nil {
		return Response{}, ErrCompatibilityPending
	}
	s := auth.NewWAPHomepageState()
	s.Site, s.BLL = model, bll
	s.SiteID, s.ClassID, s.UserID = text(site), text("0"), text("0")
	s.Ver, s.Lang, s.Width, s.CS, s.MyUA = text("4"), text("0"), text("320"), text("0"), text("0")
	s.SID, s.Nickname, s.HTTPStart = text("-4-0-0-0-320"), text("游客"), text("http://"+r.Host+"/")
	// Base_Load uses the WAP/user skin even when an empty WEB template falls
	// back to showTop. The separate WEB helper is only for a reached template.
	s.CSS, err = steps.Body.LookupCSS(s.SiteID, s.CS)
	if err != nil {
		return Response{}, err
	}
	if s.CSS == nil {
		return Response{}, auth.ErrWAPCSSNull
	}
	s.CSS.Text = s.CSS.Text.Replace("[width]", s.Width.String())
	s.WML = &auth.WAPWMLContext{Site: s.Site, User: s.User, Class: s.Class, Ver: s.Ver, Lang: s.Lang, DefaultLang: s.Lang, Width: s.Width, CSS: s.CSS.Text,
		SiteID: s.SiteID, ClassID: s.ClassID, UserID: s.UserID, Nickname: s.Nickname, HTTPStart: s.HTTPStart, URL: text("http://" + r.Host + r.URL.RequestURI()),
		SID: s.SID, SID1: s.SID, CS: s.CS, MyUA: s.MyUA, ShowLink: text(""), ManagerLevel: text("02"),
		GlobalTop: f.WAPStatics.PageTop, GlobalDown: f.WAPStatics.PageDown}
	p := steps.Page
	p.Model = auth.WAPUserModelAccessors()
	p.Lang = func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }
	p.Query = func() (legacy.Text, error) { return text("wapindex.aspx?siteid=" + site), nil }
	p.Charge = func(legacy.Text, legacy.Text, legacy.Text) error { return errHomepagePreviewWrite }
	p.Path = func(legacy.Text) error { return errHomepagePreviewWrite }
	p.Visit = func(legacy.Text) error { return errHomepagePreviewWrite }
	err = auth.LoadWAPLiveIndex(s, p)
	if err != nil && !errors.Is(err, errHomepagePreviewWrite) {
		return homepagePreviewMessage(http.StatusServiceUnavailable, "首页渲染尚有未接通环节："+err.Error()), nil
	}
	if len(s.Output) == 0 {
		return Response{}, ErrCompatibilityPending
	}
	output := s.Output.String()
	notice := `<div style="padding:10px;background:#fff3cd;color:#664d03;border-bottom:1px solid #ffecb5;font-size:14px">开发预览（只读）：下方使用当前 MySQL 数据和原版首页渲染代码；完整加载、会员权限、支付及访问统计仍在接线中。本页不登录、不扣费、不写统计。</div>`
	if i := strings.Index(strings.ToLower(output), "<body"); i >= 0 {
		if end := strings.Index(output[i:], ">"); end >= 0 {
			at := i + end + 1
			output = output[:at] + notice + output[at:]
		} else {
			output = notice + output
		}
	} else {
		output = notice + output
	}
	return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}, "X-Kelin-Preview": {"read-only"}}, Body: []byte(output)}, nil
}

func homepagePreviewMessage(status int, message string) Response {
	return Response{Status: status, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}, "X-Kelin-Preview": {"read-only"}}, Body: []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>首页开发预览</title></head><body><h2>首页开发预览</h2><p>` + html.EscapeString(message) + `</p><p><a href="/WapIndex.aspx?siteid=1000">返回首页</a></p></body></html>`)}
}
