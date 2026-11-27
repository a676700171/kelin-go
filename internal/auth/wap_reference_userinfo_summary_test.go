package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type referenceUserInfoSummaryFixture struct {
	t       *testing.T
	s       *WAPReferenceUserInfoState
	p       WAPReferenceUserInfoSummarySteps
	events  []string
	fail    string
	stop    error
	queries []WAPReferenceUserInfoListQuery
	saved   *WAPReferenceUserInfoSummary
	now     time.Time
}

func newReferenceUserInfoSummaryFixture(t *testing.T) *referenceUserInfoSummaryFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPReferenceUserInfoState(func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "InstanceName" {
			t.Fatalf("config key %q", key.String())
		}
		return x("saved-provider"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.ClassID, s.HTTPStart = x("0042"), x("https://example.invalid/")
	f := &referenceUserInfoSummaryFixture{t: t, s: s, stop: errors.New("summary-stop"), now: time.Date(2026, 11, 9, 1, 2, 3, 123000000, time.UTC)}
	event := func(name string) error {
		f.events = append(f.events, name)
		if f.fail == name {
			return f.stop
		}
		return nil
	}
	const key = "bbs_userinfo_public_summary:1000:2000:0042:https://example.invalid/"
	f.p = WAPReferenceUserInfoSummarySteps{
		CacheGet: func(got legacy.Text) (any, error) {
			if got.String() != key {
				t.Fatalf("cache key %q", got.String())
			}
			return nil, event("cache-get")
		},
		NewBLL: func(kind string, instance legacy.Text) (any, error) {
			if instance.String() != "saved-provider" {
				t.Fatalf("constructor provider %q", instance.String())
			}
			return kind, event("new:" + kind)
		},
		List: func(owner any, q WAPReferenceUserInfoListQuery) ([]WAPReferenceUserInfoItem, error) {
			kind := owner.(string)
			f.queries = append(f.queries, q)
			if err := event("list:" + kind); err != nil {
				return nil, err
			}
			switch kind {
			case "wap_log":
				return nil, nil
			case "wap_rizhi":
				return []WAPReferenceUserInfoItem{}, nil
			case "wap_album":
				return []WAPReferenceUserInfoItem{{ID: 9, Image: x("image.jpg")}}, nil
			case "wap2_userGuessBook":
				return []WAPReferenceUserInfoItem{{ID: 10, Content: legacy.Text{0xd800, 'x'}}}, nil
			default:
				t.Fatalf("unexpected list kind %q", kind)
				return nil, nil
			}
		},
		Count: func(owner any, where legacy.Text) (int64, error) {
			kind := owner.(string)
			var count int64
			var want string
			switch kind {
			case "wap_rizhi":
				count, want = 0, "ischeck=0 and ishidden=0 and book_type=0 and userid=1000 and makerid=2000"
			case "wap_album":
				count, want = 17, " ischeck=0 and ishidden=0  and userid=1000 and makerid=2000"
			case "wap2_userGuessBook":
				count, want = 25, " ischeck=0 and siteid=1000 and userid=2000"
			case "wap_friends":
				count, want = 123, "siteid=1000 and friendtype=0 and frienduserid=2000"
			default:
				t.Fatalf("unexpected count kind %q", kind)
			}
			if !slices.Equal(where, x(want)) {
				t.Fatalf("%s condition %q; want %q", kind, where.String(), want)
			}
			return count, event("count:" + kind)
		},
		ClanHTML: func() (legacy.Text, error) { return x("<a>clan</a><br/>"), event("clan") },
		UTCNow:   func() (time.Time, error) { return f.now, event("utc-now") },
		CacheInsert: func(got legacy.Text, value *WAPReferenceUserInfoSummary, expires time.Time) error {
			if got.String() != key || expires != f.now.Add(30*time.Second) {
				t.Fatalf("cache insert key/time = %q/%v", got.String(), expires)
			}
			if f.s.Summary == value {
				t.Fatal("page received entry before successful Cache.Insert")
			}
			if err := event("cache-insert"); err != nil {
				return err
			}
			f.saved = value
			return nil
		},
	}
	return f
}

func referenceUserInfoSummaryEvents() []string {
	return []string{"cache-get", "new:wap_log", "new:wap_rizhi", "new:wap_album", "new:wap2_userGuessBook", "new:wap_friends", "list:wap_log", "count:wap_rizhi", "list:wap_rizhi", "count:wap_album", "list:wap_album", "count:wap2_userGuessBook", "list:wap2_userGuessBook", "count:wap_friends", "clan", "utc-now", "cache-insert"}
}

func TestWAPReferenceUserInfoSummaryOriginalOrderQueriesAndIdentity(t *testing.T) {
	f := newReferenceUserInfoSummaryFixture(t)
	if err := LoadWAPReferenceUserInfoSummary(f.s, 1000, 2000, f.p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.events, referenceUserInfoSummaryEvents()) {
		t.Fatalf("events %v", f.events)
	}
	if f.saved == nil || f.s.Summary != f.saved {
		t.Fatal("Cache.Insert and ApplyPublicSummary did not share the entry")
	}
	x := legacy.TextFromString
	want := []WAPReferenceUserInfoListQuery{
		{Size: 3, Page: 1, Total: 3, Where: x("  siteid=1000 and oper_userid=2000 and oper_type=1"), Fields: x("*"), Order: x("id"), Direction: 1},
		{Size: 3, Page: 1, Total: 0, Where: x("ischeck=0 and ishidden=0 and book_type=0 and userid=1000 and makerid=2000"), Fields: x("*"), Order: x("id"), Direction: 1},
		{Size: 4, Page: 1, Total: 17, Where: x(" ischeck=0 and ishidden=0  and userid=1000 and makerid=2000"), Fields: x("*"), Order: x("id"), Direction: 1},
		{Size: 3, Page: 1, Total: 25, Where: x(" ischeck=0 and siteid=1000 and userid=2000"), Fields: x("*"), Order: x("id"), Direction: 1},
	}
	if !reflect.DeepEqual(f.queries, want) {
		t.Fatalf("queries %#v; want %#v", f.queries, want)
	}
	s := f.s.Summary
	if s.Logs != nil || s.Rizhi == nil || len(s.Rizhi) != 0 || s.RizhiCount != 0 || s.AlbumCount != 17 || s.GuessBookCount != 25 || s.Fans != 123 || s.ShowClan.String() != "<a>clan</a><br/>" {
		t.Fatalf("summary %#v", s)
	}
	if len(s.Album) != 1 || s.Album[0].ID != 9 || len(s.Guestbook) != 1 || !slices.Equal(s.Guestbook[0].Content, legacy.Text{0xd800, 'x'}) {
		t.Fatal("summary normalized lists or UTF16 cells")
	}
}

func TestWAPReferenceUserInfoSummaryFailurePrefixesDoNotPublishPartialEntry(t *testing.T) {
	all := referenceUserInfoSummaryEvents()
	for n, stage := range all {
		t.Run(stage, func(t *testing.T) {
			f := newReferenceUserInfoSummaryFixture(t)
			old := &WAPReferenceUserInfoSummary{Fans: 999}
			f.s.Summary, f.fail = old, stage
			err := LoadWAPReferenceUserInfoSummary(f.s, 1000, 2000, f.p)
			if err != f.stop || !slices.Equal(f.events, all[:n+1]) || f.saved != nil || f.s.Summary != old {
				t.Fatalf("failure %v events=%v saved=%p page=%p", err, f.events, f.saved, f.s.Summary)
			}
		})
	}
}

func TestWAPReferenceUserInfoSummaryCacheHitUsesOnlyTypedPublicEntry(t *testing.T) {
	entry := &WAPReferenceUserInfoSummary{Logs: []WAPReferenceUserInfoItem{}, Fans: 73}
	for _, tc := range []struct {
		name  string
		value any
		hit   bool
	}{{"typed", entry, true}, {"nil", nil, false}, {"typed-nil", (*WAPReferenceUserInfoSummary)(nil), false}, {"value-not-reference", *entry, false}, {"wrong-type", "cached", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReferenceUserInfoSummaryFixture(t)
			f.p.CacheGet = func(legacy.Text) (any, error) {
				f.events = append(f.events, "cache-get")
				return tc.value, nil
			}
			if tc.hit {
				f.p.NewBLL, f.p.List, f.p.Count, f.p.ClanHTML, f.p.UTCNow, f.p.CacheInsert = nil, nil, nil, nil, nil, nil
			}
			if err := LoadWAPReferenceUserInfoSummary(f.s, 1000, 2000, f.p); err != nil {
				t.Fatal(err)
			}
			if tc.hit {
				if !slices.Equal(f.events, []string{"cache-get"}) || f.s.Summary != entry || f.s.Summary.Logs == nil {
					t.Fatal("cache hit copied, queried or normalized the entry", f.events)
				}
			} else if !slices.Equal(f.events, referenceUserInfoSummaryEvents()) || f.saved == nil {
				t.Fatal("wrong cache object was reused", f.events)
			}
		})
	}
}

