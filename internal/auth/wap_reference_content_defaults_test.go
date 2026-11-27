package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceGuestContentFixture(t *testing.T, fault string) (*WAPLoadBodyState, WAPLoadBodySteps, *[]string, error) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.UserID, s.SiteID, s.R = x("0"), x("1000"), x("54321")
	user := &bodyTestModel{Text: map[string]legacy.Text{"untouched": x("user")}, Number: map[string]int64{
		"userid": 17, "SessionTimeout": 23, "MaxPerPage_Content": 77, "money": 31,
	}}
	site := &bodyTestModel{Text: map[string]legacy.Text{"untouched": x("site")}, Number: map[string]int64{"MaxPerPage_Content": 333}}
	s.User, s.Site = user, site
	trace := []string{}
	stop := errors.New("reference guest dependency failure")
	event := func(name string) error {
		trace = append(trace, name)
		if name == fault {
			return stop
		}
		return nil
	}
	p := WAPLoadBodySteps{User: WAPBodyUserSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if !slices.Equal(value, x("\u6e38\u5ba2|\u904a\u5ba2|Anonymous")) {
				t.Fatal("guest language input changed", value)
			}
			return x("Anonymous"), event("GetLang")
		},
		SetText: func(model any, name string, value legacy.Text) error {
			if model != user {
				t.Fatal("guest text setter copied the user or selected the site")
			}
			if err := event(name); err != nil {
				return err
			}
			user.Text[name] = value
			return nil
		},
		SetNumber: func(model any, name string, value int64) error {
			if model != user {
				t.Fatal("guest number setter copied the user or selected the site")
			}
			if err := event(name); err != nil {
				return err
			}
			user.Number[name] = value
			return nil
		},
		LookupUser: func(any, legacy.Text, legacy.Text) (any, error) {
			t.Fatal("guest acquired a member")
			return nil, nil
		},
		UserText: func(any, string) (legacy.Text, error) {
			t.Fatal("guest presentation read a model setting")
			return nil, nil
		},
		UserNumber: func(any, string) (int64, error) {
			t.Fatal("guest presentation read a numeric setting")
			return 0, nil
		},
	}}
	p.GuestPresentation = func(frame *WAPLoadBodyState, steps WAPBodyUserSteps) error {
		if frame != s || frame.User != user || frame.Site != site ||
			user.Number["userid"] != 0 || user.Number["SessionTimeout"] != 0 ||
			!textEqual(user.Text["nickname"], "Anonymous54321") || !textEqual(user.Text["managerlvl"], "02") {
			t.Fatal("guest hook ran before the four original setters or on a copied frame")
		}
		if err := event("presentation"); err != nil {
			return err
		}
		return ApplyWAPReferenceGuestContentSize(frame, steps)
	}
	return s, p, &trace, stop
}

func TestWAPReferenceGuestContentSizeReachedOrderAndSharedIdentity(t *testing.T) {
	s, p, trace, _ := referenceGuestContentFixture(t, "")
	user, site := s.User, s.Site
	next, err := applyWAPBodyUserGate(s, nil, p)
	want := []string{"GetLang", "userid", "nickname", "managerlvl", "SessionTimeout", "presentation", "MaxPerPage_Content"}
	if err != nil || next != WAPUserGateGuestNext || !reflect.DeepEqual(*trace, want) || s.User != user || s.Site != site {
		t.Fatal("guest presentation order/continuation changed", next, err, *trace)
	}
	m := user.(*bodyTestModel)
	if m.Number["MaxPerPage_Content"] != 60001 || m.Number["money"] != 31 || !textEqual(m.Text["untouched"], "user") ||
		site.(*bodyTestModel).Number["MaxPerPage_Content"] != 333 || !textEqual(site.(*bodyTestModel).Text["untouched"], "site") {
		t.Fatal("reference default changed fields other than the guest display setting")
	}

	book := &WAPBookViewState{WAPLoadBodyState: s, PageSize: 8, CurrentPage: 7}
	reads := 0
	paging := WAPBookViewPageSteps{Model: WAPBodyUserSteps{UserNumber: func(model any, name string) (int64, error) {
		reads++
		if model != user || name != "MaxPerPage_Content" {
			t.Fatal("pagination copied the guest or fell back to the site")
		}
		return m.Number[name], nil
	}}, RequestValue: func(name legacy.Text) (legacy.Text, error) {
		if !textEqual(name, "vpage") {
			t.Fatal("unexpected pagination request", name)
		}
		return legacy.TextFromString("1"), nil
	}}
	if err := PrepareWAPReferenceBookViewPagination(book, paging); err != nil || book.PageSize != 10000 || book.CurrentPage != 1 || reads != 1 || m.Number["MaxPerPage_Content"] != 60001 {
		t.Fatal("reference normalization did not retain the model value and cap only pageSize", book.PageSize, reads, err)
	}
}

