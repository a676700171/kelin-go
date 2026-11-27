package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func nativeReplyDeleteTestAuthority(role string) ([]string,[]sql.NullString,auth.NativeAdminForumRepliesAdmission) {
	names,actor,a := nativeAdminForumRepliesReviewTestAuthority(role)
	a.Command,a.IsCheckSite = "del","1"
	actor[4] = sql.NullString{String:"1",Valid:true}
	return names,actor,a
}

func TestNativeReplyDeleteScoped03And04KeepOriginalSiteApprovalFreedom(t *testing.T) {
	for _,role := range []string{"01","03","04"} {
		names,actor,a := nativeReplyDeleteTestAuthority(role)
		p,err := nativeAdminForumReplyDeleteRowsPlan("wap_bbsre",nativeAdminForumReplyColumns,nil,names,actor,actor,a)
		if err != nil || strings.Contains(p.query,"t.`devid`") || strings.Contains(p.query,"o.`isCheck`<>1") || !strings.Contains(p.query," AND t.`id`=?") || !strings.Contains(p.query,"BINARY a.`managerlvl`=BINARY ?") { t.Fatal(role,p,err) }
	}
}

func TestNativeReplyDeleteAttachmentScopeAndFullNullableCAS(t *testing.T) {
	names,actor,a := nativeReplyDeleteTestAuthority("04")
	row := make([]sql.NullString,len(nativeAdminForumDeleteAttachmentColumns)); row[0] = sql.NullString{String:"19",Valid:true}
	p,err := nativeAdminForumReplyDeleteRowsPlan("wap2_attachment",nativeAdminForumDeleteAttachmentColumns,[][]sql.NullString{row},names,actor,actor,a)
	if err != nil || !strings.Contains(p.query,"t.`siteid`=?") || !strings.Contains(p.query,"t.`book_type`='bbsre'") || !strings.Contains(p.query,"BINARY t.`manual` <=> BINARY ?") || p.args[len(p.args)-1] != nil { t.Fatal(p,err) }
	a.Global,a.Role = true,"00"; actor[3].String = "00"
	p,err = nativeAdminForumReplyDeleteRowsPlan("wap2_attachment",nativeAdminForumDeleteAttachmentColumns,nil,names,actor,actor,a)
	if err != nil || strings.Contains(p.query,"t.`siteid`=?") || !strings.Contains(p.query," AND 1=0") { t.Fatal(p,err) }
}

func TestNativeReplyDeleteRejectsRole02AndChangedActorBeforePlans(t *testing.T) {
	names,actor,a := nativeReplyDeleteTestAuthority("02")
	if _,err := nativeAdminForumReplyDeleteRowsPlan("wap_bbsre",nativeAdminForumReplyColumns,nil,names,actor,actor,a); !errors.Is(err,auth.ErrNativeAdminForumRepliesDenied) { t.Fatal(err) }
	names,actor,a = nativeReplyDeleteTestAuthority("03"); actor[3].String = "04"
	if _,err := nativeAdminForumReplyDeleteRowsPlan("wap_bbsre",nativeAdminForumReplyColumns,nil,names,actor,actor,a); err == nil { t.Fatal("actor snapshot role drift admitted") }
}

func TestNativeReplyDeleteGlobalCounterRetainsPostDeleteSourceAndZeroTarget(t *testing.T) {
	names,actor,a := nativeReplyDeleteTestAuthority("00"); a.Global = true
	p,err := nativeAdminForumReplyDeleteCounterPlan("wap_bbs","wap_bbsre",[]string{"id","book_re"},nativeAdminForumReplyColumns,nil,nil,actor,actor,names,a)
	if err != nil || !strings.Contains(p.query,"FROM `wap_bbsre` AS s WHERE s.`id`=? AND 1=0 LIMIT 1") || !strings.Contains(p.query,"t.`book_re`=t.`book_re`-1") || strings.Contains(p.query,"wap_book") || p.args[len(p.args)-1] != a.ReplyID { t.Fatal(p,err) }
}

