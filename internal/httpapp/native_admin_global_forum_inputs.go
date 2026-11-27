package httpapp

import (
	"errors"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeAdminGlobalForumInput = errors.New("invalid native global WEB forum input")

// These values come from the locked server Session, not posted actor/site IDs.
type NativeAdminGlobalForumControlState struct {
	Page       int
	PageSize   int
	OrderField string
	OrderType  int
}

type NativeAdminGlobalForumInputs struct {
	Values legacy.RequestValues
	State  NativeAdminGlobalForumControlState
	ToHTML func(legacy.Text) (legacy.Text, error)
}

func nativeAdminGlobalForumOrder(field string) bool {
	switch field {
	case "id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date":
		return true
	}
	return false
}

func (in NativeAdminGlobalForumInputs) Parse() (repository.NativeAdminGlobalForumFilter, NativeAdminGlobalForumControlState, error) {
	filter, controls, _, err := in.parseDisplay()
	return filter, controls, err
}

func (in NativeAdminGlobalForumInputs) parseDisplay() (repository.NativeAdminGlobalForumFilter, NativeAdminGlobalForumControlState, NativeAdminGlobalForumQueryPresentation, error) {
	state := in.State
	var query NativeAdminGlobalForumQueryPresentation
	out := repository.NativeAdminGlobalForumFilter{Page: 1}
	out.SearchEvent = in.Values.Form.Get("bt_DoSearch") != nil && in.Values.Form.Get("CommandType") == nil
	goEvent := in.Values.Form.Get("bt_go") != nil && in.Values.Form.Get("CommandType") == nil
	fail := func() (repository.NativeAdminGlobalForumFilter, NativeAdminGlobalForumControlState, NativeAdminGlobalForumQueryPresentation, error) {
		return repository.NativeAdminGlobalForumFilter{}, in.State, NativeAdminGlobalForumQueryPresentation{}, ErrNativeAdminGlobalForumInput
	}
	if in.ToHTML == nil {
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
	if state.Page < 1 || int64(state.Page) > 2147483647 || state.PageSize < 1 || int64(state.PageSize) > 2147483647 || !nativeAdminGlobalForumOrder(state.OrderField) || state.OrderType != 0 && state.OrderType != 1 {
		return fail()
	}
	out.Page = state.Page
	control := func(name, alias string) legacy.Text {
		value := in.Values.Form.Get(name)
		if value == nil {
			value = in.Values.Query.Get(name)
		}
		if value == nil && alias != "" {
			value = in.Values.RawValue(alias)
		}
		return value
	}
	filtered := func(value legacy.Text) (legacy.Text, error) {
		if value == nil {
			value = legacy.Text{}
		}
		result, err := in.ToHTML(value)
		if err != nil || result == nil {
			return nil, ErrNativeAdminGlobalForumInput
		}
		return result, nil
	}
	classValue, siteValue := control("TextBox1", ""), control("TextBox3", "")
	// BasePage request aliases are filtered before they overwrite controls;
	// the resulting control is trimmed/filtered again when WHERE is constructed.
	if !out.SearchEvent {
		for _, override := range []struct {
			name   string
			target *legacy.Text
		}{{"classid", &classValue}, {"tositeid", &siteValue}} {
			value, err := filtered(in.Values.RawValue(override.name))
			if err != nil {
				return fail()
			}
			if len(value) != 0 {
				*override.target = value
			}
		}
	}
	query.ClassID, query.SiteID = classValue.String(), siteValue.String()
	number := func(value legacy.Text) (*int64, error) {
		value = value.Trim()
		if len(value) == 0 {
			return nil, nil
		}
		value, err := filtered(value)
		if err != nil {
			return nil, err
		}
		n, err := legacy.ParseInt64(value.String())
		if err != nil {
			return nil, ErrNativeAdminGlobalForumInput
		}
		return &n, nil
	}
	var err error
	if out.ClassID, err = number(classValue); err != nil {
		return fail()
	}
	if out.SiteID, err = number(siteValue); err != nil {
		return fail()
	}
	check := control("DropDownList1", "status").Trim().String()
	switch check {
	case "", "active":
	case "0", "published":
		n := int64(0)
		out.Check = &n
	case "1", "pending":
		n := int64(1)
		out.Check = &n
	default:
		return fail()
	}
	keywordControl := control("TextBox2", "q")
	query.Keyword = keywordControl.String()
	keyword, err := filtered(keywordControl.Trim())
	if err != nil {
		return fail()
	}
	out.Keyword = keyword.String()
	pageValue := in.Values.RawValue("page")
	if goEvent {
		if value := control("tb_page", ""); value != nil && len(value.Trim()) != 0 {
			pageValue = value.Trim()
		}
	}
	if len(pageValue) != 0 {
		n, err := legacy.ParseInt64(pageValue.String())
		if err != nil || n < 1 || n > 2147483647 {
			return fail()
		}
		out.Page = int(n)
	}
	size := in.Values.Query.Get("pagesize")
	if goEvent {
		size = control("tb_pagecount", "pagesize")
	}
	if len(size.Trim()) != 0 {
		n, err := legacy.ParseInt64(size.Trim().String())
		if err != nil || n < 1 || n > 2147483647 {
			return fail()
		}
		state.PageSize = int(n)
	}
	if sortValue := in.Values.RawValue("sort"); len(sortValue) != 0 {
		field := strings.ToLower(sortValue.Trim().String())
		if !nativeAdminGlobalForumOrder(field) {
			return fail()
		}
		if field == state.OrderField && len(in.Values.RawValue("direction")) == 0 {
			state.OrderType = 1 - state.OrderType
		}
		state.OrderField = field
	}
	if direction := in.Values.RawValue("direction"); len(direction) != 0 {
		switch direction.Trim().String() {
		case "0":
			state.OrderType = 0
		case "1":
			state.OrderType = 1
		default:
			return fail()
		}
	}
	out.PageSize, out.OrderField, out.OrderType = state.PageSize, state.OrderField, state.OrderType
	state.Page = out.Page
	return out, state, query, nil
}
