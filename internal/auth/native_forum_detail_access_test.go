package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeForumDetailTestText(s string) legacy.Text { return legacy.TextFromString(s) }

func nativeForumDetailTestSlots(slot int, value string) legacy.Text {
	parts := make([]string, slot+1)
	parts[slot] = value
	return nativeForumDetailTestText(strings.Join(parts, "|"))
}

func nativeForumDetailTestInput(t *testing.T) NativeForumDetailAccessInput {
	t.Helper()
	balance, err := legacy.ParseDecimal("100.0000")
	if err != nil {
		t.Fatal(err)
	}
	return NativeForumDetailAccessInput{
		SiteID: 1, ClassID: 2, PostID: 3, PostSiteID: 1, PostClassID: 2, PostFound: true,
		UserID: 4, UserIDText: "4", AuthorID: "5", Money: 100, Experience: 100, RMB: balance,
		Content: nativeForumDetailTestText("body"), SiteVersion: legacy.Text{}, FcountFlags: legacy.Text{},
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
	}
}

func TestNativeForumDetailLatestEntry(t *testing.T) {
	base := NativeForumDetailEntryInput{SiteID: 1, ClassID: 2, ClassPath: nativeForumDetailTestText("BBS/INDEX.ASPX"),
		ClassSettings: nativeForumDetailTestSlots(12, "1"), AnonymousReplyOpen: true,
		MemberContentSize: 99, SiteContentSize: 200}
	for _, tc := range []struct {
		name, addclick     string
		edit               func(*NativeForumDetailEntryInput)
		wantRestriction    NativeForumDetailRestriction
		wantSize, wantPage int64
		wantReply          bool
	}{
		{"defaults", "", nil, "", 200, 1, true},
		{"literal-zero-default", "0", nil, "", 200, 1, true},
		{"double-zero-not-default", "00", nil, "", 200, 1, true},
		{"signed-click", "-2", nil, "", 200, 1, true},
		{"bad-click-default", "bad", nil, "", 200, 1, true},
		{"member-size", "1", func(in *NativeForumDetailEntryInput) { in.MemberContentSize = 500; in.SiteContentSize = 1 << 40 }, "", 500, 1, true},
		{"minimum-size", "1", func(in *NativeForumDetailEntryInput) { in.SiteContentSize = 50 }, "", 100, 1, true},
		{"page-minimum", "1", func(in *NativeForumDetailEntryInput) { in.ContentPage = nativeForumDetailTestText("-2") }, "", 200, 1, true},
		{"page-two", "1", func(in *NativeForumDetailEntryInput) { in.ContentPage = nativeForumDetailTestText("2") }, "", 200, 2, true},
		{"anonymous-disabled", "1", func(in *NativeForumDetailEntryInput) { in.AnonymousReplyOpen = false }, "", 200, 1, false},
		{"member-reply", "1", func(in *NativeForumDetailEntryInput) { in.AnonymousReplyOpen = false; in.UserID = 4 }, "", 200, 1, true},
		{"closed", "1", func(in *NativeForumDetailEntryInput) { in.ClassSettings = nativeForumDetailTestSlots(0, "1") }, NativeForumDetailClassClosed, 0, 0, false},
		{"other-model-before-closed", "1", func(in *NativeForumDetailEntryInput) {
			in.ClassPath = nativeForumDetailTestText("news/index.aspx")
			in.ClassSettings = nativeForumDetailTestSlots(0, "1")
		}, NativeForumDetailClassModel, 0, 0, false},
		{"zero-class-no-path-check", "1", func(in *NativeForumDetailEntryInput) { in.ClassID = 0; in.ClassPath = nil }, "", 200, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			in.SiteVersion = nativeForumDetailTestSlots(65, tc.addclick)
			if tc.edit != nil {
				tc.edit(&in)
			}
			got, err := PlanNativeForumDetailEntry(in)
			if err != nil || got.Restriction != tc.wantRestriction || got.ContentSize != tc.wantSize || got.ContentPage != tc.wantPage || got.ReplyAllowed != tc.wantReply {
				t.Fatalf("plan=%+v err=%v", got, err)
			}
			if tc.wantRestriction == "" {
				wantClick := tc.addclick
				if wantClick == "" || wantClick == "0" || wantClick == "bad" {
					wantClick = "1"
				}
				if !got.Allowed || got.ListPage.String() != "1" || got.AddClick.String() != wantClick {
					t.Fatalf("defaults=%+v", got)
				}
			}
		})
	}
	for _, value := range []string{"1.0", "2147483648", "x"} {
		in := base
		in.ContentPage = nativeForumDetailTestText(value)
		if _, err := PlanNativeForumDetailEntry(in); err == nil {
			t.Fatalf("accepted page %q", value)
		}
	}
}

