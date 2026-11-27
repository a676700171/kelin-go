package auth

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// These dependency fixtures test control flow, not native exception/culture
// output, SQL durability or the complete inherited PageWap lifecycle.
func wapLinkModifyIncrementFixture(events *[]string) (*WAPLinkModifyState, WAPLinkModifySteps, map[string]legacy.Text) {
	x := legacy.TextFromString
	s := NewWAPLinkModifyState(x("instance"))
	s.SiteID, s.ClassID, s.UserID = x("1000"), x("8"), x("9")
	s.Class = &WAPClassModel{Admin: x("class-admin")}
	loaded := &WAPLinkModel{ID: 73, UserID: 1000, ClassID: 8, MakerID: 2,
		Title: x("old-title"), Author: x("old-author"), Pub: x("old-pub"), Content: x("old-content"),
		Re: 11, Click: 12, Good: 13, Top: 14, Hidden: 15, SmallType: 16, HangBiaoShi: 17,
		ClassName: x("kept-class"), BookDate: legacy.CLRDateTimeValue{}, LastTime: legacy.CLRDateTimeValue{}}
	values := map[string]legacy.Text{"action": x("gomod"), "id": x("73"), "page": x("2"),
		"book_title": x(" new title "), "book_author": x(""), "book_pub": x("relative/raw?x=1&amp;y=2"), "book_content": x(" body[br]end ")}
	owner := new(int)
	p := WAPLinkModifySteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			*events = append(*events, "read:"+k.String())
			return values[k.String()], nil
		},
		Query: func() (legacy.Text, error) { *events = append(*events, "query"); return x("back"), nil },
		Manager: func(allow, admin, back legacy.Text) error {
			*events = append(*events, "manager")
			if allow.String() != "03" || admin.String() != "class-admin" || back.String() != "back" {
				return errors.New("wrong complete manager arguments")
			}
			return nil
		},
		NewLink: func(instance legacy.Text) (any, error) {
			*events = append(*events, "new")
			if instance.String() != "instance" {
				return nil, errors.New("wrong instance")
			}
			return owner, nil
		},
		ParseInt64: func(v legacy.Text) (int64, error) {
			*events = append(*events, "parse:"+v.String())
			return legacy.ParseCLRInt64ZhCN(v)
		},
		GetModel: func(receiver any, id int64) (*WAPLinkModel, error) {
			*events = append(*events, "model")
			if receiver != owner || id != 73 {
				return nil, errors.New("wrong id-only model call")
			}
			return loaded, nil
		},
		Int64Text: func(v int64) (legacy.Text, error) {
			*events = append(*events, "number:"+strconv.FormatInt(v, 10))
			return x(strconv.FormatInt(v, 10)), nil
		},
		Trim: func(v legacy.Text) (legacy.Text, error) {
			*events = append(*events, "trim:"+v.String())
			return TrimWAPLinkListText(v)
		},
		ShowTip: func(message, back legacy.Text) error { *events = append(*events, "tip"); return nil },
		End:     func() error { *events = append(*events, "end"); return nil },
		Update: func(receiver any, model *WAPLinkModel) (int64, error) {
			*events = append(*events, "update")
			if receiver != owner || model != s.Book {
				return 0, errors.New("wrong saved owner/current model")
			}
			return 0, nil
		},
		ExceptionString: func(err error) (legacy.Text, error) {
			*events = append(*events, "catch:"+err.Error())
			return x("fixture:" + err.Error()), nil
		},
	}
	return s, p, values
}

func TestWAPLinkModifyPageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("constructor-defaults", func(t *testing.T) {
		s := NewWAPLinkModifyState(x("instance"))
		if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Book == nil || s.BLL != nil {
			t.Fatal("constructor references differ")
		}
		for _, text := range []legacy.Text{s.Action, s.ID, s.Page, s.INFO, s.ERROR} {
			if text == nil || len(text) != 0 {
				t.Fatal("page strings must be initialized empty, not null")
			}
		}
		if s.Book.Title != nil || s.Book.Author != nil || s.Book.Pub != nil || s.Book.Content != nil || s.Book.ID != 0 || s.Book.Hidden != 0 {
			t.Fatal("new native model defaults were changed")
		}
	})
	t.Run("ordered-read-write-zero-affected-keeps-other-properties", func(t *testing.T) {
		var events []string
		s, p, values := wapLinkModifyIncrementFixture(&events)
		if err := LoadWAPLinkModifyPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"read:action", "read:id", "read:page", "query", "manager", "new", "parse:73", "model",
			"number:1000", "number:8", "read:book_title", "read:book_author", "read:book_pub", "read:book_content", "parse:9",
			"trim: new title ", "trim: body[br]end ", "update"}
		if !slices.Equal(events, want) || s.INFO.String() != "OK" || s.ERROR.String() != "" || s.BLL == nil {
			t.Fatalf("events/info/error = %v/%q/%q", events, s.INFO.String(), s.ERROR.String())
		}
		b := s.Book
		if !slices.Equal(b.Title, values["book_title"]) || !slices.Equal(b.Content, values["book_content"]) ||
			b.Author.String() != "" || b.Pub.String() != "relative/raw?x=1&amp;y=2" || b.MakerID != 9 {
			t.Fatal("submitted values were trimmed, normalized or substituted")
		}
		if b.ID != 73 || b.UserID != 1000 || b.ClassID != 8 || b.Re != 11 || b.Click != 12 || b.Good != 13 ||
			b.Top != 14 || b.Hidden != 15 || b.SmallType != 16 || b.HangBiaoShi != 17 || b.ClassName.String() != "kept-class" {
			t.Fatal("unassigned whole-model properties changed")
		}
	})
	t.Run("action-is-case-sensitive-and-not-a-method-gate", func(t *testing.T) {
		for _, action := range []string{"", "GOMOD", "gomod ", "view"} {
			t.Run(action, func(t *testing.T) {
				var events []string
				s, p, values := wapLinkModifyIncrementFixture(&events)
				values["action"] = x(action)
				if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book.Title.String() != "old-title" || s.INFO.String() != "" {
					t.Fatalf("error/model/info = %v/%q/%q", err, s.Book.Title.String(), s.INFO.String())
				}
				if slices.Contains(events, "read:book_title") || slices.Contains(events, "update") {
					t.Fatal("non-gomod entered write stage")
				}
			})
		}
	})
	t.Run("default-int64-parser-is-used-when-seam-is-absent", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkModifyIncrementFixture(&events)
		p.ParseInt64 = nil
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book.ID != 73 || s.Book.MakerID != 9 || s.INFO.String() != "OK" {
			t.Fatalf("default parser error/state = %v/%+v", err, s.Book)
		}
		if slices.Contains(events, "parse:73") || slices.Contains(events, "parse:9") {
			t.Fatal("unexpected parse seam call")
		}
	})
	t.Run("initial-read-failure-is-outside-both-catches", func(t *testing.T) {
		fault := errors.New("request fault")
		for i, key := range []string{"action", "id", "page"} {
			t.Run(key, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkModifyIncrementFixture(&events)
				read := p.RequestValue
				p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
					if k.String() == key {
						events = append(events, "read:"+key)
						return nil, fault
					}
					return read(k)
				}
				if err := LoadWAPLinkModifyPage(s, p); !errors.Is(err, fault) || s.ERROR.String() != "" {
					t.Fatalf("error/ERROR = %v/%q", err, s.ERROR.String())
				}
				if !slices.Equal(events, []string{"read:action", "read:id", "read:page"}[:i+1]) {
					t.Fatalf("events = %v", events)
				}
			})
		}
	})
	t.Run("ordinary-first-catch-continues-with-constructed-model", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkModifyIncrementFixture(&events)
		initial := s.Book
		fault := errors.New("model lookup fault")
		p.GetModel = func(any, int64) (*WAPLinkModel, error) { events = append(events, "model"); return nil, fault }
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book != initial || s.INFO.String() != "OK" || s.ERROR.String() != "fixture:model lookup fault" {
			t.Fatalf("error/model/INFO/ERROR = %v/%p/%q/%q", err, s.Book, s.INFO.String(), s.ERROR.String())
		}
		if slices.Index(events, "catch:model lookup fault") >= slices.Index(events, "read:book_title") || !slices.Contains(events, "update") {
			t.Fatalf("catch continuation = %v", events)
		}
	})
	t.Run("manager-fault-does-not-require-a-bll-for-null-validation", func(t *testing.T) {
		var events []string
		s, p, values := wapLinkModifyIncrementFixture(&events)
		values["book_title"] = x(" \t")
		p.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return errors.New("permission ordinary fault") }
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.INFO.String() != "NULL" || s.BLL != nil || s.Book.MakerID != 9 || s.ERROR.String() != "fixture:permission ordinary fault" {
			t.Fatalf("error/state = %v/%q/%q", err, s.INFO.String(), s.ERROR.String())
		}
		if slices.Contains(events, "new") || slices.Contains(events, "update") || slices.Contains(events, "trim: body[br]end ") {
			t.Fatalf("short-circuit boundary = %v", events)
		}
	})
	t.Run("pending-and-terminal-are-not-ordinary-catches", func(t *testing.T) {
		for _, kind := range []string{"link-pending", "classifier-pending", "terminal"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkModifyIncrementFixture(&events)
				fault := errors.New(kind)
				if kind == "link-pending" {
					fault = ErrWAPLinkPending
				}
				p.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return fault }
				p.IsPending = func(err error) bool { return kind == "classifier-pending" && errors.Is(err, fault) }
				p.IsTerminal = func(err error) bool { return kind == "terminal" && errors.Is(err, fault) }
				if err := LoadWAPLinkModifyPage(s, p); !errors.Is(err, fault) || s.ERROR.String() != "" || slices.Contains(events, "read:book_title") {
					t.Fatalf("error/events = %v/%v", err, events)
				}
			})
		}
	})
	t.Run("null-class-fault-before-query", func(t *testing.T) {
		var events []string
		s, p, values := wapLinkModifyIncrementFixture(&events)
		s.Class, values["action"] = nil, x("view")
		if err := LoadWAPLinkModifyPage(s, p); err != nil || slices.Contains(events, "query") || !slices.Contains(events, "catch:"+legacy.ErrCLRNullString.Error()) {
			t.Fatalf("error/events = %v/%v", err, events)
		}
	})
	t.Run("site-class-string-guards-and-returning-end", func(t *testing.T) {
		terminal := errors.New("Response.End terminal fixture")
		for _, which := range []string{"site", "class", "both-return"} {
			t.Run(which, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkModifyIncrementFixture(&events)
				if which != "class" {
					s.SiteID = x("01000")
				}
				if which != "site" {
					s.ClassID = x("08")
				}
				p.End = func() error {
					events = append(events, "end")
					if which == "both-return" {
						return nil
					}
					return terminal
				}
				p.IsTerminal = func(err error) bool { return errors.Is(err, terminal) }
				err := LoadWAPLinkModifyPage(s, p)
				if which == "both-return" {
					ends := 0
					for _, event := range events {
						if event == "end" {
							ends++
						}
					}
					if err != nil || s.INFO.String() != "OK" || ends != 2 {
						t.Fatalf("returning End changed control flow: %v/%v", err, events)
					}
				} else if !errors.Is(err, terminal) || slices.Contains(events, "read:book_title") || (which == "site" && slices.Contains(events, "number:8")) {
					t.Fatalf("terminal order = %v/%v", err, events)
				}
			})
		}
	})
	t.Run("missing-model-returning-tip-rhs-still-runs", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkModifyIncrementFixture(&events)
		p.GetModel = func(any, int64) (*WAPLinkModel, error) { events = append(events, "model"); return nil, nil }
		p.ShowTip = func(message, back legacy.Text) error {
			events = append(events, "tip")
			if message.String() != "\u4e0d\u5b58\u5728\uff0c\u6216\u5df2\u5220\u9664\uff01" || back.String() != "back" {
				t.Fatal("wrong missing-record tip")
			}
			return nil
		}
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book != nil || s.INFO.String() != "" {
			t.Fatalf("error/model/INFO = %v/%p/%q", err, s.Book, s.INFO.String())
		}
		wantTail := []string{"query", "tip", "catch:" + legacy.ErrCLRNullString.Error(), "read:book_title", "catch:" + legacy.ErrCLRNullString.Error()}
		if !slices.Equal(events[len(events)-len(wantTail):], wantTail) || slices.Contains(events, "read:book_author") {
			t.Fatalf("missing model boundary = %v", events)
		}
	})
	t.Run("each-setter-captures-receiver-before-request-reader", func(t *testing.T) {
		for _, key := range []string{"book_title", "book_author", "book_pub", "book_content"} {
			t.Run(key, func(t *testing.T) {
				var events []string
				s, p, values := wapLinkModifyIncrementFixture(&events)
				var old *WAPLinkModel
				replacement := &WAPLinkModel{Title: x("replacement-title"), Author: x("replacement-author"), Pub: x("replacement-pub"), Content: x("replacement-content")}
				read := p.RequestValue
				p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
					if k.String() == key {
						old, s.Book = s.Book, replacement
					}
					return read(k)
				}
				if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book != replacement || old == nil {
					t.Fatalf("receiver capture failed: %v", err)
				}
				get := func(b *WAPLinkModel) legacy.Text {
					switch key {
					case "book_title":
						return b.Title
					case "book_author":
						return b.Author
					case "book_pub":
						return b.Pub
					default:
						return b.Content
					}
				}
				if !slices.Equal(get(old), values[key]) || slices.Equal(get(replacement), values[key]) || replacement.MakerID != 9 {
					t.Fatal("RHS replacement received the already-captured setter")
				}
			})
		}
	})
	t.Run("maker-receiver-before-parse-and-before-trim", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkModifyIncrementFixture(&events)
		parse := p.ParseInt64
		var old *WAPLinkModel
		replacement := &WAPLinkModel{Title: x("replacement-title"), Content: x("replacement-content"), MakerID: 22}
		p.ParseInt64 = func(v legacy.Text) (int64, error) {
			if v.String() == "9" {
				old, s.Book = s.Book, replacement
			}
			return parse(v)
		}
		if err := LoadWAPLinkModifyPage(s, p); err != nil || old == nil || old.MakerID != 9 || replacement.MakerID != 22 || s.INFO.String() != "OK" {
			t.Fatalf("maker state/error = %v/%+v/%+v", err, old, replacement)
		}
		if slices.Index(events, "parse:9") >= slices.Index(events, "trim:replacement-title") {
			t.Fatalf("MakerID order = %v", events)
		}
	})
	t.Run("second-catch-retains-assigned-fields-before-write-failure", func(t *testing.T) {
		for _, stage := range []string{"book_author", "maker", "update", "update-terminal", "update-pending"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, values := wapLinkModifyIncrementFixture(&events)
				fault := errors.New("write fixture fault")
				switch stage {
				case "book_author":
					read := p.RequestValue
					p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
						if key.String() == stage {
							events = append(events, "read:"+stage)
							return nil, fault
						}
						return read(key)
					}
				case "maker":
					parse := p.ParseInt64
					p.ParseInt64 = func(value legacy.Text) (int64, error) {
						if value.String() == "9" {
							return 0, fault
						}
						return parse(value)
					}
				default:
					p.Update = func(any, *WAPLinkModel) (int64, error) { events = append(events, "update"); return 0, fault }
				}
				p.IsTerminal = func(err error) bool { return stage == "update-terminal" && errors.Is(err, fault) }
				p.IsPending = func(err error) bool { return stage == "update-pending" && errors.Is(err, fault) }
				err := LoadWAPLinkModifyPage(s, p)
				if stage == "update-terminal" || stage == "update-pending" {
					if !errors.Is(err, fault) || s.ERROR.String() != "" {
						t.Fatalf("terminal/pending = %v/%q", err, s.ERROR.String())
					}
				} else if err != nil || s.ERROR.String() != "fixture:write fixture fault" {
					t.Fatalf("ordinary second catch = %v/%q", err, s.ERROR.String())
				}
				if s.INFO.String() != "" || !slices.Equal(s.Book.Title, values["book_title"]) {
					t.Fatal("write failure discarded prior setter or manufactured OK")
				}
				if stage == "book_author" && (s.Book.Author.String() != "old-author" || slices.Contains(events, "read:book_pub")) {
					t.Fatal("failed RHS committed a setter or continued to later read")
				}
				if stage == "maker" && (s.Book.MakerID != 2 || slices.Contains(events, "trim: new title ")) {
					t.Fatal("failed MakerID parse committed or reached Trim")
				}
			})
		}
	})
	t.Run("validation-keeps-mutations-and-short-circuits", func(t *testing.T) {
		for _, key := range []string{"book_title", "book_content"} {
			t.Run(key, func(t *testing.T) {
				var events []string
				s, p, values := wapLinkModifyIncrementFixture(&events)
				values[key] = x(" \r\n\t")
				if err := LoadWAPLinkModifyPage(s, p); err != nil || s.INFO.String() != "NULL" || s.Book.MakerID != 9 || slices.Contains(events, "update") {
					t.Fatalf("error/state = %v/%q/%v", err, s.INFO.String(), events)
				}
				if !slices.Equal(s.Book.Title, values["book_title"]) || !slices.Equal(s.Book.Content, values["book_content"]) ||
					(key == "book_title" && slices.Contains(events, "trim: body[br]end ")) {
					t.Fatal("validation changed values or lost short circuit")
				}
			})
		}
	})
	t.Run("null-title-trim-fault-does-not-call-trim-seam", func(t *testing.T) {
		var events []string
		s, p, values := wapLinkModifyIncrementFixture(&events)
		values["book_title"] = nil
		p.Trim = func(legacy.Text) (legacy.Text, error) {
			t.Fatal("null Trim receiver reached callback")
			return nil, nil
		}
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.Book.MakerID != 9 || s.Book.Title != nil || s.ERROR.String() != "fixture:"+legacy.ErrCLRNullString.Error() {
			t.Fatalf("error/state = %v/%q", err, s.ERROR.String())
		}
	})
	t.Run("parse-before-null-bll-and-no-id-fallback", func(t *testing.T) {
		var events []string
		s, p, values := wapLinkModifyIncrementFixture(&events)
		values["id"], values["action"] = x("invalid"), x("view")
		p.NewLink = func(legacy.Text) (any, error) { events = append(events, "new"); var owner *int; return owner, nil }
		if err := LoadWAPLinkModifyPage(s, p); err != nil || s.ID.String() != "invalid" || slices.Contains(events, "model") {
			t.Fatalf("error/id/events = %v/%q/%v", err, s.ID.String(), events)
		}
		if slices.Index(events, "new") >= slices.Index(events, "parse:invalid") || s.ERROR.String() == "fixture:"+legacy.ErrCLRNullString.Error() {
			t.Fatalf("parameter parse did not precede receiver null: %v/%q", events, s.ERROR.String())
		}
	})
	t.Run("missing-dependency-and-exception-formatter-failure", func(t *testing.T) {
		for _, stage := range []string{"trim", "formatter-missing", "formatter-error"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkModifyIncrementFixture(&events)
				fault := errors.New("formatter fault")
				if stage == "trim" {
					p.Trim = nil
				} else {
					p.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return errors.New("ordinary") }
					p.ExceptionString = nil
					if stage == "formatter-error" {
						p.ExceptionString = func(error) (legacy.Text, error) { return nil, fault }
					}
				}
				err := LoadWAPLinkModifyPage(s, p)
				if stage == "formatter-error" {
					if !errors.Is(err, fault) {
						t.Fatalf("error = %v", err)
					}
				} else if !errors.Is(err, ErrWAPLinkPending) {
					t.Fatalf("error = %v", err)
				}
				if s.ERROR.String() != "" || s.INFO.String() != "" || slices.Contains(events, "update") {
					t.Fatal("pending/formatter error manufactured success or native ERROR")
				}
			})
		}
	})
}
