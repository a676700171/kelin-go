package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapUBBVIPContext20261108() *auth.WAPWMLContext {
	text := legacy.TextFromString
	user := auth.NewWAPUserModel()
	user.SessionTimeout, user.IDName = 7, text("reader")
	return &auth.WAPWMLContext{Ver: text("4"), Lang: text("0"), DefaultLang: text("0"), CSS: text("style"),
		HTTPStart: text("http://site.test/"), SiteID: text("1000"), UserID: text("7"), SID: text("token"), User: user}
}

func wapUBBVIPBind20261108(t *testing.T, f LegacyFlow, owner auth.WAPToolConnection) {
	t.Helper()
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.SetInstanceName(legacy.TextFromString("unresolved-later-owner")); err != nil {
		t.Fatal(err)
	}
	f.WAPCache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) {
		t.Fatal("VIP re-resolved the mutable instance instead of using its saved owner")
		return nil, nil
	}
}

func TestWAPUBBVIPBindingFirstPermissionAllowsAll20261108(t *testing.T) {
	f := runtimeWAPRender(t)
	w := wapUBBVIPContext20261108()
	w.User.(*auth.WAPUserModel).SessionTimeout = 101
	queries := 0
	owner := &wapRolePassTestConnection{card: func(context.Context, int32, legacy.Text) (*auth.WAPCardIDDataset, error) {
		queries++
		t.Fatal("allowed VIP queried card names")
		return nil, nil
	}}
	wapUBBVIPBind20261108(t, f, owner)
	p := f.wapRendering(context.Background())
	readID := p.UBB.IDName
	p.UBB.IDName = func(model any) (legacy.Text, error) {
		t.Error("allowed VIP read the current identity")
		return readID(model)
	}
	// The old engine applies the first permission to every match, not per block.
	got, err := p.Convert(legacy.TextFromString(" [vip=100|101]first[/vip] [vip=999]second[/vip] [font=Arial]tail[/font][sid]"), w)
	if err != nil || got.String() != " first second <font face='Arial'>tail</font>token" || queries != 0 {
		t.Fatal("first-match allow shortcut or later rendering changed", got.String(), err, queries)
	}
}

func TestWAPUBBVIPBindingDenialSavedOwnerAndReads20261108(t *testing.T) {
	for _, lang := range []string{"0", "2"} {
		t.Run("lang"+lang, func(t *testing.T) {
			f := runtimeWAPRender(t)
			text := legacy.TextFromString
			w := wapUBBVIPContext20261108()
			w.Lang, w.DefaultLang = text(lang), text(lang)
			first := w.User
			next := auth.NewWAPUserModel()
			next.SessionTimeout, next.IDName = 100, text("Current.GIF")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reads := []string{}
			queries := 0
			owner := &wapRolePassTestConnection{card: func(actual context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
				queries++
				reads = append(reads, "query")
				want := "select * from [wap2_smallType] where siteid = 1000 and systype='card' and id in (100,101,0)"
				if actual != ctx || command != 1 || source.String() != want {
					t.Fatal("original context/command/first permission SQL changed", actual == ctx, command, source.String())
				}
				// A completed card read changes the live model. The second User read
				// must see this identity, without rechecking its now-allowed timeout.
				w.User = next
				return auth.NewWAPCardIDDataset([]*auth.WAPCardIDRow{
					{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: text("\u94f6\u5361\u4f1a\u5458")}}},
					{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: text("Gold.JPG")}}},
				}), nil
			}}
			wapUBBVIPBind20261108(t, f, owner)
			p := f.wapRendering(ctx)
			readUser, readTimeout, readID := p.UBB.User, p.UBB.SessionTimeout, p.UBB.IDName
			p.UBB.User = func(w *auth.WAPWMLContext) (any, error) {
				reads = append(reads, "user")
				return readUser(w)
			}
			p.UBB.SessionTimeout = func(model any) (int64, error) {
				reads = append(reads, "timeout")
				if model != first {
					t.Error("permission used the later user model")
				}
				return readTimeout(model)
			}
			p.UBB.IDName = func(model any) (legacy.Text, error) {
				reads = append(reads, "id")
				if model != next {
					t.Error("current identity used the stale user model")
				}
				return readID(model)
			}
			got, err := p.Convert(text(" [vip=100|101]first[/vip] [vip=7]second[/vip] [font=Arial]tail[/font][sid]"), w)
			label := "\u56fe"
			if lang == "2" {
				label = "PIC"
			}
			denied := "{\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>\u94f6\u5361\u4f1a\u5458 ; <img src=\"Gold.JPG\" alt=\"" + label + "\"/> ; </b>\u624d\u53ef\u4ee5\u6d4f\u89c8\uff0c\u6211\u5f53\u524d\u4e3a\uff1a<img src=\"Current.GIF\" alt=\"" + label + "\"/>}"
			want := " " + denied + " " + denied + " <font face='Arial'>tail</font>token"
			if err != nil || got.String() != want || queries != 1 || !reflect.DeepEqual(reads, []string{"user", "timeout", "query", "user", "id"}) {
				t.Fatal("real denial/name enumeration/model read order changed", got.String(), err, queries, reads)
			}
		})
	}
}

func TestWAPUBBVIPBindingVerZeroDoesNotReadMember20261108(t *testing.T) {
	f := runtimeWAPRender(t)
	w := wapUBBVIPContext20261108()
	w.Ver, w.User = legacy.TextFromString("0"), nil
	wapUBBVIPBind20261108(t, f, nil)
	got, err := f.wapRendering(context.Background()).Convert(legacy.TextFromString(" [vip=100|101]first[/vip] [vip=999]second[/vip] [font=Arial]tail[/font][sid]"), w)
	want := " {\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>VIP100|101</b>\u624d\u53ef\u4ee5\u6d4f\u89c8} {\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>VIP999</b>\u624d\u53ef\u4ee5\u6d4f\u89c8} <font face='Arial'>tail</font>token"
	if err != nil || got.String() != want {
		t.Fatal("Ver0 queried/read membership or lost each original replacement group", got.String(), err)
	}
}

