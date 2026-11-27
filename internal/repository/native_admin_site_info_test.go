package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func nativeSiteInfoTestRepository(t *testing.T) (NativeAdminSiteInfoRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil { t.Error(err) }
		_ = db.Close()
	})
	return NativeAdminSiteInfoRepository{Pool: NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second,
		Binding: nativeAdminDirectTestBinding()}, Now: func() time.Time {
		return time.Date(2026,11,16,12,0,0,0,legacy.Shanghai())
	}}, mock
}

func setNativeSiteInfoTestCell(t *testing.T, owner *nativeDefaultsOwner, name, value string) {
	t.Helper()
	i := slices.IndexFunc(owner.columns,func(column string) bool {return strings.EqualFold(column,name)})
	if i < 0 {t.Fatal("missing owner fixture column",name)}
	owner.cells[i] = sql.NullString{String:value,Valid:true}
}

func nativeSiteInfoTestOwner(t *testing.T, layout bool) *nativeDefaultsOwner {
	t.Helper()
	owner := nativeDefaultsTestOwner(t,layout)
	for name,value := range map[string]string{
		"sitename":"original title", "sitemoneyname":"coin", "MaxPerPage_Default":"10", "MaxPerPage_Content":"1000",
		"MaxFileSize":"1024", "UpFileType":"jpg|png", "CharFilter":"filter", "UAFilter":"UA_IP",
		"MailServer":"welcome", "MailServerPassWord":"100", "sitetype":"2", "LockUser":"0",
		"sitespace":"50", "myspace":"20", "siteVIP":"1", "endTime":"2026-11-20 23:59:59",
	} {setNativeSiteInfoTestCell(t,owner,name,value)}
	return owner
}

func nativeSiteInfoTestInput(t *testing.T, r NativeAdminSiteInfoRepository, owner *nativeDefaultsOwner) auth.NativeAdminSiteInfoInput {
	t.Helper()
	view,err:=nativeSiteInfoView(1000,owner,r.Now())
	if err!=nil {t.Fatal(err)}
	var input auth.NativeAdminSiteInfoInput
	for i,value:=range view.Fields {input.Fields[i]=legacy.TextFromString(value)}
	return input
}

func nativeSiteInfoTestPlan(t *testing.T, input auth.NativeAdminSiteInfoInput) wapBaseSiteInfoPlan {
	t.Helper()
	parameters,err:=auth.NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"),input)
	if err!=nil {t.Fatal(err)}
	plan,err:=planWAPBaseSiteInfo(1,legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL),parameters)
	if err!=nil {t.Fatal(err)}
	return plan
}

func expectNativeSiteInfoTestTypes(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeSiteInfoTypesSQL)).WillReturnRows(
		sqlmock.NewRows([]string{"ID","classname","rank"}).AddRow("2","second", "1").AddRow("1","first","2"))
}

func expectNativeSiteInfoTestRead(mock sqlmock.Sqlmock, owner *nativeDefaultsOwner) {
	expectNativeDefaultsRead(mock,owner.columns,owner)
	expectNativeSiteInfoTestTypes(mock)
}

// A read-admitted detached fixture exercises post-admission logic only. It does
// not fabricate a qualified MySQL command pool or test an actual database write.
func nativeSiteInfoTestDetachedLease(t *testing.T,r NativeAdminSiteInfoRepository,mock sqlmock.Sqlmock,layout bool) (*sql.Conn,context.Context,[]string) {
	t.Helper()
	if database.LegacyCommandUsesMatchedRows(r.Pool.CommandDB) {t.Fatal("fixture unexpectedly command-qualified")}
	expectNativeDefaultsDirectGuard(t,mock,layout)
	conn,ctx,cancel,columns,err:=r.open(context.Background(),false)
	if err!=nil {t.Fatal(err)}
	t.Cleanup(func(){_ = conn.Close();cancel()})
	return conn,ctx,columns
}

func expectNativeSiteInfoTestWrite(t *testing.T,mock sqlmock.Sqlmock,owner *nativeDefaultsOwner,plan wapBaseSiteInfoPlan) (*sqlmock.ExpectedExec,*nativeDefaultsOwner) {
	t.Helper()
	query,args,_,cells,err:=nativeSiteInfoUpdate(owner,plan)
	if err!=nil {t.Fatal(err)}
	values:=make([]driver.Value,len(args))
	for i:=range args {values[i]=args[i]}
	fresh:=cloneNativeDefaultsTestOwner(owner)
	fresh.cells=cells
	return mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(values...),fresh
}