func TestWAPReferenceUserInfoSummaryKeyScopeAndNoViewerLeak(t *testing.T) {
	x := legacy.TextFromString
	f := newReferenceUserInfoSummaryFixture(t)
	for _, tc := range []struct {
		name, class, host, viewer, want string
		site, target                    int64
	}{
		{"default", "0042", "https://example.invalid/", "0", "bbs_userinfo_public_summary:1000:2000:0042:https://example.invalid/", 1000, 2000},
		{"other-viewer", "0042", "https://example.invalid/", "3000", "bbs_userinfo_public_summary:1000:2000:0042:https://example.invalid/", 1000, 2000},
		{"other-site", "0042", "https://example.invalid/", "0", "bbs_userinfo_public_summary:1001:2000:0042:https://example.invalid/", 1001, 2000},
		{"other-target", "0042", "https://example.invalid/", "0", "bbs_userinfo_public_summary:1000:2001:0042:https://example.invalid/", 1000, 2001},
		{"raw-class", "42", "https://example.invalid/", "0", "bbs_userinfo_public_summary:1000:2000:42:https://example.invalid/", 1000, 2000},
		{"raw-host", "0042", "HTTPS://EXAMPLE.invalid", "0", "bbs_userinfo_public_summary:1000:2000:0042:HTTPS://EXAMPLE.invalid", 1000, 2000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.s.ClassID, f.s.HTTPStart, f.s.UserID = x(tc.class), x(tc.host), x(tc.viewer)
			got, err := WAPReferenceUserInfoSummaryKey(f.s, tc.site, tc.target)
			if err != nil || !slices.Equal(got, x(tc.want)) {
				t.Fatalf("key %q, %v", got.String(), err)
			}
		})
	}
	// Public cache objects have no target account, permission, session or token.
	typ := reflect.TypeFor[WAPReferenceUserInfoSummary]()
	wantFields := []string{"Logs", "Rizhi", "Album", "Guestbook", "RizhiCount", "AlbumCount", "GuessBookCount", "Fans", "ShowClan"}
	var gotFields []string
	for n := 0; n < typ.NumField(); n++ {
		gotFields = append(gotFields, typ.Field(n).Name)
	}
	if !slices.Equal(gotFields, wantFields) {
		t.Fatalf("cache field contract %v", gotFields)
	}
	for _, state := range []*WAPReferenceUserInfoState{nil, {}} {
		if _, err := WAPReferenceUserInfoSummaryKey(state, 1, 2); err != legacy.ErrCLRNullString {
			t.Fatalf("nil key error %v", err)
		}
		if err := LoadWAPReferenceUserInfoSummary(state, 1, 2, WAPReferenceUserInfoSummarySteps{}); err != legacy.ErrCLRNullString {
			t.Fatalf("nil load error %v", err)
		}
	}
}

