package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func favoritesDeleteFixture(f *favoritesEditFixture) (*WAPFavoritesDeleteState, WAPFavoritesDeletePageSteps, *legacy.Text) {
	s := NewWAPFavoritesDeleteState(f.base.InstanceName)
	s.WAPMyFavoritesState = f.base
	var command legacy.Text
	p := WAPFavoritesDeletePageSteps{WAPMyFavoritesPageSteps: f.steps,
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.trace = append(f.trace, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		MainBLL: func() (any, error) { f.trace = append(f.trace, "main"); return f.owner, nil },
		UpdateSQL: func(owner any, sql legacy.Text) error {
			f.trace = append(f.trace, "sql")
			if owner != f.owner {
				return errors.New("saved main changed")
			}
			command = sql
			return nil
		},
	}
	return s, p, &command
}

func TestWAPFavoritesDeleteScopedCommands(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, action, category, want string
		subject                      bool
	}{
		{"detail", "godel", "ignored", "delete  from favdetail where siteid=1000 and userid=42 and id=7", false},
		{"all-details", "godelall", "0", "delete  from favdetail where siteid=1000 and userid=42", false},
		{"category-details", "godelall", " +3 ", "delete  from favdetail where siteid=1000 and userid=42 and favtypeid=3", false},
		{"noncanonical-zero", "godelall", "00", "delete  from favdetail where siteid=1000 and userid=42 and favtypeid=0", false},
		{"subject", "godel", "ignored", "delete  from favsubject where siteid=1000 and userid=42 and id=7", true},
		{"all-subjects", "godelall", "ignored", "delete  from favsubject where siteid=1000 and userid=42", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = x(tc.action)
			f.query["id"], f.query["favtypeid"], f.query["page"] = x("7"), x(tc.category), x("unparsed-page")
			s, p, sql := favoritesDeleteFixture(f)
			load := LoadWAPFavoritesDeletePage
			if tc.subject {
				load = LoadWAPFavoritesSubjectDeletePage
			}
			if err := load(s, p); err != nil || sql.String() != tc.want || s.INFO.String() != "OK" {
				t.Fatalf("command or state differs: %v %q", err, sql.String())
			}
			want := []string{"request:action", "query:backurl", "query:id", "query:page", "query:favtypeid", "query:backurl", "form:backurl", "decode:myfile.aspx?siteid=1000", "towap:myfile.aspx?siteid=1000", "numeric:7", "login:42:myfile.aspx?siteid=1000", "main", "sql"}
			if !reflect.DeepEqual(f.trace, want) || s.Page.String() != "unparsed-page" {
				t.Fatalf("source order/raw query differs: %v", f.trace)
			}
		})
	}
}

func TestWAPFavoritesDeleteRereadsQueryAndIgnoresPostedTargets(t *testing.T) {
	f := newFavoritesEditFixture()
	x := legacy.TextFromString
	f.values["action"] = x("godel")
	f.form["id"], f.form["page"], f.form["favtypeid"] = x("123"), x("2"), x("8")
	s, p, sql := favoritesDeleteFixture(f)
	old := p.QueryValue
	reads := 0
	p.QueryValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "backurl" {
			reads++
			if reads == 1 {
				return x("ignored-first"), nil
			}
			return x(" raw%2526second "), nil
		}
		return old(name)
	}
	if err := LoadWAPFavoritesDeletePage(s, p); err != nil || reads != 2 || s.BackURL.String() != " raw%2526second " || s.ID.String() != "0" || s.Page != nil || s.FavoriteTypeID != nil || !strings.HasSuffix(sql.String(), " and id=0") {
		t.Fatalf("raw/repeated collection semantics differ: %v %v", err, f.trace)
	}
}

func TestWAPFavoritesDeleteNoCatchOrUnexpectedWrites(t *testing.T) {
	x := legacy.TextFromString
	failure := errors.New("source failure")
	for _, stage := range []string{"confirm", "upper-action", "numeric", "login", "site-parse", "category-parse", "null-main", "main-error", "update-error", "missing-update"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesEditFixture()
			f.values["action"] = x("godel")
			f.query["id"] = x("7")
			s, p, sql := favoritesDeleteFixture(f)
			switch stage {
			case "confirm":
				f.values["action"] = x("del")
			case "upper-action":
				f.values["action"] = x("GODEL")
			case "numeric":
				p.IsNumeric = func(legacy.Text) (bool, error) { return false, failure }
			case "login":
				p.IsLogin = func(legacy.Text, legacy.Text) error { return failure }
			case "site-parse":
				s.SiteID = x("bad")
			case "category-parse":
				f.values["action"] = x("godelall")
				f.query["favtypeid"] = nil
			case "null-main":
				p.MainBLL = func() (any, error) { return (*struct{})(nil), nil }
			case "main-error":
				p.MainBLL = func() (any, error) { return nil, failure }
			case "update-error":
				p.UpdateSQL = func(any, legacy.Text) error { return failure }
			case "missing-update":
				p.UpdateSQL = nil
			}
			err := LoadWAPFavoritesDeletePage(s, p)
			if stage == "confirm" || stage == "upper-action" {
				if err != nil || strings.Contains(strings.Join(f.trace, "|"), "main") {
					t.Fatal("confirmation wrote", err)
				}
			} else if err == nil {
				t.Fatal("source exception swallowed")
			}
			if *sql != nil || s.INFO.String() != "" || s.ERROR.String() != "" || f.caught != nil {
				t.Fatal("error formatted, success invented or command ran")
			}
		})
	}
}

func TestWAPFavoritesDeleteMainReceiverPrecedesSQLAndNullCheck(t *testing.T) {
	t.Run("live-values", func(t *testing.T) {
		f := newFavoritesEditFixture()
		f.values["action"] = legacy.TextFromString("godelall")
		f.query["favtypeid"] = legacy.TextFromString("0")
		s, p, sql := favoritesDeleteFixture(f)
		p.MainBLL = func() (any, error) {
			s.UserID = legacy.TextFromString("43")
			s.FavoriteTypeID = legacy.TextFromString("8")
			return f.owner, nil
		}
		if err := LoadWAPFavoritesDeletePage(s, p); err != nil || sql.String() != "delete  from favdetail where siteid=1000 and userid=43" {
			t.Fatalf("branch snapshot/receiver/live SQL order differs: %v %q", err, sql.String())
		}
	})
	t.Run("bad-site-before-null-main", func(t *testing.T) {
		f := newFavoritesEditFixture()
		f.values["action"] = legacy.TextFromString("godel")
		s, p, _ := favoritesDeleteFixture(f)
		s.SiteID = legacy.TextFromString("bad")
		called := false
		p.MainBLL = func() (any, error) { called = true; return nil, nil }
		err := LoadWAPFavoritesDeletePage(s, p)
		if !called || err == nil || errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("receiver/null/parse precedence differs: %v", err)
		}
	})
}

func TestWAPFavoritesDeleteInvalidState(t *testing.T) {
	for _, s := range []*WAPFavoritesDeleteState{nil, {}, {WAPMyFavoritesState: &WAPMyFavoritesState{}}} {
		for _, call := range []func(*WAPFavoritesDeleteState, WAPFavoritesDeletePageSteps) error{LoadWAPFavoritesDeletePage, LoadWAPFavoritesSubjectDeletePage} {
			if err := call(s, WAPFavoritesDeletePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		}
		if err := LoadWAPFavoritesDelete(s, WAPHomepageSteps{}, WAPFavoritesDeletePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if err := LoadWAPFavoritesSubjectDelete(s, WAPHomepageSteps{}, WAPFavoritesDeletePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
