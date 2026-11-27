package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// Literal complete DDL copied from 930462 queries[9], not a projected schema.
const nativeAdminGlobalForumTestDDL = "CREATE TABLE `wap_bbs` (\n"+
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n"+
	"  `userid` bigint DEFAULT '0',\n"+
	"  `book_classid` bigint DEFAULT '0',\n"+
	"  `book_title` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n"+
	"  `book_author` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n"+
	"  `book_pub` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n"+
	"  `book_content` longtext COLLATE utf8mb4_bin,\n"+
	"  `book_re` bigint DEFAULT '0',\n"+
	"  `book_click` bigint DEFAULT '0',\n"+
	"  `book_date` datetime DEFAULT NULL,\n"+
	"  `book_good` int DEFAULT '0',\n"+
	"  `book_top` int DEFAULT '0',\n"+
	"  `sysid` bigint DEFAULT '0',\n"+
	"  `reDate` datetime(3) DEFAULT NULL,\n"+
	"  `reShow` int DEFAULT '0',\n"+
	"  `suport` bigint DEFAULT '0',\n"+
	"  `oppose` bigint DEFAULT '0',\n"+
	"  `topic` bigint DEFAULT NULL,\n"+
	"  `islock` smallint DEFAULT '0',\n"+
	"  `isVote` int DEFAULT NULL,\n"+
	"  `whylock` longtext COLLATE utf8mb4_bin,\n"+
	"  `sendMoney` int DEFAULT NULL,\n"+
	"  `hasMoney` int DEFAULT NULL,\n"+
	"  `isdown` smallint DEFAULT NULL,\n"+
	"  `isCheck` smallint DEFAULT '0',\n"+
	"  `smalltype` bigint DEFAULT NULL,\n"+
	"  `MakerID` bigint DEFAULT NULL,\n"+
	"  `HangBiaoShi` int DEFAULT NULL,\n"+
	"  `viewType` smallint DEFAULT NULL,\n"+
	"  `viewMoney` bigint DEFAULT NULL,\n"+
	"  `freeMoney` bigint DEFAULT '0',\n"+
	"  `freeleftMoney` bigint DEFAULT '0',\n"+
	"  `freeRule` longtext COLLATE utf8mb4_bin,\n"+
	"  `myGetMoney` bigint NOT NULL DEFAULT '0',\n"+
	"  `book_img` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n"+
	"  `MarkSixBetID` bigint DEFAULT NULL,\n"+
	"  `MarkSixWin` int DEFAULT NULL,\n"+
	"  UNIQUE KEY `PK_id` (`id`),\n"+
	"  KEY `PK_bbs` (`userid`,`book_classid`),\n"+
	"  KEY `PK_userid` (`userid`),\n"+
	"  KEY `PK_book_classid` (`book_classid`),\n"+
	"  KEY `PK_reDate` (`reDate`)\n"+
	") ENGINE=InnoDB AUTO_INCREMENT=574 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

// Independent transcription of the receipt's view columns; \N means SQL NULL.
const nativeAdminGlobalForumTestViewMetadata = `id|bigint|NO|0|\N|\N
userid|bigint|YES|0|\N|\N
book_classid|bigint|YES|0|\N|\N
book_title|varchar(200)|YES|\N|utf8mb4|utf8mb4_bin
book_author|varchar(50)|YES|\N|utf8mb4|utf8mb4_bin
book_pub|varchar(50)|YES|\N|utf8mb4|utf8mb4_bin
book_content|longtext|YES|\N|utf8mb4|utf8mb4_bin
book_good|int|YES|0|\N|\N
book_top|int|YES|0|\N|\N
book_re|bigint|YES|0|\N|\N
book_click|bigint|YES|0|\N|\N
book_date|datetime|YES|\N|\N|\N
topic|bigint|NO|0|\N|\N
sysid|bigint|YES|0|\N|\N
islock|bigint|NO|0|\N|\N
ischeck|bigint|NO|0|\N|\N
reDate|datetime(3)|YES|\N|\N|\N
reShow|int|YES|0|\N|\N
suport|bigint|YES|0|\N|\N
oppose|bigint|YES|0|\N|\N
HangBiaoShi|int|YES|\N|\N|\N
isVote|bigint|NO|0|\N|\N
isdown|bigint|NO|0|\N|\N
sendMoney|bigint|NO|0|\N|\N
classname|varchar(50)|YES|\N|utf8mb4|utf8mb4_bin
freeMoney|bigint|YES|0|\N|\N
freeLeftMoney|bigint|YES|0|\N|\N
freeRule|longtext|YES|\N|utf8mb4|utf8mb4_bin
book_img|varchar(200)|YES|\N|utf8mb4|utf8mb4_bin
MarkSixBetID|bigint|YES|\N|\N|\N
MarkSixWin|int|YES|\N|\N|\N`

