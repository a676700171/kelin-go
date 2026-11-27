package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
)

var groupInfoRulePaths = []string{"/bbs/tomoneyinfo.html", "/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html"}
var groupInfoRuleLabels = []string{"\u5145\u503c\u91d1\u5e01\u89c4\u5219", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219"}

func ValidateGroupInfoView(v GroupInfoView) error {
	if _, err := newPageLayout(v.PageContext, groupBuyLang(v.Lang, "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219", "Time online ")); err != nil {
		return err
	}
	if (v.SourceVersion != "2" && v.SourceVersion != "3") || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.FormattingConfirmed || !v.ManagerConfirmed || v.Navigation == nil || !groupBuyInteger(v.SiteID, false) || !groupBuyText(v.CurrentExpiry, v.BackURL, v.SID, v.ClassID) {
		return errors.New("group-info original backend display context is unconfirmed")
	}
	if v.Denied {
		if v.Message == nil || v.CurrentIdentity != nil || v.CurrentExpiry != "" || v.BackURL != "" || v.Manager || v.Manage != (GroupBuyControl{}) || v.Return != (GroupBuyControl{}) || v.NullList || len(v.Rows) != 0 || len(v.ContactNames) != 0 || v.DefaultContactCount != 0 || v.ContactSpaceFallback || len(v.RuleLinks) != 0 {
			return errors.New("group-info denied outcome includes invented/private ready data")
		}
		_, err := renderHomepageContent(v.Message, v.PageContext)
		return err
	}
	// There is no IsLogin gate on this original leaf. Backend-confirmed guest
	// navigation is accepted; neither SID nor row IDs create member authority.
	if v.Message != nil {
		return errors.New("original group-info ver2 has no ready ERROR/message slot")
	}
	if err := groupBuyOrderedCheck(v.CurrentIdentity); err != nil {
		return err
	}
	if v.BackURL == "" {
		return errors.New("group-info original backend-resolved return target is missing")
	}
	if err := groupBuyBackURLCheck(v.BackURL, v.SiteID, v.SID); err != nil {
		return err
	}
	u, err := url.Parse(v.BackURL)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	if err := groupBuyControlCheck(v.Return, u.Path, q); err != nil {
		return err
	}
	if v.Return.Bound && v.Return.URL != v.BackURL {
		return errors.New("group-info return link rewrites the actual decoded backurl")
	}
	if v.Manager {
		if err := groupBuyControlCheck(v.Manage, "/bbs/smalltypelist.html", url.Values{"siteid": {v.SiteID}, "systype": {"card"}}); err != nil {
			return err
		}
	} else if v.Manage != (GroupBuyControl{}) {
		return errors.New("nonmanager group-info view carries a source-hidden management control")
	}
	if v.NullList && len(v.Rows) != 0 {
		return errors.New("group-info null list contains invented records")
	}
	for _, row := range v.Rows {
		if !groupBuyInteger(row.ID, false) || !groupBuyInteger(row.PriceRank, true) || !groupBuyText(row.MoneyRate, row.ExperienceRate) {
			return errors.New("invalid original group-info row display")
		}
		if err := groupBuyOrderedCheck(row.Name); err != nil {
			return err
		}
		query := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}, "toid": {row.ID}}
		if err := groupBuyControlCheck(row.Purchase, GroupBuyPath, query); err != nil {
			return err
		}
		if err := groupBuyControlCheck(row.Permission, "/bbs/togroupview.html", query); err != nil {
			return err
		}
	}
	if v.DefaultContactCount < 0 || v.ContactSpaceFallback && (v.DefaultContactCount != 0 || len(v.ContactNames) != 0) {
		return errors.New("group-info actual contact-selection result is inconsistent")
	}
	for _, name := range v.ContactNames {
		if err := groupBuyOrderedCheck(name); err != nil {
			return err
		}
	}
	if len(v.RuleLinks) != len(groupInfoRulePaths) {
		return errors.New("group-info original rule controls are missing or expanded")
	}
	for i, c := range v.RuleLinks {
		if err := groupBuyControlCheck(c, groupInfoRulePaths[i], url.Values{"siteid": {v.SiteID}, "backurl": {v.BackURL}}); err != nil {
			return err
		}
	}
	return nil
}

type groupInfoRenderedRow struct {
	GroupInfoRow
	Class string
}
type groupInfoRuleControl struct {
	GroupBuyControl
	Number, Label string
}
type groupInfoRenderData struct {
	GroupInfoView
	Layout          pageLayout
	Title           string
	MessageHTML     template.HTML
	RenderedRows    []groupInfoRenderedRow
	DefaultContacts []struct{}
	Rules           []groupInfoRuleControl
}

var groupInfoTemplate = template.Must(template.New("group_info.html").ParseFS(files, "templates/layout.html", "templates/group_info.html"))

func RenderGroupInfoPage(w io.Writer, view GroupInfoView) error {
	v := view
	v.PageContext = ClonePageContext(view.PageContext)
	if view.CustomLayout != nil {
		copy := *view.CustomLayout
		v.CustomLayout = &copy
	}
	v.CurrentIdentity = CloneMyFileDisplayContent(view.CurrentIdentity)
	v.Rows = append([]GroupInfoRow(nil), view.Rows...)
	for i := range v.Rows {
		v.Rows[i].Name = CloneMyFileDisplayContent(v.Rows[i].Name)
	}
	v.ContactNames = append([]*MyFileDisplayContent(nil), view.ContactNames...)
	for i := range v.ContactNames {
		v.ContactNames[i] = CloneMyFileDisplayContent(v.ContactNames[i])
	}
	v.RuleLinks = append([]GroupBuyControl(nil), view.RuleLinks...)
	if err := ValidateGroupInfoView(v); err != nil {
		return err
	}
	title := groupBuyLang(v.Lang, "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219", "Time online ")
	layout, err := newPageLayout(v.PageContext, title)
	if err != nil {
		return err
	}
	d := groupInfoRenderData{GroupInfoView: v, Layout: layout, Title: title}
	if v.Message != nil {
		d.MessageHTML, err = renderHomepageContent(v.Message, v.PageContext)
		if err != nil {
			return err
		}
	}
	for i, row := range v.Rows {
		class := "line1"
		if i%2 != 0 {
			class = "line2"
		}
		d.RenderedRows = append(d.RenderedRows, groupInfoRenderedRow{row, class})
	}
	for i := 0; i < v.DefaultContactCount; i++ {
		d.DefaultContacts = append(d.DefaultContacts, struct{}{})
	}
	for i, c := range v.RuleLinks {
		d.Rules = append(d.Rules, groupInfoRuleControl{c, fmt.Sprint(i + 1), groupInfoRuleLabels[i]})
	}
	return renderNativeLayout(w, groupInfoTemplate, "group_info.html", v.CustomLayout, nativeLayoutData{Layout: layout, Page: d})
}

// Backend NativeGroupInfoRoutes is the sole registrar/provider. Its closure
// performs original formatting then calls this DTO-only complete byte renderer.
func RenderGroupInfoHTML(ctx context.Context, view GroupInfoView) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("group-info renderer context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	if err := RenderGroupInfoPage(&body, view); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
