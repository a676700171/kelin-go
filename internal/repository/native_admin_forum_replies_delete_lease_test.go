package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

type nativeReplyDeleteLeaseTestAuthority struct { admission auth.NativeAdminForumRepliesAdmission }
func (a *nativeReplyDeleteLeaseTestAuthority) AuthorizeNativeAdminForumRepliesBatch(context.Context,auth.NativeAdminForumRepliesRequest)(auth.NativeAdminForumRepliesAdmission,error){b:=a.admission;b.Index,b.ReplyID=-1,0;return b,nil}
func (a *nativeReplyDeleteLeaseTestAuthority) AuthorizeNativeAdminForumRepliesItem(_ context.Context,index int,id int64)(auth.NativeAdminForumRepliesAdmission,error){b:=a.admission;b.Index,b.ReplyID=index,id;return b,nil}
func (*nativeReplyDeleteLeaseTestAuthority) RevalidateNativeAdminForumReplies(context.Context,auth.NativeAdminForumRepliesAdmission)error{return nil}
type nativeReplyDeleteLeaseTestFiles struct{ calls int; err error }
func (f *nativeReplyDeleteLeaseTestFiles) DeleteNativeAdminForumReplyFiles(_ context.Context,_ auth.NativeAdminForumRepliesAdmission,files []string,_ auth.NativeAdminForumRepliesAuthorizer)(auth.NativeAdminForumDeleteFilesReceipt,error){f.calls++;if len(files)!=1||files[0]!="first.jpg"{return auth.NativeAdminForumDeleteFilesReceipt{},auth.ErrNativeAdminForumRepliesPending};return auth.NativeAdminForumDeleteFilesReceipt{Attempted:true,Deleted:1,Confirmed:f.err==nil},f.err}

func nativeReplyDeleteLeaseTestSchema(t *testing.T) NativeAdminForumRepliesDeleteSchema {
	t.Helper()
	data,err:=os.ReadFile("testdata/native_admin_forum_delete_least_metadata_schema_v1.json");if err!=nil{t.Fatal(err)}
	var saved struct{Tables map[string]string `json:"tables"`};if err:=json.Unmarshal(data,&saved);err!=nil{t.Fatal(err)}
	return NativeAdminForumRepliesDeleteSchema{UserDDL:nativeDefaultsTestDDL(t,false),AttachmentDDL:saved.Tables["wap2_attachment"],ReplyDDL:saved.Tables["wap_bbsre"],ForumDDL:saved.Tables["wap_bbs"]}
}
func nativeReplyDeleteLeaseTestGuard(m sqlmock.Sqlmock,r *NativeAdminForumRepliesDeleteRepository){
	b:=r.pool.Binding
	m.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows(strings.Split("server,schema,actor,auto,client,connection,results,zone,roles,mode",",")).AddRow(b.ServerUUID,b.Schema,b.Actor,1,"utf8mb4","utf8mb4","utf8mb4","+08:00","NONE","STRICT_TRANS_TABLES"))
	m.ExpectQuery(regexp.QuoteMeta("SELECT @@max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(16<<20))
	for _,p:=range []struct{table,ddl string}{{"user",r.schema.UserDDL},{"wap2_attachment",r.schema.AttachmentDDL},{"wap_bbsre",r.schema.ReplyDDL},{"wap_bbs",r.schema.ForumDDL}}{m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `"+p.table+"`")).WillReturnRows(sqlmock.NewRows([]string{"Table","DDL"}).AddRow(p.table,p.ddl))}
	m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `actor`@`host`"))
	m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(0))
	for _,table:=range []string{"wap2_attachment","wap_bbsre","wap_bbs"}{m.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs(b.Schema,table,b.Schema,table,b.Schema,table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(0))}
}
func nativeReplyDeleteLeaseTestUsers(m sqlmock.Sqlmock,r *NativeAdminForumRepliesDeleteRepository,cells []sql.NullString){
	values:=make([]driver.Value,len(cells));for i,c:=range cells{if c.Valid{values[i]=c.String}}
	for i:=0;i<2;i++{m.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(r.users))).WithArgs(int64(1000),int64(1000)).WillReturnRows(sqlmock.NewRows(r.users).AddRow(values...))}
}
func nativeReplyDeleteLeaseTestFresh(m sqlmock.Sqlmock,r *NativeAdminForumRepliesDeleteRepository,cells []sql.NullString){nativeReplyDeleteLeaseTestGuard(m,r);nativeReplyDeleteLeaseTestUsers(m,r,cells)}
func nativeReplyDeleteLeaseTestAttachment(m sqlmock.Sqlmock,a auth.NativeAdminForumRepliesAdmission,present bool){
	q,args,_:=nativeAdminForumReplyAttachmentSQL(true,a.SiteID,a.ReplyID,false)
	rows:=sqlmock.NewRows(nativeAdminForumDeleteAttachmentColumns)
	if present{rows.AddRow("19","1000","1000","9","title","jpg","1","bbsre","first.jpg",nil,nil,"0",nil,nil,nil,nil)}
	values:=make([]driver.Value,len(args));for i,v:=range args{values[i]=v}
	m.ExpectQuery(regexp.QuoteMeta(q+" ORDER BY `ID` ASC")).WithArgs(values...).WillReturnRows(rows)
}
func nativeReplyDeleteLeaseTestReply(m sqlmock.Sqlmock,a auth.NativeAdminForumRepliesAdmission,present bool){
	rows:=sqlmock.NewRows(nativeAdminForumReplyColumns)
	if present{rows.AddRow("9","2000",nil,nil,nil,"71",nil,nil,nil,"0",nil,nil,nil,nil)}
	m.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeAdminForumRepliesProjection()+" FROM `wap_bbsre` WHERE `id`=? LIMIT 2")).WithArgs(a.ReplyID).WillReturnRows(rows)
}

