package auth

import (
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookModAddNormalWholeModel20261107(t *testing.T) {
	for _, manager := range []bool{false, true} {
		name := "author-nonmanager"
		if manager {
			name = "nonauthor-manager04"
		}
		t.Run(name, func(t *testing.T) {
			f := newBookModAddFixture(t)
			x := legacy.TextFromString
			f.manager = manager
			f.book.BookAuthor, f.book.ClassName, f.book.FreeRule = x("saved-author"), x("saved-class"), x("saved-free-rule")
			f.book.BookRe, f.book.BookClick, f.book.BookGood, f.book.BookTop, f.book.SysID = 11, 12, 13, 14, 15
			f.book.ReDate = legacy.CLRDateTimeValue{Ticks: 99}
			f.book.ReShow, f.book.Suport, f.book.Oppose, f.book.Topic, f.book.IsVote = 16, 17, 18, 19, 20
			f.book.SendMoney, f.book.HasMoney, f.book.IsDown, f.book.SmallType = 21, 22, 23, 24
			f.book.HangBiaoShi, f.book.FreeMoney, f.book.FreeLeftMoney = 25, 26, 27
			if manager {
				f.book.BookPub = x("42")
			}
			before := *f.book
			request := f.p.RequestValue
			f.p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				switch name.String() {
				case "book_author", "viewtype", "viewmoney", "sendmoney":
					t.Fatal("continued-post does not read this editable-field decoy", name)
				}
				return request(name)
			}
			get := f.p.GetModel
			f.p.GetModel = func(owner any, id int64) (*WAPBBSModel, error) {
				f.s.BLL = new(int)
				return get(owner, id)
			}
			var committed *WAPBBSModel
			update := f.p.Update
			f.p.Update = func(owner any, model *WAPBBSModel) error {
				if err := update(owner, model); err != nil {
					return err
				}
				copy := *model
				committed = &copy
				return nil
			}
			if err := LoadWAPBookModAddPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want, lowers := before, 2
			want.BookTitle = x("\uff3bT\uff3d\uff0f'&")
			want.BookContent = x("oldabc=[sid2];[/buy][br]newa&b=[sid2]")
			if manager {
				want.BookContent = x("OldABC=[SID];[/buy][br]NewA&B=[SID1]")
				lowers = 0
			}
			want.WhyLock = x("{member(ID23)\u6587\u5b57\u7eed\u8d3411-02 08:09}<br/>old|{}")
			if committed == nil || !reflect.DeepEqual(*committed, want) || !reflect.DeepEqual(*f.book, want) ||
				f.s.Book != f.book || f.writes != 1 || f.lowers != lowers ||
				!textEqual(f.s.BookContent, "NewA&B=[SID1]") || !textEqual(f.s.INFO, "OK") ||
				!textEqual(f.s.ERROR, "old-error") || len(f.caught) != 0 {
				t.Fatal("only original title/full-content/reason may change", f.book, committed, f.events)
			}
			login, password, lookup := slices.Index(f.events, "login"), slices.Index(f.events, "password"), slices.Index(f.events, "get-model")
			if login < 0 || password <= login || lookup <= password {
				t.Fatal("every append retains login/password before lookup", f.events)
			}
			if manager != slices.Contains(f.events, "manager04") {
				t.Fatal("nonauthor requires original manager04 gate", f.events)
			}
			// Existing fixture ClearCache/UpdateSQL callbacks fail if called.
			if f.events[len(f.events)-1] != "update" {
				t.Fatal("append must not add Mod's post-UPDATE cache clear", f.events)
			}
		})
	}
}

func TestWAPBookModAddNormalReadAndTerminalGates20261107(t *testing.T) {
	for _, action := range []string{"", "GoMod", "GOMOD"} {
		t.Run("read-"+action, func(t *testing.T) {
			f := newBookModAddFixture(t)
			before := *f.book
			f.values["action"] = legacy.TextFromString(action)
			if err := LoadWAPBookModAddPage(f.s, f.p); err != nil || f.writes != 0 ||
				!reflect.DeepEqual(before, *f.book) || slices.Contains(f.events, "request:book_content") {
				t.Fatal("only exact gomod appends", err, f.events)
			}
		})
	}
	for _, branch := range []string{"login", "password", "manager", "closed", "site", "class", "locked", "ended", "review"} {
		t.Run("deny-"+branch, func(t *testing.T) {
			f := newBookModAddFixture(t)
			f.p.End = func() error { return f.stop }
			switch branch {
			case "login":
				f.p.IsLogin = func(legacy.Text, legacy.Text) error { return f.stop }
			case "password":
				f.p.NeedPassWordToAdmin = func() error { return f.stop }
			case "manager":
				f.book.BookPub = legacy.TextFromString("42")
				f.p.CheckManager = func(level, admin, back legacy.Text) error {
					if !textEqual(level, "04") || !textEqual(admin, "admins") ||
						!textEqual(back, "bbs/book_view_admin.aspx?siteid=1000&amp;classid=18&amp;lpage=2&raw&amp;id= +17 ") {
						t.Fatal("manager04 original arguments", level, admin, back)
					}
					return f.stop
				}
			case "closed":
				f.rules("1", "", "2", "2")
				f.fail = "tip"
			case "site":
				f.book.UserID = 999
			case "class":
				f.book.BookClassID, f.fail = 777, "tip"
			case "locked":
				f.book.IsLock, f.fail = 1, "tip"
			case "ended":
				f.book.IsLock, f.fail = 2, "tip"
			case "review":
				f.book.IsCheck, f.fail = 1, "tip"
			}
			before := *f.book
			if err := LoadWAPBookModAddPage(f.s, f.p); err != f.stop || f.writes != 0 ||
				slices.Contains(f.events, "request:book_content") || slices.Contains(f.events, "update") ||
				len(f.caught) != 0 || !reflect.DeepEqual(before, *f.book) {
				t.Fatal("terminal original gate reached append", err, f.events, f.caught)
			}
		})
	}
}
