package frontend

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func memberMessageKindPath(kind MemberMessageKind) string {
	switch kind {
	case MemberMessageListKind:
		return MemberMessageListPath
	case MemberMessageComposeKind:
		return MemberMessageComposePath
	case MemberMessageDetailKind:
		return MemberMessageDetailPath
	case MemberMessageDeleteKind:
		return MemberMessageDeletePath
	default:
		return ""
	}
}

func memberMessagePrivateSlots(view MemberMessageView) bool {
	return view.List != nil || view.Compose != nil || view.Detail != nil || view.Delete != nil || view.Receipt != nil
}

func memberMessageValidatePassword(view MemberMessageView) error {
	if memberMessagePrivateSlots(view) || view.Terminal != nil || view.Diagnostic != nil {
		return errors.New("member message password prompt mixes private slots")
	}
	if err := validateMemberPasswordPrompt(view.PasswordPrompt, view.PageContext, memberMessageKindPath(view.Kind)); err != nil {
		return err
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "sid": true, "csrf": true, "action": true, "continuation": true}
	values := map[string]string{}
	for _, field := range view.PasswordPrompt.HiddenFields {
		if !allowed[field.Name] {
			return errors.New("member message password prompt has a noncanonical hidden field")
		}
		values[field.Name] = field.Value
	}
	if len(values) != len(allowed) || values["action"] != "resume" || strings.TrimSpace(values["continuation"]) == "" {
		return errors.New("member message password continuation admission is missing")
	}
	return MemberMessageRequiredText(view.PasswordPrompt.ClientIP)
}

func memberMessageValidateTerminal(view MemberMessageView) error {
	t := view.Terminal
	if t == nil || view.PasswordPrompt != nil || view.Diagnostic != nil || memberMessagePrivateSlots(view) {
		return errors.New("member message terminal mixes private slots")
	}
	if err := MemberMessageRequiredText(t.Message); err != nil {
		return err
	}
	switch view.Outcome {
	case MemberMessageTaskCompleted:
		if view.Kind != MemberMessageComposeKind || t.Operation != "send" || !t.TaskCompleted || !t.WriteConfirmed || !t.ReadbackConfirmed || t.NoopAcknowledged {
			return errors.New("member message task terminal has no confirmed completion")
		}
	case MemberMessageNoop:
		if !t.NoopAcknowledged || t.TaskCompleted || t.WriteConfirmed || t.ReadbackConfirmed ||
			!(view.Kind == MemberMessageComposeKind && t.Operation == "send" || view.Kind == MemberMessageDeleteKind && t.Operation == "delall") {
			return errors.New("member message no-op terminal fabricates a write or operation")
		}
	default:
		return errors.New("member message terminal outcome is not admitted")
	}
	if view.Outcome == MemberMessageNoop && view.Kind == MemberMessageComposeKind {
		if t.Continue == nil {
			return errors.New("member message send no-op loses its original Continue")
		}
		if err := MemberMessageValidateLink(*t.Continue, view.PageContext, true, MemberMessageDetailPath, MemberMessageListPath); err != nil {
			return err
		}
	} else if t.Continue != nil {
		return errors.New("member message task/delete terminal fabricates Continue")
	}
	return nil
}

func memberMessageValidateRefresh(result MemberMessageResult) error {
	if result.RefreshSeconds == 0 {
		if result.RefreshURL != "" {
			return errors.New("member message zero refresh carries a URL")
		}
		return nil
	}
	v := result.View
	if result.RefreshSeconds != 3 || result.Status != http.StatusOK || result.RedirectURL != "" || v.Kind != MemberMessageComposeKind {
		return errors.New("member message refresh differs from original timer3")
	}
	if v.Outcome == MemberMessageOK {
		if v.Receipt == nil || v.Receipt.Operation != "send" {
			return errors.New("member message refresh has no send receipt")
		}
	} else if v.Outcome == MemberMessageNoop {
		if err := memberMessageValidateTerminal(v); err != nil {
			return err
		}
	} else if v.Outcome == MemberMessageSourceError {
		if v.Diagnostic == nil || v.Diagnostic.Operation != "send" || v.Diagnostic.Info != "OK" {
			return errors.New("member message source error timer has no retained INFO=OK")
		}
		if err := memberMessageValidateDiagnostic(v); err != nil {
			return err
		}
	} else {
		return errors.New("member message refresh is not an original send outcome")
	}
	if strings.ContainsAny(result.RefreshURL, "\r\n") {
		return errors.New("member message refresh contains a header delimiter")
	}
	if err := MemberMessageURL(result.RefreshURL, v.PageContext, MemberMessageDetailPath); err != nil {
		return err
	}
	u, _ := url.Parse(result.RefreshURL)
	// Original compose does not parse toid; it preserves any nonempty raw value
	// in this validated native navigation target. Detail owns its own parsing.
	if len(u.Query()["id"]) != 1 || u.Query().Get("id") == "" {
		return errors.New("member message refresh has no original target ID")
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "types": true, "issystem": true, "page": true, "backurl": true, "sid": true, "id": true}
	for name := range u.Query() {
		if !allowed[name] {
			return errors.New("member message refresh contains an extra request field")
		}
	}
	return nil
}

func memberMessageSignedNumber(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != value {
		return 0, errors.New("member message signed page is not canonical Int64")
	}
	return n, nil
}

