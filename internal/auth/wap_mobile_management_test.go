package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPMobileConstructorsStaticsAndBaseOrder(t *testing.T) {
	base := newWAPBaseState()
	var fields []string
	login, err := newWAPLoginWapState(&wapLoginWapConstructorHooks{Store: func(s *WAPLoginWapState, name string, value legacy.Text) error {
		if value == nil || len(value) != 0 || s.WAPLoadBodyState != nil {
			t.Fatal("derived store/base order", name, value)
		}
		fields = append(fields, name)
		return nil
	}, Base: func(*WAPLoginWapState) (*WAPLoadBodyState, error) { fields = append(fields, "base"); return base, nil }})
	if err != nil || login.WAPLoadBodyState != base || !reflect.DeepEqual(fields, []string{"strTitle2", "strHtml", "strHtml1", "strHtml2", "cname", "msg", "backurl", "base"}) {
		t.Fatal(err, fields)
	}
	for fail := 0; fail < 7; fail++ {
		calls := 0
		stop := errors.New("field store")
		partial, err := newWAPLoginWapState(&wapLoginWapConstructorHooks{Store: func(*WAPLoginWapState, string, legacy.Text) error {
			calls++
			if calls == fail+1 {
				return stop
			}
			return nil
		}, Base: func(*WAPLoginWapState) (*WAPLoadBodyState, error) {
			t.Fatal("base after failed field")
			return nil, nil
		}})
		if err != stop || calls != fail+1 || partial.WAPLoadBodyState != nil {
			t.Fatal(fail, calls, err)
		}
	}
	var order []string
	list := &WAPClassList{Rows: []*WAPClassModel{}}
	classes, err := newWAPAdminWAPClassListState(&wapAdminWAPClassListConstructorHooks{NewList: func() (*WAPClassList, error) { order = append(order, "new-list"); return list, nil }, Store: func(s *WAPAdminWAPClassListState, name string, value any) error {
		order = append(order, name)
		if s.WAPLoadBodyState != nil {
			t.Fatal("base precedes derived fields")
		}
		if name == "classList" && value != list {
			t.Fatal(value)
		}
		return nil
	}, Base: func(*WAPAdminWAPClassListState) (*WAPLoadBodyState, error) {
		order = append(order, "base")
		return base, nil
	}})
	if err != nil || classes.ClassList != list || classes.WAPLoadBodyState != base || !reflect.DeepEqual(order, []string{"new-list", "classList", "gopathname", "gopath", "base"}) {
		t.Fatal(err, order)
	}
	plain, err := NewWAPAdminWAPClassListState()
	if err != nil || plain.ClassList == nil || plain.ClassList.Rows == nil || len(plain.ClassList.Rows) != 0 || plain.GoPath == nil || plain.GoPathName == nil {
		t.Fatal("original new list/empty strings", err, plain)
	}
	menu, err := newWAPAdminWAPListState(&wapAdminWAPListConstructorHooks{Base: func(s *WAPAdminWAPListState) (*WAPLoadBodyState, error) {
		if s.WAPLoadBodyState != nil {
			t.Fatal("premature base")
		}
		return base, nil
	}})
	if err != nil || menu.WAPLoadBodyState != base {
		t.Fatal(err)
	}
	stop := errors.New("static config")
	statics := &WAPAdminWAPClassListStaticValues{InstanceName: legacy.TextFromString("old")}
	if err := InitWAPAdminWAPClassListStatics(statics, nil); !errors.Is(err, ErrWAPAdminWAPClassListPending) {
		t.Fatal(err)
	}
	if err := InitWAPAdminWAPClassListStatics(statics, func(legacy.Text) (legacy.Text, error) { return nil, stop }); err != stop || !textEqual(statics.InstanceName, "old") {
		t.Fatal(err, statics)
	}
	if err := InitWAPAdminWAPClassListStatics(statics, func(name legacy.Text) (legacy.Text, error) {
		if !textEqual(name, "InstanceName") {
			t.Fatal(name)
		}
		return nil, nil
	}); err != nil || statics.InstanceName != nil {
		t.Fatal("static null is not default provider", err, statics)
	}
}

