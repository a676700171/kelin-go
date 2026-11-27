package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
)

// NOTRUN. These are static plan/phase tests, not SQL/HTTP acceptance.
func nativeBookViewAddWriteFixture() NativeBookViewAddWrite {
	return NativeBookViewAddWrite{Policy: auth.NativeBookViewAddPolicy{Site: &auth.SiteInfo{UserID: 1000, SiteID: 1000, IsCheck: 1}, Class: &auth.ClassInfo{ClassID: 12, UserID: 1000, TypePath: "bbs/index.aspx"}, User: &auth.UserInfo{UserID: 42, SiteID: 1000, Nickname: "writer", Money: 100, Expr: 20, ManagerLevel: "02"}, Now: time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)}, Extras: NativeBookViewAddActorExtras{SiteID: 1000, UserID: 42, Count: 11, RawCount: sql.NullInt64{Int64: 11, Valid: true}, RawNickname: "writer"}, Prepared: auth.NativeBookViewAddPrepared{StoredTitle: "title", ViewType: 0}, Content: "body", Image: "upload/1000/image.jpg", IP: "127.0.0.1"}
}

func TestNativeBookViewAddPlanUsesLatest34FieldsNotBookAdd31(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	query, args, err := nativeBookViewAddInsertPlan(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(nativeBookViewAddInsertColumns) != 34 || !strings.Contains(query, "`book_img`,`MarkSixBetID`,`MarkSixWin`") || strings.Contains(query, "`title`") || strings.Contains(query, "`content`") || strings.Contains(query, "@@IDENTITY") {
		t.Fatal(query)
	}
	if strings.Count(query, "?") != len(args) {
		t.Fatal(len(args), strings.Count(query, "?"))
	}
	if !strings.Contains(query, "JOIN `class`") || !strings.Contains(query, "a.`siteid`=?") || !strings.Contains(query, "a.`userid`=?") || !strings.Contains(query, "BINARY c.`smallimg`") {
		t.Fatal(query)
	}
	if args[18] != nil || args[28] != nil || args[29] != w.Image {
		t.Fatal("latest nullable string defaults or book_img mapping changed")
	}
}

func TestNativeBookViewAddMainCarriesSiteReviewEvenAdmin(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	w.Policy.User.ManagerLevel = "00"
	_, args, err := nativeBookViewAddInsertPlan(w)
	if err != nil || args[16] != int64(1) {
		t.Fatal("administrator silently bypassed site isCheck", err)
	}
}

func TestNativeBookViewAddScopeAndMissingAttachmentWitnessNeverProduceSQL(t *testing.T) {
	for _, change := range []func(*NativeBookViewAddWrite){func(w *NativeBookViewAddWrite) { w.Policy.Class.UserID = 999 }, func(w *NativeBookViewAddWrite) { w.Extras.UserID = 7 }, func(w *NativeBookViewAddWrite) { w.Attachments = []NativeBookViewAddAttachment{{File: "upload/x"}} }, func(w *NativeBookViewAddWrite) { w.Policy.User.UserID = 0 }} {
		w := nativeBookViewAddWriteFixture()
		change(&w)
		query, args, err := nativeBookViewAddInsertPlan(w)
		if !errors.Is(err, ErrNativeBookViewAddStorage) || query != "" || args != nil {
			t.Fatal("unadmitted input produced SQL", err)
		}
	}
}

func TestNativeBookViewAddUnqualifiedPoolCannotOpen(t *testing.T) {
	operation, err := (NativeBookViewAddRepository{}).OpenBookViewAddWrite(context.Background(), nativeBookViewAddWriteFixture())
	if operation != nil || err == nil {
		t.Fatal("unqualified pool admitted a command")
	}
}

func TestNativeBookViewAddUncertainPhaseAndNilOperationCannotReplay(t *testing.T) {
	var operation *NativeBookViewAddOperation
	if _, err := operation.InsertMain(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal(err)
	}
	if err := operation.UpdateReward(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal(err)
	}
	if err := operation.SaveBankLogs(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal(err)
	}
	if err := operation.SetContentBeforeMain("body"); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal(err)
	}
}

func TestNativeBookViewAddPacketPlanNeverInterpolatesText(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	w.Content = "quote ' comment --"
	w.Image = "[img]opaque[/img]"
	query, args, err := nativeBookViewAddInsertPlan(w)
	if err != nil || strings.Contains(query, w.Content) || strings.Contains(query, w.Image) || args[5] != w.Content || args[29] != w.Image {
		t.Fatal("post text was interpolated", err)
	}
}

func TestNativeBookViewAddNullableOriginalCounterBecomesSnapshotOne(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	w.Extras.Count = 0
	w.Extras.RawCount = sql.NullInt64{}
	query, args, err := nativeBookViewAddInsertPlan(w)
	if err != nil || !strings.Contains(query, "BINARY a.`bbsCount` <=> BINARY ?") || nativeBookViewAddRawCount(w.Extras) != nil {
		t.Fatal("original nullable counter was fabricated", err)
	}
	if strings.Count(query, "?") != len(args) {
		t.Fatal("nullable CAS placeholder differs")
	}
	w.Extras.Count = 9
	if _, _, err := nativeBookViewAddInsertPlan(w); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("unobserved counter admitted", err)
	}
}

func TestNativeBookViewAddIDNameUsesOriginalDerivedJoinAndRawNicknameCAS(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	w.Extras.RawNickname = "raw[name]"
	w.Policy.User.Nickname = "raw［name］"
	query, _, err := nativeBookViewAddInsertPlan(w)
	if err != nil || strings.Contains(query, "a.`idname`") || !strings.Contains(query, "LEFT JOIN `wap2_smalltype`") || !strings.Contains(query, "IFNULL(s.`subclassName`,'')") {
		t.Fatal("raw user identity column invented", err)
	}
	if _, err := (NativeBookViewAddRepository{}).ReadBookViewAddProfile(context.Background(), 42, 1000, w.Policy.Now); err == nil {
		t.Fatal("missing real profile repository became a synthetic model")
	}
}
