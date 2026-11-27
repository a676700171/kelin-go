package repository

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Latest Int64 read projection is independent of the narrower write-domain
// contract. These tests must not widen any assignment or database write gate.
func TestNativeAdminSiteInfoDisplayCanonicalInt64KeepsRawRevision(t *testing.T){
	r,_:=nativeSiteInfoTestRepository(t);owner:=nativeSiteInfoTestOwner(t,true)
	for name,value:=range map[string]string{"MaxPerPage_Default":"00010","MaxPerPage_Content":"00123","MaxFileSize":"+001024","sitetype":"0002","sitespace":"00050","myspace":"00020","isCheck":"01","siteVIP":"01"}{setNativeSiteInfoTestCell(t,owner,name,value)}
	version:=strings.Split(owner.cells[nativeDefaultsVersionColumn].String,"|");version[30]="0";owner.cells[nativeDefaultsVersionColumn].String=strings.Join(version,"|")
	before:=slices.Clone(owner.cells);revision:=nativeSiteInfoRevision(1000,owner)
	view,err:=nativeSiteInfoView(1000,owner,r.Now())
	if err!=nil||view.Fields[2]!="10"||view.Fields[3]!="123"||view.Fields[4]!="1024"||view.Fields[11]!="2"||view.Space!="50"||view.UsedSpace!="20"||!view.Audit||view.VIP{t.Fatal(view,err)}
	if !slices.Equal(owner.cells,before)||view.Revision!=revision||nativeSiteInfoRevision(1000,owner)!=revision{t.Fatal("display canonicalization changed raw CAS cells")}
}

func TestNativeAdminSiteInfoDisplayOptionalZeroRequiredAndOverflow(t *testing.T){
	for _,forcedAudit:=range []bool{false,true}{t.Run(map[bool]string{false:"optional-zero",true:"version-index-30"}[forcedAudit],func(t *testing.T){
		r,_:=nativeSiteInfoTestRepository(t);owner:=nativeSiteInfoTestOwner(t,true)
		for _,name:=range []string{"MaxPerPage_Default","MaxPerPage_Content","isCheck"}{setNativeSiteInfoTestCell(t,owner,name,"");i:=slices.IndexFunc(owner.columns,func(column string)bool{return strings.EqualFold(column,name)});owner.cells[i].Valid=false}
		version:=strings.Split(owner.cells[nativeDefaultsVersionColumn].String,"|");version[30]=map[bool]string{false:"0",true:"1"}[forcedAudit];owner.cells[nativeDefaultsVersionColumn].String=strings.Join(version,"|")
		view,err:=nativeSiteInfoView(1000,owner,r.Now());if err!=nil||view.Fields[2]!="0"||view.Fields[3]!="100"||view.Audit!=forcedAudit{t.Fatal(view,err)}
	})}
	for _,name:=range []string{"MaxFileSize","sitetype","sitespace","myspace"}{t.Run("required-"+name,func(t *testing.T){r,_:=nativeSiteInfoTestRepository(t);owner:=nativeSiteInfoTestOwner(t,true);setNativeSiteInfoTestCell(t,owner,name,"");if _,err:=nativeSiteInfoView(1000,owner,r.Now());err==nil{t.Fatal("empty required Int64 model field accepted",name)}})}
	r,_:=nativeSiteInfoTestRepository(t);owner:=nativeSiteInfoTestOwner(t,true);setNativeSiteInfoTestCell(t,owner,"MaxPerPage_Content","9223372036854775808");if _,err:=nativeSiteInfoView(1000,owner,r.Now());err==nil{t.Fatal("Int64 read overflow accepted")}
}

func TestNativeAdminSiteInfoDisplayCategoryThreeColumnsInt64ProviderOrder(t *testing.T){
	r,mock:=nativeSiteInfoTestRepository(t);conn,err:=r.Pool.ReadDB.Conn(context.Background());if err!=nil{t.Fatal(err)};defer conn.Close()
	if strings.Contains(nativeSiteInfoTypesSQL,"HangBiaoShi")||strings.Contains(nativeSiteInfoTypesSQL,"ORDER BY `rank` ASC,"){t.Fatal("unreferenced category field or artificial tie sort retained",nativeSiteInfoTypesSQL)}
	mock.ExpectQuery(regexp.QuoteMeta(nativeSiteInfoTypesSQL)).WillReturnRows(sqlmock.NewRows([]string{"ID","classname","rank"}).AddRow("2147483648","large", "2147483649").AddRow("0003","second tie","2147483649"))
	types,err:=readNativeSiteInfoTypes(context.Background(),conn)
	if err!=nil||!slices.Equal(types,[]NativeAdminSiteInfoType{{ID:2147483648,Name:"large"},{ID:3,Name:"second tie"}}){t.Fatal(types,err)}
	// Provider order above is fixture evidence only, not a current MySQL tie-order
	// claim. An extra projected column remains rejected; HangBiaoShi is not read.
	mock.ExpectQuery(regexp.QuoteMeta(nativeSiteInfoTypesSQL)).WillReturnRows(sqlmock.NewRows([]string{"ID","classname","rank","HangBiaoShi"}).AddRow("1","extra","1",nil))
	if _,err:=readNativeSiteInfoTypes(context.Background(),conn);err==nil{t.Fatal("unexpected four-column projection accepted")}
}