func nativeAdminGlobalForumTestFilter() NativeAdminGlobalForumFilter {
	return NativeAdminGlobalForumFilter{OrderField:"id", OrderType:1, Page:1, PageSize:15}
}

func nativeAdminGlobalForumInt(value int64) *int64 { return &value }

func nativeAdminGlobalForumMock(t *testing.T) (NativeAdminGlobalForumRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { if err := mock.ExpectationsWereMet(); err != nil { t.Error(err) }; _ = db.Close() })
	return NativeAdminGlobalForumRepository{Pool:NativeAdminDirectPool{ReadDB:db, Timeout:time.Second, Binding:nativeAdminDirectTestBinding()}}, mock
}

func nativeAdminGlobalForumExact(query string) string { return "^"+regexp.QuoteMeta(query)+"$" }

func nativeAdminGlobalForumDriverValues(values []any) []driver.Value {
	out := make([]driver.Value, len(values)); for i := range values { out[i] = values[i] }; return out
}

func nativeAdminGlobalForumTestMetadata() *sqlmock.Rows {
	rows := sqlmock.NewRows(nativeAdminGlobalForumMetadataColumns)
	for i, line := range strings.Split(nativeAdminGlobalForumTestViewMetadata,"\n") {
		fields := strings.Split(line,"|")
		values := []driver.Value{"wap_bbs_view",strconv.Itoa(i+1),fields[0],fields[1],fields[2],nil,"",nil,nil,""}
		for _, pair := range [][2]int{{3,5},{4,7},{5,8}} { if fields[pair[0]] != `\N` { values[pair[1]] = fields[pair[0]] } }
		rows.AddRow(values...)
	}
	return rows
}

func TestNativeAdminGlobalForumMetadataMatchesIndependentReceiptFixture(t *testing.T) {
	lines := strings.Split(nativeAdminGlobalForumTestViewMetadata,"\n")
	if len(lines)!=31 || len(nativeAdminGlobalForumMetadata)!=31 || len(nativeAdminGlobalForumColumns)!=31 { t.Fatal("current view is not 31 columns") }
	for i,line:=range lines {
		fields:=strings.Split(line,"|"); row:=nativeAdminGlobalForumExpectedMetadata(i)
		if row[0].String!="wap_bbs_view" || row[1].String!=strconv.Itoa(i+1) || row[2].String!=fields[0] || row[3].String!=fields[1] || row[4].String!=fields[2] || nativeAdminGlobalForumColumns[i]!=fields[0] { t.Fatal("receipt name/type/ordinal drift",i,row) }
		for _,pair:=range [][2]int{{3,5},{4,7},{5,8}} { field:=fields[pair[0]];want:=sql.NullString{};if field!=`\N` {want=sql.NullString{String:field,Valid:true}};if row[pair[1]]!=want {t.Fatal("receipt default/charset/collation drift",i,pair,row)} }
		if row[6]!=(sql.NullString{String:"",Valid:true}) || row[9]!=(sql.NullString{String:"",Valid:true}) {t.Fatal("extra/generation empty cells changed",i)}
	}
}

func expectNativeAdminGlobalForumGuard(mock sqlmock.Sqlmock) {
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbs", nativeAdminGlobalForumTestDDL))
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminGlobalForumViewKindSQL)).WithArgs(nativeAdminDirectTestBinding().Schema, "wap_bbs_view").WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME","TABLE_TYPE"}).AddRow("wap_bbs_view","VIEW"))
	mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminGlobalForumMetadataSQL)).WithArgs(nativeAdminDirectTestBinding().Schema, "wap_bbs_view").WillReturnRows(nativeAdminGlobalForumTestMetadata()).RowsWillBeClosed()
}