func TestWAPReferenceUserInfoSummaryMissingDependenciesAndUnchangedTotals(t *testing.T) {
	for _, dep := range []string{"CacheGet", "NewBLL", "List", "Count", "ClanHTML", "UTCNow", "CacheInsert"} {
		t.Run(dep, func(t *testing.T) {
			f := newReferenceUserInfoSummaryFixture(t)
			field := reflect.ValueOf(&f.p).Elem().FieldByName(dep)
			field.Set(reflect.Zero(field.Type()))
			if err := LoadWAPReferenceUserInfoSummary(f.s, 1000, 2000, f.p); !errors.Is(err, ErrWAPReferenceUserInfoPending) || f.s.Summary != nil || f.saved != nil {
				t.Fatalf("missing %s error %v", dep, err)
			}
		})
	}
	for _, total := range []int64{-1, 0, 1, 2147483648} {
		t.Run(fmt.Sprint(total), func(t *testing.T) {
			f := newReferenceUserInfoSummaryFixture(t)
			f.p.Count = func(any, legacy.Text) (int64, error) { return total, nil }
			if err := LoadWAPReferenceUserInfoSummary(f.s, 1000, 2000, f.p); err != nil {
				t.Fatal(err)
			}
			if f.queries[0].Total != 3 {
				t.Fatal("log hardcoded total changed")
			}
			for _, q := range f.queries[1:] {
				if q.Total != total {
					t.Fatalf("page normalized BLL total %d to %d", total, q.Total)
				}
			}
		})
	}
}

