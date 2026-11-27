package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type favoritesEditFixture struct {
	base     *WAPMyFavoritesState
	steps    WAPMyFavoritesPageSteps
	trace    []string
	values   map[string]legacy.Text
	query    map[string]legacy.Text
	form     map[string]legacy.Text
	owner    any
	model    *WAPFavoriteDetail
	written  *WAPFavoriteDetail
	caught   error
	classErr error
}

func newFavoritesEditFixture() *favoritesEditFixture {
	x := legacy.TextFromString
	f := &favoritesEditFixture{base: NewWAPMyFavoritesState(x("saved")), values: map[string]legacy.Text{},
		query: map[string]legacy.Text{}, form: map[string]legacy.Text{}, owner: &struct{ label string }{"detail"}}
	f.base.SiteID, f.base.UserID = x("1000"), x("42")
	f.values["id"], f.values["favtypeid"], f.values["tofavtypeid"] = x("7"), x("3"), x("8")
	f.values["title"], f.form["url"] = x(" raw title "), x("raw%26url")
	subjectOwner := &struct{ label string }{"subject"}
	f.steps = WAPMyFavoritesPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "request:"+name.String())
			if v, ok := f.values[name.String()]; ok {
				return v, nil
			}
			return x(""), nil
		},
		QueryValue: func(name legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "query:"+name.String())
			return f.query[name.String()], nil
		},
		FormValue: func(name legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "form:"+name.String())
			return f.form[name.String()], nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "decode:"+v.String())
			return v, nil
		},
		URLtoWAP: func(v legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "towap:"+v.String())
			return v, nil
		},
		IsLogin: func(user, back legacy.Text) error {
			f.trace = append(f.trace, "login:"+user.String()+":"+back.String())
			return nil
		},
		NewSubjects: func(instance legacy.Text) (any, error) {
			f.trace = append(f.trace, "new-subjects:"+instance.String())
			return subjectOwner, nil
		},
		SubjectList: func(owner any, q WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error) {
			f.trace = append(f.trace, "subjects")
			want := WAPFavoritesListQuery{PageSize: 100, PageIndex: 1, Where: concatWAPGateText(x(" siteid = "), f.base.SiteID, x(" and userid="), f.base.UserID), Fields: x("*"), OrderField: x("ordernum"), TotalCount: 100, OrderType: 0}
			if owner != subjectOwner || !reflect.DeepEqual(q, want) {
				return nil, fmt.Errorf("unexpected category query: %#v", q)
			}
			return []*WAPFavoriteSubject{{ID: 3}}, f.classErr
		},
		NewDetails: func(instance legacy.Text) (any, error) {
			f.trace = append(f.trace, "new-details:"+instance.String())
			return f.owner, nil
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			f.caught = err
			f.trace = append(f.trace, "exception")
			return x("exception-text"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "format:"+v.String())
			return x("formatted-error"), nil
		},
	}
	return f
}

func (f *favoritesEditFixture) add() (*WAPFavoritesAddState, WAPFavoritesAddPageSteps) {
	s := NewWAPFavoritesAddState(f.base.InstanceName)
	s.WAPMyFavoritesState = f.base
	p := WAPFavoritesAddPageSteps{WAPMyFavoritesPageSteps: f.steps,
		NewDetail: func() (*WAPFavoriteDetail, error) {
			f.trace = append(f.trace, "new-model")
			f.model = &WAPFavoriteDetail{}
			return f.model, nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.trace = append(f.trace, "now")
			return legacy.CLRDateTimeValue{Ticks: 638000000000000000, Kind: 2}, nil
		},
		Add: func(owner any, model *WAPFavoriteDetail) (int32, error) {
			f.trace = append(f.trace, "add")
			if owner != f.owner {
				return 0, errors.New("owner changed")
			}
			f.written = model
			return -1, nil
		},
	}
	return s, p
}