func nativeAdminGlobalForumTestRow(id int64) []driver.Value {
	values := make([]driver.Value, 31)
	for i, meta := range nativeAdminGlobalForumMetadata { if meta.nullable == "NO" { values[i] = "0" } }
	values[0], values[1], values[2] = strconv.FormatInt(id,10), "1000", "7"
	values[3], values[4], values[5], values[6] = "title <raw>", "author", "1003", "content O'Reilly%_[]"
	values[7], values[8], values[9], values[10] = "2", "-1", "12", "99"
	values[11], values[16], values[24], values[30] = "2026-11-15 01:02:03", "2026-11-15 01:02:03.123", "class <raw>", "-7"
	return values
}

func expectNativeAdminGlobalForumData(mock sqlmock.Sqlmock, filter NativeAdminGlobalForumFilter, total int64, records ...[]driver.Value) {
	plan, err := nativeAdminGlobalForumQueryPlan(filter); if err != nil { panic(err) }
	list, offset, err := nativeAdminGlobalForumPager(total, plan.filter); if err != nil { panic(err) }
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE "+plan.where)).WithArgs(nativeAdminGlobalForumDriverValues(plan.args)...).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total)).RowsWillBeClosed()
	rows := sqlmock.NewRows(nativeAdminGlobalForumColumns); for _, record := range records { rows.AddRow(record...) }
	args := append(slices.Clone(plan.args), int64(list.PageSize), offset)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT "+nativeAdminGlobalForumProjection()+" FROM `wap_bbs_view` WHERE "+plan.where+" ORDER BY "+plan.order+" LIMIT ? OFFSET ?")).WithArgs(nativeAdminGlobalForumDriverValues(args)...).WillReturnRows(rows).RowsWillBeClosed()
}

func TestNativeAdminGlobalForumPlanGlobalUnselectedAndZeroNegativeIDs(t *testing.T) {
	filter := nativeAdminGlobalForumTestFilter()
	plan, err := nativeAdminGlobalForumQueryPlan(filter)
	if err != nil || plan.where != "1=1" || len(plan.args) != 0 || plan.order != "`id` DESC" { t.Fatal("unselected became a scoped/status exclusion", plan, err) }
	filter.Check, filter.ClassID, filter.SiteID = nativeAdminGlobalForumInt(0), nativeAdminGlobalForumInt(0), nativeAdminGlobalForumInt(-9)
	plan, err = nativeAdminGlobalForumQueryPlan(filter)
	if err != nil || plan.where != "1=1 AND `ischeck`=? AND `book_classid`=? AND `userid`=?" || !reflect.DeepEqual(plan.args, []any{int64(0),int64(0),int64(-9)}) { t.Fatal("zero/negative pointer changed into missing", plan, err) }
	*filter.Check, *filter.ClassID, *filter.SiteID = 1, 42, 43
	if *plan.filter.Check != 0 || *plan.filter.ClassID != 0 || *plan.filter.SiteID != -9 { t.Fatal("plan aliases caller pointers") }
}

func TestNativeAdminGlobalForumPlanBindAndSearchEventSeparatePrecedence(t *testing.T) {
	filter := nativeAdminGlobalForumTestFilter()
	filter.Check, filter.ClassID, filter.SiteID = nativeAdminGlobalForumInt(1), nativeAdminGlobalForumInt(8), nativeAdminGlobalForumInt(9)
	filter.Keyword = " O'Reilly%_[]&lt; "
	for _, search := range []bool{false,true} {
		filter.SearchEvent = search
		plan, err := nativeAdminGlobalForumQueryPlan(filter)
		where := "1=1 AND `ischeck`=? AND `book_classid`=? AND `userid`=? AND (`book_title` LIKE ? OR `book_content` LIKE ?)"
		args := []any{int64(1),int64(8),int64(9), "%"+filter.Keyword, "%"+filter.Keyword}
		if search { where = "1=1 AND `ischeck`=? AND `userid`=? AND `book_classid`=? AND `book_title` LIKE ? OR `book_content` LIKE ?"; args[1], args[2] = int64(9),int64(8) }
		if err != nil || plan.where != where || !reflect.DeepEqual(plan.args,args) || strings.Contains(plan.where,filter.Keyword) { t.Fatal("search precedence/wildcard/parameterization changed", search, plan, err) }
	}
}