func memberMessageValidateJump(jump *MemberMessagePageJump, list *MemberMessageList, page PageContext, value string) (map[string]string, error) {
	if jump == nil || jump.Value != value {
		return nil, errors.New("member message original jump value differs")
	}
	if err := MemberMessageFormURL(jump.ActionURL, page, MemberMessageListPath); err != nil {
		return nil, err
	}
	u, _ := url.Parse(jump.ActionURL)
	if u.RawQuery != "" || u.ForceQuery {
		return nil, errors.New("member message page jump duplicates hidden query")
	}
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "types": true, "issystem": true, "backurl": true, "sid": true, "key": true, "gettotal": true}
	values := map[string]string{}
	for _, field := range jump.HiddenFields {
		if !allowed[field.Name] {
			return nil, errors.New("member message page jump has an unknown or visible hidden field")
		}
		if _, ok := values[field.Name]; ok {
			return nil, errors.New("member message page jump duplicates hidden context")
		}
		if err := MemberMessageText(field.Value); err != nil {
			return nil, err
		}
		values[field.Name] = field.Value
	}
	if len(values) != len(allowed) || values["action"] != "class" || values["siteid"] != page.SiteID || values["classid"] != page.ClassID || values["sid"] != page.SID ||
		values["types"] != list.Types || values["issystem"] != list.IsSystem || values["gettotal"] != list.Total {
		return nil, errors.New("member message jump request context differs from list")
	}
	if values["backurl"] != "" {
		if err := memberMessageURL(values["backurl"], page, 1); err != nil {
			return nil, err
		}
	}
	search := map[string]string{}
	for _, field := range list.Search.HiddenFields {
		search[field.Name] = field.Value
	}
	if values["backurl"] != search["backurl"] {
		return nil, errors.New("member message jump replaces original return context")
	}
	return values, nil
}

func memberMessageValidatePagination(list *MemberMessageList, page PageContext) error {
	p := list.Pagination
	if p == nil {
		return nil
	}
	if len(list.PageLinks) != 0 || (p.Mode != "html" && p.Mode != "mobile") || p.Total != list.Total || !MemberMessageNumber(p.Total, true) ||
		!MemberMessageNumber(p.Page, true) || !MemberMessageNumber(p.Pages, true) {
		return errors.New("member message pagination metadata is not admitted")
	}
	current, _ := strconv.ParseInt(p.Page, 10, 64)
	pages, _ := strconv.ParseInt(p.Pages, 10, 64)
	// The real list caller first clamps to data page0; six-argument GetPageLink
	// then receives0 and independently clamps again to pager1/pages0.
	if p.Total == "0" && (pages != 0 || current > 1) || p.Total != "0" && (pages < 1 || current < 1 || current > pages) || current == int64(1<<63-1) {
		return errors.New("member message pagination count/page state differs")
	}
	if p.Mode == "mobile" && pages == 0 {
		if len(p.Links) != 0 || p.Jump != nil {
			return errors.New("member message empty mobile pagination invents controls")
		}
		return nil
	}
	jumpValue := current + 1
	if p.Mode == "mobile" {
		jumpValue = current
	}
	values, err := memberMessageValidateJump(p.Jump, list, page, strconv.FormatInt(jumpValue, 10))
	if err != nil {
		return err
	}
	type expectedLink struct {
		kind   string
		number int64
		label  string
	}
	var expected []expectedLink
	if p.Mode == "mobile" {
		expected = append(expected, expectedLink{"next", current + 1, "\u4e0b\u4e00\u9875"}, expectedLink{"previous", current - 1, "\u4e0a\u4e00\u9875"})
	} else {
		if current > 1 {
			expected = append(expected, expectedLink{"previous", current - 1, " "})
		}
		// Keep original zero-page group -7..0 without overflowing current+7.
		start := int64(-7)
		if current > 0 {
			start = ((current-1)/8)*8 + 1
		}
		for n, count := start, 0; n <= pages && count < 8; n, count = n+1, count+1 {
			expected = append(expected, expectedLink{"number", n, strconv.FormatInt(n, 10)})
			if n == int64(1<<63-1) {
				break
			}
		}
		expected = append(expected, expectedLink{"next", current + 1, "\u4e0b\u4e00\u9875"})
	}
	if len(p.Links) != len(expected) {
		return errors.New("member message original pagination link count differs")
	}
	for i, want := range expected {
		link := p.Links[i]
		number := strconv.FormatInt(want.number, 10)
		isCurrent := want.kind == "number" && want.number == current
		if link.Kind != want.kind || link.Key != want.kind+"-"+number || link.Label != want.label || link.Current != isCurrent || link.PendingReason != "" {
			return errors.New("member message original pagination link order/label differs")
		}
		if isCurrent {
			if link.URL != "" {
				return errors.New("member message current page carries a link")
			}
			continue
		}
		if err := MemberMessageURL(link.URL, page, MemberMessageListPath); err != nil {
			return err
		}
		u, _ := url.Parse(link.URL)
		query := u.Query()
		if _, err := memberMessageSignedNumber(query.Get("page")); err != nil {
			return err
		}
		if query.Get("page") != number {
			return errors.New("member message page label and URL differ")
		}
		for name, value := range values {
			if name == "sid" {
				if supplied, exists := query[name]; exists && (len(supplied) != 1 || supplied[0] != value) {
					return errors.New("member message pagination SID differs")
				}
				continue
			}
			if len(query[name]) != 1 || query.Get(name) != value {
				return errors.New("member message pagination URL replaces jump context")
			}
		}
		for name := range query {
			if name != "page" {
				if _, ok := values[name]; !ok {
					return errors.New("member message pagination URL contains extra fields")
				}
			}
		}
	}
	return nil
}