func TestNativeForumDetailLatestAdmissionOrder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		edit      func(*NativeForumDetailAccessInput)
		want      NativeForumDetailRestriction
		wantError bool
	}{
		{"missing", func(in *NativeForumDetailAccessInput) { in.PostFound = false; in.Content = nil }, NativeForumDetailMissing, false},
		{"wrong-site", func(in *NativeForumDetailAccessInput) { in.PostSiteID = 2; in.IsAdmin = true }, "", true},
		{"review-even-admin", func(in *NativeForumDetailAccessInput) { in.CheckState = 1; in.IsAdmin = true; in.Content = nil }, NativeForumDetailReview, false},
		{"review-before-class", func(in *NativeForumDetailAccessInput) { in.CheckState = 1; in.PostClassID = 8 }, NativeForumDetailReview, false},
		{"class-before-recycle", func(in *NativeForumDetailAccessInput) { in.CheckState = 2; in.PostClassID = 8 }, NativeForumDetailClassMismatch, false},
		{"recycle-admin-not-manager", func(in *NativeForumDetailAccessInput) { in.CheckState = 2; in.IsAdmin = true }, NativeForumDetailRecycle, false},
		{"recycle-04", func(in *NativeForumDetailAccessInput) { in.CheckState = 2; in.CanManageRecycle = true }, "", false},
		{"null-content", func(in *NativeForumDetailAccessInput) { in.Content = nil }, "", true},
		{"unbound-user", func(in *NativeForumDetailAccessInput) { in.UserIDText = "5" }, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := nativeForumDetailTestInput(t)
			tc.edit(&in)
			got, err := PlanNativeForumDetailAccess(in)
			if (err != nil) != tc.wantError || got.Restriction != tc.want {
				t.Fatalf("plan=%+v err=%v", got, err)
			}
			if tc.want == NativeForumDetailClassMismatch && got.RedirectClassID != 8 {
				t.Fatalf("redirect=%d", got.RedirectClassID)
			}
		})
	}
}

func TestNativeForumDetailLatestWholeGates(t *testing.T) {
	for _, tc := range []struct {
		name string
		view int64
		edit func(*NativeForumDetailAccessInput)
		want NativeForumDetailRestriction
	}{
		{"public", 0, nil, ""},
		{"guest-login-even-admin", 1, func(in *NativeForumDetailAccessInput) {
			in.UserID = 0
			in.UserIDText = "0"
			in.AuthorID = "0"
			in.IsAdmin = true
		}, NativeForumDetailLogin},
		{"mobile-block", 2, nil, NativeForumDetailMobile},
		{"UA-allowed", 2, func(in *NativeForumDetailAccessInput) { in.AllowedUA = true }, ""},
		{"IP-allowed", 2, func(in *NativeForumDetailAccessInput) { in.AllowedIP = true }, ""},
		{"mobile-owner", 2, func(in *NativeForumDetailAccessInput) { in.AuthorID = "4" }, ""},
		{"reply-block", 3, nil, NativeForumDetailReply},
		{"reply-present", 3, func(in *NativeForumDetailAccessInput) { in.HasReply = true }, ""},
		{"reply-manager", 3, func(in *NativeForumDetailAccessInput) { in.CanManageReply = true }, ""},
		{"coins-threshold", 4, func(in *NativeForumDetailAccessInput) { in.ViewMoney = 101 }, NativeForumDetailMoney},
		{"coins-boundary", 4, func(in *NativeForumDetailAccessInput) { in.ViewMoney = 100 }, ""},
		{"exp-threshold", 5, func(in *NativeForumDetailAccessInput) { in.ViewMoney = 101 }, NativeForumDetailExperience},
		{"exp-admin", 5, func(in *NativeForumDetailAccessInput) { in.IsAdmin = true; in.ViewMoney = 1000 }, ""},
		{"owner-text-not-number", 4, func(in *NativeForumDetailAccessInput) { in.AuthorID = "04"; in.ViewMoney = 101 }, NativeForumDetailMoney},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := nativeForumDetailTestInput(t)
			in.ViewType = tc.view
			if tc.edit != nil {
				tc.edit(&in)
			}
			got, err := PlanNativeForumDetailAccess(in)
			if err != nil || !got.PageAllowed || got.Restriction != tc.want || got.ShowContent != (tc.want == "") || got.Purchase != nil {
				t.Fatalf("plan=%+v err=%v", got, err)
			}
		})
	}
}