func TestNativeAdminGlobalForumSortClosedEightNamesAndDirection(t *testing.T) {
	for _, field := range []string{"", "id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date"} {
		for _, direction := range []int{0,1} {
			filter := nativeAdminGlobalForumTestFilter(); filter.OrderField, filter.OrderType = field,direction
			plan, err := nativeAdminGlobalForumQueryPlan(filter); wantField := field; if field == "" { wantField = "id" }; wantDirection := "ASC"; if direction == 1 { wantDirection = "DESC" }
			if err != nil || plan.order != "`"+wantField+"` "+wantDirection || strings.Contains(plan.order,",") { t.Fatal("sort guessed title/ties or direction", plan, err) }
		}
	}
	for _, field := range []string{"book_title", "ID", "isCheck", "id DESC", "id` LIMIT 1", "classname;UPDATE", "book_re,id"} {
		filter := nativeAdminGlobalForumTestFilter(); filter.OrderField = field
		if _, err := nativeAdminGlobalForumQueryPlan(filter); !errors.Is(err,ErrAdminForumInput) { t.Fatal("foreign sort admitted", field, err) }
	}
}

func TestNativeAdminGlobalForumPagerExplicitSizeAndInt32Count(t *testing.T) {
	cases := []struct{total int64; page,size,wantPage,wantPages int; offset int64}{
		{0,1,15,1,1,0}, {0,999,25,1,1,0}, {16,999,15,2,2,15}, {15,1,15,1,1,0},
		{16,1,999,1,1,0}, {math.MaxInt32,math.MaxInt32,1,math.MaxInt32,math.MaxInt32,math.MaxInt32-1},
		{math.MaxInt32,math.MaxInt32,math.MaxInt32,1,1,0},
	}
	for _, c := range cases {
		filter := nativeAdminGlobalForumTestFilter(); filter.Page, filter.PageSize = c.page,c.size
		list, offset, err := nativeAdminGlobalForumPager(c.total,filter)
		if err != nil || list.Page != c.wantPage || list.Pages != c.wantPages || list.PageSize != c.size || list.Total != c.total || offset != c.offset { t.Fatal("pager/domain changed", c,list,offset,err) }
	}
	for _, total := range []int64{-1,math.MaxInt32+1,math.MaxInt64} { if _,_,err := nativeAdminGlobalForumPager(total,nativeAdminGlobalForumTestFilter()); err == nil { t.Fatal("foreign count admitted",total) } }
}

func TestNativeAdminGlobalForumCloneDeepCopiesAllPointersRowsAndPosts(t *testing.T) {
	page := NativeAdminGlobalForumPage{Filter:nativeAdminGlobalForumTestFilter(), List:AdminForumList{Posts:[]AdminForumPost{{ID:9,Title:"original"}}}, Rows:[]NativeAdminGlobalForumRow{{}}}
	page.Filter.Check,page.Filter.ClassID,page.Filter.SiteID = nativeAdminGlobalForumInt(0),nativeAdminGlobalForumInt(-1),nativeAdminGlobalForumInt(2)
	page.Rows[0].Cells[6] = sql.NullString{String:"raw",Valid:true}
	copy := CloneNativeAdminGlobalForumPage(page)
	*copy.Filter.Check,*copy.Filter.ClassID,*copy.Filter.SiteID = 1,8,9
	copy.List.Posts[0].Title = "changed"; copy.Rows[0].Cells[6] = sql.NullString{}
	if *page.Filter.Check != 0 || *page.Filter.ClassID != -1 || *page.Filter.SiteID != 2 || page.List.Posts[0].Title != "original" || page.Rows[0].Cells[6].String != "raw" { t.Fatal("clone aliases published DTO",page) }
	columns := NativeAdminGlobalForumColumns(); columns[0] = "tampered"
	if cell,ok := page.Rows[0].Column("book_content"); !ok || cell.String != "raw" || NativeAdminGlobalForumColumns()[0] != "id" { t.Fatal("column access aliases identities") }
	if _,ok := page.Rows[0].Column("whylock"); ok { t.Fatal("missing view field invented") }
	if !reflect.DeepEqual(CloneNativeAdminGlobalForumPage(NativeAdminGlobalForumPage{}),NativeAdminGlobalForumPage{}) { t.Fatal("clone invented empty data") }
}

