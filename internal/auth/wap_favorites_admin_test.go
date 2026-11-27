package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func favoritesAdminFixture(f *favoritesEditFixture) (*WAPFavoritesAdminState, WAPFavoritesAdminPageSteps, **WAPFavoriteSubject) {
	s := NewWAPFavoritesAdminState(f.base.InstanceName)
	s.WAPMyFavoritesState = f.base
	var model *WAPFavoriteSubject
	p := WAPFavoritesAdminPageSteps{WAPMyFavoritesPageSteps: f.steps,
		NewSubject: func() (*WAPFavoriteSubject, error) {
			f.trace = append(f.trace, "new-subject-model")
			model = &WAPFavoriteSubject{}
			return model, nil
		},
		Add: func(owner any, m *WAPFavoriteSubject) (int64, error) {
			f.trace = append(f.trace, "subject-add")
			if m != model {
				return 0, errors.New("model changed")
			}
			return 0, nil
		},
	}
	return s, p, &model
}

func favoritesAdminModFixture(f *favoritesEditFixture) (*WAPFavoritesAdminModState, WAPFavoritesAdminModPageSteps, **WAPFavoriteSubject) {
	s := NewWAPFavoritesAdminModState(f.base.InstanceName)
	s.WAPMyFavoritesState = f.base
	model := &WAPFavoriteSubject{ID: 7, SiteID: 1000, UserID: 42, SubjectName: legacy.TextFromString("old"), OrderNum: 19, SubjectLogNum: 23, HangBiaoShi: 41}
	p := WAPFavoritesAdminModPageSteps{WAPMyFavoritesPageSteps: f.steps,
		Subject: func(owner any, id int64) (*WAPFavoriteSubject, error) {
			f.trace = append(f.trace, "subject-model")
			if id != 7 {
				return nil, errors.New("unexpected id")
			}
			return model, nil
		},
		Update: func(owner any, got *WAPFavoriteSubject) error {
			f.trace = append(f.trace, "subject-update")
			if owner != s.BLL || got != s.Book {
				return errors.New("model/receiver changed")
			}
			return nil
		},
		End: func() error { f.trace = append(f.trace, "end"); return errors.New("response ended") },
	}
	return s, p, &model
}

func TestWAPFavoritesAdminOriginalAddAndRefresh(t *testing.T) {
	f := newFavoritesEditFixture()
	x := legacy.TextFromString
	f.values["action"], f.values["subjectname"], f.values["ordernum"] = x("goadd"), x(" raw name "), x("not numeric")
	s, p, model := favoritesAdminFixture(f)
	if s.Subjects != nil || s.SubjectName == nil || s.OrderNum == nil || s.INFO == nil {
		t.Fatal("initial state differs")
	}
	if err := LoadWAPFavoritesAdminPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := &WAPFavoriteSubject{SiteID: 1000, UserID: 42, SubjectName: x(" raw name ")}
	if !reflect.DeepEqual(*model, want) || s.OrderNum.String() != "0" || s.INFO.String() != "ADDOK" || len(s.Subjects) != 1 {
		t.Fatalf("original category add differs: %#v", *model)
	}
	trace := strings.Join(f.trace, "|")
	if !strings.HasSuffix(trace, "request:subjectname|request:ordernum|new-subject-model|new-subjects:saved|subject-add|new-subjects:saved|subjects") {
		t.Fatalf("source construct/write/refresh order differs: %v", f.trace)
	}
}