func TestNativeForumDetailLatestPaidPlanAndCap(t *testing.T) {
	for _, tc := range []struct {
		cap         string
		price, want int64
	}{
		{"", 2000, 1000}, {"bad", 2000, 1000}, {"0", 2000, 1000}, {"1", 2000, 1000}, {"20", 30, 20}, {"20", -2, 0},
	} {
		in := nativeForumDetailTestInput(t)
		in.ViewType, in.ViewMoney, in.Money, in.BuyConfirmed = 6, tc.price, 3000, true
		in.SiteVersion = nativeForumDetailTestSlots(22, tc.cap)
		got, err := PlanNativeForumDetailAccess(in)
		if err != nil || got.ShowContent || got.Restriction != NativeForumDetailPayment || got.Purchase == nil || got.Purchase.Price != tc.want || got.Purchase.Flag != "BBSNEED3" || !got.Purchase.PasswordRequired {
			t.Fatalf("cap=%q plan=%+v err=%v", tc.cap, got, err)
		}
		want := []string{"fcount-purchase-flag", "buyer-debit", "seller-credit", "buyer-log", "seller-log"}
		if !reflect.DeepEqual(got.Purchase.RequiredStages(), want) {
			t.Fatalf("stages=%v", got.Purchase.RequiredStages())
		}
	}
	in := nativeForumDetailTestInput(t)
	in.ViewType, in.ViewMoney = 6, 50
	in.FcountFlags = nativeForumDetailTestText("BBSNEED30,")
	got, err := PlanNativeForumDetailAccess(in)
	if err != nil || !got.ShowContent || got.Purchase != nil {
		t.Fatalf("substring semantics: %+v %v", got, err)
	}
	in.FcountFlags, in.IndexOf = nil, nil
	if _, err := PlanNativeForumDetailAccess(in); !errors.Is(err, ErrNativeForumDetailAccess) {
		t.Fatalf("missing flags err=%v", err)
	}
	in.IsAdmin = true
	if got, err := PlanNativeForumDetailAccess(in); err != nil || !got.ShowContent {
		t.Fatalf("admin bypass: %+v %v", got, err)
	}
}

func TestNativeForumDetailLatestRMBExactAndLock(t *testing.T) {
	for _, tc := range []struct {
		balance string
		want    NativeForumDetailRestriction
	}{
		{"99.99999999999999999999999999", NativeForumDetailBalance}, {"100.0000", NativeForumDetailPayment}, {"100.00000000000000000000000001", NativeForumDetailPayment},
	} {
		in := nativeForumDetailTestInput(t)
		var err error
		in.RMB, err = legacy.ParseDecimal(tc.balance)
		if err != nil {
			t.Fatal(err)
		}
		in.ViewType, in.ViewMoney, in.BuyConfirmed, in.LockState = 7, 100, true, 1
		got, err := PlanNativeForumDetailAccess(in)
		if err != nil || got.ShowContent || !got.Locked || got.Restriction != tc.want {
			t.Fatalf("balance=%s plan=%+v err=%v", tc.balance, got, err)
		}
		if tc.want == NativeForumDetailPayment && (got.Purchase == nil || !got.Purchase.OrderIDRequired || got.Purchase.Flag != "BBSNEEDRMB3") {
			t.Fatalf("missing full RMB plan: %+v", got)
		}
	}
	in := nativeForumDetailTestInput(t)
	in.LockState = 2
	if got, err := PlanNativeForumDetailAccess(in); err != nil || !got.ShowContent || got.Locked {
		t.Fatalf("lock2: %+v %v", got, err)
	}
}

