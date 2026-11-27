package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeClanRemainingExactlyNineOriginalKindsNoAddedAdminPasswordGate(t *testing.T) {
	kinds := []frontend.ClanPageKind{frontend.ClanArena, frontend.ClanArenaChat, frontend.ClanChat, frontend.ClanPrivateChat, frontend.ClanDeleteChat, frontend.ClanAttack, frontend.ClanBuyMembers, frontend.ClanBuyPower, frontend.ClanBuyAdminPower}
	for _, kind := range kinds {
		if !nativeClanRemainingKind(kind) || nativeClanNeedsPassword(kind) {
			t.Fatal(kind)
		}
	}
	if nativeClanRemainingKind(frontend.ClanMain) || nativeClanRemainingKind("foreign") {
		t.Fatal("foreign remaining kind")
	}
}

func TestNativeClanGuestClanAndPrivateChatLoginBeforeAllProducerReadsAndSQL(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/chat_list.html?siteid=1000&classid=0", nil)
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0"}}
	read := func(string) (legacy.Text, error) { t.Fatal("guest reached a producer read"); return nil, nil }
	open := func(bool) (*repository.NativeClanLease, error) { t.Fatal("guest reached SQL"); return nil, nil }
	var receipts []repository.NativeClanReceipt
	view := frontend.ClanPageView{PageContext: page.context, Kind: frontend.ClanChat}
	step, err := (&NativeClanService{}).conversationPage(r.Context(), r, view, page, auth.ClassInfo{}, nil, legacy.RequestValues{}, read, open, &receipts)
	if err != nil || step.Terminal != nativeClanAdminLogin || len(receipts) != 0 {
		t.Fatal(step, err)
	}
	view.Kind = frontend.ClanPrivateChat
	step, err = (&NativeClanService{}).privateChatPage(r.Context(), r, view, page, nil, legacy.RequestValues{}, read, open, &receipts)
	if err != nil || step.Terminal != nativeClanAdminLogin || len(receipts) != 0 {
		t.Fatal(step, err)
	}
}

func TestNativeClanChatInitialKeepsDuplicateRawIDReadAndOriginalOrder(t *testing.T) {
	calls := []string{}
	read := func(name string) (legacy.Text, error) {
		calls = append(calls, name)
		if name == "id" {
			return legacy.TextFromString("03"), nil
		}
		if name == "touserid" {
			return legacy.TextFromString("07"), nil
		}
		return legacy.Text{}, nil
	}
	v, _, _, _, err := nativeClanChatInitial(frontend.ClanPageView{}, read, true)
	if err != nil || v.ID != "03" || v.ToUserID != "07" || !reflect.DeepEqual(calls, []string{"action", "id", "type", "touserid", "tonickname", "id"}) {
		t.Fatal(v, err, calls)
	}
}

func TestNativeClanBuyPowerGuestDoesNotParseUnusedClanIDOrOpenSQL(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/buypower.html", nil)
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0"}, filter: legacy.NativeMemberInputFilter{Manager01: true}}
	read := func(name string) (legacy.Text, error) {
		if name == "id" {
			return legacy.TextFromString("not-a-clan-number"), nil
		}
		return legacy.Text{}, nil
	}
	open := func(bool) (*repository.NativeClanLease, error) { t.Fatal("guest opened purchase SQL"); return nil, nil }
	var receipts []repository.NativeClanReceipt
	step, _, err := (&NativeClanService{}).purchasePage(r.Context(), r, frontend.ClanPageView{PageContext: page.context, Kind: frontend.ClanBuyPower}, page, nil, legacy.RequestValues{}, read, open, &receipts)
	if err != nil || step.Terminal != nativeClanAdminLogin || len(receipts) != 0 {
		t.Fatal(step, err)
	}
}

func TestNativeClanRemainingGetSiteDefaultPads38PipesThenReturnsZeroOnBounds(t *testing.T) {
	if nativeClanVersionSlot("", 38) != "" || nativeClanVersionSlot("", 39) != "0" || nativeClanVersionSlot("x|", 39) != "" || nativeClanVersionSlot("x|", 40) != "0" || nativeClanVersionSlot("x", -1) != "0" {
		t.Fatal("original GetSiteDefault padding/catch changed")
	}
}

func TestNativeClanRemainingRobElapsedUsesCivilTicksAndFullDateTimeRange(t *testing.T) {
	updated := time.Date(2026, 11, 20, 1, 2, 3, 0, time.FixedZone("db", 0))
	now := time.Date(2026, 11, 20, 1, 2, 8, 900000000, time.FixedZone("business", 8*3600))
	got, err := nativeClanRobElapsed(now, updated)
	if err != nil || got != 5 {
		t.Fatal(got, err)
	}
	got, err = nativeClanRobElapsed(updated, now)
	if err != nil || got != -5 {
		t.Fatal(got, err)
	}
	got, err = nativeClanRobElapsed(time.Date(1001, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || got != 31556908800 {
		t.Fatal(got, err)
	}
}

func TestNativeClanRemainingClosedVisitDoesNotNeedFrameOrExecutor(t *testing.T) {
	closed := "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_VisiteCount_Close": &closed})
	if err != nil {
		t.Fatal(err)
	}
	s := NativeClanService{Pages: NativeMemberPages{Settings: settings}}
	if err = s.remainingVisit(context.Background(), nil, nativeMemberResolvedPage{}, nil, legacy.RequestValues{}, "closed"); err != nil {
		t.Fatal(err)
	}
}