func TestWAPFavoritesAdminCatchRefreshAndOutsideParse(t *testing.T) {
	x := legacy.TextFromString
	failure := errors.New("source write failure")
	for _, stage := range []string{"blank", "null-name", "write", "pending", "bad-site", "bad-user", "numeric-but-unparseable", "refresh-failure", "formatter"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"], f.values["subjectname"], f.values["ordernum"] = x("goadd"), x("name"), x("3")
			s, p, m := favoritesAdminFixture(f)
			switch stage {
			case "blank":
				f.values["subjectname"] = x(" \t")
			case "null-name":
				f.values["subjectname"] = nil
			case "write", "pending", "formatter":
				p.Add = func(any, *WAPFavoriteSubject) (int64, error) { return 0, failure }
			case "bad-site":
				s.SiteID = x("bad")
			case "bad-user":
				s.UserID = x("bad")
			case "numeric-but-unparseable":
				f.values["ordernum"] = x("1.5")
				p.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
			case "refresh-failure":
				f.classErr = failure
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			if stage == "formatter" {
				p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, failure }
			}
			err := LoadWAPFavoritesAdminPage(s, p)
			outside := stage == "bad-site" || stage == "bad-user" || stage == "numeric-but-unparseable"
			stopped := outside || stage == "pending" || stage == "formatter"
			if (err != nil) != stopped || (s.Subjects == nil) != (stopped || stage == "refresh-failure") {
				t.Fatalf("refresh boundary differs: %v %v", err, f.trace)
			}
			if outside && (f.caught != nil || s.ERROR.String() != "") {
				t.Fatal("model parse caught inside later try")
			}
			if stage == "blank" && s.INFO.String() != "NULL" {
				t.Fatal("blank did not refresh with NULL")
			}
			if stage == "write" || stage == "null-name" || stage == "refresh-failure" {
				if s.ERROR.String() != "formatted-error" {
					t.Fatal("ordinary error formatting differs")
				}
			}
			if stage == "refresh-failure" && s.INFO.String() != "ADDOK" {
				t.Fatal("refresh failure undid add success")
			}
			if stage == "bad-user" && ((*m).SiteID != 1000 || (*m).UserID != 0) {
				t.Fatal("partial model assignment differs")
			}
		})
	}
}

func TestWAPFavoritesAdminDefaultDispatchAndConditionTiming(t *testing.T) {
	for _, action := range []string{"", "class", "godel", "GOADD"} {
		t.Run(action, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString(action)
			s, p, m := favoritesAdminFixture(f)
			if err := LoadWAPFavoritesAdminPage(s, p); err != nil || len(s.Subjects) != 1 || *m != nil {
				t.Fatalf("default source branch differs: %v", err)
			}
		})
	}
	f := newFavoritesEditFixture()
	s, p, _ := favoritesAdminFixture(f)
	old := p.NewSubjects
	p.NewSubjects = func(v legacy.Text) (any, error) { s.UserID = legacy.TextFromString("43"); return old(v) }
	p.SubjectList = func(any, WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error) {
		if s.Condition.String() != " siteid = 1000 and userid=42" {
			t.Fatal("condition moved after constructor")
		}
		return nil, nil
	}
	if err := ShowWAPFavoritesAdmin(s, p); err != nil {
		t.Fatal(err)
	}
}

func TestWAPFavoritesAdminModOriginalUpdateAndInvalidOrderRetention(t *testing.T) {
	for _, order := range []string{"7", "not numeric"} {
		t.Run(order, func(t *testing.T) {
			f := newFavoritesEditFixture()
			x := legacy.TextFromString
			f.values["action"], f.values["subjectname"], f.values["ordernum"] = x("gomod"), x(" raw name "), x(order)
			s, p, m := favoritesAdminModFixture(f)
			old := **m
			if err := LoadWAPFavoritesAdminModPage(s, p); err != nil {
				t.Fatal(err)
			}
			old.SubjectName = x(" raw name ")
			if order == "7" {
				old.OrderNum = 7
			}
			if !reflect.DeepEqual(*s.Book, old) || s.INFO.String() != "MODOK" || s.Book != *m {
				t.Fatalf("full model/invalid number handling differs: %#v", s.Book)
			}
			if !strings.HasSuffix(strings.Join(f.trace, "|"), "new-subjects:saved|subject-model|request:subjectname|request:ordernum|subject-update") {
				t.Fatalf("original modify order differs: %v", f.trace)
			}
		})
	}
}

func TestWAPFavoritesAdminModOwnerStringGatesAndEnd(t *testing.T) {
	x := legacy.TextFromString
	for _, stage := range []string{"site", "user", "noncanonical-site", "noncanonical-user", "null-model", "lookup", "returning-end"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = x("gomod")
			f.values["subjectname"] = x("name")
			s, p, m := favoritesAdminModFixture(f)
			switch stage {
			case "site":
				(*m).SiteID = 900
			case "user":
				(*m).UserID = 900
			case "noncanonical-site":
				s.SiteID = x("01000")
			case "noncanonical-user":
				s.UserID = x("042")
			case "null-model":
				*m = nil
			case "lookup":
				p.Subject = func(any, int64) (*WAPFavoriteSubject, error) { return nil, errors.New("lookup failure") }
			case "returning-end":
				(*m).SiteID = 900
				(*m).UserID = 901
				p.End = func() error { f.trace = append(f.trace, "end"); return nil }
			}
			err := LoadWAPFavoritesAdminModPage(s, p)
			if stage == "returning-end" {
				if err != nil || s.INFO.String() != "MODOK" || strings.Count(strings.Join(f.trace, "|"), "end") != 2 {
					t.Fatalf("returning End control flow differs: %v %v", err, f.trace)
				}
			} else {
				if err == nil || s.INFO.String() != "" || s.ERROR.String() != "" || f.caught != nil || strings.Contains(strings.Join(f.trace, "|"), "request:subjectname") {
					t.Fatalf("admission failure caught or continued: %v %v", err, f.trace)
				}
			}
		})
	}
}

