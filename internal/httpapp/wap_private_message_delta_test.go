package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPPrivateMessageDeltaErrorToStringUsesWAPWithoutCache(t *testing.T) {
	cacheCalls := 0
	cache := &auth.WAPCacheRuntime{
		Config: func(legacy.Text) (legacy.Text, error) {
			cacheCalls++
			return nil, errors.New("cache must not initialize")
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			t.Fatal("ErrorToString initialized cache connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			t.Fatal("ErrorToString initialized cache clock")
			return time.Time{}, nil
		},
	}
	for _, show := range []string{"0", "1", ""} {
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_ShowAllError": &show})
		if err != nil {
			t.Fatal(err)
		}
		for _, currentCache := range []*auth.WAPCacheRuntime{nil, cache} {
			f := LegacyFlow{WAPSettings: settings, WAPCache: currentCache}
			h, _ := bookAdminTransportHTTP()
			s, err := auth.NewWAPMessageListAddState(settings.GetAppString)
			if err != nil {
				t.Fatal(err)
			}
			p := f.bindMessageListAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMessageListAddPageSteps{})
			values := []legacy.Text{nil, {}, legacy.TextFromString("a&\r\nb&\nlast"), {'&', 0xd800, '\r', '\n', 0xdc00}}
			for _, value := range values {
				got, err := p.ErrorToString(value)
				want, wantErr := auth.ErrorToWAPString(value, settings.GetAppString)
				if err != wantErr || !reflect.DeepEqual(got, want) || cacheCalls != 0 {
					t.Fatal(show, value, got, want, err, cacheCalls)
				}
			}
			got, err := p.ErrorToString(legacy.TextFromString("a&\r\nb&\nlast"))
			want := "a&amp;<br/>b&amp;\nlast"
			if show == "0" {
				want = "a&amp;\r<br/>"
			}
			if err != nil || got.String() != want {
				t.Fatal(show, got, err)
			}
		}
	}
	h, _ := bookAdminTransportHTTP()
	s, _ := auth.NewWAPMessageListAddState(bookReplySettings(t).GetAppString)
	p := (LegacyFlow{}).bindMessageListAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMessageListAddPageSteps{})
	for _, value := range []legacy.Text{nil, legacy.TextFromString("error")} {
		if _, err := p.ErrorToString(value); !errors.Is(err, auth.ErrWAPMessageListAddPending) {
			t.Fatal("missing settings lost pending boundary", err)
		}
	}
}

func TestWAPPrivateMessageDeltaHelperConcatEvaluationOrder(t *testing.T) {
	site, user := legacy.TextFromString("+1000"), legacy.TextFromString("+202")
	cases := []struct {
		name  string
		call  func(wapPrivateMessageHelperSteps) error
		query string
	}{
		{"exists", func(p wapPrivateMessageHelperSteps) error {
			_, err := privateMessageExistUser(site, user, p)
			return err
		}, "SELECT top 1 userid from [user] where siteid=1000 and userid=202"},
		{"friends", func(p wapPrivateMessageHelperSteps) error {
			_, err := privateMessageGetMyAllFriend(site, user, p)
			return err
		}, "select frienduserid from wap_friends where siteid=1000 and userid=202 and friendtype=0"},
		{"daily", func(p wapPrivateMessageHelperSteps) error {
			_, err := privateMessageCheckSendMSGCount(site, user, p)
			return err
		}, "select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) < 1) and siteid=1000 and userid=202 and isnew=1"},
		{"admin", func(p wapPrivateMessageHelperSteps) error { _, err := privateMessageGetAllAdmin(site, p); return err }, "select adminusername from [class] where adminusername<>'' and adminusername is not null and userid=1000"},
	}
	for _, tc := range cases {
		for _, failFormat := range []bool{false, true} {
			t.Run(tc.name+"/fail="+strconv.FormatBool(failFormat), func(t *testing.T) {
				var events []string
				owner := &struct{ Label string }{"saved"}
				current := any(owner)
				failure := errors.New("site formatting failed")
				p := wapPrivateMessageHelperSteps{
					Ensure:     func() error { events = append(events, "ensure"); return nil },
					IsNumeric:  func(legacy.Text) (bool, error) { events = append(events, "numeric"); return true, nil },
					Connection: func() (any, error) { events = append(events, "connection"); return current, nil },
					ParseInt64: func(v legacy.Text) (int64, error) {
						events = append(events, "parse:"+v.String())
						current = &struct{}{}
						return legacy.ParseCLRInt64ZhCN(v)
					},
					Int64Text: func(v int64) (legacy.Text, error) {
						events = append(events, "format:"+strconv.FormatInt(v, 10))
						if failFormat && v == 1000 {
							return nil, failure
						}
						return legacy.FormatCLRMembershipInt64ZhCN(v)
					},
					Query: func(saved any, q legacy.Text) (*auth.WAPCountDataset, error) {
						events = append(events, "query")
						if saved != owner || q.String() != tc.query {
							t.Fatal("saved connection or SQL changed", saved, q)
						}
						return nil, nil
					},
				}
				err := tc.call(p)
				want := []string{"ensure"}
				if tc.name == "exists" {
					want = append(want, "numeric")
				}
				want = append(want, "connection", "parse:+1000", "format:1000")
				if failFormat {
					if !errors.Is(err, failure) {
						t.Fatal(err)
					}
				} else {
					if tc.name != "admin" {
						want = append(want, "parse:+202", "format:202")
					}
					want = append(want, "query")
					if err != nil {
						t.Fatal(err)
					}
				}
				if !reflect.DeepEqual(events, want) {
					t.Fatal(events, want)
				}
			})
		}
	}
}

func TestWAPPrivateMessageDeltaHelperZeroTablesGuard(t *testing.T) {
	p := wapPrivateMessageHelperSteps{
		Ensure:     func() error { return nil },
		Connection: func() (any, error) { return struct{}{}, nil },
		Query: func(any, legacy.Text) (*auth.WAPCountDataset, error) {
			return &auth.WAPCountDataset{Tables: &auth.WAPCountTables{}}, nil
		},
	}
	site, user := legacy.TextFromString("1000"), legacy.TextFromString("202")
	for _, admin := range []bool{false, true} {
		text, err := privateMessageIDList(site, user, admin, p)
		if err != nil || text == nil || len(text) != 0 {
			t.Fatal("original IDList Tables.Count guard missing", admin, text, err)
		}
	}
	assertTableIndex := func(err error) {
		t.Helper()
		var index *auth.WAPCountDataIndexError
		if !errors.As(err, &index) || index.Collection != "tables" || index.Index != 0 {
			t.Fatal("unguarded Tables[0] lost original failure", err)
		}
	}
	_, err := privateMessageExistUser(site, user, p)
	assertTableIndex(err)
	_, err = privateMessageExistNotFriends(site, user, user, p)
	assertTableIndex(err)
	_, err = privateMessageCheckSendMSGCount(site, user, p)
	assertTableIndex(err)
}