func TestWAPReferenceUserInfoConstructorAndBaseStopBeforeDerived(t *testing.T) {
	stop := errors.New("constructor-stop")
	partial, err := NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return nil, stop })
	if err != stop || partial.WAPLoadBodyState != nil || partial.Target != nil {
		t.Fatal("constructor continued after config failure", partial, err)
	}
	if _, err := NewWAPReferenceUserInfoState(nil); !errors.Is(err, ErrWAPReferenceUserInfoPending) {
		t.Fatal("missing constructor config", err)
	}
	first, second := newReferenceUserInfoSummaryFixture(t), newReferenceUserInfoSummaryFixture(t)
	if first.s.Target == second.s.Target || first.s.WAPLoadBodyState == second.s.WAPLoadBodyState || first.s.Target == first.s.User {
		t.Fatal("constructor shares base or target models")
	}
	for _, v := range []legacy.Text{first.s.ToUserID, first.s.INFO, first.s.ERROR, first.s.BackURL, first.s.IDType, first.s.MyMobile, first.s.AdminClass, first.s.Type, first.s.StrHTML, first.s.ToUserIDRemark} {
		if v == nil || len(v) != 0 {
			t.Fatal("reference string field not initialized empty")
		}
	}
	for _, closed := range []bool{false, true} {
		f := newReferenceUserInfoSummaryFixture(t)
		base := WAPHomepageSteps{}
		want := error(ErrWAPBootstrapPending)
		if closed {
			base.Bootstrap.CloseTip = func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }
			base.Body.Response = func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return stop }}, nil
			}
			want = stop
		}
		p := WAPReferenceUserInfoPageSteps{Query: func(legacy.Text) (legacy.Text, error) {
			t.Fatal("derived page ran after base failure/End")
			return nil, nil
		}}
		old := f.s.Target
		if err := LoadWAPReferenceUserInfo(f.s, base, p); !errors.Is(err, want) || f.s.Target != old || f.s.Summary != nil {
			t.Fatalf("base stop = %v, want %v", err, want)
		}
	}
	for _, state := range []*WAPReferenceUserInfoState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPReferenceUserInfoPage(state, WAPReferenceUserInfoPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("invalid page state", err)
		}
		if err := LoadWAPReferenceUserInfo(state, WAPHomepageSteps{}, WAPReferenceUserInfoPageSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("invalid lifecycle state", err)
		}
	}
}
