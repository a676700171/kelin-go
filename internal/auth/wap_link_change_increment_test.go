package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Prepared fixtures exercise source ordering, not native exception text,
// database durability, destination membership or a full hosted Page lifecycle.
func wapLinkChangeIncrementFixture(t *testing.T, events *[]string) (*WAPLinkChangeState, WAPLinkChangeSteps, map[string]legacy.Text) {
	x := legacy.TextFromString
	s := NewWAPLinkChangeState(x("page-instance"))
	s.SiteID, s.ClassID, s.UserID = x("1000"), x("8"), x("9")
	s.Class = &WAPClassModel{Admin: x("class-admin")}
	model := &WAPLinkModel{ID: 73, UserID: 1000, ClassID: 44, MakerID: 2,
		Title: x("title"), Author: x("author"), Pub: x("relative/raw"), Content: x("body[br]end"),
		Re: 11, Click: 12, Good: 13, Top: 14, Hidden: 15, SmallType: 16, HangBiaoShi: 17, ClassName: x("loaded-class")}
	owner, classesOwner := new(int), new(int)
	classes := WAPClassListFromRows([]*WAPClassModel{{ClassID: 1, Name: x("only-option")}})
	values := map[string]legacy.Text{"action": x("gomod"), "id": x("73"), "page": x("2"), "toclassid": x(" +0099 ")}
	log := func(value string) { *events = append(*events, value) }
	p := WAPLinkChangeSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			log("read:" + key.String())
			return values[key.String()], nil
		},
		Query: func() (legacy.Text, error) { log("query"); return x("back"), nil },
		Manager: func(allow, admin, back legacy.Text) error {
			log("manager")
			if allow.String() != "03" || admin.String() != "class-admin" || back.String() != "back" {
				t.Fatal("complete allow03 manager arguments differ")
			}
			return nil
		},
		NewLink: func(instance legacy.Text) (any, error) {
			log("newlink")
			if instance.String() != "page-instance" {
				t.Fatal("page instance changed")
			}
			return owner, nil
		},
		GetModel: func(receiver any, id int64) (*WAPLinkModel, error) {
			log("model")
			if receiver != owner || id != 73 {
				t.Fatal("id-only saved model call changed")
			}
			return model, nil
		},
		NewClasses: func(instance legacy.Text) (any, error) {
			log("newclasses")
			if instance.String() != "page-instance" {
				t.Fatal("class BLL instance changed")
			}
			return classesOwner, nil
		},
		Classes: func(receiver any, site int64, path legacy.Text) (*WAPClassList, error) {
			log("classes")
			if receiver != classesOwner || site != 1000 || path.String() != "link/index.aspx" {
				t.Fatal("saved exact class path query changed")
			}
			return classes, nil
		},
		ParseInt64: func(value legacy.Text) (int64, error) {
			log("parse:" + value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(value, 10))
			return x(strconv.FormatInt(value, 10)), nil
		},
		End: func() error { log("end"); return nil },
		Update: func(receiver any, book *WAPLinkModel) (int64, error) {
			log("update")
			if receiver != owner || book != s.Book {
				t.Fatal("Update changed local BLL/current book")
			}
			return 0, nil
		},
		ExceptionString: func(err error) (legacy.Text, error) { log("catch:" + err.Error()); return x("EX:" + err.Error()), nil },
	}
	return s, p, values
}

func TestWAPLinkChangePageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("constructor-defaults", func(t *testing.T) {
		s := NewWAPLinkChangeState(x("instance"))
		if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Book == nil || s.Classes == nil || s.Classes.Rows == nil || len(s.Classes.Rows) != 0 || s.BLL != nil {
			t.Fatal("constructor references differ")
		}
		for _, value := range []legacy.Text{s.Action, s.ID, s.ToClassID, s.Page, s.INFO, s.ERROR} {
			if value == nil || len(value) != 0 {
				t.Fatal("initial empty string changed to null")
			}
		}
		if s.Book.Title != nil || s.Book.Author != nil || s.Book.Pub != nil || s.Book.Content != nil || s.Book.UserID != 0 || s.Book.ClassID != 0 {
			t.Fatal("new model initialized with invented data")
		}
	})
	t.Run("ordered-read-classes-guard-and-whole-model-update", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		if err := LoadWAPLinkChangePage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"read:action", "read:id", "read:page", "query", "manager", "newlink", "parse:73", "model", "newclasses", "parse:1000", "classes", "number:1000",
			"read:toclassid", "parse: +0099 ", "parse:9", "update"}
		if !slices.Equal(events, want) || s.INFO.String() != "OK" || s.ERROR.String() != "" || !slices.Equal(s.ToClassID, v["toclassid"]) ||
			s.Book.ClassID != 99 || s.Book.MakerID != 9 || s.Classes.Rows[0].ClassID != 1 || s.ClassID.String() != "8" {
			t.Fatalf("events/state %v/%+v", events, s)
		}
		book := s.Book
		if book.ID != 73 || book.UserID != 1000 || book.Re != 11 || book.Click != 12 || book.Good != 13 || book.Top != 14 || book.Hidden != 15 || book.SmallType != 16 || book.HangBiaoShi != 17 ||
			book.Title.String() != "title" || book.Author.String() != "author" || book.Pub.String() != "relative/raw" || book.Content.String() != "body[br]end" || book.ClassName.String() != "loaded-class" {
			t.Fatal("unassigned whole-model fields changed")
		}
	})
	t.Run("read-phase-errors-are-outside-only-catch", func(t *testing.T) {
		for _, stage := range []string{"action", "id", "page", "query", "manager", "newlink", "parse-id", "model", "newclasses", "parse-site", "classes", "number"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkChangeIncrementFixture(t, &events)
				s.ERROR = x("retained")
				failure := errors.New(stage)
				oldRead, oldParse := p.RequestValue, p.ParseInt64
				switch stage {
				case "action", "id", "page":
					p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
						if key.String() == stage {
							return nil, failure
						}
						return oldRead(key)
					}
				case "query":
					p.Query = func() (legacy.Text, error) { return nil, failure }
				case "manager":
					p.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return failure }
				case "newlink":
					p.NewLink = func(legacy.Text) (any, error) { return nil, failure }
				case "parse-id", "parse-site":
					p.ParseInt64 = func(value legacy.Text) (int64, error) {
						if stage == "parse-id" && value.String() == "73" || stage == "parse-site" && value.String() == "1000" {
							return 0, failure
						}
						return oldParse(value)
					}
				case "model":
					p.GetModel = func(any, int64) (*WAPLinkModel, error) { return nil, failure }
				case "newclasses":
					p.NewClasses = func(legacy.Text) (any, error) { return nil, failure }
				case "classes":
					p.Classes = func(any, int64, legacy.Text) (*WAPClassList, error) { return nil, failure }
				case "number":
					p.Int64Text = func(int64) (legacy.Text, error) { return nil, failure }
				}
				if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || slices.Contains(events, "read:toclassid") || slices.Contains(events, "update") {
					t.Fatalf("read error caught or write entered %v/%v", err, events)
				}
				for _, event := range events {
					if strings.HasPrefix(event, "catch:") {
						t.Fatal("read-phase exception was caught")
					}
				}
			})
		}
	})
	t.Run("initial-target-is-inherited-class-not-model-class", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		v["action"] = x("go")
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.ToClassID.String() != "8" || s.Book.ClassID != 44 || slices.Contains(events, "end") {
			t.Fatal("added class guard or loaded-class default")
		}
	})
	t.Run("unknown-case-sensitive-action-still-loads-without-write", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		v["action"] = x("GOMOD")
		if err := LoadWAPLinkChangePage(s, p); err != nil || !slices.Contains(events, "classes") || slices.Contains(events, "read:toclassid") || slices.Contains(events, "update") {
			t.Fatal("action case normalized or read skipped")
		}
	})
	t.Run("empty-target-parses-before-null-info-branch", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		v["toclassid"] = x("")
		s.INFO = x("old-info")
		if err := LoadWAPLinkChangePage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.INFO.String() != "old-info" || !strings.HasPrefix(s.ERROR.String(), "EX:") || s.Book.ClassID != 44 || s.Book.MakerID != 2 ||
			!slices.Contains(events, "parse:") || slices.Contains(events, "parse:9") || slices.Contains(events, "update") {
			t.Fatalf("empty target shortcut introduced %v", events)
		}
	})
	t.Run("returning-parse-seam-retains-late-null-branch", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		v["toclassid"] = x("")
		old := p.ParseInt64
		p.ParseInt64 = func(value legacy.Text) (int64, error) {
			if value != nil && len(value) == 0 {
				return 5, nil
			}
			return old(value)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.INFO.String() != "NULL" || s.Book.ClassID != 5 || s.Book.MakerID != 9 || slices.Contains(events, "update") {
			t.Fatal("late empty comparison removed")
		}
	})
	t.Run("class-setter-receiver-loaded-before-target-parse", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		oldParse := p.ParseInt64
		var original *WAPLinkModel
		replacement := &WAPLinkModel{ID: 901, ClassID: 3}
		p.ParseInt64 = func(value legacy.Text) (int64, error) {
			if value.String() == " +0099 " {
				original = s.Book
				s.Book = replacement
			}
			return oldParse(value)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil {
			t.Fatal(err)
		}
		if original == nil || original.ClassID != 99 || original.MakerID != 2 || s.Book != replacement || replacement.ClassID != 3 || replacement.MakerID != 9 {
			t.Fatal("class setter followed replaced current model")
		}
	})
	t.Run("maker-setter-receiver-loaded-before-user-parse", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		oldParse := p.ParseInt64
		var original *WAPLinkModel
		replacement := &WAPLinkModel{ID: 902, MakerID: 55}
		p.ParseInt64 = func(value legacy.Text) (int64, error) {
			if value.String() == "9" {
				original = s.Book
				s.Book = replacement
			}
			return oldParse(value)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil {
			t.Fatal(err)
		}
		if original == nil || original.ClassID != 99 || original.MakerID != 9 || replacement.MakerID != 55 {
			t.Fatal("maker setter followed replaced model")
		}
	})
	t.Run("failed-maker-parse-retains-prior-class-mutation", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		s.UserID = x("bad")
		s.INFO = x("old-info")
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.Book.ClassID != 99 || s.Book.MakerID != 2 || s.INFO.String() != "old-info" || !strings.HasPrefix(s.ERROR.String(), "EX:") || slices.Contains(events, "update") {
			t.Fatal("failed maker Parse rolled back or updated")
		}
	})
	t.Run("missing-model-queries-classes-before-uncaught-null", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		s.ERROR = x("retained")
		p.GetModel = func(any, int64) (*WAPLinkModel, error) { events = append(events, "model"); return nil, nil }
		err := LoadWAPLinkChangePage(s, p)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.Book != nil || s.Classes == nil || !slices.Contains(events, "classes") || s.ERROR.String() != "retained" || slices.Contains(events, "number:1000") || slices.Contains(events, "read:toclassid") {
			t.Fatalf("missing model substituted/guard moved %v/%v", err, events)
		}
	})
	t.Run("null-class-query-result-is-not-missing-tip-or-write-gate", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		p.Classes = func(any, int64, legacy.Text) (*WAPClassList, error) { return nil, nil }
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.Classes != nil || s.Book.ClassID != 99 || s.INFO.String() != "OK" {
			t.Fatal("destination-list membership/null check introduced")
		}
	})
	t.Run("terminal-site-mismatch-propagates-before-write", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		old := p.GetModel
		terminal := errors.New("terminal")
		p.GetModel = func(owner any, id int64) (*WAPLinkModel, error) {
			model, err := old(owner, id)
			model.UserID = 999
			return model, err
		}
		p.End = func() error { events = append(events, "end"); return terminal }
		if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, terminal) || !slices.Contains(events, "classes") || slices.Contains(events, "read:toclassid") || s.ERROR.String() != "" {
			t.Fatal("terminal guard swallowed or class query skipped")
		}
	})
	t.Run("returning-end-seam-does-not-invent-unconditional-return", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		old := p.GetModel
		p.GetModel = func(owner any, id int64) (*WAPLinkModel, error) {
			model, err := old(owner, id)
			model.UserID = 999
			return model, err
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil || !slices.Contains(events, "end") || !slices.Contains(events, "update") || s.INFO.String() != "OK" {
			t.Fatal("returning Response.End seam changed control flow")
		}
	})
	t.Run("update-uses-saved-local-bll-not-observational-field", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		old := p.RequestValue
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "toclassid" {
				s.BLL = new(int)
			}
			return old(key)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.INFO.String() != "OK" {
			t.Fatal("Update used mutable BLL observation")
		}
	})
	t.Run("pending-and-terminal-write-errors-propagate", func(t *testing.T) {
		for _, kind := range []string{"link", "base", "classifier", "terminal"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkChangeIncrementFixture(t, &events)
				s.ERROR = x("retained")
				failure := error(fmt.Errorf("%w: nested", ErrWAPLinkPending))
				if kind == "base" {
					failure = fmt.Errorf("%w: nested", ErrWAPLoadBodyPending)
				}
				if kind == "classifier" {
					failure = errors.New("classified pending")
					p.IsPending = func(err error) bool { return errors.Is(err, failure) }
				}
				if kind == "terminal" {
					failure = errors.New("terminal")
					p.IsTerminal = func(err error) bool { return errors.Is(err, failure) }
				}
				p.Update = func(any, *WAPLinkModel) (int64, error) { return 0, failure }
				if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || s.INFO.String() != "" || s.Book.ClassID != 99 || s.Book.MakerID != 9 {
					t.Fatal("pending/terminal caught or mutation undone")
				}
				for _, event := range events {
					if strings.HasPrefix(event, "catch:") {
						t.Fatal("pending exception string invented")
					}
				}
			})
		}
	})
	t.Run("ordinary-update-error-keeps-mutations-and-old-info", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		s.INFO = x("old-info")
		failure := errors.New("write")
		p.Update = func(any, *WAPLinkModel) (int64, error) { return 0, failure }
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.ERROR.String() != "EX:write" || s.INFO.String() != "old-info" || s.Book.ClassID != 99 || s.Book.MakerID != 9 {
			t.Fatal("ordinary sole catch behavior differs")
		}
	})
	t.Run("exception-string-failure-does-not-overwrite-error", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		s.ERROR = x("retained")
		failure := errors.New("formatter")
		p.Update = func(any, *WAPLinkModel) (int64, error) { return 0, errors.New("write") }
		p.ExceptionString = func(error) (legacy.Text, error) { return nil, failure }
		if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" {
			t.Fatal("failed Exception.ToString committed ERROR")
		}
	})
	t.Run("target-read-failure-does-not-overwrite-inherited-target", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		old := p.RequestValue
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "toclassid" {
				return nil, errors.New("target-read")
			}
			return old(key)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.ToClassID.String() != "8" || s.Book.ClassID != 44 || s.ERROR.String() != "EX:target-read" {
			t.Fatal("failed target reader committed value or bypassed catch")
		}
	})
	t.Run("null-setter-receiver-still-parses-rhs", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		old := p.RequestValue
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "toclassid" {
				s.Book = nil
			}
			return old(key)
		}
		if err := LoadWAPLinkChangePage(s, p); err != nil || !slices.Contains(events, "parse: +0099 ") || !strings.HasPrefix(s.ERROR.String(), "EX:") || slices.Contains(events, "parse:9") {
			t.Fatal("null setter checked before Parse or catch omitted")
		}
	})
	t.Run("typed-null-bll-still-parses-id-before-callvirt-check", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		p.NewLink = func(legacy.Text) (any, error) { return (*int)(nil), nil }
		if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Contains(events, "parse:73") || slices.Contains(events, "model") || s.ERROR.String() != "" {
			t.Fatal("null model-query receiver timing changed")
		}
	})
	t.Run("typed-null-classes-bll-still-parses-site", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		p.NewClasses = func(legacy.Text) (any, error) { return (*int)(nil), nil }
		if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Contains(events, "parse:1000") || slices.Contains(events, "classes") || s.ERROR.String() != "" {
			t.Fatal("null classes-query receiver timing changed")
		}
	})
	t.Run("class-admin-snapshot-precedes-query-replacement", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		p.Query = func() (legacy.Text, error) { s.Class = &WAPClassModel{Admin: x("replacement")}; return x("back"), nil }
		if err := LoadWAPLinkChangePage(s, p); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("default-parser-and-formatter", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		p.ParseInt64, p.Int64Text = nil, nil
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.Book.ClassID != 99 || s.Book.MakerID != 9 || s.INFO.String() != "OK" {
			t.Fatal("default numeric semantics differ")
		}
	})
	t.Run("site-identity-comparison-is-exact-string-not-numeric", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkChangeIncrementFixture(t, &events)
		s.SiteID = x("01000")
		terminal := errors.New("terminal-site")
		p.End = func() error { events = append(events, "end"); return terminal }
		if err := LoadWAPLinkChangePage(s, p); !errors.Is(err, terminal) || !slices.Contains(events, "classes") || slices.Contains(events, "read:toclassid") {
			t.Fatal("site identity was normalized numerically")
		}
	})
	t.Run("zero-destination-not-in-options-is-still-updated", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkChangeIncrementFixture(t, &events)
		v["toclassid"] = x("0")
		if err := LoadWAPLinkChangePage(s, p); err != nil || s.Book.ClassID != 0 || s.INFO.String() != "OK" || !slices.Contains(events, "update") {
			t.Fatal("destination membership or nonzero validation was added")
		}
	})
}