func (f *favoritesEditFixture) change() (*WAPFavoritesChangeState, WAPFavoritesChangePageSteps) {
	s := NewWAPFavoritesChangeState(f.base.InstanceName)
	s.WAPMyFavoritesState = f.base
	f.model = &WAPFavoriteDetail{ID: 7, SiteID: 900, UserID: 901, FavoriteTypeID: 3, Title: legacy.TextFromString("old"), URL: legacy.TextFromString("url"), HangBiaoShi: 12, AddDate: legacy.CLRDateTimeValue{Ticks: 42}}
	p := WAPFavoritesChangePageSteps{WAPMyFavoritesPageSteps: f.steps,
		NewDetail: func() (*WAPFavoriteDetail, error) {
			f.trace = append(f.trace, "new-model")
			return &WAPFavoriteDetail{}, nil
		},
		Detail: func(owner any, id int64) (*WAPFavoriteDetail, error) {
			f.trace = append(f.trace, fmt.Sprintf("get:%d", id))
			if owner != f.owner {
				return nil, errors.New("owner changed")
			}
			return f.model, nil
		},
		Update: func(owner any, model *WAPFavoriteDetail) error {
			f.trace = append(f.trace, "update")
			if owner != f.owner {
				return errors.New("owner changed")
			}
			f.written = model
			return nil
		},
	}
	return s, p
}

func TestWAPFavoritesAddOriginalFlowAndIgnoredResult(t *testing.T) {
	f := newFavoritesEditFixture()
	f.values["action"] = legacy.TextFromString("goadd")
	s, p := f.add()
	if s.ClassList == nil || len(s.ClassList) != 0 || s.Title == nil || s.URL == nil || s.INFO == nil {
		t.Fatal("initializers differ")
	}
	if err := LoadWAPFavoritesAddPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "query:backurl", "form:backurl", "decode:myfile.aspx?siteid=1000", "towap:myfile.aspx?siteid=1000", "request:id", "request:favtypeid", "login:42:myfile.aspx?siteid=1000", "new-subjects:saved", "subjects", "request:title", "query:url", "form:url", "towap:raw%26url", "new-details:saved", "new-model", "now", "add"}
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("order differs: %v", f.trace)
	}
	wantModel := &WAPFavoriteDetail{SiteID: 1000, UserID: 42, FavoriteTypeID: 3, Title: legacy.TextFromString(" raw title "), URL: legacy.TextFromString("raw%26url"), AddDate: legacy.CLRDateTimeValue{Ticks: 638000000000000000, Kind: 2}}
	if !reflect.DeepEqual(f.written, wantModel) || f.written != f.model || s.INFO.String() != "ADDOK" || s.ERROR.String() != "" || s.Condition.String() != "" {
		t.Fatalf("write/state differs: %#v", f.written)
	}
}

func TestWAPFavoritesAddOnlyExactActionReadsSubmission(t *testing.T) {
	for _, action := range []string{"", "GOADD", "goadd", "godel"} {
		t.Run(action, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString(action)
			f.values["id"] = legacy.TextFromString("unused-not-a-number")
			s, p := f.add()
			if err := LoadWAPFavoritesAddPage(s, p); err != nil {
				t.Fatal(err)
			}
			if s.ClassList == nil || (f.written != nil) != (action == "goadd") || (s.Title.String() != "") != (action == "goadd") {
				t.Fatal("dispatch or GET prefill differs")
			}
		})
	}
}

func TestWAPFavoritesAddRawURLAndBackURL(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name     string
		query    legacy.Text
		want     string
		formRead bool
	}{
		{"raw-query", x("a%2526b"), "a%2526b", false}, {"whitespace", x(" "), " ", false}, {"empty", x(""), "form%2526", true}, {"null", nil, "form%2526", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = x("goadd")
			f.query["backurl"], f.query["url"] = tc.query, tc.query
			f.form["backurl"], f.form["url"] = x("form%2526"), x("form%2526")
			s, p := f.add()
			if err := LoadWAPFavoritesAddPage(s, p); err != nil {
				t.Fatal(err)
			}
			if s.BackURL.String() != tc.want || s.URL.String() != tc.want {
				t.Fatal("raw value changed")
			}
			trace := strings.Join(f.trace, "|")
			if strings.Contains(trace, "form:url") != tc.formRead || strings.Contains(trace, "form:backurl") != tc.formRead || strings.Count(trace, "decode:") != 1 {
				t.Fatalf("collection/decode order changed: %v", f.trace)
			}
		})
	}
}

