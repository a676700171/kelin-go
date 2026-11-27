package auth

import (
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookModNormalSavedModelAndCommit20261107(t *testing.T) {
	for _, branch := range []string{"author", "manager", "cache-failure"} {
		t.Run(branch, func(t *testing.T) {
			f := newBookModFixture(t)
			x := legacy.TextFromString
			f.book.BookAuthor, f.book.ClassName, f.book.FreeRule = x("saved-author"), x("saved-class"), x("saved-free-rule")
			f.book.BookRe, f.book.BookGood, f.book.BookTop, f.book.SysID = 13, 14, 15, 16
			f.book.ReDate = legacy.CLRDateTimeValue{Ticks: 99}
			f.book.ReShow, f.book.Suport, f.book.Oppose, f.book.Topic, f.book.IsVote = 17, 18, 19, 20, 21
			f.book.SendMoney, f.book.HasMoney, f.book.IsDown, f.book.SmallType = 22, 23, 24, 25
			f.book.HangBiaoShi, f.book.FreeMoney, f.book.FreeLeftMoney = 26, 27, 28
			if branch == "manager" {
				f.book.BookPub = x("42")
			}
			before := *f.book
			f.values["book_author"] = x("must-not-be-read")
			request := f.p.RequestValue
			f.p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "book_author" {
					t.Fatal("original modification does not read author form field")
				}
				return request(name)
			}
			// A later Main owner must not replace the saved BBS used by GetModel.
			get := f.p.GetModel
			f.p.GetModel = func(owner any, id int64) (*WAPBBSModel, error) {
				f.s.BLL = new(int)
				return get(owner, id)
			}
			var committed *WAPBBSModel
			update := f.p.Update
			f.p.Update = func(owner any, model *WAPBBSModel) error {
				if owner == f.s.BLL {
					t.Fatal("Update used the later Main owner")
				}
				if err := update(owner, model); err != nil {
					return err
				}
				copy := *model
				committed = &copy
				return nil
			}
			cache, cacheCalls := f.p.ClearCache, 0
			f.p.ClearCache = func(key legacy.Text) error {
				cacheCalls++
				if committed == nil || f.writes != 1 {
					t.Fatal("cache clear preceded Update")
				}
				if err := cache(key); err != nil {
					return err
				}
				if branch == "cache-failure" {
					return f.stop
				}
				return nil
			}
			if err := LoadWAPBookModPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := before
			want.BookTitle, want.BookContent = x("\uff3bT\uff3d\uff0f'&"), x("A&amp;B")
			want.ViewType, want.ViewMoney = 0, 7
			want.WhyLock = x("{member(ID23)\u4fee\u6539\u6b64\u8d3411-02 08:09}<br/>old|{}")
			if committed == nil || !reflect.DeepEqual(*committed, want) ||
				!reflect.DeepEqual(*f.book, want) || f.s.Book != f.book || f.writes != 1 || cacheCalls != 1 {
				t.Fatal("only original five edit fields may change", f.snapshot(), committed, want)
			}
			if branch == "manager" {
				if !slices.Contains(f.events, "manager") || slices.Contains(f.events, "login") || slices.Contains(f.events, "password") {
					t.Fatal("manager04 owns its original gates", f.events)
				}
			} else if !slices.Contains(f.events, "login") || !slices.Contains(f.events, "password") || slices.Contains(f.events, "manager") {
				t.Fatal("author must retain both original gates", f.events)
			}
			if branch == "cache-failure" {
				if !textEqual(f.s.INFO, "initial-info") || !textEqual(f.s.ERROR, "raw-exception") ||
					!reflect.DeepEqual(f.catch, []error{f.stop}) {
					t.Fatal("post-Update cache failure must not roll back or report OK", f.snapshot(), f.catch)
				}
			} else if !textEqual(f.s.INFO, "OK") || !textEqual(f.s.ERROR, "initial-error") || len(f.catch) != 0 {
				t.Fatal("INFO must become OK only after cache", f.snapshot(), f.catch)
			}
		})
	}
}

func TestWAPBookModNormalReadAndTerminalGates20261107(t *testing.T) {
	for _, action := range []string{"", "GoMod", "GOMOD"} {
		t.Run("read-"+action, func(t *testing.T) {
			f := newBookModFixture(t)
			before := *f.book
			f.values["action"] = legacy.TextFromString(action)
			if err := LoadWAPBookModPage(f.s, f.p); err != nil || f.writes != 0 ||
				!reflect.DeepEqual(*f.book, before) || slices.Contains(f.events, "request:book_title") {
				t.Fatal("only exact gomod submits", err, f.events)
			}
		})
	}
	for _, branch := range []string{"author-password", "manager", "site", "class", "locked", "ended", "review"} {
		t.Run("deny-"+branch, func(t *testing.T) {
			f := newBookModFixture(t)
			f.p.End = func() error { return f.stop }
			tip := f.p.ShowTip
			f.p.ShowTip = func(message, back legacy.Text) error {
				if err := tip(message, back); err != nil {
					return err
				}
				return f.stop
			}
			switch branch {
			case "author-password":
				f.p.NeedPassWordToAdmin = func() error { return f.stop }
			case "manager":
				f.book.BookPub = legacy.TextFromString("42")
				f.p.CheckManager = func(level, admin, back legacy.Text) error {
					if !textEqual(level, "04") || !textEqual(admin, "admins") ||
						!textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid=18&amp;lpage=2&raw&amp;id= +17 ") {
						t.Fatal("original manager arguments", level, admin, back)
					}
					return f.stop
				}
			case "site":
				f.book.UserID = 999
			case "class":
				f.book.BookClassID = 777
			case "locked":
				f.book.IsLock = 1
			case "ended":
				f.book.IsLock = 2
			case "review":
				f.book.IsCheck = 1
			}
			before := *f.book
			if err := LoadWAPBookModPage(f.s, f.p); err != f.stop || f.writes != 0 ||
				slices.Contains(f.events, "request:book_title") || slices.Contains(f.events, "update") ||
				slices.Contains(f.events, "cache") || len(f.catch) != 0 || !reflect.DeepEqual(*f.book, before) {
				t.Fatal("terminal original gate reached edit writes", err, f.events, f.catch)
			}
		})
	}
}
