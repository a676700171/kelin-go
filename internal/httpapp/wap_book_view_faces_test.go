package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookViewFaceRandom func(int, int) (int, error)

func (r bookViewFaceRandom) NextRange(min, max int) (int, error) { return r(min, max) }

func TestBookViewFacesBindingBothReplyPathsAndOriginalVisit(t *testing.T) {
	text := legacy.TextFromString
	for _, cached := range []bool{false, true} {
		t.Run(map[bool]string{false: "loaded", true: "cached"}[cached], func(t *testing.T) {
			f := runtimeWAPRender(t)
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.SiteID, s.ClassID, s.ID, s.SID = text("1000"), text("42"), text("101"), text("sid")
			s.HTTPStart, s.InstanceName = text("/"), text("saved instance")
			s.Class, s.Site, s.Book = auth.NewWAPClassModel(), auth.NewWAPUserModel(), auth.NewWAPBBSModel()
			s.Class.BBSFace, s.Class.BBSType = text("smile|cry_a.png|b.png"), text("label_first|second|last")
			s.Book.BookTitle = text("<title>")
			oldRandom := bookViewFaceRandom(func(int, int) (int, error) { t.Fatal("reused page Random"); return 0, nil })
			s.Random = oldRandom
			user, ad, bbs, reply := new(int), new(int), new(int), new(int)
			list := &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 9}}}
			queries, ticks, visits := 0, 0, 0
			var events []string
			f.TickCount = func() (int32, error) { ticks++; events = append(events, "tick"); return 1234, nil }
			if cached {
				if err := f.WAPCache.BBSRe.Load().Add(text("bbsRe1000101"), list); err != nil {
					t.Fatal(err)
				}
			}
			body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
				ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) { return text("1"), nil }},
				ReplyList: auth.WAPBookViewReplyListSteps{
					NewReply: func(instance legacy.Text) (any, error) {
						if cached || instance.String() != "saved instance" {
							t.Fatal("eager/changed reply constructor")
						}
						return reply, nil
					},
					GetListVo: func(owner any, _, _ int64, _, _, _ legacy.Text, _ int64, _ int32) (*auth.WAPBBSReplyList, error) {
						queries++
						events = append(events, "reply")
						if cached || owner != reply {
							t.Fatal("wrong saved reply owner")
						}
						if queries == 1 {
							return nil, nil
						}
						return list, nil
					},
				},
				Tail: auth.WAPBookViewTailSteps{
					NewVote: func(legacy.Text) (any, error) { t.Fatal("constructed vote for non-vote post"); return nil, nil },
					Next: func(frame *auth.WAPBookViewState, u, a, b any) error {
						if frame != s || u != user || a != ad || b != bbs || visits != 1 {
							t.Fatal("tail changed frame/owners/order")
						}
						events = append(events, "end")
						return nil
					},
				},
			}}
			base := auth.WAPHomepageSteps{}
			base.Page.Visit = func(message legacy.Text) error {
				visits++
				events = append(events, "visit")
				if message.String() != "正在浏览贴子:<a href=\"/bbs/book_view.aspx?siteid=1000&amp;classid=42&amp;id=101&amp;sid=[sid]\"><title></a>" || s.ReplyList != list || ticks != 1 {
					t.Fatal("Visit bytes/order/list identity changed", message.String())
				}
				return nil
			}
			p := f.bindBookViewCharge(context.Background(), s, bbs, nil, base, body, auth.WAPBookViewChargeSteps{})
			if ticks != 0 || queries != 0 || visits != 0 {
				t.Fatal("binding performed reached operations")
			}
			if err := p.CachePolicy(s, user, ad); err != nil {
				t.Fatal(err)
			}
			want := []string{"tick", "visit", "end"}
			if !cached {
				want = append([]string{"reply", "reply"}, want...)
			}
			if !reflect.DeepEqual(events, want) || len(s.Faces) != 2 || len(s.FaceImages) != 2 || s.ReplyShowInfo.String() == "last" || visits != 1 {
				t.Fatal("face/tail order or exclusive Random bound changed", events)
			}
		})
	}
}