func TestNativeReplyDeleteActualLeaseGlobalOrderedAutocommitAndPostDeleteZeroTail(t *testing.T){nativeReplyDeleteLeaseTestRun(t,"")}
func TestNativeReplyDeleteActualLeaseReplyFailurePreservesFilesAndAttachmentRows(t *testing.T){nativeReplyDeleteLeaseTestRun(t,"reply")}
func TestNativeReplyDeleteActualLeaseFileAbortNeverStartsDatabaseEffects(t *testing.T){nativeReplyDeleteLeaseTestRun(t,"files")}

func nativeReplyDeleteLeaseTestRun(t *testing.T,failure string){
	t.Helper()
	db,m,err:=sqlmock.New();if err!=nil{t.Fatal(err)};defer db.Close()
	conn,err:=db.Conn(context.Background());if err!=nil{t.Fatal(err)};defer conn.Close()
	a:=auth.NativeAdminForumRepliesAdmission{Global:true,SiteID:1000,ActorID:1000,ActorSiteID:1000,OwnerID:1000,Role:"00",Index:0,ReplyID:9,Command:"del"}
	f:=&nativeReplyDeleteLeaseTestFiles{};if failure=="files"{f.err=errors.New("original file abort")}
	schema:=nativeReplyDeleteLeaseTestSchema(t)
	r:=&NativeAdminForumRepliesDeleteRepository{schema:schema,users:nativeDefaultsSchemaColumns(schema.UserDDL),pool:NativeAdminDirectPool{Binding:NativeMemberCommonEffectsBinding{ServerUUID:"uuid",Schema:"owned",Actor:"actor@host"}},authorizer:&nativeReplyDeleteLeaseTestAuthority{admission:a},files:f}
	cells:=make([]sql.NullString,len(r.users));for i,name:=range r.users{switch name{case "userid","siteid":cells[i]=sql.NullString{String:"1000",Valid:true};case "managerlvl":cells[i]=sql.NullString{String:"00",Valid:true};case "LockUser":cells[i]=sql.NullString{String:"0",Valid:true}}}
	batch:=a;batch.Index,batch.ReplyID=-1,0
	l:=&nativeAdminForumRepliesDeleteLease{repo:r,conn:conn,ctx:context.Background(),batch:batch,cancel:func(){}}
	nativeReplyDeleteLeaseTestFresh(m,r,cells)
	nativeReplyDeleteLeaseTestAttachment(m,a,true)
	nativeReplyDeleteLeaseTestReply(m,a,true)
	nativeReplyDeleteLeaseTestFresh(m,r,cells)
	if failure!="files"{
		nativeReplyDeleteLeaseTestFresh(m,r,cells)
		m.ExpectExec("DELETE t FROM `wap2_attachment`.*").WillReturnResult(sqlmock.NewResult(0,1))
		nativeReplyDeleteLeaseTestAttachment(m,a,false)
		nativeReplyDeleteLeaseTestFresh(m,r,cells)
		nativeReplyDeleteLeaseTestFresh(m,r,cells)
		if failure=="reply"{m.ExpectExec("DELETE t FROM `wap_bbsre`.*").WillReturnError(errors.New("reply command rejected"))}else{
			m.ExpectExec("DELETE t FROM `wap_bbsre`.*").WillReturnResult(sqlmock.NewResult(0,1))
			nativeReplyDeleteLeaseTestReply(m,a,false)
			nativeReplyDeleteLeaseTestFresh(m,r,cells)
			// Original tail source is read only now, after the reply readback.
			m.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeAdminForumRepliesProjection()+" FROM `wap_bbsre` WHERE `id`=? LIMIT 2")).WithArgs("9").WillReturnRows(sqlmock.NewRows(nativeAdminForumReplyColumns))
			nativeReplyDeleteLeaseTestFresh(m,r,cells)
			m.ExpectExec("UPDATE `wap_bbs`.*SET t.`book_re`=t.`book_re`-1.*FROM `wap_bbsre`.*").WillReturnResult(sqlmock.NewResult(0,0))
			m.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeAdminForumRepliesProjection()+" FROM `wap_bbsre` WHERE `id`=? LIMIT 2")).WithArgs("9").WillReturnRows(sqlmock.NewRows(nativeAdminForumReplyColumns))
			nativeReplyDeleteLeaseTestFresh(m,r,cells)
		}
	}
	entry,err:=l.Apply(context.Background(),0,9)
	if f.calls!=1||entry.Files.Deleted!=1||!entry.Files.Attempted{t.Fatal("file receipt lost",entry,f.calls,err)}
	switch failure{
	case "files":if err==nil||entry.DatabaseAttempted||entry.Confirmed||entry.Stage!="files"{t.Fatal(entry,err)}
	case "reply":if err==nil||!entry.DatabaseAttempted||entry.AttachmentRows!=1||entry.ReplyRows!=0||entry.Confirmed||entry.Stage!="reply"{t.Fatal(entry,err)}
	default:if err!=nil||!entry.Confirmed||entry.AttachmentRows!=1||entry.ReplyRows!=1||entry.OriginalCounterRows!=0||!entry.Changed{t.Fatal(entry,err)}
	}
	if err:=m.ExpectationsWereMet();err!=nil{t.Fatal(err)}
}