func TestWAPMobileLoginWapRawBackURLOrderDefaultsAndUTF16(t *testing.T) {
	x := legacy.TextFromString
	raw := append(x("q='raw'&amp;a=1&b=2\uff3e%2526"), 0xd800)
	for _, c := range []struct {
		query, form, site legacy.Text
		formRead          bool
		decode            legacy.Text
	}{
		{raw, x("ignored"), x("1000"), false, raw},
		{x(" "), x("ignored"), x("1000"), false, x(" ")},
		{nil, x("form%2526'"), x("1000"), true, x("form%2526'")},
		{x(""), x("form%2526'"), x("1000"), true, x("form%2526'")},
		{nil, nil, x("1000"), true, x("myfile.aspx?siteid=late-site")},
		{x(""), x(""), x("1000"), true, x("myfile.aspx?siteid=late-site")},
	} {
		s, _ := NewWAPLoginWapState()
		s.SiteID = c.site
		var events []string
		p := WAPLoginWapPageSteps{QueryGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "query")
			if !textEqual(name, "backurl") {
				t.Fatal(name)
			}
			return c.query, nil
		}, FormGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "form")
			if !reflect.DeepEqual(s.BackURL, c.query) || !textEqual(name, "backurl") {
				t.Fatal("query assignment before form", s.BackURL, name)
			}
			s.SiteID = x("late-site")
			return c.form, nil
		}, URLDecode: func(value legacy.Text) (legacy.Text, error) {
			events = append(events, "decode")
			if !reflect.DeepEqual(value, c.decode) || !reflect.DeepEqual(s.BackURL, value) {
				t.Fatal("raw collection/default/decode boundary", value, s.BackURL, c.decode)
			}
			return value, nil
		}, URLtoWAP: func(value legacy.Text) (legacy.Text, error) {
			events = append(events, "urlwap")
			return AdminLayoutURLtoWAP(value)
		}}
		if err := LoadWAPLoginWapPage(s, p); err != nil {
			t.Fatal(err)
		}
		wantEvents := []string{"query", "decode", "urlwap"}
		if c.formRead {
			wantEvents = []string{"query", "form", "decode", "urlwap"}
		}
		want, _ := AdminLayoutURLtoWAP(c.decode)
		if !reflect.DeepEqual(events, wantEvents) || !reflect.DeepEqual(s.BackURL, want) {
			t.Fatal(events, s.BackURL, want)
		}
	}
	s, _ := NewWAPLoginWapState()
	if err := LoadWAPLoginWapPage(s, WAPLoginWapPageSteps{QueryGet: func(legacy.Text) (legacy.Text, error) { return x("q"), nil }, URLDecode: func(legacy.Text) (legacy.Text, error) { return nil, nil }, URLtoWAP: AdminLayoutURLtoWAP}); err != nil || !textEqual(s.BackURL, "") {
		t.Fatal("converter receives decoded null", err, s.BackURL)
	}
}

func TestWAPMobileLoginWapFailureAssignmentsAndMissingLeaves(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("original request/decode error")
	for fail := 1; fail <= 4; fail++ {
		s, _ := NewWAPLoginWapState()
		s.SiteID, s.BackURL = x("1000"), x("old")
		calls := 0
		check := func() error {
			calls++
			if calls == fail {
				return stop
			}
			return nil
		}
		p := WAPLoginWapPageSteps{QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, check() }, FormGet: func(legacy.Text) (legacy.Text, error) { return x("form"), check() }, URLDecode: func(legacy.Text) (legacy.Text, error) { return x("decoded"), check() }, URLtoWAP: func(legacy.Text) (legacy.Text, error) { return x("converted"), check() }}
		if err := LoadWAPLoginWapPage(s, p); err != stop || calls != fail {
			t.Fatal(fail, err, calls)
		}
		want := []legacy.Text{x("old"), nil, x("form"), x("decoded")}[fail-1]
		if !reflect.DeepEqual(s.BackURL, want) {
			t.Fatal("assignment after failed RHS", fail, s.BackURL, want)
		}
	}
	for _, missing := range []string{"query", "form", "decode", "urlwap"} {
		s, _ := NewWAPLoginWapState()
		p := WAPLoginWapPageSteps{QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, nil }, FormGet: func(legacy.Text) (legacy.Text, error) { return x("form"), nil }, URLDecode: func(legacy.Text) (legacy.Text, error) { return x("decoded"), nil }, URLtoWAP: AdminLayoutURLtoWAP}
		switch missing {
		case "query":
			p.QueryGet = nil
		case "form":
			p.FormGet = nil
		case "decode":
			p.URLDecode = nil
		case "urlwap":
			p.URLtoWAP = nil
		}
		if err := LoadWAPLoginWapPage(s, p); !errors.Is(err, ErrWAPLoginWapPending) {
			t.Fatal(missing, err)
		}
	}
}

