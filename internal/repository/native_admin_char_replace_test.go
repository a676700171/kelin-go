package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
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

// Synthetic metadata describes the detached fixture only. Its computed SHA is
// never a production pin, and this sqlmock pool remains command-unqualified.
func nativeCharReplaceTestMetadata()[][][]sql.NullString{
	cell:=func(value string)sql.NullString{return sql.NullString{String:value,Valid:true}}
	table:=[][]sql.NullString{{cell("sys_ad_show"),cell("InnoDB"),cell("fixture_collation"),cell("Dynamic"),cell("")}}
	var columns [][]sql.NullString
	for i,name:=range nativeCharReplaceColumnNames{extra:="";if i==0{extra="auto_increment"};columns=append(columns,[]sql.NullString{cell(strconv.Itoa(i+1)),cell(name),cell("fixture_type"),cell("YES"),{},cell(extra),{}, {},cell("")})}
	indexes:=[][]sql.NullString{{cell("fixture_id"),cell("0"),cell("1"),cell("id"),{},cell("A"),cell("BTREE"),cell("")}}
	return [][][]sql.NullString{table,columns,indexes}
}

func nativeCharReplaceTestPin(metadata [][][]sql.NullString)string{
	h:=sha256.New();for i,rows:=range metadata{fmt.Fprintf(h,"Q%d:%d;",i,len(rows));for _,cells:=range rows{nativeCharReplaceFrame(h,cells)}};h.Write([]byte("triggers=0;foreignkeys=0;"));return hex.EncodeToString(h.Sum(nil))
}

func expectNativeCharReplaceTestMetadata(mock sqlmock.Sqlmock,metadata [][][]sql.NullString){
	queries:=[]string{"SELECT TABLE_NAME,ENGINE,TABLE_COLLATION,ROW_FORMAT,CREATE_OPTIONS FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY TABLE_NAME","SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY ORDINAL_POSITION","SELECT INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME,SUB_PART,COLLATION,INDEX_TYPE,NULLABLE FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY INDEX_NAME,SEQ_IN_INDEX"}
	for i,data:=range metadata{names:=make([]string,len(data[0]));for j:=range names{names[j]="column"+strconv.Itoa(j)};rows:=sqlmock.NewRows(names);for _,cells:=range data{values:=make([]driver.Value,len(cells));for j,cell:=range cells{if cell.Valid{values[j]=cell.String}};rows.AddRow(values...)};mock.ExpectQuery(regexp.QuoteMeta(queries[i])).WithArgs("kelin").WillReturnRows(rows)}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE='sys_ad_show'")).WithArgs("kelin").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE (TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' AND REFERENCED_TABLE_NAME IS NOT NULL) OR (REFERENCED_TABLE_SCHEMA=? AND REFERENCED_TABLE_NAME='sys_ad_show')")).WithArgs("kelin","kelin").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func expectNativeCharReplaceTestGuard(mock sqlmock.Sqlmock){expectNativeAdminDirectBinding(mock);expectNativeCharReplaceTestMetadata(mock,nativeCharReplaceTestMetadata())}

func nativeCharReplaceTestRepository(t *testing.T)(*NativeAdminCharReplaceRepository,sqlmock.Sqlmock){
	t.Helper();db,mock,err:=sqlmock.New();if err!=nil{t.Fatal(err)}
	t.Cleanup(func(){if err:=mock.ExpectationsWereMet();err!=nil{t.Error(err)};db.Close()})
	r:=&NativeAdminCharReplaceRepository{Pool:NativeAdminDirectPool{ReadDB:db,CommandDB:db,Timeout:time.Second,Binding:nativeAdminDirectTestBinding()},SchemaSHA256:nativeCharReplaceTestPin(nativeCharReplaceTestMetadata()),MaxScanRows:100,MaxBatchRows:10,
		CheckPage:func(total,size,page int64)(int64,error){if total==0{return 0,nil};if page<1{return 1,nil};last:=(total+size-1)/size;if page>last{return last,nil};return page,nil},
		Like:func(pattern,value legacy.Text)(bool,error){return false,errors.New("test must explicitly provide search semantics")}}
	if database.LegacyCommandUsesMatchedRows(db){t.Fatal("synthetic pool unexpectedly qualified")};return r,mock
}

func nativeCharReplaceTestCells(id int64,old,replacement string)[]sql.NullString{
	values:=[]string{strconv.FormatInt(id,10),"7","charReplace",old,replacement,"","","99","0"};cells:=make([]sql.NullString,len(values));for i,value:=range values{cells[i]=sql.NullString{String:value,Valid:true}};return cells
}