func TestWAPReferenceGuestContentSizeStopsAtReachedFailure(t *testing.T) {
	order := []string{"GetLang", "userid", "nickname", "managerlvl", "SessionTimeout", "presentation", "MaxPerPage_Content"}
	for i, fault := range order {
		t.Run(fault, func(t *testing.T) {
			s, p, trace, stop := referenceGuestContentFixture(t, fault)
			next, err := applyWAPBodyUserGate(s, nil, p)
			if err != stop || next != WAPUserGateStopped || !reflect.DeepEqual(*trace, order[:i+1]) || s.User.(*bodyTestModel).Number["MaxPerPage_Content"] != 77 {
				t.Fatal("guest failure advanced the hook or changed its error", next, err, *trace)
			}
		})
	}
}

func TestWAPReferenceGuestContentSizeNilHookKeepsOldGuestPath(t *testing.T) {
	s, p, trace, _ := referenceGuestContentFixture(t, "")
	p.GuestPresentation = nil
	next, err := applyWAPBodyUserGate(s, nil, p)
	want := []string{"GetLang", "userid", "nickname", "managerlvl", "SessionTimeout"}
	if err != nil || next != WAPUserGateGuestNext || !reflect.DeepEqual(*trace, want) || s.User.(*bodyTestModel).Number["MaxPerPage_Content"] != 77 {
		t.Fatal("nil hook changed the original guest path", next, err, *trace)
	}
}

func TestWAPReferenceGuestContentSizeMemberGateDoesNotInvokeHook(t *testing.T) {
	x := legacy.TextFromString
	s, p, trace, _ := referenceGuestContentFixture(t, "")
	previous, site := s.User, s.Site
	member := &bodyTestModel{Text: map[string]legacy.Text{"SidTimeOut": x("session")}, Number: map[string]int64{"LockUser": 0, "MaxPerPage_Content": 321}}
	s.UserID, s.SessionID, s.BLL = x("9"), x("SESSION"), new(int)
	p.User.LookupUser = func(bll any, userID, siteID legacy.Text) (any, error) {
		if bll != s.BLL || !textEqual(userID, "9") || !textEqual(siteID, "1000") {
			t.Fatal("member lookup lost the original receiver/arguments")
		}
		return member, nil
	}
	p.User.UserNumber = func(model any, name string) (int64, error) {
		if model != member || name != "LockUser" {
			t.Fatal("unexpected member number getter", name)
		}
		return member.Number[name], nil
	}
	p.User.UserText = func(model any, name string) (legacy.Text, error) {
		if model != member || name != "SidTimeOut" {
			t.Fatal("unexpected member text getter", name)
		}
		return member.Text[name], nil
	}
	p.GuestPresentation = func(*WAPLoadBodyState, WAPBodyUserSteps) error {
		t.Fatal("member entered the guest presentation hook")
		return nil
	}
	next, err := applyWAPBodyUserGate(s, nil, p)
	if err != nil || next != WAPUserGateMemberUA || len(*trace) != 0 || s.User != member || s.Site != site ||
		member.Number["MaxPerPage_Content"] != 321 || previous.(*bodyTestModel).Number["MaxPerPage_Content"] != 77 || site.(*bodyTestModel).Number["MaxPerPage_Content"] != 333 {
		t.Fatal("guest hook altered a member/previous/site setting", next, err, *trace)
	}
}

