package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type toGroupInfoPageFixture struct {
	s           *WAPToGroupInfoState
	p           WAPToGroupInfoPageSteps
	query, form legacy.Text
	owner       any
	events      []string
}

func toGroupInfoPagePrepared(t *testing.T) *toGroupInfoPageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPToGroupInfoState(func(legacy.Text) (legacy.Text, error) { return x("saved-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.User = x(" +001000 "), x("0"), nil
	f := &toGroupInfoPageFixture{s: s, owner: &struct{ Saved bool }{true}, query: x("query&back")}
	f.p = WAPToGroupInfoPageSteps{
		Query: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "query:"+name.String())
			if name.String() != "backurl" {
				t.Fatal("invented request field", name)
			}
			return f.query, nil
		},
		Form: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "form:"+name.String())
			if name.String() != "backurl" {
				t.Fatal(name)
			}
			return f.form, nil
		},
		URLDecode: func(value legacy.Text) (legacy.Text, error) { f.events = append(f.events, "decode"); return value, nil },
		URLToWAP: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "wap")
			return AdminLayoutURLtoWAP(value)
		},
		NewSmallTypeBLL: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new")
			if instance.String() != "saved-instance" {
				t.Fatal(instance)
			}
			return f.owner, nil
		},
		GetSmallTypes: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPSmallTypeList, error) {
			f.events = append(f.events, "list")
			if owner != f.owner || size != 100 || page != 1 || where.String() != " siteid = "+s.SiteID.String()+" and systype='card'" || fields.String() != "*" || order.String() != "id" || total != 100 || direction != 0 {
				t.Fatal("original saved list arguments changed", owner, size, page, where, fields, order, total, direction)
			}
			return &WAPSmallTypeList{Rows: []*WAPSmallTypeModel{{ID: 7, SubclassName: x(" raw category ")}}}, nil
		},
	}
	return f
}

func TestWAPToGroupInfoConstructorOrderAndFailurePrefix(t *testing.T) {
	want := []string{"config:InstanceName", "a", "action", "linkURL", "condition", "ERROR", "INFO", "key", "friendtype", "backurl", "linkTOP", "favtypeid", "subjectname", "ordernum", "sublistVo", "base"}
	var events []string
	h := &wapToGroupInfoConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.TextFromString("saved"), nil
		},
		Store: func(_ *WAPToGroupInfoState, name string, _ any) error { events = append(events, name); return nil },
		Base: func(s *WAPToGroupInfoState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.WAPLoadBodyState != nil || s.SmallTypes != nil || s.OrderNum == nil || s.Action == nil || s.INFO == nil {
				t.Fatal("derived fields did not precede base", s)
			}
			return newWAPBaseState(), nil
		},
	}
	s, err := newWAPToGroupInfoState(h)
	if err != nil || !slices.Equal(events, want) || s.WAPLoadBodyState == nil {
		t.Fatal(events, s, err)
	}
	fields := []legacy.Text{s.Action, s.LinkURL, s.Condition, s.ERROR, s.INFO, s.Key, s.FriendType, s.BackURL, s.LinkTOP, s.FavTypeID, s.SubjectName, s.OrderNum}
	for _, value := range fields {
		if value == nil || len(value) != 0 {
			t.Fatal("original empty field was not initialized", value)
		}
	}
	cause := errors.New("constructor stop")
	for i, name := range want[1 : len(want)-1] {
		events = nil
		h.Store = func(_ *WAPToGroupInfoState, cur string, _ any) error {
			events = append(events, cur)
			if cur == name {
				return cause
			}
			return nil
		}
		s, err = newWAPToGroupInfoState(h)
		if err != cause || s.WAPLoadBodyState != nil || !slices.Equal(events, want[:i+2]) {
			t.Fatal("constructor ran past failure prefix", name, events, err)
		}
	}
	h.Config = func(legacy.Text) (legacy.Text, error) { return nil, cause }
	if s, err = newWAPToGroupInfoState(h); err != cause || s.Action != nil || s.WAPLoadBodyState != nil {
		t.Fatal("config failure acquired derived/base fields", s, err)
	}
	if s, err = NewWAPToGroupInfoState(nil); !errors.Is(err, ErrWAPToGroupInfoPending) || s.Action != nil {
		t.Fatal(s, err)
	}
}

