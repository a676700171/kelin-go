package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

func groupBuyText(values ...string) bool {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > 16384 {
			return false
		}
		for _, r := range value {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return false
			}
		}
	}
	return true
}

func groupBuyInteger(value string, signed bool) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	if signed && value[0] == '-' {
		value = value[1:]
	}
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Validate display shape only, never parse/round/recompute the captured balance.
func groupBuyFixed2(value string) bool {
	if len(value) < 4 {
		return false
	}
	dot := len(value) - 3
	return value[dot] == '.' && groupBuyInteger(value[:dot], true) && groupBuyInteger(value[dot+1:], false)
}

func groupBuyURLCheck(raw, path string, want url.Values) error {
	if !groupBuyText(raw) || strings.ContainsAny(raw, "\r\n\t\\") || layoutURLHasLegacyTarget(raw) {
		return errors.New("invalid group purchase native URL")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != path || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("group purchase target differs from original native role")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != len(want) {
		return errors.New("group purchase target has different query fields")
	}
	for key, values := range want {
		actual, ok := q[key]
		if !ok || len(values) != 1 || len(actual) != 1 || actual[0] != values[0] {
			return fmt.Errorf("group purchase target differs from actual context: %s", key)
		}
	}
	return nil
}

func groupBuyControlCheck(c GroupBuyControl, path string, q url.Values) error {
	if c.URL == "" {
		if c.Bound || !groupBuyText(c.PendingReason) || strings.TrimSpace(c.PendingReason) == "" {
			return errors.New("group purchase pending control requires a real dependency reason")
		}
		return nil
	}
	if !c.Bound || c.PendingReason != "" {
		return errors.New("group purchase URL alone does not attest a native provider")
	}
	return groupBuyURLCheck(c.URL, path, q)
}

func groupBuyBackURLCheck(raw, siteID, sid string) error {
	// Source may supply actual empty backurl. No synthetic return is inserted.
	if raw == "" {
		return nil
	}
	if !groupBuyText(raw) || strings.ContainsAny(raw, "\r\n\t\\") || layoutURLHasLegacyTarget(raw) {
		return errors.New("group purchase return URL contains legacy or private target")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("group purchase return URL is not a local native page")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name, values := range q {
		if len(values) != 1 {
			return errors.New("group purchase return query is repeated")
		}
		switch strings.ToLower(name) {
		case "siteid":
			if name != "siteid" || values[0] != siteID {
				return errors.New("group purchase return site differs")
			}
		case "sid":
			if values[0] != "" && values[0] != sid {
				return errors.New("group purchase return SID differs from admitted navigation data")
			}
		case "password", "changepw", "passwd", "logpass", "token", "session", "sessionid":
			return errors.New("group purchase return target carries private credentials")
		}
	}
	return nil
}

func groupBuyOrderedCheck(content *MyFileDisplayContent) error {
	if content == nil || len(content.Parts) > 128 {
		return errors.New("group purchase original ordered display is unresolved")
	}
	// A non-nil empty result is the backend-confirmed original empty formatter
	// result, not a missing group or an invented label/image placeholder.
	for _, part := range content.Parts {
		if part.Image == nil {
			if !groupBuyText(part.Text) {
				return errors.New("invalid group purchase display text")
			}
			continue
		}
		img := part.Image
		if part.Text != "" || !groupBuyText(img.URL, img.Alt) || !myFileImageURL(img.URL) || layoutURLHasLegacyTarget(img.URL) {
			return errors.New("invalid group purchase original display image")
		}
		u, err := url.Parse(img.URL)
		if err != nil || u.RawPath != "" || path.Clean(u.Path) != u.Path {
			return errors.New("invalid group purchase image path")
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return err
		}
		for name, values := range q {
			if len(values) != 1 {
				return errors.New("group purchase image query is repeated")
			}
			switch strings.ToLower(name) {
			case "sid", "token", "csrf", "password", "changepw", "passwd", "logpass", "session", "sessionid", "backurl", "return":
				return errors.New("group purchase original image carries private navigation")
			}
		}
	}
	return nil
}

func groupBuyShowPurchase(v GroupBuyView) bool {
	return v.Outcome == GroupBuyReady && v.Info != "OK" && v.Info != "CLOSE" && v.Info != "NOTRIGHT" && v.Info != "MASTERNO"
}

type groupBuyLinkSpec struct {
	Path  string
	Query url.Values
}

func groupBuyLinkSpecs(v GroupBuyView) map[string]groupBuyLinkSpec {
	s := map[string]groupBuyLinkSpec{
		"up":   {"/bbs/togroupinfo.html", url.Values{"siteid": {v.SiteID}}},
		"home": {"/wapindex.html", url.Values{"siteid": {v.SiteID}, "classid": {"0"}}},
	}
	if groupBuyShowPurchase(v) {
		s["recharge"] = groupBuyLinkSpec{"/chinabank_wap/selbank_wap.html", url.Values{"siteid": {v.SiteID}}}
	}
	return s
}

func ValidateGroupBuyView(v GroupBuyView) error {
	if _, err := newPageLayout(v.PageContext, "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b"); err != nil {
		return err
	}
	if (v.SourceVersion != "2" && v.SourceVersion != "3") || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.InfoConfirmed || v.Navigation == nil || !groupBuyInteger(v.SiteID, false) || !groupBuyText(v.Info, v.ActorUserID, v.SID, v.ClassID) {
		return errors.New("group purchase original backend display context is unconfirmed")
	}
	if v.Outcome != GroupBuyReady && v.Outcome != GroupBuyDenied && v.Outcome != GroupBuyMissing {
		return errors.New("unknown actual group purchase outcome")
	}
	if v.Outcome == GroupBuyReady && (!groupBuyInteger(v.ActorUserID, false) || v.ActorUserID == "0" || v.Navigation.State != NativeAccountMember) {
		return errors.New("group purchase ready display lacks backend-admitted member identity")
	}
	if v.Outcome != GroupBuyReady && (v.Purchase != nil || v.PurchaseCommitted || v.VisitReached || v.RetryForbidden || v.Info == "OK" || v.Error == nil) {
		return errors.New("denied or missing group purchase requires its actual error and no purchase success")
	}
	if v.Info == "OK" && (!v.PurchaseCommitted || !v.VisitReached || !v.RetryForbidden) {
		return errors.New("group purchase success requires both real writes, returned Visit and no-retry boundary")
	}
	if v.Info != "OK" && (v.PurchaseCommitted || v.RetryForbidden) {
		return errors.New("partial group purchase failure must not render retry/payment controls")
	}
	if v.Error != nil {
		if _, err := renderHomepageContent(v.Error, v.PageContext); err != nil {
			return err
		}
	}
	if groupBuyShowPurchase(v) != (v.Purchase != nil) {
		return errors.New("group purchase content differs from original INFO suppression")
	}
	if p := v.Purchase; p != nil {
		if !p.FormattingConfirmed || !groupBuyText(p.Num, p.ToID, p.BackURL, p.CurrentRMBF2, p.CurrentExpiry, p.PriceRank) || p.Num == "" || !groupBuyInteger(p.ToID, false) || !groupBuyFixed2(p.CurrentRMBF2) || !groupBuyInteger(p.PriceRank, true) {
			return errors.New("group purchase pre-purchase values are not original backend-formatted display")
		}
		if err := groupBuyOrderedCheck(p.CurrentIdentity); err != nil {
			return err
		}
		if err := groupBuyOrderedCheck(p.TargetName); err != nil {
			return err
		}
		if err := groupBuyBackURLCheck(p.BackURL, v.SiteID, v.SID); err != nil {
			return err
		}
		if err := groupBuyControlCheck(p.Preview, GroupBuyPath, nil); err != nil {
			return err
		}
		if err := groupBuyControlCheck(p.Payment, GroupBuyPath, nil); err != nil {
			return err
		}
	}
	specs := groupBuyLinkSpecs(v)
	if len(v.Links) != len(specs) {
		return errors.New("group purchase original navigation controls are missing or expanded")
	}
	for key, spec := range specs {
		c, ok := v.Links[key]
		if !ok {
			return fmt.Errorf("group purchase original link missing: %s", key)
		}
		if err := groupBuyControlCheck(c, spec.Path, spec.Query); err != nil {
			return err
		}
	}
	return nil
}

type groupBuyDisplayControl struct {
	Control GroupBuyControl
	Label   string
}

func groupBuyLink(links map[string]GroupBuyControl, key, label string) (groupBuyDisplayControl, error) {
	c, ok := links[key]
	if !ok {
		return groupBuyDisplayControl{}, fmt.Errorf("missing group purchase link: %s", key)
	}
	return groupBuyDisplayControl{c, label}, nil
}

func groupBuyLang(lang, chinese, english string) string {
	if lang == "0" || lang == "1" {
		return chinese
	}
	return english
}

var groupBuyTemplate = template.Must(template.New("group_buy.html").Funcs(template.FuncMap{"gbLink": groupBuyLink}).ParseFS(files, "templates/layout.html", "templates/group_buy.html"))

type groupBuyRenderData struct {
	GroupBuyView
	Layout                                        pageLayout
	ErrorHTML                                     template.HTML
	Success, Months, PreviewSubmit, PaymentSubmit string
}

func RenderGroupBuyPage(w io.Writer, view GroupBuyView) error {
	v := view
	v.PageContext = ClonePageContext(view.PageContext)
	v.InlineCSS = append(v.InlineCSS, ".kl-group-buy fieldset{border:0;margin:0;padding:0;min-width:0}")
	v.InlineCSS = append(v.InlineCSS, ".kl-group-buy input[type=text]{width:auto;max-width:100%}")
	if view.CustomLayout != nil {
		copy := *view.CustomLayout
		v.CustomLayout = &copy
	}
	if view.Purchase != nil {
		copy := *view.Purchase
		copy.CurrentIdentity = CloneMyFileDisplayContent(copy.CurrentIdentity)
		copy.TargetName = CloneMyFileDisplayContent(copy.TargetName)
		v.Purchase = &copy
	}
	if err := ValidateGroupBuyView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, "\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b")
	if err != nil {
		return err
	}
	d := groupBuyRenderData{GroupBuyView: v, Layout: layout,
		Success:       groupBuyLang(v.Lang, "\u8d2d\u4e70\u6210\u529f\uff01", "Successfully Update"),
		Months:        groupBuyLang(v.Lang, "\u8d2d\u4e70\u6708\u6570", "month Number"),
		PreviewSubmit: groupBuyLang(v.Lang, "\u786e\u5b9a", "GO"),
		PaymentSubmit: groupBuyLang(v.Lang, "\u786e\u5b9a\u652f\u4ed8", "submit play")}
	if v.Error != nil {
		d.ErrorHTML, err = renderHomepageContent(v.Error, v.PageContext)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, groupBuyTemplate, "group_buy.html", v.CustomLayout, nativeLayoutData{Layout: layout, Page: d})
}

// Backend NativeGroupBuyRoutes.Render translates its actual display/formatting
// result to this frontend-owned DTO, then calls this complete byte renderer.
// This adapter registers no route and performs no service call or retry.
func RenderGroupBuyHTML(ctx context.Context, view GroupBuyView) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("group purchase render context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	if err := RenderGroupBuyPage(&body, view); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