func nativeCharReplaceTestRows(cells ...[]sql.NullString)*sqlmock.Rows{
	rows:=sqlmock.NewRows(nativeCharReplaceColumnNames);for _,row:=range cells{values:=make([]driver.Value,len(row));for i,cell:=range row{if cell.Valid{values[i]=cell.String}};rows.AddRow(values...)};return rows
}

func expectNativeCharReplaceTestRead(mock sqlmock.Sqlmock,id int64,cells []sql.NullString){mock.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? AND `id`=?")).WithArgs(int64(7),id).WillReturnRows(nativeCharReplaceTestRows(cells))}

func nativeCharReplaceTestDetachedLease(t *testing.T,r *NativeAdminCharReplaceRepository)*sql.Conn{
	t.Helper();conn,err:=r.Pool.ReadDB.Conn(context.Background());if err!=nil{t.Fatal(err)};t.Cleanup(func(){conn.Close()});return conn
}

func nativeCharReplaceTestDriverValues(arguments []any)[]driver.Value{values:=make([]driver.Value,len(arguments));for i:=range arguments{values[i]=arguments[i]};return values}

func TestNativeCharReplaceRepositoryUnavailableBeforeSQL(t *testing.T){
	r,_:=nativeCharReplaceTestRepository(t)
	if r.Ready(){t.Fatal("sqlmock accepted as actual matched command pool")}
	for _,operation:=range []string{"add","modify","delete"}{var result NativeCharReplaceMutation;var err error;switch operation{case "add":result,err=r.Add(context.Background(),7,9,legacy.TextFromString("a"),legacy.TextFromString(""));case "modify":result,err=r.Modify(context.Background(),7,1,strings.Repeat("a",64),legacy.TextFromString("a"),legacy.TextFromString(""));case "delete":result,err=r.Delete(context.Background(),7,1,strings.Repeat("a",64))};if !errors.Is(err,ErrNativeCharReplaceDependencies)||result.WriteAttempted{t.Fatal(operation,result,err)}}
	r.SchemaSHA256="";if _,err:=r.Read(context.Background(),7,1);!errors.Is(err,ErrNativeCharReplaceDependencies){t.Fatal("missing current pin reached SQL",err)}
}

func TestNativeCharReplaceRepositoryMetadataPinAndNullRevision(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);expectNativeCharReplaceTestMetadata(mock,nativeCharReplaceTestMetadata())
	pin,err:=NativeCharReplaceSchemaFingerprint(context.Background(),conn,"kelin");if err!=nil||pin!=r.SchemaSHA256{t.Fatal(pin,err)}
	left:=nativeCharReplaceTestCells(1,"a","");left[5]=sql.NullString{};right:=slices.Clone(left);right[5]=sql.NullString{Valid:true}
	a,err:=nativeCharReplaceRecord(7,left);if err!=nil{t.Fatal(err)};b,err:=nativeCharReplaceRecord(7,right);if err!=nil{t.Fatal(err)}
	if a.Revision==b.Revision||a.Rule.ThreeTop==nil||a.Rule.ThreeTop.String()!=""{t.Fatal("raw NULL revision collapsed",a,b)}
	query,args:=nativeCharReplaceCAS(left);if strings.Count(query,"<=>")!=9||args[5]!=nil||!strings.Contains(query,"CAST(`makerID` AS BINARY)"){t.Fatal(query,args)}
}

func TestNativeCharReplaceRepositoryReadAndListUseOriginalOrderAndRawSearch(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);cells:=nativeCharReplaceTestCells(1," a ","")
	expectNativeAdminDirectBinding(mock);expectNativeCharReplaceTestGuard(mock);expectNativeCharReplaceTestRead(mock,1,cells)
	record,err:=r.Read(context.Background(),7,1);if err!=nil||record.Rule.Old.String()!=" a "{t.Fatal(record,err)}
	var patterns []string;r.Like=func(pattern,value legacy.Text)(bool,error){patterns=append(patterns,pattern.String());return true,nil}
	second:=nativeCharReplaceTestCells(2,"b","c");second[4]=sql.NullString{}
	expectNativeAdminDirectBinding(mock);expectNativeCharReplaceTestGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? LIMIT ?")).WithArgs(int64(7),101).WillReturnRows(nativeCharReplaceTestRows(cells,second))
	page,err:=r.List(context.Background(),7,1,legacy.TextFromString(" a "));if err!=nil||page.Size!=30||page.Total!=2||page.Rows[0].Rule.ID!=2||page.Rows[1].Rule.ID!=1||!slices.Equal(patterns,[]string{"% a %","% a %","% a %"}){t.Fatal(page,patterns,err)}
}

