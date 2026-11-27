package httpapp

import (
	"errors"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
	"strings"
)

var ErrNativeAdminForumWebContentInput = errors.New("invalid original WEB forum content input")

// RawValue deliberately returns a non-nil empty Text for an absent key.
func nativeAdminForumWebContentHasValue(v legacy.RequestValues, name string) bool {
	return v.Form.Get(name) != nil || v.Query.Get(name) != nil
}

func nativeAdminForumWebContentValuesAllowed(v legacy.RequestValues, global bool) bool {
	for _, group := range []struct {
		fields legacy.Values
		form   bool
	}{{v.Query, false}, {v.Form, true}} {
		for _, field := range group.fields {
			name := strings.ToLower(field.Name.String())
			if !group.form {
				if name == "classid" || name == "page" || name == "sort" || name == "direction" || global && name == "tositeid" {
					continue
				}
				return false
			}
			switch name {
			case "dropdownlist1", "tb_page", "tb_pagecount", "bt_go", "bt_dosearch", "commandtype", "hidhangbiaoshis", "chkselect", "chkall", "csrf", "sort", "direction", "classid":
				continue
			case "textbox1", "textbox2", "textbox3", "tositeid":
				if global {
					continue
				}
			case "textbox4", "textbox5", "totopic", "dropdownlist2", "dropdownlist3":
				if !global {
					continue
				}
			}
			return false
		}
	}
	return true
}

func nativeAdminForumWebContentInputs(v legacy.RequestValues, state NativeAdminForumWebContentControls, global bool, siteID int64, klIn string) (repository.NativeAdminForumWebContentFilter, NativeAdminForumWebContentControls, error) {
	fail := func() (repository.NativeAdminForumWebContentFilter, NativeAdminForumWebContentControls, error) {
		return repository.NativeAdminForumWebContentFilter{}, state, ErrNativeAdminForumWebContentInput
	}
	if !nativeAdminForumWebContentValuesAllowed(v, global) || v.Form.Get("bt_go") != nil && v.Form.Get("bt_DoSearch") != nil {
		return fail()
	}
	if state.Page == 0 {
		state.Page = 1
	}
	if state.PageSize == 0 {
		state.PageSize = 15
	}
	if state.OrderField == "" {
		state.OrderField, state.OrderType = "id", 1
	}
	command := strings.ToLower(v.Form.Get("CommandType").String())
	search := command == "" && v.Form.Get("bt_DoSearch") != nil
	goEvent := command == "" && v.Form.Get("bt_go") != nil
	if command != "" && (v.Form.Get("bt_DoSearch") != nil || v.Form.Get("bt_go") != nil || nativeAdminForumWebContentHasValue(v, "sort")) {
		return fail()
	}
	if nativeAdminForumWebContentHasValue(v, "sort") && (search || goEvent) {
		return fail()
	}
	classControl, keywordControl := "TextBox4", "TextBox5"
	if global {
		classControl, keywordControl = "TextBox1", "TextBox2"
	}
	for _, field := range []struct {
		name   string
		target *string
	}{
		{"DropDownList1", &state.Check}, {classControl, &state.ClassID}, {keywordControl, &state.Keyword},
		{"TextBox3", &state.SiteID}, {"totopic", &state.TopicID}, {"DropDownList2", &state.TransferClassID}, {"DropDownList3", &state.TransferTopicID},
	} {
		if value := v.Form.Get(field.name); value != nil {
			*field.target = value.String()
		}
	}
	clean := func(value legacy.Text) (string, error) {
		out, err := legacy.NativeAdminForumRepliesToHtm(value, klIn)
		return out.String(), err
	}
	requestClass, err := clean(v.RawValue("classid"))
	if err != nil {
		return fail()
	}
	state.RequestClassID = requestClass
	// Refresh request-only echo on every request; never reuse Session state.
	state.RequestSiteID = ""
	if global {
		requestSite, err := clean(v.RawValue("tositeid"))
		if err != nil {
			return fail()
		}
		state.RequestSiteID = requestSite
	}
	if !search {
		if requestClass != "" {
			state.ClassID = requestClass
		}
		if global {
			if state.RequestSiteID != "" {
				state.SiteID = state.RequestSiteID
			}
		}
	} else if !global {
		// The scoped search event sets the public classid from the unfiltered
		// trimmed control, not from the earlier Page_Load request alias.
		state.RequestClassID = legacy.TextFromString(state.ClassID).Trim().String()
	}
	parsePage := func(raw legacy.Text) (int, error) {
		n, err := legacy.ParseInt64(raw.Trim().String())
		if err != nil || n < 1 || n > 2147483647 {
			return 0, ErrNativeAdminForumWebContentInput
		}
		return int(n), nil
	}
	if page := v.Query.Get("page"); page != nil {
		state.Page, err = parsePage(page)
		if err != nil {
			return fail()
		}
	}
	if goEvent {
		state.Page, err = parsePage(v.Form.Get("tb_page"))
		if err != nil {
			return fail()
		}
		state.PageSize, err = parsePage(v.Form.Get("tb_pagecount"))
		if err != nil {
			return fail()
		}
	}
	if sort := v.RawValue("sort"); nativeAdminForumWebContentHasValue(v, "sort") {
		field := strings.ToLower(sort.Trim().String())
		if !repository.NativeAdminForumWebContentOrder(global, field) {
			return fail()
		}
		if !nativeAdminForumWebContentHasValue(v, "direction") && state.OrderField == field {
			state.OrderType = 1 - state.OrderType
		}
		state.OrderField = field
	}
	if direction := v.RawValue("direction"); nativeAdminForumWebContentHasValue(v, "direction") {
		if direction.String() != "0" && direction.String() != "1" {
			return fail()
		}
		state.OrderType = 0
		if direction.String() == "1" {
			state.OrderType = 1
		}
	}
	if state.Page < 1 || state.PageSize < 1 || int64(state.Page) > 2147483647 || int64(state.PageSize) > 2147483647 || !repository.NativeAdminForumWebContentOrder(global, state.OrderField) || state.OrderType != 0 && state.OrderType != 1 {
		return fail()
	}
	f := repository.NativeAdminForumWebContentFilter{Global: global, ScopeSiteID: siteID, SearchEvent: search, OrderField: state.OrderField, OrderType: state.OrderType, Page: state.Page, PageSize: state.PageSize}
	status := legacy.TextFromString(state.Check).Trim().String()
	if !global {
		status, err = clean(legacy.TextFromString(status))
		if err != nil {
			return fail()
		}
	}
	if status != "" {
		if status != "0" && status != "1" && (global || status != "2") {
			return fail()
		}
		n := int64(status[0] - '0')
		f.Check = &n
	}
	for _, field := range []struct {
		raw    string
		target **int64
		used   bool
	}{
		{state.ClassID, &f.ClassID, true}, {state.SiteID, &f.SiteID, global}, {state.TopicID, &f.TopicID, !global},
	} {
		if !field.used {
			continue
		}
		value := legacy.TextFromString(field.raw).Trim()
		if len(value) == 0 {
			continue
		}
		text, err := clean(value)
		if err != nil {
			return fail()
		}
		n, err := legacy.ParseInt64(text)
		if err != nil {
			return fail()
		}
		*field.target = &n
	}
	f.Keyword, err = clean(legacy.TextFromString(state.Keyword).Trim())
	if err != nil {
		return fail()
	}
	return f, state, nil
}