func TestWAPReferenceGuestContentSizeReachedNullAndDependencies(t *testing.T) {
	for _, c := range []struct {
		name string
		s    *WAPLoadBodyState
	}{
		{"null-state", nil}, {"null-user", &WAPLoadBodyState{}},
		{"typed-null-user", &WAPLoadBodyState{User: (*bodyTestModel)(nil)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := WAPBodyUserSteps{SetNumber: func(any, string, int64) error {
				t.Fatal("null model reached the setter")
				return nil
			}}
			if err := ApplyWAPReferenceGuestContentSize(c.s, p); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("null reference was not propagated", err)
			}
		})
	}
	user := new(int)
	s := &WAPLoadBodyState{User: user, Site: new(int)}
	if err := ApplyWAPReferenceGuestContentSize(s, WAPBodyUserSteps{}); !errors.Is(err, ErrWAPLoadBodyPending) {
		t.Fatal("missing setter was not pending", err)
	}
	stop := errors.New("guest numeric setter failure")
	calls := 0
	p := WAPBodyUserSteps{SetNumber: func(model any, name string, value int64) error {
		calls++
		if model != user || name != "MaxPerPage_Content" || value != 60001 {
			t.Fatal("reached-only helper changed its receiver/property/value")
		}
		return stop
	}}
	if err := ApplyWAPReferenceGuestContentSize(s, p); err != stop || calls != 1 {
		t.Fatal("setter error was changed or replayed", err, calls)
	}
}

func referenceReplyContentFixture(t *testing.T, whole bool) (*WAPBookViewState, WAPBookViewChargeSteps, error, *int) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.UserID, s.SiteID, s.ID, s.ClassID = x("9"), x("1000"), x("568"), x("42")
	s.Book.BookPub = x("2")
	s.Content = x("intro[reply]secret[/reply]tail")
	if whole {
		s.Book.ViewType, s.Content = 3, x("intro[go]secret")
	}
	s.Class.SmallImg = x("")
	s.LinkURL = append(x("unchanged pager"), 0xd800)
	stop := errors.New("reply/cache boundary")
	calls := 0
	p := WAPBookViewChargeSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			return wapBookListIndexOfForBodyTest(t, source, value), nil
		},
		HasReply:        func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, nil },
		CheckManagerLvl: func(legacy.Text, legacy.Text) (bool, error) { return false, nil },
		ToWML:           func(value legacy.Text, _ *WAPWMLContext) (legacy.Text, error) { return value, nil },
		CachePolicy: func(frame *WAPBookViewState, user, ad any) error {
			if frame != s || user != nil || ad != nil {
				t.Fatal("reply continuation copied frame/owners")
			}
			calls++
			return stop
		},
	}
	return s, p, stop, &calls
}

func TestWAPReferenceReplyDeniedMessageSourceLiteral(t *testing.T) {
	value, err := WAPReferenceReplyDeniedMessage()
	want := "<span class=\"infoTip\">\u6b64\u5904\u5185\u5bb9\u88ab\u9690\u85cf\uff0c\u8bc4\u8bba\u540e\u624d\u80fd\u67e5\u770b\u3002</span>"
	if err != nil || value == nil || !slices.Equal(value, legacy.TextFromString(want)) {
		t.Fatal("reference source denial literal changed", value, err)
	}
}

func TestWAPReferenceReplyDeniedMessageOnlyReachedDenials(t *testing.T) {
	for _, whole := range []bool{true, false} {
		for _, mode := range []string{"denied", "has-reply", "manager", "owner"} {
			name := "hidden-" + mode
			if whole {
				name = "whole-" + mode
			}
			t.Run(name, func(t *testing.T) {
				s, p, stop, terminalCalls := referenceReplyContentFixture(t, whole)
				link := slices.Clone(s.LinkURL)
				calls, replyCalls, managerCalls := 0, 0, 0
				p.ReplyDeniedMessage = func() (legacy.Text, error) {
					calls++
					return WAPReferenceReplyDeniedMessage()
				}
				p.HasReply = func(site, user, id legacy.Text) (bool, error) {
					replyCalls++
					if !textEqual(site, "1000") || !slices.Equal(user, s.UserID) || !textEqual(id, "568") {
						t.Fatal("reply predicate arguments changed")
					}
					return mode == "has-reply", nil
				}
				p.CheckManagerLvl = func(level, names legacy.Text) (bool, error) {
					managerCalls++
					if !textEqual(level, "04") || !slices.Equal(names, s.Class.Admin) {
						t.Fatal("manager predicate arguments changed")
					}
					return mode == "manager", nil
				}
				if mode == "owner" {
					s.UserID = legacy.TextFromString("2")
				}
				if err := LoadWAPBookViewContentGate(s, nil, nil, p); err != stop || *terminalCalls != 1 || !slices.Equal(s.LinkURL, link) {
					t.Fatal("reply gate changed continuation or LinkURL", err, *terminalCalls)
				}
				want := "introsecrettail"
				if whole {
					want = "introsecret"
				}
				wantCalls := 0
				if mode == "denied" {
					wantCalls = 1
					message, _ := WAPReferenceReplyDeniedMessage()
					want = "intro" + message.String() + "tail"
					if whole {
						want = "intro<br/>" + message.String()
					}
				}
				wantReply, wantManager := 1, 1
				if whole && mode == "owner" {
					wantReply, wantManager = 0, 0
				} else if mode == "has-reply" {
					wantManager = 0
				}
				if calls != wantCalls || replyCalls != wantReply || managerCalls != wantManager || !slices.Equal(s.Content, legacy.TextFromString(want)) {
					t.Fatal("denial hook broadened predicates or changed content", calls, replyCalls, managerCalls, s.Content)
				}
			})
		}
	}
}

