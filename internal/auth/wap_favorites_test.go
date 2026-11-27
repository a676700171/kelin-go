package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func myFavoritesFixture(t *testing.T) (*WAPMyFavoritesState, WAPMyFavoritesPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPMyFavoritesState(x("saved-instance"))
	s.SiteID, s.UserID = x("1000"), x("42")
	trace := []string{}
	details, subjects := &struct{ label string }{"details"}, &struct{ label string }{"subjects"}
	p := WAPMyFavoritesPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "request:"+name.String())
			if name.String() == "key" {
				return x("unused-key"), nil
			}
			return x(""), nil
		},
		QueryValue: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "query:"+name.String())
			return nil, nil
		},
		FormValue: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "form:"+name.String())
			return x(""), nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) { trace = append(trace, "decode:"+v.String()); return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { trace = append(trace, "towap:"+v.String()); return v, nil },
		IsLogin: func(user, back legacy.Text) error {
			trace = append(trace, "login:"+user.String()+":"+back.String())
			return nil
		},
		NewDetails: func(instance legacy.Text) (any, error) {
			trace = append(trace, "new-details:"+instance.String())
			return details, nil
		},
		DetailList: func(owner any, q WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) {
			trace = append(trace, "details")
			want := WAPFavoritesListQuery{PageSize: 5, PageIndex: 1, TotalCount: 100, OrderType: 1, Where: x(" siteid = 1000 and userid=42"), Fields: x("*"), OrderField: x("id")}
			if owner != details || !reflect.DeepEqual(q, want) {
				t.Fatalf("detail owner/query differs: %#v", q)
			}
			return []*WAPFavoriteDetail{{ID: 7, Title: x("original title")}}, nil
		},
		NewSubjects: func(instance legacy.Text) (any, error) {
			trace = append(trace, "new-subjects:"+instance.String())
			return subjects, nil
		},
		SubjectList: func(owner any, q WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error) {
			trace = append(trace, "subjects")
			want := WAPFavoritesListQuery{PageSize: 100, PageIndex: 1, TotalCount: 100, OrderType: 0, Where: x(" siteid = 1000 and userid=42"), Fields: x("*"), OrderField: x("ordernum")}
			if owner != subjects || !reflect.DeepEqual(q, want) {
				t.Fatalf("subject owner/query differs: %#v", q)
			}
			return []*WAPFavoriteSubject{{ID: 8, SubjectName: x("original category")}}, nil
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			trace = append(trace, "exception")
			return x("source exception"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			trace = append(trace, "error-format:"+v.String())
			return x("formatted source exception"), nil
		},
	}
	return s, p, &trace
}

func TestWAPMyFavoritesInitialAndOriginalQueryOrder(t *testing.T) {
	s, p, trace := myFavoritesFixture(t)
	if s.List != nil || s.Subjects != nil || s.KK != 1 || s.Index != 0 || s.Total != 0 || s.PageSize != 10 || s.CurrentPage != 1 {
		t.Fatal("original initial values differ")
	}
	for _, value := range []legacy.Text{s.Action, s.LinkURL, s.Condition, s.ERROR, s.Key, s.FriendType, s.BackURL, s.LinkTOP, s.FavoriteTypeID} {
		if value == nil || len(value) != 0 {
			t.Fatal("original string initializer is not empty non-null")
		}
	}
	if err := LoadWAPMyFavoritesPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "query:backurl", "form:backurl", "decode:myfile.aspx?siteid=1000", "towap:myfile.aspx?siteid=1000", "login:42:myfile.aspx?siteid=1000", "request:key", "new-details:saved-instance", "details", "new-subjects:saved-instance", "subjects"}
	if !reflect.DeepEqual(*trace, want) || s.Key.String() != "unused-key" || s.List[0].ID != 7 || s.Subjects[0].ID != 8 || s.ERROR.String() != "" {
		t.Fatalf("original trace/state differs: %v", *trace)
	}
}