func TestNativeAdminSiteInfoDirectReadProjectionAndCategoryOrder(t *testing.T) {
	for _,layout:=range []bool{false,true} {
		t.Run(strconv.FormatBool(layout),func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			owner:=nativeSiteInfoTestOwner(t,layout)
			setNativeSiteInfoTestCell(t,owner,"MaxPerPage_Content","5")
			parts:=strings.Split(owner.cells[nativeDefaultsVersionColumn].String,"|")
			parts[30]="1"
			owner.cells[nativeDefaultsVersionColumn].String=strings.Join(parts,"|")
			expectNativeDefaultsDirectGuard(t,mock,layout)
			expectNativeSiteInfoTestRead(mock,owner)
			view,err:=r.Read(context.Background(),1000)
			if err!=nil || view.SiteID!=1000 || view.OwnerID!=1000 || view.Revision!=nativeSiteInfoRevision(1000,owner) {t.Fatal("direct owner witness",err)}
			if view.Fields[3]!="100" || view.Fields[7]!="UA" || view.Fields[8]!="IP" || view.Fields[9]!="welcome" || view.Fields[10]!="100" {t.Fatal("original site-info field projection changed",view.Fields)}
			if !view.VIP || !view.Audit || view.EndTime!="2026-11-20(4天)" || view.EndTimeRaw!="2026-11-20 23:59:59" {t.Fatal("site-info status/date projection changed",view)}
			if !slices.Equal(view.Types,[]NativeAdminSiteInfoType{{ID:2,Name:"second"},{ID:1,Name:"first"}}) || !strings.HasSuffix(nativeSiteInfoTypesSQL,"ORDER BY `rank` ASC") {t.Fatal("category SQL/projection changed")}
			encoded,err:=json.Marshal(view)
			if err!=nil || strings.Contains(string(encoded),"private-") || strings.Contains(string(encoded),"server-par64") {t.Fatal("raw private owner row leaked",err)}
		})
	}
}

func TestNativeAdminSiteInfoDirectInvalidBeforeLeaseAndUnqualifiedCommand(t *testing.T) {
	for _,failure:=range []string{"site","revision","nil_context","clock","read_db","command_db","timeout","binding","missing","integer","surrogate","unqualified"} {
		t.Run(failure,func(t *testing.T){
			r,_:=nativeSiteInfoTestRepository(t)
			owner:=nativeSiteInfoTestOwner(t,true)
			input:=nativeSiteInfoTestInput(t,r,owner)
			siteID,revision,ctx:=int64(1000),nativeSiteInfoRevision(1000,owner),context.Background()
			switch failure {
			case "site":siteID=0
			case "revision":revision="bad"
			case "nil_context":ctx=nil
			case "clock":r.Now=nil
			case "read_db":r.Pool.ReadDB=nil
			case "command_db":r.Pool.CommandDB=nil
			case "timeout":r.Pool.Timeout=0
			case "binding":r.Pool.Binding.Schema=""
			case "missing":input.Fields[10]=nil
			case "integer":input.Fields[2]=legacy.TextFromString("32768")
			case "surrogate":input.Fields[0]=legacy.Text{0xd800}
			}
			if failure!="read_db" {
				result,err:=r.Save(ctx,siteID,revision,input)
				if err==nil || result.WriteAttempted || result.State!=NativeAdminSiteInfoNotWritten {t.Fatal("invalid or unqualified command reached a write",err,result.State)}
			}
			if slices.Contains([]string{"site","nil_context","clock","read_db","timeout","binding"},failure) {
				if view,err:=r.Read(ctx,siteID);err==nil || view.Revision!="" {t.Fatal("invalid read reached owner",err)}
			}
		})
	}
}

