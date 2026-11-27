package httpapp

import (
	"errors"
	"testing"
)

func TestLinkDesktopAddUserPageModeNewLiveFields(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	fields := linkDesktopPagePostBackState{}
	calls := 0
	var failure error
	if err := bindLinkDesktopAddUserPagePostBack(x.Host, func(page *linkDesktopPageDispatch) (linkDesktopPagePostBackState, error) {
		if page != x.Host.Page {
			t.Fatal("postback reader received another Page")
		}
		calls++
		return fields, failure
	}); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		before := calls
		got, err := x.Host.Dropdown.Owner.IsPostBack(x.Host.Page)
		if err != nil || got != want || calls != before+1 {
			t.Fatal("live Page fields/primitive differ", got, want, calls, err)
		}
	}
	check(false)
	fields.RequestValues = &linkDesktopPageValueCollection{}
	fields.CrossPagePostBack = true
	check(true)
	fields.CrossPagePostBack = false
	fields.PageFlag8 = true
	check(false)
	fields.PageFlag8 = false
	fields.ViewStateMacErrorWasSuppressed = func() (bool, error) { return true, nil }
	check(false)
	fields.ViewStateMacErrorWasSuppressed = func() (bool, error) { return false, nil }
	fields.Context = func() (*linkDesktopPageTransportContext, error) {
		return &linkDesktopPageTransportContext{ServerExecuteDepth: func() (int32, error) { return 0, nil }}, nil
	}
	check(true)
	fields.LayoutChanged = true
	check(false)
	failure = errors.New("new page field read failure")
	if _, err := x.Host.Dropdown.Owner.IsPostBack(x.Host.Page); !errors.Is(err, failure) {
		t.Fatal("field read failure was swallowed", err)
	}
	y := linkDesktopAddUserHostTestNew(t)
	if _, err := x.Host.Dropdown.Owner.IsPostBack(y.Host.Page); err == nil {
		t.Fatal("cross-Page IsPostBack reader admitted")
	}
	if err := bindLinkDesktopAddUserPagePostBack(x.Host, func(*linkDesktopPageDispatch) (linkDesktopPagePostBackState, error) { return fields, nil }); err == nil {
		t.Fatal("duplicate transport property owner admitted")
	}
}