func TestNativeAdminGlobalForumCompleteDDLAndAllocatorOnly(t *testing.T) {
	if !nativeAdminGlobalForumBBSProven(nativeAdminGlobalForumTestDDL) || !nativeAdminGlobalForumBBSProven(strings.ReplaceAll(nativeAdminGlobalForumTestDDL,"\n","\r\n")) || !nativeAdminGlobalForumBBSProven(strings.Replace(nativeAdminGlobalForumTestDDL,"AUTO_INCREMENT=574","AUTO_INCREMENT=999999",1)) { t.Fatal("admitted current DDL was rejected") }
	for _, ddl := range []string{
		strings.Replace(nativeAdminGlobalForumTestDDL,"`isCheck` smallint DEFAULT '0'","`isCheck` smallint NOT NULL DEFAULT '0'",1),
		strings.Replace(nativeAdminGlobalForumTestDDL,"`reDate` datetime(3)","`reDate` datetime",1),
		strings.Replace(nativeAdminGlobalForumTestDDL,"UNIQUE KEY `PK_id`","KEY `PK_id`",1),
		strings.Replace(nativeAdminGlobalForumTestDDL,"ROW_FORMAT=DYNAMIC","ROW_FORMAT=COMPACT",1),
		strings.Replace(nativeAdminGlobalForumTestDDL,"`book_pub` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL","`book_pub` varchar(50) COLLATE utf8mb4_bin DEFAULT ' AUTO_INCREMENT=123'",1),
		nativeAdminGlobalForumTestDDL+"\n", strings.Replace(nativeAdminGlobalForumTestDDL,"AUTO_INCREMENT=574","AUTO_INCREMENT=1 AUTO_INCREMENT=2",1),
	} { if nativeAdminGlobalForumBBSProven(ddl) { t.Fatal("unrelated DDL drift was normalized") } }
}

func TestNativeAdminGlobalForumInvalidStopsBeforeLease(t *testing.T) {
	r,mock := nativeAdminGlobalForumMock(t); _ = mock
	for _, scenario := range []string{"page_zero","page_negative","size_zero","size_negative","direction_negative","direction_two","check_negative","check_two","utf8","sort"} {
		filter := nativeAdminGlobalForumTestFilter()
		switch scenario { case "page_zero":filter.Page=0; case "page_negative":filter.Page=-1; case "size_zero":filter.PageSize=0; case "size_negative":filter.PageSize=-1; case "direction_negative":filter.OrderType=-1; case "direction_two":filter.OrderType=2; case "check_negative":filter.Check=nativeAdminGlobalForumInt(-1); case "check_two":filter.Check=nativeAdminGlobalForumInt(2); case "utf8":filter.Keyword=string([]byte{0xff}); case "sort":filter.OrderField="id;DELETE" }
		if out,err := r.List(context.Background(),filter); !errors.Is(err,ErrAdminForumInput) || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) { t.Fatal("invalid input reached lease",scenario,out,err) }
	}
	if out,err := r.List(nil,nativeAdminGlobalForumTestFilter()); !errors.Is(err,ErrNativeAdminDirectPool) || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) { t.Fatal("nil context admitted",out,err) }
}