func TestWAPReferenceReplyDeniedMessageNilHookRetainsBothOldLiterals(t *testing.T) {
	for _, whole := range []bool{true, false} {
		s, p, stop, terminalCalls := referenceReplyContentFixture(t, whole)
		link := slices.Clone(s.LinkURL)
		want := "intro{\u6b64\u5904\u5185\u5bb9\u987b\u56de\u590d\u540e\u624d\u80fd\u6d4f\u89c8}tail"
		if whole {
			want = "intro<br/>{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u56de\u590d\u624d\u80fd\u67e5\u770b}"
		}
		if err := LoadWAPBookViewContentGate(s, nil, nil, p); err != stop || *terminalCalls != 1 || !slices.Equal(s.Content, legacy.TextFromString(want)) || !slices.Equal(s.LinkURL, link) {
			t.Fatal("nil hook altered an original denial literal or pager", whole, err, s.Content)
		}
	}
}

func TestWAPReferenceReplyDeniedMessageUnrelatedContentDoesNotInvokeHook(t *testing.T) {
	for _, viewType := range []int64{0, 1} {
		s, p, stop, terminalCalls := referenceReplyContentFixture(t, false)
		s.Book.ViewType, s.Content, s.UserID = viewType, legacy.TextFromString("visible"), legacy.TextFromString("0")
		link := slices.Clone(s.LinkURL)
		p.ReplyDeniedMessage = func() (legacy.Text, error) {
			t.Fatal("ordinary/login content reached the reply denial hook")
			return nil, nil
		}
		p.HasReply = func(legacy.Text, legacy.Text, legacy.Text) (bool, error) {
			t.Fatal("ordinary/login content checked replies")
			return false, nil
		}
		want := "visible"
		if viewType == 1 {
			want = "{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u767b\u5f55\u624d\u80fd\u67e5\u770b}"
		}
		if err := LoadWAPBookViewContentGate(s, nil, nil, p); err != stop || *terminalCalls != 1 || !slices.Equal(s.Content, legacy.TextFromString(want)) || !slices.Equal(s.LinkURL, link) {
			t.Fatal("reply hook altered unrelated content", viewType, err, s.Content)
		}
	}
}

func TestWAPReferenceReplyDeniedMessageErrorsEscapeBeforeContinuation(t *testing.T) {
	for _, whole := range []bool{true, false} {
		for _, fault := range []string{"has-reply", "manager", "message"} {
			name := "hidden-" + fault
			if whole {
				name = "whole-" + fault
			}
			t.Run(name, func(t *testing.T) {
				s, p, _, terminalCalls := referenceReplyContentFixture(t, whole)
				link := slices.Clone(s.LinkURL)
				failure := errors.New("reply dependency failure")
				calls := 0
				p.ReplyDeniedMessage = func() (legacy.Text, error) {
					calls++
					return nil, failure
				}
				if fault == "has-reply" {
					p.HasReply = func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, failure }
				}
				if fault == "manager" {
					p.CheckManagerLvl = func(legacy.Text, legacy.Text) (bool, error) { return false, failure }
				}
				wantCalls := 0
				if fault == "message" {
					wantCalls = 1
				}
				want := "intro[reply]secret[/reply]tail"
				if whole {
					want = "intro\uff3esecret"
				}
				if err := LoadWAPBookViewContentGate(s, nil, nil, p); err != failure || calls != wantCalls || *terminalCalls != 0 || !slices.Equal(s.Content, legacy.TextFromString(want)) || !slices.Equal(s.LinkURL, link) {
					t.Fatal("reply error was changed, assigned denial, or advanced downstream", err, calls, *terminalCalls, s.Content)
				}
			})
		}
	}
}