func TestNativeAdminSiteInfoDirectReadRejectsUnknownRowsAndTypes(t *testing.T) {
	for _,failure:=range []string{"missing","duplicate","owner","site","locked","number","utf8","date","projection","type_query","type_columns","type_number","type_utf8","type_row"} {
		t.Run(failure,func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			owner:=nativeSiteInfoTestOwner(t,true)
			switch failure {
			case "owner":owner.cells[0].String="1001"
			case "site":owner.cells[1].String="1001"
			case "locked":setNativeSiteInfoTestCell(t,owner,"LockUser","1")
			case "number":setNativeSiteInfoTestCell(t,owner,"MaxPerPage_Content","not-a-number")
			case "utf8":setNativeSiteInfoTestCell(t,owner,"MailServer",string([]byte{0xff}))
			case "date":setNativeSiteInfoTestCell(t,owner,"endTime","not-a-date")
			}
			expectNativeDefaultsDirectGuard(t,mock,true)
			switch failure {
			case "missing":expectNativeDefaultsRead(mock,owner.columns)
			case "duplicate":expectNativeDefaultsRead(mock,owner.columns,owner,cloneNativeDefaultsTestOwner(owner))
			case "projection":mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(owner.columns))).WithArgs(int64(1000),int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"userid"}))
			default:expectNativeDefaultsRead(mock,owner.columns,owner)
			}
			if strings.HasPrefix(failure,"type_") {
				query:=mock.ExpectQuery(regexp.QuoteMeta(nativeSiteInfoTypesSQL))
				switch failure {
				case "type_query":query.WillReturnError(errors.New("type query failed"))
				case "type_columns":query.WillReturnRows(sqlmock.NewRows([]string{"ID","classname"}))
				default:
					id,name:="1","category"
					if failure=="type_number" {id="9223372036854775808"}
					if failure=="type_utf8" {name=string([]byte{0xff})}
					rows:=sqlmock.NewRows([]string{"ID","classname","rank"}).AddRow(id,name,"1")
					if failure=="type_row" {rows.RowError(0,errors.New("type row failed"))}
					query.WillReturnRows(rows)
				}
			}
			if view,err:=r.Read(context.Background(),1000);err==nil || view.Revision!="" {t.Fatal("unknown owner/type projection accepted",err)}
		})
	}
}

func TestNativeAdminSiteInfoFullRevisionAndOnlyOriginalElevenSET(t *testing.T) {
	for _,layout:=range []bool{false,true} {
		r,_:=nativeSiteInfoTestRepository(t)
		owner:=nativeSiteInfoTestOwner(t,layout)
		revision:=nativeSiteInfoRevision(1000,owner)
		for i:=range owner.cells {
			changed:=cloneNativeDefaultsTestOwner(owner)
			changed.cells[i]=sql.NullString{String:owner.cells[i].String+"x",Valid:true}
			if nativeSiteInfoRevision(1000,changed)==revision {t.Fatal("revision omitted complete raw cell",owner.columns[i])}
			changed.cells[i]=sql.NullString{}
			empty:=cloneNativeDefaultsTestOwner(changed)
			empty.cells[i]=sql.NullString{Valid:true}
			if nativeSiteInfoRevision(1000,changed)==nativeSiteInfoRevision(1000,empty) {t.Fatal("NULL became empty revision",owner.columns[i])}
		}
		if nativeSiteInfoRevision(1001,owner)==revision {t.Fatal("revision omitted session site scope")}
		input:=nativeSiteInfoTestInput(t,r,owner)
		input.Fields[9]=legacy.TextFromString("changed welcome")
		plan:=nativeSiteInfoTestPlan(t,input)
		query,args,packet,cells,err:=nativeSiteInfoUpdate(owner,plan)
		if err!=nil {t.Fatal(err)}
		set,_,ok:=strings.Cut(query," WHERE ")
		want:="UPDATE `user` SET `sitename`=?,`MaxPerPage_Default`=?,`MaxPerPage_Content`=?,`MaxFileSize`=?,`UpFileType`=?,`CharFilter`=?,`UAFilter`=?,`MailServer`=?,`MailServerPassWord`=?,`sitemoneyname`=?,`sitetype`=?"
		if !ok || set!=want || len(args)!=len(owner.columns)+13 || strings.Count(query," <=> BINARY ?")!=len(owner.columns) || !strings.Contains(query,"WHERE `userid`=? AND `siteid`=?") || packet<=int64(len(query)) {t.Fatal("write broadened original SET or omitted complete scoped CAS",query)}
		mail:=slices.IndexFunc(owner.columns,func(name string)bool{return strings.EqualFold(name,"MailServer")})
		for i:=range owner.cells {
			if i==mail {if cells[i].String!="changed welcome" {t.Fatal("wrong welcome target")};continue}
			if cells[i]!=owner.cells[i] {t.Fatal("unrelated owner cell changed",owner.columns[i])}
		}
	}
}