func TestNativeForumDetailLatestInlineModeAndPurchase(t *testing.T) {
	for _, tc := range []struct {
		content string
		want    NativeForumDetailInlineMode
	}{
		{"plain", NativeForumDetailInlineNone}, {"[/reply]first", NativeForumDetailInlineNone}, {"x[/reply]", NativeForumDetailInlineReply},
		{"x[/buy]x[/reply]", NativeForumDetailInlineCoins}, {"x[/buyrmb]x[/buy]x[/reply]", NativeForumDetailInlineRMB},
	} {
		if got := NativeForumDetailInlineProtection(nativeForumDetailTestText(tc.content), false); got != tc.want {
			t.Fatalf("content=%q got=%q", tc.content, got)
		}
		if got := NativeForumDetailInlineProtection(nativeForumDetailTestText(tc.content), true); got != NativeForumDetailInlineNone {
			t.Fatalf("admin mode=%q", got)
		}
	}
	in := nativeForumDetailTestInput(t)
	in.BuyConfirmed = true
	got, err := PlanNativeForumDetailInlinePurchase(in, NativeForumDetailCoins, nativeForumDetailTestText("-5"))
	if err != nil || got.Purchase == nil || got.Purchase.Price != -5 || !got.Purchase.Inline || got.ShowContent {
		t.Fatalf("negative preserved: %+v %v", got, err)
	}
	in.AuthorID = "4"
	got, err = PlanNativeForumDetailInlinePurchase(in, NativeForumDetailCoins, nativeForumDetailTestText("5"))
	if err != nil || got.Purchase == nil || !got.ShowContent || got.Restriction != "" {
		t.Fatalf("owner explicit self-buy: %+v %v", got, err)
	}
	in.LockState = 1
	got, err = PlanNativeForumDetailInlinePurchase(in, NativeForumDetailCoins, nativeForumDetailTestText("5"))
	if err != nil || got.Purchase == nil || got.ShowContent || !got.Locked {
		t.Fatalf("owner lock final: %+v %v", got, err)
	}
	in.IsAdmin, in.FcountFlags, in.IndexOf = true, nil, nil
	got, err = PlanNativeForumDetailInlinePurchase(in, NativeForumDetailRMB, nil)
	if err != nil || got.Purchase != nil || !got.AdminInlineAnnotation || got.ShowContent {
		t.Fatalf("admin no price/flag stage: %+v %v", got, err)
	}
	in.IsAdmin, in.LockState, in.AuthorID, in.FcountFlags = false, 0, "5", legacy.Text{}
	in.IndexOf = func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	// WapTool.IsNumeric is the witnessed Int64 parse-and-catch check, not a
	// floating-point predicate. A decimal/overflow price therefore defaults to 0.
	for _, value := range []string{"1.5", "1e2", "9223372036854775808", "notnumeric"} {
		text := nativeForumDetailTestText(value)
		if numeric, err := legacy.CLRIsNumericZhCN(text); err != nil || numeric {
			t.Fatalf("fixture price=%q numeric=%v err=%v", value, numeric, err)
		}
		got, err := PlanNativeForumDetailInlinePurchase(in, NativeForumDetailCoins, text)
		if err != nil || got.ShowContent || got.Restriction != NativeForumDetailPayment || got.Purchase == nil || got.Purchase.Price != 0 || !got.Purchase.PasswordRequired {
			t.Fatalf("nonnumeric price=%q plan=%+v err=%v", value, got, err)
		}
	}
}

func TestNativeForumDetailLatestReactionPlan(t *testing.T) {
	index := func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	for _, state := range []string{"0", "1", "2"} {
		got, err := PlanNativeForumDetailReaction(3, state, legacy.Text{}, index)
		if err != nil || !got.Required || got.State != state || got.Flag != "BBSH3" {
			t.Fatalf("plan=%+v err=%v", got, err)
		}
		got, err = PlanNativeForumDetailReaction(3, state, nativeForumDetailTestText("BBSH30,"), index)
		if err != nil || got.Required {
			t.Fatalf("dedup substring: %+v %v", got, err)
		}
	}
	if got, err := PlanNativeForumDetailReaction(3, "", nil, nil); err != nil || got.Required {
		t.Fatalf("empty-state: %+v %v", got, err)
	}
	if _, err := PlanNativeForumDetailReaction(3, "x", legacy.Text{}, index); !errors.Is(err, ErrNativeForumDetailAction) {
		t.Fatalf("unsupported-state err=%v", err)
	}
}