func TestWAPFavoritesAddBlankAndNullShortCircuit(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name       string
		title, url legacy.Text
		info       string
		nullErr    bool
	}{
		{"blank-title-null-url", x(" \t"), nil, "NULL", false}, {"blank-url", x("title"), x(" \r\n"), "NULL", false},
		{"null-title", nil, x("url"), "", true}, {"null-url", x("title"), nil, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"], f.values["title"], f.form["url"] = x("goadd"), tc.title, tc.url
			s, p := f.add()
			if err := LoadWAPFavoritesAddPage(s, p); err != nil {
				t.Fatal(err)
			}
			if s.INFO.String() != tc.info || f.model != nil || f.written != nil || errors.Is(f.caught, legacy.ErrCLRNullString) != tc.nullErr {
				t.Fatalf("blank/null branch differs: %v/%v", s.INFO, f.caught)
			}
		})
	}
}

func TestWAPFavoritesAddFailuresBeforeWriteCatch(t *testing.T) {
	failure := errors.New("outside source catch")
	for _, stage := range []string{"login", "categories", "title", "url", "urltowap"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString("goadd")
			s, p := f.add()
			switch stage {
			case "login":
				p.IsLogin = func(legacy.Text, legacy.Text) error { return failure }
			case "categories":
				f.classErr = failure
			case "title":
				old := p.RequestValue
				p.RequestValue = func(n legacy.Text) (legacy.Text, error) {
					if n.String() == "title" {
						return nil, failure
					}
					return old(n)
				}
			case "url":
				old := p.QueryValue
				p.QueryValue = func(n legacy.Text) (legacy.Text, error) {
					if n.String() == "url" {
						return nil, failure
					}
					return old(n)
				}
			case "urltowap":
				old := p.URLtoWAP
				p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) {
					if v.String() == "raw%26url" {
						return nil, failure
					}
					return old(v)
				}
			}
			if err := LoadWAPFavoritesAddPage(s, p); !errors.Is(err, failure) || f.caught != nil || s.ERROR.String() != "" || f.model != nil {
				t.Fatalf("outside failure caught/continued: %v", err)
			}
			if (len(s.ClassList) == 0) != (stage == "login" || stage == "categories") {
				t.Fatal("partial class list lost")
			}
		})
	}
}

func TestWAPFavoritesAddPartialModelAndWriteFailures(t *testing.T) {
	failure := errors.New("storage or clock failure")
	for _, stage := range []string{"site", "user", "category", "now", "add", "null-owner", "null-model", "missing-now", "pending", "exception", "format"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString("goadd")
			s, p := f.add()
			switch stage {
			case "site":
				s.SiteID = legacy.TextFromString("bad")
			case "user":
				s.UserID = legacy.TextFromString("bad")
			case "category":
				f.values["favtypeid"] = legacy.TextFromString("9223372036854775808")
			case "null-owner":
				f.owner = (*struct{})(nil)
			case "null-model":
				p.NewDetail = func() (*WAPFavoriteDetail, error) { return nil, nil }
			case "now":
				p.Now = func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, failure }
			case "missing-now":
				p.Now = nil
			default:
				p.Add = func(any, *WAPFavoriteDetail) (int32, error) { return 0, failure }
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			if stage == "exception" {
				p.ExceptionText = func(error) (legacy.Text, error) { return nil, failure }
			}
			if stage == "format" {
				p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, failure }
			}
			err := LoadWAPFavoritesAddPage(s, p)
			switch stage {
			case "pending", "exception", "format":
				if !errors.Is(err, failure) || s.ERROR.String() != "" {
					t.Fatalf("pending/format failure changed: %v", err)
				}
			case "missing-now":
				if !errors.Is(err, ErrWAPFavoritesPending) || s.ERROR.String() != "" {
					t.Fatal(err)
				}
			default:
				if err != nil || s.ERROR.String() != "formatted-error" {
					t.Fatalf("ordinary catch differs: %v", err)
				}
			}
			if s.INFO.String() != "" || f.written != nil || len(s.ClassList) != 1 {
				t.Fatal("failure discarded prior state or reported success")
			}
			if f.model != nil {
				if stage == "site" {
					if f.model.SiteID != 0 || f.model.UserID != 0 {
						t.Fatal("assigned after failed site parse")
					}
				} else if f.model.SiteID != 1000 {
					t.Fatal("earlier site assignment lost")
				}
				if stage == "user" {
					if f.model.UserID != 0 {
						t.Fatal("assigned failed userid")
					}
				}
				if stage == "category" {
					if f.model.UserID != 42 || f.model.Title != nil {
						t.Fatal("partial numeric/text boundary differs")
					}
				}
				if stage == "now" || stage == "missing-now" {
					if f.model.Title.String() != " raw title " || f.model.URL.String() != "raw%26url" || f.model.AddDate.Ticks != 0 {
						t.Fatal("clock failure boundary differs")
					}
				}
				if stage == "null-owner" && f.model.AddDate.Ticks == 0 {
					t.Fatal("null owner checked before original Now")
				}
			}
		})
	}
}

