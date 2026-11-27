package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestNativeAdminForumWebScoped00ReviewSQLActorOwnSiteAndExplicitTargetSite(t *testing.T) {
	columns, post, actor, owner, a := nativeAdminForumReviewSQLFixture()
	post[1] = sql.NullString{String: "7", Valid: true}
	q, args, packet, err := nativeAdminForumWebScoped00ReviewSQL(columns, post, actor, owner, a)
	if err != nil || !strings.HasSuffix(q, " AND t.`userid`=?") || args[len(args)-1] != int64(7) || args[4] != int64(9) || !strings.Contains(q, "BINARY a.`managerlvl`=BINARY '00'") || strings.Contains(q, "BINARY '01'") || packet <= int64(len(q)) {
		t.Fatal(q, args, packet, err)
	}
	if strings.Count(q, " <=> BINARY ?") != 45 {
		t.Fatal("complete actor/owner/post snapshot CAS lost", q)
	}
}

func TestNativeAdminForumWebScoped00ReviewSQLCrossScopeDeniedInsteadOfGlobalUpdate(t *testing.T) {
	columns, post, actor, owner, a := nativeAdminForumReviewSQLFixture()
	if _, _, _, err := nativeAdminForumWebScoped00ReviewSQL(columns, post, actor, owner, a); !errors.Is(err, ErrNativeAdminDirectForumReviewDenied) {
		t.Fatal("global site99 post admitted into site7", err)
	}
	post[1] = sql.NullString{}
	if _, _, _, err := nativeAdminForumWebScoped00ReviewSQL(columns, post, actor, owner, a); !errors.Is(err, ErrNativeAdminDirectForumReviewDenied) {
		t.Fatal("null target owner admitted", err)
	}
}

func TestNativeAdminForumWebScoped00ReviewSQLAbsenceRemainsZeroMatchWithSitePredicate(t *testing.T) {
	columns, _, actor, owner, a := nativeAdminForumReviewSQLFixture()
	q, args, _, err := nativeAdminForumWebScoped00ReviewSQL(columns, nil, actor, owner, a)
	if err != nil || !strings.Contains(q, " AND 1=0") || !strings.HasSuffix(q, " AND t.`userid`=?") || args[len(args)-1] != int64(7) {
		t.Fatal(q, args, err)
	}
}

func TestNativeAdminForumWebScoped00ReviewSQLDoesNotAddRole01SiteApprovalRestriction(t *testing.T) {
	columns, post, actor, owner, a := nativeAdminForumReviewSQLFixture()
	post[1] = sql.NullString{String: "7", Valid: true}
	columns = append(columns, "isCheck")
	actor = append(actor, sql.NullString{String: "0", Valid: true})
	owner = append(owner, sql.NullString{String: "1", Valid: true})
	if _, _, _, err := nativeAdminForumWebScoped00ReviewSQL(columns, post, actor, owner, a); err != nil {
		t.Fatal("original WEB00 incorrectly blocked by owner IsCheckSite1", err)
	}
	wrong := slices.Clone(actor)
	wrong[2] = sql.NullString{String: "01", Valid: true}
	if _, _, _, err := nativeAdminForumWebScoped00ReviewSQL(columns, post, wrong, owner, a); err == nil {
		t.Fatal("actor was coerced to a fake role00")
	}
}