func TestWAPMobileClassListSavedBLLDynamicPathAndNilList(t *testing.T) {
	x := legacy.TextFromString
	for _, path := range []legacy.Text{x("bbs/index.aspx"), x("article/index.aspx"), x("download/index.aspx"), x("raw'path&x=1"), x(""), nil, append(x("unicode"), 0xd800)} {
		s, _ := NewWAPAdminWAPClassListState()
		initial := s.ClassList
		s.SiteID, s.BLL = x("1000"), &struct{ Name string }{"base-main"}
		statics := &WAPAdminWAPClassListStaticValues{InstanceName: x("saved-static")}
		owner := &struct{ Name string }{"saved-class"}
		var events []string
		p := WAPAdminWAPClassListPageSteps{Static: statics, RequestValue: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, name.String())
			if textEqual(name, "gopath") {
				return x("before-constructor"), nil
			}
			if !textEqual(name, "gopathname") || !textEqual(s.GoPath, "before-constructor") {
				t.Fatal(name, s.GoPath)
			}
			return x("raw-label"), nil
		}, NewClassBLL: func(instance legacy.Text) (any, error) {
			events = append(events, "constructor")
			if !textEqual(instance, "saved-static") || !textEqual(s.GoPathName, "raw-label") {
				t.Fatal(instance, s.GoPathName)
			}
			statics.InstanceName = x("late-static")
			s.SiteID, s.GoPath = x(" +002000 "), path
			return owner, nil
		}, GetFromPathList: func(got any, site int64, gotPath legacy.Text) (*WAPClassList, error) {
			events = append(events, "get-path-list")
			if got != owner || got == s.BLL || site != 2000 || !reflect.DeepEqual(gotPath, path) || s.ClassList != initial {
				t.Fatal(got, site, gotPath)
			}
			return nil, nil
		}}
		if err := LoadWAPAdminWAPClassListPage(s, p); err != nil || s.ClassList != nil || !reflect.DeepEqual(events, []string{"gopath", "gopathname", "constructor", "get-path-list"}) {
			t.Fatal(err, s.ClassList, events)
		}
	}
	s, _ := NewWAPAdminWAPClassListState()
	s.SiteID = x("1000")
	result := &WAPClassList{Rows: []*WAPClassModel{{ClassID: 7}}}
	p := WAPAdminWAPClassListPageSteps{Static: &WAPAdminWAPClassListStaticValues{}, RequestValue: func(legacy.Text) (legacy.Text, error) { return nil, nil }, NewClassBLL: func(instance legacy.Text) (any, error) {
		if instance != nil {
			t.Fatal("null static became default")
		}
		return &struct{}{}, nil
	}, GetFromPathList: func(any, int64, legacy.Text) (*WAPClassList, error) { return result, nil }}
	if err := LoadWAPAdminWAPClassListPage(s, p); err != nil || s.ClassList != result || s.GoPath != nil || s.GoPathName != nil {
		t.Fatal(err, s)
	}
}

func TestWAPMobileClassListErrorsPartialFieldsAndParsePrecedence(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("class-list operation")
	for fail := 1; fail <= 4; fail++ {
		s, _ := NewWAPAdminWAPClassListState()
		initial := s.ClassList
		s.SiteID = x("1000")
		calls := 0
		check := func() error {
			calls++
			if calls == fail {
				return stop
			}
			return nil
		}
		p := WAPAdminWAPClassListPageSteps{Static: &WAPAdminWAPClassListStaticValues{}, RequestValue: func(name legacy.Text) (legacy.Text, error) { return name, check() }, NewClassBLL: func(legacy.Text) (any, error) { return &struct{}{}, check() }, GetFromPathList: func(any, int64, legacy.Text) (*WAPClassList, error) { return nil, check() }}
		if err := LoadWAPAdminWAPClassListPage(s, p); err != stop || calls != fail || s.ClassList != initial {
			t.Fatal(fail, err, calls, s.ClassList)
		}
		if fail == 1 && !textEqual(s.GoPath, "") || fail == 2 && (!textEqual(s.GoPath, "gopath") || !textEqual(s.GoPathName, "")) {
			t.Fatal("failed assignment committed", fail, s)
		}
	}
	for _, bad := range []legacy.Text{nil, legacy.Text{}, x("invalid"), x("9223372036854775808")} {
		s, _ := NewWAPAdminWAPClassListState()
		s.SiteID = x("1000")
		constructors := 0
		p := WAPAdminWAPClassListPageSteps{Static: &WAPAdminWAPClassListStaticValues{}, RequestValue: func(legacy.Text) (legacy.Text, error) { return x("path"), nil }, NewClassBLL: func(legacy.Text) (any, error) { constructors++; s.SiteID = bad; return (*struct{})(nil), nil }, GetFromPathList: func(any, int64, legacy.Text) (*WAPClassList, error) { t.Fatal("lookup before parse"); return nil, nil }}
		_, expected := legacy.ParseCLRInt64ZhCN(bad)
		if err := LoadWAPAdminWAPClassListPage(s, p); err == nil || err != expected || constructors != 1 {
			t.Fatal("constructor then argument parse before null receiver", bad, err, expected, constructors)
		}
	}
	s, _ := NewWAPAdminWAPClassListState()
	s.SiteID = x("1000")
	p := WAPAdminWAPClassListPageSteps{Static: &WAPAdminWAPClassListStaticValues{}, RequestValue: func(legacy.Text) (legacy.Text, error) { return nil, nil }, NewClassBLL: func(legacy.Text) (any, error) { return nil, nil }}
	if err := LoadWAPAdminWAPClassListPage(s, p); err != legacy.ErrCLRNullString {
		t.Fatal("receiver null after valid arguments", err)
	}
}