func TestNativeAdminGlobalForumListRealBaseCountViewPagingAndNullableFullRows(t *testing.T) {
	r,mock := nativeAdminGlobalForumMock(t)
	filter := nativeAdminGlobalForumTestFilter(); filter.Page,filter.PageSize = 999,15
	row := nativeAdminGlobalForumTestRow(9); row[1],row[2],row[3],row[4],row[5],row[9],row[10],row[11],row[24] = nil,nil,nil,nil,nil,nil,nil,nil,nil
	row[15] = "2"
	expectNativeAdminDirectBinding(mock); expectNativeAdminGlobalForumGuard(mock)
	expectNativeAdminGlobalForumData(mock,filter,16,row)
	expectNativeAdminGlobalForumGuard(mock)
	out,err := r.List(context.Background(),filter)
	if err != nil || out.List.Total != 16 || out.List.Page != 2 || out.Filter.Page != 2 || out.List.Pages != 2 || out.List.PageSize != 15 || len(out.List.Posts) != 1 || len(out.Rows) != 1 { t.Fatal("real global list receipt changed",out,err) }
	post := out.List.Posts[0]
	if post.SiteID != 0 || post.ClassID != 0 || post.Title != "" || post.Date != "" || post.ClassName != "" || post.Check != 2 || post.WhyLock != "" || post.ClassAdmin != "" || post.Good != 2 || post.Top != -1 { t.Fatal("view NULL/other-state display invented",post) }
	if out.Rows[0].Cells[1].Valid || out.Rows[0].Cells[11].Valid || out.Rows[0].Cells[6].String != "content O'Reilly%_[]" || out.Rows[0].Cells[16].String != "2026-11-15 01:02:03.123" || out.Rows[0].Cells[30].String != "-7" { t.Fatal("raw31 cells mutated",out.Rows) }
}

func TestNativeAdminGlobalForumListFilteredSearchEventUsesExactPlan(t *testing.T) {
	for _, event := range []bool{false,true} {
		t.Run(strconv.FormatBool(event),func(t *testing.T) {
			r,mock := nativeAdminGlobalForumMock(t); filter:=nativeAdminGlobalForumTestFilter()
			filter.Check,filter.ClassID,filter.SiteID = nativeAdminGlobalForumInt(0),nativeAdminGlobalForumInt(0),nativeAdminGlobalForumInt(-5)
			filter.Keyword,filter.SearchEvent,filter.OrderField,filter.OrderType = "O'Reilly%_[]",event,"classname",0
			row := nativeAdminGlobalForumTestRow(7); row[1],row[2] = "-5","0"
			expectNativeAdminDirectBinding(mock); expectNativeAdminGlobalForumGuard(mock); expectNativeAdminGlobalForumData(mock,filter,1,row); expectNativeAdminGlobalForumGuard(mock)
			if out,err := r.List(context.Background(),filter); err != nil || len(out.Rows) != 1 || out.Filter.SearchEvent != event || *out.Filter.ClassID != 0 || *out.Filter.SiteID != -5 { t.Fatal("bound request plan changed",out,err) }
		})
	}
}

func TestNativeAdminGlobalForumListEmptyAndBaseViewMissingRows(t *testing.T) {
	for _, total := range []int64{0,1,99} {
		t.Run(strconv.FormatInt(total,10),func(t *testing.T) {
			r,mock:=nativeAdminGlobalForumMock(t); filter:=nativeAdminGlobalForumTestFilter(); filter.Check=nativeAdminGlobalForumInt(1)
			expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock);expectNativeAdminGlobalForumData(mock,filter,total);expectNativeAdminGlobalForumGuard(mock)
			out,err:=r.List(context.Background(),filter)
			if err != nil || out.List.Total != total || len(out.Rows) != 0 || len(out.List.Posts) != 0 { t.Fatal("missing view rows were fabricated/recounted",out,err) }
		})
	}
}

func TestNativeAdminGlobalForumListDoesNotInventTieBreakersOrStatusExclusions(t *testing.T) {
	r,mock:=nativeAdminGlobalForumMock(t); filter:=nativeAdminGlobalForumTestFilter();filter.OrderField="book_re"
	first,second:=nativeAdminGlobalForumTestRow(-1),nativeAdminGlobalForumTestRow(-1);first[15],second[15]="-7","2"
	expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock);expectNativeAdminGlobalForumData(mock,filter,2,first,second);expectNativeAdminGlobalForumGuard(mock)
	out,err:=r.List(context.Background(),filter)
	if err != nil || len(out.Rows) != 2 || out.List.Posts[0].ID != -1 || out.List.Posts[1].ID != -1 || out.List.Posts[0].Check != -7 || out.List.Posts[1].Check != 2 { t.Fatal("legal current view rows/ties excluded",out,err) }
}