func TestBookViewFacesBindingCatchPrefixAndMissingRandom(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "original-null-caught", true: "tick-pending-escapes"}[missing], func(t *testing.T) {
			f := runtimeWAPRender(t)
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.Class, s.Book = auth.NewWAPClassModel(), auth.NewWAPBBSModel()
			s.ReplyList = &auth.WAPBBSReplyList{}
			s.ReplyShowInfo = legacy.TextFromString("old")
			if missing {
				s.Class.BBSFace, s.Class.BBSType = legacy.TextFromString("a_a.png"), legacy.TextFromString("x_one|two")
			}
			f.TickCount = func() (int32, error) { return 0, legacy.ErrLegacyTickCountPending }
			visits, catches := 0, 0
			base := auth.WAPHomepageSteps{}
			base.Page.Visit = func(legacy.Text) error { visits++; return nil }
			body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("0"), nil }}}}
			p := f.bindBookViewCharge(context.Background(), s, nil, nil, base, body, auth.WAPBookViewChargeSteps{Observe: func(e *auth.WAPBookViewEvent) error {
				if e.Stage == "face-inner-catch" {
					catches++
				}
				return nil
			}})
			err := p.CachePolicy(s, nil, nil)
			if missing {
				if !errors.Is(err, auth.ErrWAPBookViewPending) || !errors.Is(err, legacy.ErrLegacyTickCountPending) || visits != 0 || catches != 0 || len(s.FaceImages) != 1 {
					t.Fatal("pending swallowed or prefix lost", err)
				}
			} else if err != nil || visits != 1 || catches != 1 || s.Faces != nil {
				t.Fatal("original face null catch changed", err, visits, catches)
			}
			if s.ReplyShowInfo.String() != "old" {
				t.Fatal("failed Random/face replaced previous choice")
			}
		})
	}
}

func TestBookViewFacesBindingPreservesExplicitContinuationsAndVote(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Class, s.Book = auth.NewWAPClassModel(), auth.NewWAPBBSModel()
	s.Class.BBSFace, s.Class.BBSType = text("a_a.png"), text("x_one|two")
	s.Book.IsVote, s.SiteID, s.ID, s.InstanceName = 1, text("1000"), text("101"), text("saved")
	s.ReplyList = &auth.WAPBBSReplyList{}
	vote := new(int)
	list := &auth.WAPBBSVoteList{}
	var events []string
	stop := errors.New("explicit boundary")
	base := auth.WAPHomepageSteps{}
	base.Page.Visit = func(legacy.Text) error { t.Fatal("overrode explicit Visit"); return nil }
	f.TickCount = func() (int32, error) { t.Fatal("overrode explicit Random"); return 0, nil }
	body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
		ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) { return text("0"), nil }},
		Faces: auth.WAPBookViewFaceSteps{NewRandom: func() (auth.WAPChromeRandom, error) {
			return bookViewFaceRandom(func(min, max int) (int, error) {
				if min != 0 || max != 1 {
					t.Fatal("wrong original range")
				}
				events = append(events, "random")
				return 0, nil
			}), nil
		}},
		Tail: auth.WAPBookViewTailSteps{
			NewVote: func(instance legacy.Text) (any, error) {
				if instance.String() != "saved" {
					t.Fatal("instance changed")
				}
				events = append(events, "ctor")
				return vote, nil
			},
			GetVoteListVo: func(owner any, size, index int32, where, fields, order legacy.Text, total int64, typ int32) (*auth.WAPBBSVoteList, error) {
				if owner != vote || size != 100 || index != 1 || where.String() != " siteid=1000 and id=101" || fields.String() != "*" || order.String() != "vid" || total != 100 || typ != 0 {
					t.Fatal("vote arguments changed")
				}
				events = append(events, "query")
				return list, nil
			},
			Visit: func(legacy.Text) error {
				if s.VoteList != list {
					t.Fatal("Visit preceded store")
				}
				events = append(events, "visit")
				return stop
			},
		},
	}}
	p := f.bindBookViewCharge(context.Background(), s, nil, nil, base, body, auth.WAPBookViewChargeSteps{})
	if err := p.CachePolicy(s, nil, nil); err != stop || !reflect.DeepEqual(events, []string{"random", "ctor", "query", "visit"}) {
		t.Fatal("override/order lost", err, events)
	}
	events = nil
	body.Navigation.Faces.Next = func(*auth.WAPBookViewState, any, any, any) error {
		events = append(events, "explicit-next")
		return stop
	}
	p = f.bindBookViewCharge(context.Background(), s, nil, nil, base, body, auth.WAPBookViewChargeSteps{})
	if err := p.CachePolicy(s, nil, nil); err != stop || !reflect.DeepEqual(events, []string{"random", "explicit-next"}) {
		t.Fatal("explicit face continuation replaced", err, events)
	}
}