func TestNativeAdminSiteInfoDetachedUnchangedSavedAndStaleRevision(t *testing.T) {
	for _,failure:=range []string{"unchanged","saved","title_truncation","stale_private","stale_visit","stale_scope"} {
		t.Run(failure,func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			conn,ctx,columns:=nativeSiteInfoTestDetachedLease(t,r,mock,true)
			owner:=nativeSiteInfoTestOwner(t,true)
			input:=nativeSiteInfoTestInput(t,r,owner)
			revision:=nativeSiteInfoRevision(1000,owner)
			if failure=="saved" {input.Fields[9]=legacy.TextFromString("new welcome")}
			if failure=="title_truncation" {input.Fields[0]=legacy.TextFromString(strings.Repeat("x",51))}
			if failure=="stale_private" {owner.cells[4].String+="changed"}
			if failure=="stale_visit" {owner.cells[23].String="19"}
			if failure=="stale_scope" {revision=nativeSiteInfoRevision(1001,owner)}
			plan:=nativeSiteInfoTestPlan(t,input)
			expectNativeSiteInfoTestRead(mock,owner)
			if failure=="saved" || failure=="title_truncation" {
				expectNativeDefaultsDirectGuard(t,mock,true)
				write,fresh:=expectNativeSiteInfoTestWrite(t,mock,owner,plan)
				write.WillReturnResult(sqlmock.NewResult(0,1))
				expectNativeSiteInfoTestRead(mock,fresh)
			}
			result,err:=r.saveOnLease(ctx,conn,columns,1000,revision,plan)
			switch failure {
			case "unchanged":if err!=nil || result.State!=NativeAdminSiteInfoUnchanged || result.WriteAttempted || result.Site.Revision!=revision {t.Fatal("same-value command wrote",err,result.State)}
			case "saved","title_truncation":
				if err!=nil || result.State!=NativeAdminSiteInfoSaved || !result.WriteAttempted || result.Site.Revision==revision {t.Fatal("exact write not confirmed",err,result.State)}
				if failure=="saved" && result.Site.Fields[9]!="new welcome" {t.Fatal("wrong registration message")}
				if failure=="title_truncation" && (len(result.Site.Fields[0])!=50 || len(input.Fields[0])!=51) {t.Fatal("title truncate/caller ownership changed")}
			default:if !errors.Is(err,ErrNativeAdminSiteInfoConflict) || result.State!=NativeAdminSiteInfoConflict || result.WriteAttempted {t.Fatal("stale full owner revision reached command",err,result.State)}
			}
		})
	}
}

func TestNativeAdminSiteInfoDetachedGuardRecheckStopsDML(t *testing.T) {
	for _,failure:=range []string{"binding","layout","packet","trigger","fk"} {
		t.Run(failure,func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			conn,ctx,columns:=nativeSiteInfoTestDetachedLease(t,r,mock,true)
			owner:=nativeSiteInfoTestOwner(t,true)
			input:=nativeSiteInfoTestInput(t,r,owner)
			input.Fields[9]=legacy.TextFromString("changed")
			plan:=nativeSiteInfoTestPlan(t,input)
			expectNativeSiteInfoTestRead(mock,owner)
			if failure=="binding" {
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("binding drift"))
			} else {
				expectNativeAdminDirectBinding(mock)
				_,_,packet,_,err:=nativeSiteInfoUpdate(owner,plan)
				if err!=nil {t.Fatal(err)}
				if failure=="packet" {expectNativeDefaultsSession(mock,"STRICT_TRANS_TABLES",packet)} else {
					expectNativeDefaultsSession(mock,"STRICT_TRANS_TABLES",64<<20)
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table","Create Table"}).AddRow("user",nativeDefaultsTestDDL(t,failure!="layout")))
					if failure!="layout" {
						mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
						trigger:=0
						if failure=="trigger" {trigger=1}
						mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(trigger))
						if failure=="fk" {mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsForeignKeySQL)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))}
					}
				}
			}
			result,err:=r.saveOnLease(ctx,conn,columns,1000,nativeSiteInfoRevision(1000,owner),plan)
			if err==nil || result.WriteAttempted || result.State!=NativeAdminSiteInfoNotWritten {t.Fatal("guard drift reached DML",err,result.State)}
		})
	}
}