func TestNativeCharReplaceRepositoryPlainConsumerPreservesProviderOrder(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);expectNativeAdminDirectBinding(mock);expectNativeCharReplaceTestGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? LIMIT ?")).WithArgs(int64(7),101).WillReturnRows(nativeCharReplaceTestRows(nativeCharReplaceTestCells(1,"a","b"),nativeCharReplaceTestCells(2,"b","c")))
	models,err:=r.ReplacementRules(context.Background(),7);if err!=nil||len(models)!=2||models[0].ID!=1||models[1].ID!=2{t.Fatal(models,err)}
}

func TestNativeCharReplaceRepositoryDetachedAddEightColumnsReadback(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);expectNativeCharReplaceTestGuard(mock)
	model,_:=auth.NativeCharReplaceAddModel(7,9,legacy.TextFromString(" '<>&$0\r\n"),legacy.TextFromString(""))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `sys_ad_show` (`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`HangBiaoShi`,`makerID`) VALUES (?,?,?,?,?,?,?,?)")).WithArgs(nativeCharReplaceTestDriverValues(nativeCharReplaceValues(model))...).WillReturnResult(sqlmock.NewResult(11,1))
	after:=nativeCharReplaceTestCells(11,model.Old.String(),"");after[7].String="9";expectNativeCharReplaceTestRead(mock,11,after)
	result,err:=r.addOnLease(context.Background(),conn,model);if err!=nil||!result.WriteAttempted||!result.Confirmed||result.Record==nil||result.Record.Rule.ID!=11||result.Record.Rule.Old.String()!=model.Old.String(){t.Fatal(result,err)}
}

func TestNativeCharReplaceRepositoryDetachedModifyFullSETMakerZeroAndNullCAS(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);before:=nativeCharReplaceTestCells(1,"old","new");before[5],before[8]=sql.NullString{},sql.NullString{}
	current,err:=nativeCharReplaceRecord(7,before);if err!=nil{t.Fatal(err)};expected,_:=auth.NativeCharReplaceModifyModel(current.Rule,legacy.TextFromString(" '<>&$0"),legacy.TextFromString(""))
	expectNativeCharReplaceTestGuard(mock);expectNativeCharReplaceTestRead(mock,1,before);expectNativeCharReplaceTestGuard(mock)
	cas,casArgs:=nativeCharReplaceCAS(before);arguments:=append(nativeCharReplaceValues(expected),int64(7),int64(1));arguments=append(arguments,casArgs...)
	query:="UPDATE `sys_ad_show` SET `siteid`=?,`systype`=?,`secondShowTop`=?,`secondShowDown`=?,`threeShowTop`=?,`threeShowDown`=?,`HangBiaoShi`=?,`makerid`=? WHERE `siteid`=? AND `id`=? AND "+cas
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeCharReplaceTestDriverValues(arguments)...).WillReturnResult(sqlmock.NewResult(0,1))
	after:=nativeCharReplaceTestCells(1,expected.Old.String(),"");after[7].String="0";expectNativeCharReplaceTestRead(mock,1,after)
	result,err:=r.changeOnLease(context.Background(),conn,7,1,current.Revision,expected.Old,expected.New,false)
	if err!=nil||!result.Confirmed||result.Record==nil||result.Record.Rule.MakerID!=0||result.Record.Rule.HangBiaoShi!=0||result.Record.Rule.ThreeTop.String()!=""{t.Fatal(result,err)}
}

func TestNativeCharReplaceRepositoryDetachedDeleteCASAndAbsence(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);before:=nativeCharReplaceTestCells(1,"a","b");record,_:=nativeCharReplaceRecord(7,before)
	expectNativeCharReplaceTestGuard(mock);expectNativeCharReplaceTestRead(mock,1,before);expectNativeCharReplaceTestGuard(mock)
	cas,args:=nativeCharReplaceCAS(before);arguments:=append([]any{int64(7),int64(1)},args...)
	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `sys_ad_show` WHERE `siteid`=? AND `id`=? AND "+cas)).WithArgs(nativeCharReplaceTestDriverValues(arguments)...).WillReturnResult(sqlmock.NewResult(0,1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? AND `id`=?")).WithArgs(int64(7),int64(1)).WillReturnRows(nativeCharReplaceTestRows())
	result,err:=r.changeOnLease(context.Background(),conn,7,1,record.Revision,nil,nil,true);if err!=nil||!result.WriteAttempted||!result.Confirmed||result.Record!=nil{t.Fatal(result,err)}
}

func TestNativeCharReplaceRepositoryDetachedRevisionGuardDriftAndUnconfirmed(t *testing.T){
	for _,scenario:=range []string{"stale","guard-drift","zero","two","exec","readback","last-id"}{t.Run(scenario,func(t *testing.T){
		r,mock:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);before:=nativeCharReplaceTestCells(1,"a","b");record,_:=nativeCharReplaceRecord(7,before)
		expectNativeCharReplaceTestGuard(mock)
		if scenario=="last-id"{model,_:=auth.NativeCharReplaceAddModel(7,9,legacy.TextFromString("a"),legacy.TextFromString(""));mock.ExpectExec("INSERT INTO `sys_ad_show`").WillReturnResult(sqlmock.NewResult(0,1));result,err:=r.addOnLease(context.Background(),conn,model);if !errors.Is(err,ErrNativeCharReplaceUnconfirmed)||!result.WriteAttempted||result.Confirmed{t.Fatal(result,err)};return}
		expectNativeCharReplaceTestRead(mock,1,before)
		revision:=record.Revision;if scenario=="stale"{revision=strings.Repeat("c",64)}else if scenario=="guard-drift"{mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("binding drift"))}else{
			expectNativeCharReplaceTestGuard(mock);expected:=mock.ExpectExec("DELETE FROM `sys_ad_show`")
			switch scenario{case "zero":expected.WillReturnResult(sqlmock.NewResult(0,0));case "two":expected.WillReturnResult(sqlmock.NewResult(0,2));case "exec":expected.WillReturnError(errors.New("transport interrupted"));case "readback":expected.WillReturnResult(sqlmock.NewResult(0,1));expectNativeCharReplaceTestRead(mock,1,before)}
		}
		result,err:=r.changeOnLease(context.Background(),conn,7,1,revision,nil,nil,true)
		if err==nil||result.Confirmed||((scenario=="stale"||scenario=="guard-drift")&&result.WriteAttempted){t.Fatal(scenario,result,err)}
		if (scenario=="stale"||scenario=="zero")&&!errors.Is(err,ErrNativeCharReplaceConflict){t.Fatal(err)}
		if (scenario=="two"||scenario=="exec"||scenario=="readback")&&!errors.Is(err,ErrNativeCharReplaceUnconfirmed){t.Fatal(err)}
	})}
}

func TestNativeCharReplaceRepositoryCloseFailureNeverConfirmsWrite(t *testing.T){
	r,_:=nativeCharReplaceTestRepository(t);conn:=nativeCharReplaceTestDetachedLease(t,r);if err:=conn.Close();err!=nil{t.Fatal(err)}
	result:=NativeCharReplaceMutation{WriteAttempted:true,Confirmed:true};var err error;nativeCharReplaceCommandClose(conn,&result,&err)
	if result.Confirmed||!errors.Is(err,ErrNativeCharReplaceUnconfirmed)||!errors.Is(err,sql.ErrConnDone){t.Fatal(result,err)}
}

func TestNativeCharReplaceRepositoryNumberInt32Boundary(t *testing.T){
	for _,value:=range []string{"2147483648","-2147483649"}{if _,err:=NativeCharReplaceParseNumber(legacy.TextFromString(value),1,true);err==nil{t.Fatal(value)}}
	if n,err:=NativeCharReplaceParseNumber(legacy.TextFromString(""),1,true);err!=nil||n!=1{t.Fatal(n,err)}
	if n,err:=NativeCharReplaceParseNumber(legacy.TextFromString("2147483647"),1,true);err!=nil||n!=2147483647{t.Fatal(n,err)}
}

func TestNativeCharReplaceRepositoryDetachedSchemaPinMismatchNoCommand(t *testing.T){
	r,mock:=nativeCharReplaceTestRepository(t);r.SchemaSHA256=strings.Repeat("a",64);conn:=nativeCharReplaceTestDetachedLease(t,r)
	expectNativeCharReplaceTestGuard(mock);model,_:=auth.NativeCharReplaceAddModel(7,9,legacy.TextFromString("a"),legacy.TextFromString(""))
	result,err:=r.addOnLease(context.Background(),conn,model);if !errors.Is(err,ErrNativeCharReplaceStorage)||result.WriteAttempted||result.Confirmed{t.Fatal(result,err)}
}