func TestWAPUBBVIPBindingNoNumericIDsShortCircuits20261108(t *testing.T) {
	for _, ids := range []string{" | ", "none|bad"} {
		t.Run(ids, func(t *testing.T) {
			f := runtimeWAPRender(t)
			w := wapUBBVIPContext20261108()
			w.User.(*auth.WAPUserModel).IDName = nil
			queries := 0
			owner := &wapRolePassTestConnection{card: func(context.Context, int32, legacy.Text) (*auth.WAPCardIDDataset, error) {
				queries++
				t.Fatal("VIP without numeric IDs queried")
				return nil, nil
			}}
			wapUBBVIPBind20261108(t, f, owner)
			got, err := f.wapRendering(context.Background()).Convert(legacy.TextFromString(" [vip="+ids+"]secret[/vip][sid]"), w)
			want := " {\u6b64\u5904\u5185\u5bb9\u9700\u8981<b></b>\u624d\u53ef\u4ee5\u6d4f\u89c8\uff0c\u6211\u5f53\u524d\u4e3a\uff1a\u666e\u901a\u4f1a\u5458}token"
			if err != nil || got.String() != want || queries != 0 {
				t.Fatal("empty card-name short circuit/default identity changed", got.String(), err, queries)
			}
		})
	}
}

func TestWAPUBBVIPBindingFailureStopsLaterTags20261108(t *testing.T) {
	dbFailure := errors.New("controlled card database failure")
	for _, tc := range []struct {
		name      string
		queryErr  error
		badColumn bool
		missing   bool
		want      error
		wrapped   bool
	}{
		{name: "database", queryErr: dbFailure, want: dbFailure},
		{name: "saved-owner-missing", missing: true, want: auth.ErrWAPCardIDNamesPending, wrapped: true},
		{name: "real-dataset-schema-pending", badColumn: true, want: auth.ErrWAPCardIDNamesPending, wrapped: true},
		{name: "dependency-myid-pending", queryErr: auth.ErrWAPMyIDPending, want: auth.ErrWAPMyIDPending, wrapped: true},
		{name: "dependency-load-pending", queryErr: auth.ErrWAPLoadInputPending, want: auth.ErrWAPLoadInputPending, wrapped: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			w := wapUBBVIPContext20261108()
			queries := 0
			owner := &wapRolePassTestConnection{card: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
				queries++
				if command != 1 || source.String() != "select * from [wap2_smallType] where siteid = 1000 and systype='card' and id in (100,0)" {
					t.Fatal("failure exercised the wrong command", command, source.String())
				}
				if tc.badColumn {
					return auth.NewWAPCardIDDataset([]*auth.WAPCardIDRow{{Cells: map[string]any{"unknown": &auth.WAPCountString{Value: legacy.TextFromString("not-a-name")}}}}), nil
				}
				return nil, tc.queryErr
			}}
			var handle auth.WAPToolConnection = owner
			if tc.missing {
				handle = nil
			}
			wapUBBVIPBind20261108(t, f, handle)
			p := f.wapRendering(context.Background())
			readID := p.UBB.IDName
			p.UBB.IDName = func(model any) (legacy.Text, error) {
				t.Error("VIP read identity after card failure")
				return readID(model)
			}
			p.UBB.ObserveRegex = func(pattern string) error {
				if strings.Contains(pattern, `\[font=`) {
					t.Error("VIP failure continued into later font tags")
				}
				return nil
			}
			got, err := p.Convert(legacy.TextFromString(" [vip=100]secret[/vip] [font=Arial]tail[/font][sid]"), w)
			wantQueries := 1
			if tc.missing {
				wantQueries = 0
			}
			if got != nil || !errors.Is(err, tc.want) || errors.Is(err, auth.ErrWAPUBBPending) != tc.wrapped || queries != wantQueries {
				t.Fatal("VIP failure became content success or lost error identity", got, err, queries)
			}
		})
	}
}

func TestWAPUBBVIPBindingReturnedNameRespectsOldTagOrder20261108(t *testing.T) {
	f := runtimeWAPRender(t)
	w := wapUBBVIPContext20261108()
	queries := 0
	owner := &wapRolePassTestConnection{card: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
		queries++
		if command != 1 || source.String() != "select * from [wap2_smallType] where siteid = 1000 and systype='card' and id in (100,0)" {
			t.Fatal("tag-order test exercised the wrong command", command, source.String())
		}
		return auth.NewWAPCardIDDataset([]*auth.WAPCardIDRow{{Cells: map[string]any{
			"subclassName": &auth.WAPCountString{Value: legacy.TextFromString("[b]early[/b][font=Arial]late[/font]")},
		}}}), nil
	}}
	wapUBBVIPBind20261108(t, f, owner)
	got, err := f.wapRendering(context.Background()).Convert(legacy.TextFromString(" [vip=100]secret[/vip] [b]tail[/b][sid]"), w)
	// b is before VIP; font is after VIP. Callback content must not trigger a
	// second UBB pass, but must still reach the original later font stage.
	want := " {\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>[b]early[/b]<font face='Arial'>late</font> ; </b>\u624d\u53ef\u4ee5\u6d4f\u89c8\uff0c\u6211\u5f53\u524d\u4e3a\uff1areader} <b>tail</b>token"
	if err != nil || got.String() != want || queries != 1 {
		t.Fatal("returned name lost original UBB order", got.String(), err, queries)
	}
}