func TestWAPMobileClassListConstructorFailuresAndMissingLeaves(t *testing.T) {
	stop := errors.New("constructor operation")
	s, err := newWAPAdminWAPClassListState(&wapAdminWAPClassListConstructorHooks{NewList: func() (*WAPClassList, error) { return nil, stop }, Store: func(*WAPAdminWAPClassListState, string, any) error {
		t.Fatal("store after failed new list")
		return nil
	}})
	if err != stop || s.ClassList != nil || s.WAPLoadBodyState != nil {
		t.Fatal(err, s)
	}
	for fail := 1; fail <= 3; fail++ {
		calls := 0
		s, err := newWAPAdminWAPClassListState(&wapAdminWAPClassListConstructorHooks{Store: func(*WAPAdminWAPClassListState, string, any) error {
			calls++
			if calls == fail {
				return stop
			}
			return nil
		}, Base: func(*WAPAdminWAPClassListState) (*WAPLoadBodyState, error) {
			t.Fatal("base after failed field")
			return nil, nil
		}})
		if err != stop || calls != fail || s.ClassList == nil || s.WAPLoadBodyState != nil {
			t.Fatal(fail, err, calls, s)
		}
	}
	for _, missing := range []string{"request", "static", "constructor", "lookup"} {
		s, _ := NewWAPAdminWAPClassListState()
		s.SiteID = legacy.TextFromString("1000")
		p := WAPAdminWAPClassListPageSteps{Static: &WAPAdminWAPClassListStaticValues{}, RequestValue: func(legacy.Text) (legacy.Text, error) { return nil, nil }, NewClassBLL: func(legacy.Text) (any, error) { return &struct{}{}, nil }, GetFromPathList: func(any, int64, legacy.Text) (*WAPClassList, error) { return nil, nil }}
		switch missing {
		case "request":
			p.RequestValue = nil
		case "static":
			p.Static = nil
		case "constructor":
			p.NewClassBLL = nil
		case "lookup":
			p.GetFromPathList = nil
		}
		if err := LoadWAPAdminWAPClassListPage(s, p); !errors.Is(err, ErrWAPAdminWAPClassListPending) {
			t.Fatal(missing, err)
		}
	}
}

func TestWAPMobileIndependentLifecyclesAndEmptyMenuLoad(t *testing.T) {
	login, _ := NewWAPLoginWapState()
	menu, _ := NewWAPAdminWAPListState()
	classes, _ := NewWAPAdminWAPClassListState()
	if login.WAPLoadBodyState == menu.WAPLoadBodyState || login.WAPLoadBodyState == classes.WAPLoadBodyState || menu.WAPLoadBodyState == classes.WAPLoadBodyState {
		t.Fatal("pages share constructed base state")
	}
	if err := LoadWAPLoginWap(login, WAPHomepageSteps{}, WAPLoginWapPageSteps{QueryGet: func(legacy.Text) (legacy.Text, error) { t.Fatal("derived before base"); return nil, nil }}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if err := LoadWAPAdminWAPList(menu, WAPHomepageSteps{}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if err := LoadWAPAdminWAPClassList(classes, WAPHomepageSteps{}, WAPAdminWAPClassListPageSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { t.Fatal("derived before base"); return nil, nil }}); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if err := LoadWAPAdminWAPListPage(&WAPAdminWAPListState{}); err != nil {
		t.Fatal("empty Page_Load gained a gate/dependency", err)
	}
	if LoadWAPLoginWapPage(nil, WAPLoginWapPageSteps{}) != legacy.ErrCLRNullString || LoadWAPAdminWAPListPage(nil) != legacy.ErrCLRNullString || LoadWAPAdminWAPClassListPage(&WAPAdminWAPClassListState{}, WAPAdminWAPClassListPageSteps{}) != legacy.ErrCLRNullString {
		t.Fatal("invalid instance")
	}
}