func TestWAPFavoritesChangeOriginalReadMutationAndFullUpdate(t *testing.T) {
	f := newFavoritesEditFixture()
	f.values["action"] = legacy.TextFromString("gomod")
	f.values["page"] = legacy.TextFromString("page-is-not-parsed")
	s, p := f.change()
	before := *f.model
	if s.Book == nil || s.ClassList == nil || s.Page == nil || s.ToFavoriteTypeID == nil {
		t.Fatal("constructor differs")
	}
	if err := LoadWAPFavoritesChangePage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "request:id", "request:page", "request:favtypeid", "request:tofavtypeid", "new-subjects:saved", "subjects", "new-details:saved", "new-model", "get:7", "update"}
	before.FavoriteTypeID = 8
	if !reflect.DeepEqual(f.trace, want) || f.written != f.model || !reflect.DeepEqual(*f.written, before) || s.INFO.String() != "OK" || s.Page.String() != "page-is-not-parsed" {
		t.Fatalf("original move differs: %v, %#v", f.trace, f.written)
	}
}

func TestWAPFavoritesChangeOldCategoryCheckedAfterDestinationAssignment(t *testing.T) {
	for _, old := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString(" "), legacy.TextFromString("0")} {
		t.Run(fmt.Sprintf("%#v", old), func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"], f.values["favtypeid"] = legacy.TextFromString("gomod"), old
			s, p := f.change()
			if err := LoadWAPFavoritesChangePage(s, p); err != nil {
				t.Fatal(err)
			}
			blank := old != nil && len(old) == 0
			if f.model.FavoriteTypeID != 8 || (f.written == nil) != blank || (s.INFO.String() == "NULL") != blank {
				t.Fatalf("wrong category validation/order: %q %#v", s.INFO.String(), f.model)
			}
		})
	}
}

func TestWAPFavoritesChangeDispatchAndOutsideCategoryFailure(t *testing.T) {
	for _, action := range []string{"", "del", "GOMOD", "gomod"} {
		t.Run(action, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString(action)
			s, p := f.change()
			p.IsLogin = nil
			p.QueryValue = nil
			p.FormValue = nil
			p.URLDecode = nil
			p.URLtoWAP = nil
			if err := LoadWAPFavoritesChangePage(s, p); err != nil || len(s.ClassList) != 1 || (f.written != nil) != (action == "gomod") {
				t.Fatalf("dispatch/added backurl-login gate: %v", err)
			}
		})
	}
	f := newFavoritesEditFixture()
	f.values["action"] = legacy.TextFromString("gomod")
	f.classErr = errors.New("outside catch")
	s, p := f.change()
	if err := LoadWAPFavoritesChangePage(s, p); !errors.Is(err, f.classErr) || s.ERROR.String() != "" || f.caught != nil || len(s.ClassList) != 0 || f.written != nil {
		t.Fatalf("category failure boundary differs: %v", err)
	}
}

