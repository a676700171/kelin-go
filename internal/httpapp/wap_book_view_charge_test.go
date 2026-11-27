package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookViewBodyBindsChargeOnSameFrameAndSavedOwners(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return text("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.CurrentPage, s.PageSize = 2, 4
	s.ShowPreNextTitle = text("0")
	s.ClassID, s.SiteID, s.UserID = text("42"), text("1000"), text("23")
	s.WML, s.Class = &auth.WAPWMLContext{}, auth.NewWAPClassModel()
	book := auth.NewWAPBBSModel()
	book.ID, book.BookClassID = 77, 42
	book.BookTitle, book.BookPub, book.BookContent = text("title"), text("23"), text("abcdefghij")
	bbs, user, ad := new(int), new(int), new(int)
	stop := errors.New("cache response boundary")
	calls, queries := 0, 0
	title := text("original navigation")
	p := f.bindBookViewBody(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS:       func(legacy.Text) (any, error) { return bbs, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		GetModel: func(owner any, id int64) (*auth.WAPBBSModel, error) {
			if owner != bbs {
				t.Fatal("detail model lost its BBS owner")
			}
			return book, nil
		},
		IsPending: func(err error) bool { return errors.Is(err, stop) },
		TitleAuthor: auth.WAPBookViewTitleAuthorSteps{
			NewUser:  func(legacy.Text) (any, error) { return user, nil },
			UserInfo: func(any, legacy.Text, legacy.Text) (any, error) { return auth.NewWAPUserModel(), nil },
			NewAd:    func(legacy.Text) (any, error) { return ad, nil },
			AdModel:  func(any, legacy.Text) (*auth.WAPAdShowModel, error) { return auth.NewWAPAdShowModel(), nil },
		},
		Navigation: auth.WAPBookViewNavigationSteps{
			GetPreNextTitle: func(owner any, ver, lang, link, site, class, id, order legacy.Text) (*legacy.Text, error) {
				queries++
				if owner != bbs || site.String() != "1000" || class.String() != "42" || order.String() != "desc" || s.PreNextTitle == &title {
					t.Fatal("navigation owner, arguments or store order changed")
				}
				return &title, nil
			},
			ReplyCache: auth.WAPBookViewReplyCacheSteps{
				OpenCache: func() (legacy.Text, error) {
					if s.PreNextTitle != &title || queries != 1 {
						t.Fatal("cache read preceded same-builder assignment")
					}
					return text("0"), nil
				},
				ReplyConstructor: func(frame *auth.WAPBookViewState, authorOwner, adOwner, bbsOwner any, instance legacy.Text) error {
					calls++
					if frame != s || frame.Book != book || authorOwner != user || adOwner != ad || bbsOwner != bbs || frame.Content.String() != "efgh" || frame.PreNextTitle != &title {
						t.Fatal("reply continuation lost paged content, frame or captured BLLs")
					}
					return stop
				},
			},
		},
	})
	if err := auth.LoadWAPBookViewBodyGate(s, p); err != stop || calls != 1 || queries != 1 {
		t.Fatal("charge response terminal was swallowed or duplicated", err, calls)
	}
}

func TestBookViewChargeBindingPreservesOriginalGuestAndPendingLeaves(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.UserID = text("0")
	p := f.bindBookViewCharge(context.Background(), s, new(int), nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{}, auth.WAPBookViewChargeSteps{})
	if p.Purchase != nil || p.Attachment == nil || p.PreNext == nil || p.CachePolicy == nil {
		t.Fatal("purchase was partially bound or attachment/navigation was not bound")
	}
	if err := p.PreNext(s, nil, nil, p.BBS, nil, nil, nil, nil, nil, nil, nil); !errors.Is(err, auth.ErrWAPBBSPreNextPending) {
		t.Fatal("missing navigation adapter fabricated a result", err)
	}
	if allowed, err := p.AllowUA(nil); !allowed || err != nil {
		t.Fatal(allowed, err)
	}
	if allowed, err := p.AllowIP(nil); !allowed || err != nil {
		t.Fatal(allowed, err)
	}
	if reply, err := p.HasReply(nil, text("0"), nil); reply || err != nil {
		t.Fatal(reply, err)
	}
	if _, err := p.HasReply(text("1000"), text("23"), text("101")); !errors.Is(err, auth.ErrWAPBBSAccessPending) {
		t.Fatal("unbound reply query became a permission decision", err)
	}
	if manager, err := p.CheckManagerLvl(text("04"), text("0")); manager || err != nil {
		t.Fatal(manager, err)
	}
	s.WAPLoadBodyState = auth.NewWAPHomepageState()
	s.UserID = text("23")
	if manager, err := p.CheckManagerLvl(text("04"), text("23")); !manager || err != nil {
		t.Fatal("manager retained the old frame or accessed user/password after explicit admin", manager, err)
	}
}

type bookViewReplyConnectionProbe struct {
	query func(int32, legacy.Text) (*auth.WAPBBSReplyDataset, error)
}

func (*bookViewReplyConnectionProbe) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, auth.ErrWAPToWMLPending
}

func (p *bookViewReplyConnectionProbe) QueryWAPBBSHasReply(_ context.Context, command int32, sql legacy.Text) (*auth.WAPBBSReplyDataset, error) {
	return p.query(command, sql)
}

func TestBookViewHasReplyRuntimeRetainsConnectionReadBeforeParse(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	calls := 0
	old := &bookViewReplyConnectionProbe{query: func(command int32, sql legacy.Text) (*auth.WAPBBSReplyDataset, error) {
		calls++
		if command != 1 || sql.String() != "select top 1 id from [wap_bbsre]  where devid='1000' and userid=23 and bookid=101" {
			t.Fatal("reply query changed original command/SQL", command, sql.String())
		}
		return auth.NewWAPCounterDataset(nil), nil
	}}
	next := &bookViewReplyConnectionProbe{query: func(int32, legacy.Text) (*auth.WAPBBSReplyDataset, error) {
		t.Fatal("reply query resolved connection again after Parse")
		return nil, nil
	}}
	if err := f.WAPCache.SetConnectionHandle(old); err != nil {
		t.Fatal(err)
	}
	p := f.WAPCache.BBSAccessSteps(context.Background())
	parses := 0
	p.ParseInt64 = func(value legacy.Text) (int64, error) {
		parses++
		if parses == 1 {
			if err := f.WAPCache.SetConnectionHandle(next); err != nil {
				t.Fatal(err)
			}
		}
		return legacy.ParseCLRInt64ZhCN(value)
	}
	if reply, err := auth.IsWAPBBSHasReply(text("1000"), text("23"), text("101"), p); reply || err != nil || parses != 2 || calls != 1 {
		t.Fatal("reply saved-owner or real dataset count path changed", reply, err, parses, calls)
	}
}