func TestWAPFavoritesAdminModPartialStateBeforeCatch(t *testing.T) {
	x := legacy.TextFromString
	failure := errors.New("source failure")
	for _, stage := range []string{"order-read", "order-parse", "blank", "null-name", "update", "pending", "missing-update"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"], f.values["subjectname"], f.values["ordernum"] = x("gomod"), x("new-name"), x("7")
			s, p, _ := favoritesAdminModFixture(f)
			switch stage {
			case "order-read":
				old := p.RequestValue
				p.RequestValue = func(v legacy.Text) (legacy.Text, error) {
					if v.String() == "ordernum" {
						return nil, failure
					}
					return old(v)
				}
			case "order-parse":
				f.values["ordernum"] = x("1.5")
				p.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
			case "blank":
				f.values["subjectname"] = x(" ")
			case "null-name":
				f.values["subjectname"] = nil
			case "update", "pending":
				p.Update = func(any, *WAPFavoriteSubject) error { return failure }
			case "missing-update":
				p.Update = nil
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			err := LoadWAPFavoritesAdminModPage(s, p)
			outside := stage == "order-read" || stage == "order-parse"
			if (err != nil) != (outside || stage == "pending" || stage == "missing-update") {
				t.Fatalf("catch region differs: %v", err)
			}
			if outside {
				if s.Book.SubjectName.String() != "new-name" || s.Book.OrderNum != 19 || f.caught != nil {
					t.Fatal("outside partial mutation lost/caught")
				}
			} else if s.Book.OrderNum != 7 {
				t.Fatal("in-try failure undid preceding model assignment")
			}
			if stage == "blank" && s.INFO.String() != "NULL" {
				t.Fatal("blank branch differs")
			}
			if stage == "null-name" || stage == "update" {
				if s.ERROR.String() != "formatted-error" {
					t.Fatal("write/trim catch differs")
				}
			}
		})
	}
}

func TestWAPFavoritesAdminModCapturesSetterReceiver(t *testing.T) {
	f := newFavoritesEditFixture()
	x := legacy.TextFromString
	f.values["action"], f.values["subjectname"] = x("gomod"), x("assigned-old-receiver")
	s, p, m := favoritesAdminModFixture(f)
	oldModel := *m
	replacement := &WAPFavoriteSubject{SiteID: 1000, UserID: 42, SubjectName: x("replacement-name"), OrderNum: 11}
	old := p.RequestValue
	p.RequestValue = func(v legacy.Text) (legacy.Text, error) {
		if v.String() == "subjectname" {
			s.Book = replacement
		}
		return old(v)
	}
	if err := LoadWAPFavoritesAdminModPage(s, p); err != nil || oldModel.SubjectName.String() != "assigned-old-receiver" || replacement.SubjectName.String() != "replacement-name" || s.Book != replacement {
		t.Fatalf("setter receiver was not captured before request: %v", err)
	}
}

func TestWAPFavoritesAdminInvalidState(t *testing.T) {
	for _, s := range []*WAPFavoritesAdminState{nil, {}, {WAPMyFavoritesState: &WAPMyFavoritesState{}}} {
		for _, call := range []func(*WAPFavoritesAdminState, WAPFavoritesAdminPageSteps) error{LoadWAPFavoritesAdminPage, ShowWAPFavoritesAdmin, AddWAPFavoritesSubject} {
			if err := call(s, WAPFavoritesAdminPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		}
		if err := LoadWAPFavoritesAdmin(s, WAPHomepageSteps{}, WAPFavoritesAdminPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, s := range []*WAPFavoritesAdminModState{nil, {}, {WAPMyFavoritesState: &WAPMyFavoritesState{}}} {
		if err := LoadWAPFavoritesAdminModPage(s, WAPFavoritesAdminModPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if err := LoadWAPFavoritesAdminMod(s, WAPHomepageSteps{}, WAPFavoritesAdminModPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