func TestNativeAdminGlobalForumGuardRejectsMetadataBeforeCount(t *testing.T) {
	for _, scenario:=range []string{"binding","name","ddl","view_kind","view_name","view_query","query","projection","missing","extra","column_case","type","nullable","default_null","charset","collation","generation","ordinal","row","early_close"} {
		t.Run(scenario,func(t *testing.T) {
			r,mock:=nativeAdminGlobalForumMock(t);filter:=nativeAdminGlobalForumTestFilter()
			expectNativeAdminDirectBinding(mock)
			if scenario=="binding" { mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("binding changed")) } else {
				expectNativeAdminDirectBinding(mock)
				name,ddl:="wap_bbs",nativeAdminGlobalForumTestDDL
				if scenario=="name" {name="other"};if scenario=="ddl" {ddl=strings.Replace(ddl,"datetime(3)","datetime(2)",1)}
				mock.ExpectQuery(nativeAdminGlobalForumExact("SHOW CREATE TABLE `wap_bbs`")).WillReturnRows(sqlmock.NewRows([]string{"Table","Create Table"}).AddRow(name,ddl))
				if scenario!="name" && scenario!="ddl" {
					view,kind:="wap_bbs_view","VIEW";if scenario=="view_kind" {kind="BASE TABLE"};if scenario=="view_name" {view="other"}
					ve:=mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminGlobalForumViewKindSQL)).WithArgs(nativeAdminDirectTestBinding().Schema,"wap_bbs_view")
					if scenario=="view_query" {ve.WillReturnError(errors.New("view identity unavailable"))} else {ve.WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME","TABLE_TYPE"}).AddRow(view,kind))}
					if scenario!="view_kind" && scenario!="view_name" && scenario!="view_query" {
					e:=mock.ExpectQuery(nativeAdminGlobalForumExact(nativeAdminGlobalForumMetadataSQL)).WithArgs(nativeAdminDirectTestBinding().Schema,"wap_bbs_view")
					if scenario=="query" {e.WillReturnError(errors.New("metadata hidden"))} else {
						columns:=slices.Clone(nativeAdminGlobalForumMetadataColumns);if scenario=="projection" || scenario=="early_close" {columns[0]="other"}
						rows:=sqlmock.NewRows(columns);limit:=31;if scenario=="missing" {limit=30};if scenario=="extra" {limit=32}
						for i:=0;i<limit;i++ {
							index:=i;if index==31 {index=30}; row:=nativeAdminGlobalForumExpectedMetadata(index)
							if i==3 {switch scenario {case "column_case":row[2].String="Book_Title";case "type":row[3].String="varchar(199)";case "nullable":row[4].String="NO";case "default_null":row[5]=sql.NullString{String:"",Valid:true};case "charset":row[7].String="utf8";case "collation":row[8].String="utf8mb4_general_ci";case "generation":row[9].String="1";case "ordinal":row[1].String="3"}}
							values:=make([]driver.Value,10);for j,cell:=range row {if cell.Valid {values[j]=cell.String}};rows.AddRow(values...)
						}
						if scenario=="row" {rows.RowError(0,errors.New("metadata stream"))};if scenario=="early_close" {rows.CloseError(errors.New("metadata early close"))}
						e.WillReturnRows(rows).RowsWillBeClosed()
					}
					}
				}
			}
			out,err:=r.List(context.Background(),filter)
			if err==nil || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) {t.Fatal("unproven metadata published/count executed",scenario,out,err)}
			if scenario=="early_close" && !strings.Contains(err.Error(),"metadata early close") {t.Fatal("explicit metadata close error was lost",err)}
		})
	}
}

