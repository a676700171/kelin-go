package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkAddFixture struct {
	s      *WAPLinkAddState
	p      WAPLinkAddSteps
	values map[string]legacy.Text
	prior  any
	events []string
	visits []string
	writes int
}

func newLinkAddFixture(t *testing.T) *linkAddFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &linkAddFixture{s: NewWAPLinkAddState(x("link-owner"), x("7")), values: map[string]legacy.Text{
		"action": x("gomod"), "page": x("3"), "toclassid": x("42"), "num": x(""),
		"book_title": x("  title  "), "book_content": x(" content "), "book_pub": x("EXAMPLE.test:8080"),
	}}
	f.s.SiteID, f.s.UserID, f.s.ClassID, f.s.HTTPStart = x("1000"), x("1001"), x("41"), x("http://local/")
	f.s.Class, f.s.User, f.s.Nickname = &WAPClassModel{SmallImg: x("page||links|unused")}, &struct{}{}, x("stale nickname")
	f.p = WAPLinkAddSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+key.String())
			return f.values[key.String()], nil
		},
		NewClasses: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-classes:"+instance.String())
			return "classes-owner", nil
		},
		Classes: func(owner any, site int64, path legacy.Text) (*WAPClassList, error) {
			if owner != "classes-owner" || site != 1000 || path.String() != "link/index.aspx" {
				t.Fatal(owner, site, path)
			}
			f.events = append(f.events, "classes")
			return nil, nil
		},
		NewLink: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-link:"+instance.String())
			return "link-owner", nil
		},
		ModelText: func(owner any, key string) (legacy.Text, error) {
			if owner != f.s.User || key != "nickname" {
				t.Fatal(owner, key)
			}
			f.events = append(f.events, "nickname")
			return x("fresh nickname"), nil
		},
		SessionGet: func(key legacy.Text) (any, error) {
			f.events = append(f.events, "session-get:"+key.String())
			return f.prior, nil
		},
		SessionSet: func(key, value legacy.Text) error {
			f.events = append(f.events, "session-set:"+key.String())
			f.prior = slices.Clone(value)
			return nil
		},
		CheckIPTime: func(delay int64) (bool, error) {
			f.events = append(f.events, fmt.Sprintf("delay:%d", delay))
			return false, nil
		},
		IsLockUser: func(site, user, class legacy.Text) (int64, error) {
			f.events = append(f.events, "lock:"+site.String()+":"+user.String()+":"+class.String())
			return -1, nil
		},
		// These unit callbacks check wiring/order only, not CLR cultural data.
		StartsWith: func(source, prefix legacy.Text) (bool, error) {
			f.events = append(f.events, "starts:"+source.String()+":"+prefix.String())
			if source == nil {
				return false, legacy.ErrCLRNullString
			}
			return false, nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.events = append(f.events, "now")
			return legacy.CLRDateTimeValue{Ticks: 1234, Kind: 2}, nil
		},
		Insert: func(owner any, model *WAPLinkModel) (int32, error) {
			if owner != "link-owner" || model != f.s.Model {
				t.Fatal(owner, model)
			}
			f.events = append(f.events, "insert")
			f.writes++
			return 9, nil
		},
		Host: func() (legacy.Text, error) { f.events = append(f.events, "host"); return x("local.test:8080"), nil },
		ExceptionText: func(err error) (legacy.Text, error) {
			f.events = append(f.events, "exception:"+err.Error())
			return x("caught original exception"), nil
		},
		Visit: func(value legacy.Text) error {
			f.events = append(f.events, "visit")
			f.visits = append(f.visits, value.String())
			return nil
		},
	}
	return f
}

func loadLinkAddFixture(t *testing.T, f *linkAddFixture) {
	t.Helper()
	if err := LoadWAPLinkAddPage(f.s, f.p); err != nil {
		t.Fatal(err, f.events)
	}
}

func TestWAPLinkAddIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("guest-get-default-visit-zero-model", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["action"], f.values["toclassid"], f.s.UserID = x(""), x(""), x("0")
		loadLinkAddFixture(t, f)
		want := []string{"request:action", "request:page", "request:toclassid", "request:num", "new-classes:link-owner", "classes", "visit"}
		if !reflect.DeepEqual(f.events, want) || f.s.Model.Title != nil || f.s.AddedID != 0 || f.s.ID.String() != "" || f.s.Pub.String() != "http://" || f.s.ToClassID.String() != "41" || f.s.Classes != nil || f.visits[0] != "\u52a0\u5165\u4e86\u7f51\u7ad9:<a href=\"http://local/link/book_view.aspx?siteid=1000&amp;classid=41&amp;id=0&amp;sid=[sid]\"></a>" {
			t.Fatal(f.s, f.events, f.visits)
		}
	})
	t.Run("prelude-error-keeps-earlier-assignment-uncaught", func(t *testing.T) {
		f := newLinkAddFixture(t)
		failure := errors.New("page getter failed")
		original := f.p.RequestValue
		f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "page" {
				return nil, failure
			}
			return original(key)
		}
		if err := LoadWAPLinkAddPage(f.s, f.p); err != failure || f.s.Action.String() != "gomod" || f.s.Page.String() != "" || f.s.Model != nil || len(f.visits) != 0 || len(f.events) != 1 {
			t.Fatal(err, f.s, f.events)
		}
	})
	t.Run("num-independent-read-and-case-sensitive-action", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["action"] = x("GOMOD")
		original, n := f.p.RequestValue, 0
		f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "num" {
				n++
				if n == 1 {
					return x("not parsed"), nil
				}
				return x("-2"), nil
			}
			return original(key)
		}
		loadLinkAddFixture(t, f)
		if n != 2 || f.s.Num != -2 || f.writes != 0 || len(f.visits) != 1 || slices.Contains(f.events, "new-link:link-owner") {
			t.Fatal(n, f.s, f.events)
		}
	})
	t.Run("class-construction-before-site-parse-outside-catch", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.s.SiteID = x("bad")
		if err := LoadWAPLinkAddPage(f.s, f.p); !errors.Is(err, legacy.ErrCLRFormat) || f.events[len(f.events)-1] != "new-classes:link-owner" || f.s.Model != nil || len(f.visits) != 0 {
			t.Fatal(err, f.events)
		}
	})
	t.Run("short-title-skips-null-content-trim", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["book_title"], f.values["book_content"] = x(" x "), nil
		loadLinkAddFixture(t, f)
		if f.s.INFO.String() != "NULL" || f.s.ERROR.String() != "" || f.writes != 0 || slices.Contains(f.events, "session-get:content") || len(f.visits) != 1 {
			t.Fatal(f.s, f.events)
		}
	})
	t.Run("utf16-two-unit-title-and-ordinal-session", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["book_title"] = legacy.Text{0xd83d, 0xde00}
		f.prior = &struct{ String string }{String: f.values["book_title"].String()}
		loadLinkAddFixture(t, f)
		if f.writes != 1 || f.s.INFO.String() != "OK" {
			t.Fatal(f.s, f.events)
		}
		next := newLinkAddFixture(t)
		next.prior, next.values["book_title"] = f.prior, slices.Clone(f.values["book_title"])
		loadLinkAddFixture(t, next)
		if next.s.INFO.String() != "REPEAT" || next.writes != 0 || slices.Contains(next.events, "delay:7") || next.s.Model.Title != nil {
			t.Fatal(next.s, next.events)
		}
	})
	t.Run("waiting-and-lock-reject-before-session-set", func(t *testing.T) {
		for _, locked := range []bool{false, true} {
			f := newLinkAddFixture(t)
			if locked {
				f.p.IsLockUser = func(_, _, _ legacy.Text) (int64, error) { f.events = append(f.events, "locked"); return 0, nil }
			} else {
				f.p.CheckIPTime = func(delay int64) (bool, error) { f.events = append(f.events, "waiting"); return delay == 7, nil }
			}
			loadLinkAddFixture(t, f)
			want := "WAITING"
			if locked {
				want = "LOCK"
			}
			if f.s.INFO.String() != want || f.prior != nil || f.writes != 0 || len(f.visits) != 1 || slices.Contains(f.events, "session-set:content") {
				t.Fatal(f.s, f.events)
			}
		}
	})
	t.Run("success-exact-order-raw-fields-and-host-port", func(t *testing.T) {
		f := newLinkAddFixture(t)
		loadLinkAddFixture(t, f)
		want := []string{"request:action", "request:page", "request:toclassid", "request:num", "new-classes:link-owner", "classes", "new-link:link-owner", "request:book_title", "request:book_content", "request:book_pub", "session-get:content", "delay:7", "lock:1000:1001:41", "session-set:content", "nickname", "starts:EXAMPLE.test:8080:http", "now", "insert", "host", "visit"}
		m := f.s.Model
		if !reflect.DeepEqual(f.events, want) || f.s.INFO.String() != "OK" || f.s.AutoCheck.String() != "1" || f.s.ShowPage.String() != "page" || f.s.ShowLink.String() != "links" || m.ClassID != 42 || m.UserID != 1000 || m.MakerID != 1001 || m.Hidden != 1 || m.Re != 0 || m.Click != 0 || m.Good != 0 || m.Top != 0 || m.SmallType != 0 || m.HangBiaoShi != 0 || m.LastTime != (legacy.CLRDateTimeValue{}) || m.Author.String() != "fresh nickname" || m.Title.String() != "  title  " || m.Content.String() != " content " || m.Pub.String() != "http://EXAMPLE.test:8080" || m.BookDate.Ticks != 1234 || f.s.ToMyLink.String() != "http://local.test:8080/link/gourl.aspx?id=1000_9" || f.s.ID.String() != "" {
			t.Fatal(f.s, f.events)
		}
	})
	t.Run("configured-html-detail-and-return-paths", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.s.LinkPaths = WAPLinkPagePaths{View: "/link/book_view.html", Return: "/link/gourl.html"}
		loadLinkAddFixture(t, f)
		if f.s.INFO.String() != "OK" || f.s.ToMyLink.String() != "http://local.test:8080/link/gourl.html?id=1000_9" ||
			!strings.Contains(f.visits[0], "href=\"/link/book_view.html?siteid=1000&amp;classid=42&amp;id=9&amp;sid=[sid]\"") {
			t.Fatal(f.s, f.visits)
		}
	})
	t.Run("culture-starts-result-no-url-normalization", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["book_pub"] = x("https://raw.test/A?b=1")
		f.s.Class.SmallImg = x("|0|")
		f.p.StartsWith = func(value, prefix legacy.Text) (bool, error) {
			if value.String() != "https://raw.test/A?b=1" || prefix.String() != "http" {
				t.Fatal(value, prefix)
			}
			return true, nil
		}
		loadLinkAddFixture(t, f)
		if f.s.Model.Hidden != 0 || f.s.Model.Pub.String() != "https://raw.test/A?b=1" {
			t.Fatal(f.s)
		}
	})
	t.Run("session-retained-after-target-parse-error", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["toclassid"] = x("bad")
		loadLinkAddFixture(t, f)
		if f.prior == nil || f.s.Model.Title != nil || f.s.ERROR.String() != "caught original exception" || f.writes != 0 || len(f.visits) != 1 {
			t.Fatal(f.s, f.events)
		}
		next := newLinkAddFixture(t)
		next.prior = f.prior
		loadLinkAddFixture(t, next)
		if next.s.INFO.String() != "REPEAT" || next.writes != 0 || slices.Contains(next.events, "delay:7") {
			t.Fatal(next.s, next.events)
		}
	})
	t.Run("field-get-error-preserves-only-assigned-prefix", func(t *testing.T) {
		f := newLinkAddFixture(t)
		original := f.p.RequestValue
		f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "book_content" {
				return nil, errors.New("content getter")
			}
			return original(key)
		}
		loadLinkAddFixture(t, f)
		if f.s.Title.String() != "  title  " || f.s.Content.String() != "" || f.s.Pub.String() != "http://" || f.prior != nil || len(f.visits) != 1 {
			t.Fatal(f.s, f.events)
		}
	})
	t.Run("insert-error-does-not-reset-session-or-model", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.p.Insert = func(_ any, _ *WAPLinkModel) (int32, error) { f.writes++; return 0, legacy.ErrCLROverflow }
		loadLinkAddFixture(t, f)
		if f.prior == nil || f.s.AddedID != 0 || f.s.INFO.String() != "" || f.s.Model.Hidden != 1 || f.s.Model.Title.String() != "  title  " || slices.Contains(f.events, "host") || f.writes != 1 || len(f.visits) != 1 {
			t.Fatal(f.s, f.events)
		}
	})
	t.Run("host-error-after-insert-keeps-ok-and-visit-id", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.p.Host = func() (legacy.Text, error) { return nil, errors.New("host getter") }
		loadLinkAddFixture(t, f)
		if f.s.INFO.String() != "OK" || f.s.AddedID != 9 || f.s.ToMyLink.String() != "" || f.writes != 1 || len(f.visits) != 1 || !strings.Contains(f.visits[0], "&amp;id=9&amp;sid=[sid]") {
			t.Fatal(f.s, f.visits)
		}
	})
	t.Run("visit-error-is-not-in-submit-catch", func(t *testing.T) {
		f := newLinkAddFixture(t)
		failure := errors.New("visit failure")
		f.p.Visit = func(_ legacy.Text) error { return failure }
		if err := LoadWAPLinkAddPage(f.s, f.p); err != failure || f.s.INFO.String() != "OK" || f.s.ERROR.String() != "" || f.writes != 1 {
			t.Fatal(err, f.s, f.events)
		}
	})
	t.Run("missing-exception-adapter-stays-pending", func(t *testing.T) {
		f := newLinkAddFixture(t)
		f.values["book_title"] = nil
		f.p.ExceptionText = nil
		if err := LoadWAPLinkAddPage(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || len(f.visits) != 0 || f.s.ERROR.String() != "" {
			t.Fatal(err, f.s, f.events)
		}
	})
}