func TestWAPFavoritesChangeParsingNullAndPartialModel(t *testing.T) {
	for _, stage := range []string{"id", "destination", "nil-model-bad-destination", "nil-model", "constructor", "lookup", "update", "missing-update", "pending"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = legacy.TextFromString("gomod")
			s, p := f.change()
			failure := errors.New("controlled source failure")
			switch stage {
			case "id":
				f.values["id"] = legacy.TextFromString("bad")
			case "destination":
				f.values["tofavtypeid"] = legacy.TextFromString("bad")
			case "nil-model-bad-destination":
				f.model = nil
				f.values["tofavtypeid"] = legacy.TextFromString("bad")
			case "nil-model":
				f.model = nil
			case "constructor":
				p.NewDetail = func() (*WAPFavoriteDetail, error) { return nil, failure }
			case "lookup":
				p.Detail = func(any, int64) (*WAPFavoriteDetail, error) { return nil, failure }
			case "update", "pending":
				p.Update = func(any, *WAPFavoriteDetail) error { return failure }
			case "missing-update":
				p.Update = nil
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			err := LoadWAPFavoritesChangePage(s, p)
			if stage == "missing-update" {
				if !errors.Is(err, ErrWAPFavoritesPending) || s.ERROR.String() != "" {
					t.Fatal(err)
				}
			} else if stage == "pending" {
				if !errors.Is(err, failure) || s.ERROR.String() != "" {
					t.Fatal(err)
				}
			} else if err != nil || s.ERROR.String() != "formatted-error" {
				t.Fatalf("catch differs: %v", err)
			}
			if stage == "nil-model" && !errors.Is(f.caught, legacy.ErrCLRNullString) {
				t.Fatalf("null setter: %v", f.caught)
			}
			if stage == "nil-model-bad-destination" && (f.caught == nil || errors.Is(f.caught, legacy.ErrCLRNullString)) {
				t.Fatalf("null checked before RHS parse: %v", f.caught)
			}
			if stage == "update" || stage == "pending" || stage == "missing-update" {
				if f.model.FavoriteTypeID != 8 {
					t.Fatal("failed update undid source model mutation")
				}
			} else if f.model != nil && f.model.FavoriteTypeID != 3 {
				t.Fatal("mutated before parse/lookup success")
			}
			if s.INFO.String() != "" || len(s.ClassList) != 1 || f.written != nil {
				t.Fatal("reported success or lost class list")
			}
		})
	}
}

func TestWAPFavoritesEditConstructorAndSavedOwnerEvaluation(t *testing.T) {
	t.Run("category-where-after-constructor", func(t *testing.T) {
		f := newFavoritesEditFixture()
		s, p := f.add()
		old := p.NewSubjects
		p.NewSubjects = func(v legacy.Text) (any, error) { s.UserID = legacy.TextFromString("43"); return old(v) }
		if err := LoadWAPFavoritesAddPage(s, p); err != nil || len(s.ClassList) != 1 {
			t.Fatal("category condition was snapshotted before constructor", err)
		}
	})
	t.Run("add-owner-and-live-values", func(t *testing.T) {
		f := newFavoritesEditFixture()
		f.values["action"] = legacy.TextFromString("goadd")
		s, p := f.add()
		owner := f.owner
		old := p.NewDetails
		p.NewDetails = func(v legacy.Text) (any, error) { s.UserID = legacy.TextFromString("43"); return old(v) }
		p.NewDetail = nil
		p.Add = func(got any, m *WAPFavoriteDetail) (int32, error) {
			if got != owner || m.UserID != 43 || m.ID != 0 || m.HangBiaoShi != 0 {
				t.Fatal("saved owner/live fields/default model differ")
			}
			return 0, nil
		}
		if err := LoadWAPFavoritesAddPage(s, p); err != nil || s.INFO.String() != "ADDOK" {
			t.Fatal(err)
		}
	})
	t.Run("discard-initial-change-model", func(t *testing.T) {
		f := newFavoritesEditFixture()
		f.values["action"] = legacy.TextFromString("gomod")
		s, p := f.change()
		p.NewDetail = func() (*WAPFavoriteDetail, error) { return nil, nil }
		if err := LoadWAPFavoritesChangePage(s, p); err != nil || s.INFO.String() != "OK" || f.written != f.model {
			t.Fatalf("discarded initial allocation became a gate: %v", err)
		}
	})
}

func TestWAPFavoritesEditInvalidFrames(t *testing.T) {
	for _, s := range []*WAPFavoritesAddState{nil, {}, {WAPMyFavoritesState: &WAPMyFavoritesState{}}, {WAPMyFavoritesState: &WAPMyFavoritesState{WAPLoadBodyState: &WAPLoadBodyState{}}}} {
		if err := LoadWAPFavoritesAddPage(s, WAPFavoritesAddPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if err := LoadWAPFavoritesAdd(s, WAPHomepageSteps{}, WAPFavoritesAddPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, s := range []*WAPFavoritesChangeState{nil, {}, {WAPMyFavoritesState: &WAPMyFavoritesState{}}, {WAPMyFavoritesState: &WAPMyFavoritesState{WAPLoadBodyState: &WAPLoadBodyState{}}}} {
		if err := LoadWAPFavoritesChangePage(s, WAPFavoritesChangePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if err := LoadWAPFavoritesChange(s, WAPHomepageSteps{}, WAPFavoritesChangePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