func TestWAPToGroupInfoQueryFormDefaultAndGuestSavedList(t *testing.T) {
	x := legacy.TextFromString
	raw := append(x("q='raw'&amp;a=1&b=2\uff3e%2526"), 0xd800)
	for _, tc := range []struct {
		query, form legacy.Text
		formRead    bool
	}{{raw, x("ignored"), false}, {x(" "), x("ignored"), false}, {nil, x("form&raw"), true}, {x(""), x("form&raw"), true}, {nil, nil, true}, {x(""), x(""), true}} {
		f := toGroupInfoPagePrepared(t)
		f.query, f.form = tc.query, tc.form
		oldForm := f.p.Form
		f.p.Form = func(name legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(f.s.BackURL, tc.query) {
				t.Fatal("query assignment did not precede form")
			}
			f.s.SiteID = x("raw-site&after-form")
			return oldForm(name)
		}
		if err := LoadWAPToGroupInfoPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		wantEvents := []string{"query:backurl", "decode", "wap", "new", "list"}
		rawBack := tc.query
		if tc.formRead {
			wantEvents = []string{"query:backurl", "form:backurl", "decode", "wap", "new", "list"}
			rawBack = tc.form
		}
		if rawBack == nil || len(rawBack) == 0 {
			rawBack = x("myfile.aspx?siteid=" + f.s.SiteID.String())
		}
		wantBack, _ := AdminLayoutURLtoWAP(rawBack)
		if !slices.Equal(f.events, wantEvents) || !reflect.DeepEqual(f.s.BackURL, wantBack) || f.s.SmallTypes == nil || f.s.SmallTypes.Rows[0].ID != 7 || f.s.User != nil || f.s.Action.String() != "" || f.s.INFO.String() != "" || f.s.Key.String() != "" || f.s.FriendType.String() != "" || f.s.FavTypeID.String() != "" {
			t.Fatal("raw backurl or invented guest/derived gate changed", f.events, f.s)
		}
	}
}

func TestWAPToGroupInfoDecodeAndCollectionFailuresStayOutsideCatch(t *testing.T) {
	x := legacy.TextFromString
	cause := errors.New("controlled URL failure")
	for _, stage := range []string{"query", "form", "decode", "wap"} {
		f := toGroupInfoPagePrepared(t)
		f.s.Condition, f.s.ERROR = x("old-condition"), x("old-error")
		f.p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("outside-try failure was caught", stage); return nil, nil }
		switch stage {
		case "query":
			f.p.Query = func(legacy.Text) (legacy.Text, error) { return x("unassigned"), cause }
		case "form":
			f.query = nil
			f.p.Form = func(legacy.Text) (legacy.Text, error) { return x("unassigned"), cause }
		case "decode":
			f.p.URLDecode = func(legacy.Text) (legacy.Text, error) { return x("unassigned"), cause }
		case "wap":
			f.p.URLDecode = func(legacy.Text) (legacy.Text, error) { return x("decoded&raw"), nil }
			f.p.URLToWAP = func(legacy.Text) (legacy.Text, error) { return x("unassigned"), cause }
		}
		if err := LoadWAPToGroupInfoPage(f.s, f.p); err != cause || f.s.Condition.String() != "old-condition" || f.s.ERROR.String() != "old-error" || f.s.SmallTypes != nil {
			t.Fatal("outside-try failure continued", stage, f.s, err)
		}
		if stage == "wap" && f.s.BackURL.String() != "decoded&raw" {
			t.Fatal("failed WAP assignment lost decoded prefix", f.s.BackURL)
		}
	}
	f := toGroupInfoPagePrepared(t)
	f.query = x("a%2526b%2Bc+%26d")
	f.p.URLDecode = func(value legacy.Text) (legacy.Text, error) {
		f.events = append(f.events, "decode")
		return legacy.URLDecode([]byte(value.String()), "utf-8")
	}
	if err := LoadWAPToGroupInfoPage(f.s, f.p); err != nil || f.s.BackURL.String() != "a%26b+c &amp;d" {
		t.Fatal("decode/WAP ordering or extra decode changed", f.s.BackURL, err)
	}
	f = toGroupInfoPagePrepared(t)
	f.p.URLDecode = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	if err := LoadWAPToGroupInfoPage(f.s, f.p); err != nil || f.s.BackURL == nil || len(f.s.BackURL) != 0 {
		t.Fatal("native URLtoWAP null result changed", f.s.BackURL, err)
	}
}