func TestNativeReplyDeleteScopedCounterUsesBookNotForumAndRawSourceCAS(t *testing.T) {
	names,actor,a := nativeReplyDeleteTestAuthority("03")
	columns := []string{"id","bookid","content"}
	source := []sql.NullString{{String:"9",Valid:true},{String:"71",Valid:true},{}}
	target := []sql.NullString{{String:"71",Valid:true},{String:"0",Valid:true}}
	p,err := nativeAdminForumReplyDeleteCounterPlan("wap_book","wap_bookre",[]string{"id","book_re"},columns,target,source,actor,actor,names,a)
	if err != nil || !strings.Contains(p.query,"UPDATE `wap_book`") || !strings.Contains(p.query,"FROM `wap_bookre`") || !strings.Contains(p.query,"BINARY s.`content` <=> BINARY ?") || strings.Contains(p.query,"wap_bbs") { t.Fatal(p,err) }
	if _,err := nativeAdminForumReplyDeleteCounterPlan("wap_bbs","wap_bbsre",nil,nil,nil,nil,actor,actor,names,a); err == nil { t.Fatal("scoped tail silently corrected to forum tables") }
}

func TestNativeReplyDeleteCounterExpectedDecrementsZeroAndPreservesNULL(t *testing.T) {
	columns := []string{"id","book_re","other"}
	for _,cell := range []sql.NullString{{String:"0",Valid:true},{String:"-2",Valid:true},{}} {
		before := []sql.NullString{{String:"7",Valid:true},cell,{String:"keep",Valid:true}}
		after,err := nativeAdminForumReplyDeleteCounterExpected(columns,before)
		if err != nil || after[0] != before[0] || after[2] != before[2] || cell.Valid && after[1] == before[1] || !cell.Valid && after[1].Valid { t.Fatal(after,err) }
		if cell.String == "0" && after[1].String != "-1" { t.Fatal("clamped original decrement",after) }
		if !slices.Equal(before,[]sql.NullString{{String:"7",Valid:true},cell,{String:"keep",Valid:true}}) { t.Fatal("mutated before snapshot") }
	}
	if _,err := nativeAdminForumReplyDeleteCounterExpected(columns,[]sql.NullString{{},{String:"-9223372036854775808",Valid:true},{}}); err == nil { t.Fatal("Int64 underflow admitted") }
}

func TestNativeReplyDeleteRawOneRejectsSecondRowAndKeepsNULL(t *testing.T) {
	db,mock,err := sqlmock.New(); if err != nil { t.Fatal(err) }; defer db.Close()
	conn,err := db.Conn(context.Background()); if err != nil { t.Fatal(err) }; defer conn.Close()
	columns := []string{"id","book_re"}
	mock.ExpectQuery("SELECT .* FROM `wap_book` WHERE `id`=\\? LIMIT 2").WithArgs("7").WillReturnRows(sqlmock.NewRows(columns).AddRow("7",nil))
	row,err := nativeAdminForumReplyDeleteRawOne(context.Background(),conn,"wap_book",columns,sql.NullString{String:"7",Valid:true})
	if err != nil || row[1].Valid { t.Fatal(row,err) }
	mock.ExpectQuery("SELECT .* FROM `wap_book` WHERE `id`=\\? LIMIT 2").WithArgs("7").WillReturnRows(sqlmock.NewRows(columns).AddRow("7",nil).AddRow("7","1"))
	if _,err := nativeAdminForumReplyDeleteRawOne(context.Background(),conn,"wap_book",columns,sql.NullString{String:"7",Valid:true}); err == nil { t.Fatal("nonunique row guessed") }
	if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}

func TestNativeReplyDeletePacketReservationRejectsLargeCASBeforeFiles(t *testing.T) {
	names,actor,a := nativeReplyDeleteTestAuthority("00")
	row := make([]sql.NullString,len(nativeAdminForumReplyColumns)); row[6] = sql.NullString{String:strings.Repeat("x",int(nativeAdminForumReplyDeletePacketLimit)),Valid:true}
	if _,err := nativeAdminForumReplyDeleteRowsPlan("wap_bbsre",nativeAdminForumReplyColumns,[][]sql.NullString{row},names,actor,actor,a); err == nil { t.Fatal("unbounded effect plan") }
}