func TestNativeAdminSiteInfoDetachedCommandAndReadbackFailuresNeverRetry(t *testing.T) {
	for _,failure:=range []string{"exec","affected","zero","two","negative","overflow","missing","duplicate","read","row","projection","other_cell","wrong_field","type_read"} {
		t.Run(failure,func(t *testing.T){
			r,mock:=nativeSiteInfoTestRepository(t)
			conn,ctx,columns:=nativeSiteInfoTestDetachedLease(t,r,mock,false)
			owner:=nativeSiteInfoTestOwner(t,false)
			input:=nativeSiteInfoTestInput(t,r,owner)
			input.Fields[9]=legacy.TextFromString("new welcome")
			plan:=nativeSiteInfoTestPlan(t,input)
			expectNativeSiteInfoTestRead(mock,owner)
			expectNativeDefaultsDirectGuard(t,mock,false)
			write,fresh:=expectNativeSiteInfoTestWrite(t,mock,owner,plan)
			switch failure {
			case "exec":write.WillReturnError(errors.New("connection lost after send"))
			case "affected":write.WillReturnResult(sqlmock.NewErrorResult(errors.New("row count unavailable")))
			case "zero":write.WillReturnResult(sqlmock.NewResult(0,0))
			case "two":write.WillReturnResult(sqlmock.NewResult(0,2))
			case "negative":write.WillReturnResult(sqlmock.NewResult(0,-1))
			case "overflow":write.WillReturnResult(sqlmock.NewResult(0,math.MaxInt32+1))
			default:
				write.WillReturnResult(sqlmock.NewResult(0,1))
				switch failure {
				case "missing":expectNativeDefaultsRead(mock,columns)
				case "duplicate":expectNativeDefaultsRead(mock,columns,fresh,cloneNativeDefaultsTestOwner(fresh))
				case "read":mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000),int64(1000)).WillReturnError(errors.New("readback failed"))
				case "row":mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000),int64(1000)).WillReturnRows(nativeDefaultsTestRows(columns,fresh).RowError(0,errors.New("row failed")))
				case "projection":mock.ExpectQuery(regexp.QuoteMeta(nativeDefaultsReadSQL(columns))).WithArgs(int64(1000),int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"MailServer"}))
				default:
					if failure=="other_cell" {fresh.cells[4].String="racing private password"}
					if failure=="wrong_field" {setNativeSiteInfoTestCell(t,fresh,"MailServer","old welcome")}
					expectNativeDefaultsRead(mock,columns,fresh)
					if failure=="type_read" {mock.ExpectQuery(regexp.QuoteMeta(nativeSiteInfoTypesSQL)).WillReturnError(errors.New("category readback failed"))} else {expectNativeSiteInfoTestTypes(mock)}
				}
			}
			result,err:=r.saveOnLease(ctx,conn,columns,1000,nativeSiteInfoRevision(1000,owner),plan)
			if err==nil || !result.WriteAttempted || result.Site.Revision!="" {t.Fatal("ambiguous write reported success",err,result.State)}
			if failure=="zero" {
				if result.State!=NativeAdminSiteInfoConflict || !errors.Is(err,ErrNativeAdminSiteInfoConflict) {t.Fatal("zero CAS not conflict",err)}
			} else if result.State!=NativeAdminSiteInfoUnconfirmed || !errors.Is(err,ErrNativeAdminSiteInfoUnconfirmed) {t.Fatal("potential write not unconfirmed",err,result.State)}
		})
	}
}

func TestNativeAdminSiteInfoCleanupFailureClassification(t *testing.T) {
	closeErr:=errors.New("lease close failed")
	for _,state:=range []NativeAdminSiteInfoSaveState{NativeAdminSiteInfoNotWritten,NativeAdminSiteInfoUnchanged,NativeAdminSiteInfoSaved,NativeAdminSiteInfoConflict,NativeAdminSiteInfoUnconfirmed} {
		attempted:=state==NativeAdminSiteInfoSaved || state==NativeAdminSiteInfoConflict || state==NativeAdminSiteInfoUnconfirmed
		before:=NativeAdminSiteInfoSaveResult{State:state,WriteAttempted:attempted,Site:NativeAdminSiteInfo{Revision:strings.Repeat("a",64)}}
		result,err:=nativeSiteInfoCleanup(before,nil,closeErr)
		if !errors.Is(err,closeErr) || result.Site.Revision!="" || result.WriteAttempted!=attempted {t.Fatal("cleanup failure hidden")}
		if attempted && (result.State!=NativeAdminSiteInfoUnconfirmed || !errors.Is(err,ErrNativeAdminSiteInfoUnconfirmed)) {t.Fatal("write cleanup remained confirmed")}
		if !attempted && (result.State!=state || errors.Is(err,ErrNativeAdminSiteInfoUnconfirmed)) {t.Fatal("prewrite cleanup mislabeled potential write")}
	}
}