func TestNativeAdminGlobalForumListCountFailuresPublishNothing(t *testing.T) {
	for _, scenario:=range []string{"query","projection","zero_rows","two_rows","negative","overflow","null","scan","row","early_close"} {
		t.Run(scenario,func(t *testing.T) {
			r,mock:=nativeAdminGlobalForumMock(t);filter:=nativeAdminGlobalForumTestFilter()
			expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock)
			e:=mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE 1=1"))
			if scenario=="query" {e.WillReturnError(errors.New("count query failed"))} else {
				columns:=[]string{"total"};if scenario=="projection" || scenario=="early_close" {columns[0]="other"};rows:=sqlmock.NewRows(columns)
				var value driver.Value=int64(1);switch scenario {case "negative":value=int64(-1);case "overflow":value=int64(math.MaxInt32+1);case "null":value=nil;case "scan":value="notcount"}
				if scenario!="zero_rows" {rows.AddRow(value)};if scenario=="two_rows" {rows.AddRow(int64(1))};if scenario=="row" {rows.RowError(0,errors.New("count row"))};if scenario=="early_close" {rows.CloseError(errors.New("count early close"))}
				e.WillReturnRows(rows).RowsWillBeClosed()
			}
			out,err:=r.List(context.Background(),filter);if err==nil || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) {t.Fatal("count failure published data",scenario,out,err)}
			if scenario=="early_close" && !strings.Contains(err.Error(),"count early close") {t.Fatal("explicit count close error was lost",err)}
		})
	}
}

func TestNativeAdminGlobalForumListRowFailuresPublishNothing(t *testing.T) {
	for _, scenario:=range []string{"query","projection","utf8","numeric","int32","nonnull_null","date","row","early_close","too_many","base_zero"} {
		t.Run(scenario,func(t *testing.T) {
			r,mock:=nativeAdminGlobalForumMock(t);filter:=nativeAdminGlobalForumTestFilter();filter.PageSize=1
			expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock)
			total:=int64(1);if scenario=="base_zero" {total=0}
			mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE 1=1")).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total)).RowsWillBeClosed()
			e:=mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT "+nativeAdminGlobalForumProjection()+" FROM `wap_bbs_view` WHERE 1=1 ORDER BY `id` DESC LIMIT ? OFFSET ?")).WithArgs(int64(1),int64(0))
			if scenario=="query" {e.WillReturnError(errors.New("page query failed"))} else {
				columns:=slices.Clone(nativeAdminGlobalForumColumns);if scenario=="projection" || scenario=="early_close" {columns[30]="other"};row:=nativeAdminGlobalForumTestRow(1)
				switch scenario {case "utf8":row[6]=string([]byte{0xff});case "numeric":row[9]="01";case "int32":row[30]=strconv.FormatInt(math.MaxInt32+1,10);case "nonnull_null":row[15]=nil;case "date":row[16]="2026-99-15 01:02:03.123"}
				rows:=sqlmock.NewRows(columns).AddRow(row...);if scenario=="too_many" {rows.AddRow(nativeAdminGlobalForumTestRow(2)...)};if scenario=="row" {rows.RowError(0,errors.New("page row"))};if scenario=="early_close" {rows.CloseError(errors.New("page early close"))};e.WillReturnRows(rows).RowsWillBeClosed()
			}
			out,err:=r.List(context.Background(),filter);if err==nil || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) {t.Fatal("page failure published partial receipt",scenario,out,err)}
			if scenario=="early_close" && !strings.Contains(err.Error(),"page early close") {t.Fatal("explicit page close error was lost",err)}
		})
	}
}

func TestNativeAdminGlobalForumListFinalLeaseGuardRejectsAfterRows(t *testing.T) {
	r,mock:=nativeAdminGlobalForumMock(t);filter:=nativeAdminGlobalForumTestFilter()
	expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock);expectNativeAdminGlobalForumData(mock,filter,1,nativeAdminGlobalForumTestRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("final lease changed"))
	out,err:=r.List(context.Background(),filter);if err==nil || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) {t.Fatal("pre-final-guard page leaked",out,err)}
}

func TestNativeAdminGlobalForumListCancellationIsNotAnEmptySuccess(t *testing.T) {
	r,mock:=nativeAdminGlobalForumMock(t);r.Pool.Timeout=250*time.Millisecond
	expectNativeAdminDirectBinding(mock);expectNativeAdminGlobalForumGuard(mock)
	mock.ExpectQuery(nativeAdminGlobalForumExact("SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE 1=1")).WillDelayFor(time.Second).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(int64(0)))
	out,err:=r.List(context.Background(),nativeAdminGlobalForumTestFilter());if err==nil || !reflect.DeepEqual(out,NativeAdminGlobalForumPage{}) {t.Fatal("cancelled count became empty receipt",out,err)}
}