func TestWAPMyFavoritesBackURLUsesRawQueryThenForm(t *testing.T) {
	x := legacy.TextFromString
	for _, test := range []struct {
		name, query, form, want string
		queryNull, formRead     bool
	}{
		{"query", "a%2526b", "ignored", "a%2526b", false, false},
		{"whitespace-is-not-empty", " ", "ignored", " ", false, false},
		{"empty-query", "", "raw%26form", "raw%26form", false, true},
		{"null-query", "", "raw-form", "raw-form", true, true},
		{"default", "", "", "myfile.aspx?siteid=1000", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, p, _ := myFavoritesFixture(t)
			reads := 0
			p.QueryValue = func(legacy.Text) (legacy.Text, error) {
				if test.queryNull {
					return nil, nil
				}
				return x(test.query), nil
			}
			p.FormValue = func(legacy.Text) (legacy.Text, error) { reads++; return x(test.form), nil }
			p.URLDecode = func(v legacy.Text) (legacy.Text, error) {
				if v.String() != test.want {
					t.Fatalf("raw input was changed: %q", v.String())
				}
				return x("decoded"), nil
			}
			p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) {
				if v.String() != "decoded" {
					t.Fatal("URLtoWAP ran before decoding")
				}
				return x("wap-result"), nil
			}
			p.IsLogin = func(user, back legacy.Text) error {
				if user.String() != "42" || back.String() != "wap-result" {
					t.Fatal("login received the wrong source arguments")
				}
				return nil
			}
			if err := LoadWAPMyFavoritesPage(s, p); err != nil || (reads == 1) != test.formRead {
				t.Fatalf("raw collection precedence differs: reads=%d, err=%v", reads, err)
			}
		})
	}
}

func TestWAPMyFavoritesDispatchAndLoginShortCircuit(t *testing.T) {
	for _, action := range []string{"", "class", "godel", "GODEL", "unknown"} {
		t.Run(action, func(t *testing.T) {
			s, p, trace := myFavoritesFixture(t)
			original := p.RequestValue
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "action" {
					return legacy.TextFromString(action), nil
				}
				return original(name)
			}
			if err := LoadWAPMyFavoritesPage(s, p); err != nil {
				t.Fatal(err)
			}
			if (s.List == nil) != (action == "godel") {
				t.Fatalf("original action selection differs: %v", *trace)
			}
		})
	}
	s, p, trace := myFavoritesFixture(t)
	stop := errors.New("original login response ended")
	p.IsLogin = func(legacy.Text, legacy.Text) error { return stop }
	if err := LoadWAPMyFavoritesPage(s, p); !errors.Is(err, stop) || s.List != nil || s.Subjects != nil || len(*trace) != 5 {
		t.Fatalf("login did not stop before key and storage: %v, %v", err, *trace)
	}
}

func TestWAPMyFavoritesCatchRetainsPartialListsAndPending(t *testing.T) {
	failure := errors.New("source storage failure")
	for _, stage := range []string{"detail", "subject", "pending", "formatter"} {
		t.Run(stage, func(t *testing.T) {
			s, p, _ := myFavoritesFixture(t)
			if stage == "detail" {
				p.DetailList = func(any, WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) { return nil, failure }
			} else {
				p.SubjectList = func(any, WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error) { return nil, failure }
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			if stage == "formatter" {
				p.ExceptionText = func(error) (legacy.Text, error) { return nil, failure }
			}
			err := LoadWAPMyFavoritesPage(s, p)
			if stage == "pending" || stage == "formatter" {
				if !errors.Is(err, failure) || s.ERROR.String() != "" {
					t.Fatalf("pending/formatter error was disguised: %v", err)
				}
			} else if err != nil || s.ERROR.String() != "formatted source exception" {
				t.Fatalf("ordinary source catch differs: %v", err)
			}
			if (s.List == nil) != (stage == "detail") || s.Subjects != nil {
				t.Fatal("already assigned source lists were changed")
			}
		})
	}
	s, p, _ := myFavoritesFixture(t)
	p.SubjectList = nil
	if err := LoadWAPMyFavoritesPage(s, p); !errors.Is(err, ErrWAPFavoritesPending) || s.List == nil || s.ERROR.String() != "" {
		t.Fatalf("missing migration dependency was caught: %v", err)
	}
}