func TestNativeAdminSiteInfoOriginalNumericAndUTF16AssignmentDomains(t *testing.T) {
	for _,test:=range []struct{name string;field int;value string;valid bool;want string}{
		{"default_max",2,"32767",true,"32767"}, {"default_overflow",2,"32768",false,""},
		{"content_max",3,"32767",true,"32767"}, {"content_overflow",3,"32768",false,""},
		{"content_clamp",3,"5",true,"100"}, {"ascii_space_sign",2," +0010 ",true,"10"},
		{"upload_max",4,"2147483647",true,"2147483647"}, {"upload_overflow",4,"2147483648",false,""},
		{"empty_type",11,"",true,"0"}, {"type_negative",11,"-2147483648",true,"-2147483648"},
		{"type_overflow",11,"2147483648",false,""}, {"decimal",2,"1.0",false,""},
		{"exponent",2,"1e2",false,""}, {"fullwidth",2,"１０",false,""}, {"tab",2,"\t10",false,""},
		{"coin_ten",1,"1234567890",true,"1234567890"}, {"coin_eleven",1,"12345678901",false,""},
		{"gift_ten",10,"1234567890",true,"1234567890"}, {"gift_eleven",10,"12345678901",false,""},
		{"title_pair",0,strings.Repeat("x",48)+"\U0001f600",true,strings.Repeat("x",48)+"\U0001f600"},
		{"title_split_pair",0,strings.Repeat("x",49)+"\U0001f600",false,""},
		{"message_pair",9,strings.Repeat("x",3998)+"\U0001f600",true,strings.Repeat("x",3998)+"\U0001f600"},
		{"message_split_pair",9,strings.Repeat("x",3999)+"\U0001f600",false,""},
	} {
		t.Run(test.name,func(t *testing.T){
			r,_:=nativeSiteInfoTestRepository(t)
			input:=nativeSiteInfoTestInput(t,r,nativeSiteInfoTestOwner(t,true))
			input.Fields[test.field]=legacy.TextFromString(test.value)
			fields,err:=NativeAdminSiteInfoExpectedFields(1000,input)
			if test.valid {if err!=nil || fields[test.field]!=test.want {t.Fatal("original assignment domain changed",err)}} else if err==nil {t.Fatal("unwitnessed assignment admitted")}
		})
	}
	input:=auth.NativeAdminSiteInfoInput{}
	if _,err:=NativeAdminSiteInfoExpectedFields(0,input);!errors.Is(err,ErrNativeAdminSiteInfoInvalid) {t.Fatal("zero session site admitted",err)}
}

func TestNativeAdminSiteInfoOriginalUAProjectionAndMidnightRevision(t *testing.T) {
	for _,raw:=range []string{"UA_IP_more","UA_","_IP","UA"} {
		r,_:=nativeSiteInfoTestRepository(t)
		owner:=nativeSiteInfoTestOwner(t,true)
		setNativeSiteInfoTestCell(t,owner,"UAFilter",raw)
		view,err:=nativeSiteInfoView(1000,owner,r.Now())
		if err!=nil {t.Fatal(err)}
		wantUA,wantIP:=raw,""
		if split:=strings.Split(raw,"_");len(split)>1 {wantUA,wantIP=split[0],split[1]}
		if view.Fields[7]!=wantUA || view.Fields[8]!=wantIP {t.Fatal("UA first-two split changed",view.Fields[7:9])}
	}
	r,_:=nativeSiteInfoTestRepository(t)
	owner:=nativeSiteInfoTestOwner(t,true)
	setNativeSiteInfoTestCell(t,owner,"siteVIP","0")
	first,err:=nativeSiteInfoView(1000,owner,r.Now())
	if err!=nil {t.Fatal(err)}
	second,err:=nativeSiteInfoView(1000,owner,r.Now().Add(24*time.Hour))
	if err!=nil || first.VIP || first.EndTime==second.EndTime || first.EndTimeRaw!=second.EndTimeRaw || first.Revision!=second.Revision {t.Fatal("display day falsely changed raw owner revision",err)}
	setNativeSiteInfoTestCell(t,owner,"endTime","0001-01-01 00:00:00")
	zero,err:=nativeSiteInfoView(1000,owner,r.Now())
	if err!=nil || zero.EndTime!="无期限" {t.Fatal("zero end time no longer unlimited",err)}
}