func TestWAPToGroupInfoCaughtConstructionAndListKeepPriorState(t *testing.T) {
	x := legacy.TextFromString
	cause := errors.New("controlled original leaf failure")
	for _, stage := range []string{"new", "list"} {
		f := toGroupInfoPagePrepared(t)
		prior := &WAPSmallTypeList{Rows: []*WAPSmallTypeModel{{ID: 99}}}
		f.s.SmallTypes = prior
		if stage == "new" {
			f.p.NewSmallTypeBLL = func(legacy.Text) (any, error) { f.events = append(f.events, "new:fail"); return nil, cause }
		} else {
			f.p.GetSmallTypes = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
				f.events = append(f.events, "list:fail")
				return nil, cause
			}
		}
		f.p.ExceptionText = func(err error) (legacy.Text, error) {
			f.events = append(f.events, "exception:text")
			if err != cause {
				t.Fatal("actual failure lost", err)
			}
			return x("captured stack"), nil
		}
		f.p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error:format")
			if value.String() != "captured stack" {
				t.Fatal(value)
			}
			return x("visible error"), nil
		}
		if err := LoadWAPToGroupInfoPage(f.s, f.p); err != nil || f.s.ERROR.String() != "visible error" || f.s.SmallTypes != prior || f.s.Condition.String() != " siteid =  +001000  and systype='card'" || f.s.BackURL.String() != "query&amp;back" || !slices.Equal(f.events[len(f.events)-2:], []string{"exception:text", "error:format"}) {
			t.Fatal(stage, f.s, err, f.events)
		}
	}
	f := toGroupInfoPagePrepared(t)
	f.p.GetSmallTypes = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
		return nil, nil
	}
	if err := LoadWAPToGroupInfoPage(f.s, f.p); err != nil || f.s.SmallTypes != nil || f.s.ERROR.String() != "" {
		t.Fatal("native empty list not null", f.s, err)
	}
}

func TestWAPToGroupInfoPendingAndCatchFailurePrefix(t *testing.T) {
	x := legacy.TextFromString
	custom := errors.New("custom migration pending")
	for _, stage := range []string{"new-missing", "list-missing", "small-pending", "custom-pending"} {
		f := toGroupInfoPagePrepared(t)
		f.s.ERROR = x("prior-error")
		f.p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("pending became original exception", stage); return nil, nil }
		want := ErrWAPToGroupInfoPending
		switch stage {
		case "new-missing":
			f.p.NewSmallTypeBLL = nil
		case "list-missing":
			f.p.GetSmallTypes = nil
		case "small-pending":
			want = ErrWAPSmallTypeListPending
			f.p.NewSmallTypeBLL = func(legacy.Text) (any, error) { return nil, want }
		case "custom-pending":
			want = custom
			f.p.IsPending = func(err error) bool { return err == custom }
			f.p.GetSmallTypes = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
				return nil, custom
			}
		}
		if err := LoadWAPToGroupInfoPage(f.s, f.p); !errors.Is(err, want) || f.s.ERROR.String() != "prior-error" || f.s.Condition.String() == "" {
			t.Fatal(stage, f.s, err)
		}
	}
	cause := errors.New("actual constructor failure")
	f := toGroupInfoPagePrepared(t)
	f.p.NewSmallTypeBLL = func(legacy.Text) (any, error) { return nil, cause }
	textCalls := 0
	f.p.ExceptionText = func(error) (legacy.Text, error) { textCalls++; return x("captured"), nil }
	if err := LoadWAPToGroupInfoPage(f.s, f.p); !errors.Is(err, ErrWAPToGroupInfoPending) || textCalls != 1 {
		t.Fatal("formatter precheck skipped original Exception.ToString", err, textCalls)
	}
	f.p.ExceptionText = nil
	if err := LoadWAPToGroupInfoPage(f.s, f.p); !errors.Is(err, ErrWAPToGroupInfoPending) || !errors.Is(err, cause) {
		t.Fatal("uncaptured original error was fabricated", err)
	}
	f.s.ERROR = x("old-error")
	f.p.ExceptionText = func(error) (legacy.Text, error) { return x("captured"), nil }
	f.p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return x("unassigned"), cause }
	if err := LoadWAPToGroupInfoPage(f.s, f.p); err != cause || f.s.ERROR.String() != "old-error" {
		t.Fatal("catch formatter failure continued", f.s.ERROR, err)
	}
}

func TestWAPToGroupInfoCommonLifecyclePrecedesPage(t *testing.T) {
	f := toGroupInfoPagePrepared(t)
	var events []string
	base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
		events = append(events, "tip")
		return legacy.TextFromString("closed"), nil
	}}, Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
		events = append(events, "response")
		return &WAPPageResponse{Set: func(WAPResponseProperty) error { events = append(events, "set"); return nil }, Write: func(legacy.Text) error { events = append(events, "write"); return nil }, End: func() error { events = append(events, "end"); return nil }}, nil
	}}}
	if err := LoadWAPToGroupInfo(f.s, base, f.p); err != nil || len(f.events) != 0 || !slices.Equal(events, []string{"tip", "response", "set", "response", "tip", "write", "response", "end"}) {
		t.Fatal("common closed lifecycle entered derived Page_Load", events, f.events, err)
	}
	if err := LoadWAPToGroupInfo(nil, base, f.p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := LoadWAPToGroupInfoPage(nil, f.p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	f = toGroupInfoPagePrepared(t)
	if err := LoadWAPToGroupInfo(f.s, WAPHomepageSteps{}, f.p); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal("missing shared bootstrap skipped into derived page", err, f.events)
	}
}
