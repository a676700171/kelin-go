package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// A complete prospective command is bounded before any filesystem effect.
// Actual raw snapshots and every generated command must fit this reservation.
const nativeAdminForumReplyDeletePacketLimit int64 = 8 << 20

type NativeAdminForumRepliesDeleteRepository struct {
	pool NativeAdminDirectPool
	schema NativeAdminForumRepliesDeleteSchema
	users []string
	scoped bool
	authorizer auth.NativeAdminForumRepliesAuthorizer
	files auth.NativeAdminForumRepliesDeleteFiles
}

func NewNativeAdminForumRepliesDeleteRepository(pool NativeAdminDirectPool, schema NativeAdminForumRepliesDeleteSchema, scoped bool, authorizer auth.NativeAdminForumRepliesAuthorizer, files auth.NativeAdminForumRepliesDeleteFiles) (*NativeAdminForumRepliesDeleteRepository,error) {
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || nativeAdminForumRepliesMissing(authorizer) || nativeAdminForumRepliesMissing(files) || !nativeAdminForumReplyDeleteSchemaValid(schema,scoped) { return nil,auth.ErrNativeAdminForumRepliesPending }
	return &NativeAdminForumRepliesDeleteRepository{pool:pool,schema:schema,users:slices.Clone(nativeDefaultsSchemaColumns(strings.ReplaceAll(schema.UserDDL,"\r\n","\n"))),scoped:scoped,authorizer:authorizer,files:files},nil
}

func (r *NativeAdminForumRepliesDeleteRepository) guard(ctx context.Context,conn *sql.Conn,global bool,packet int64) error {
	if !global && !r.scoped || packet <= 0 || packet >= nativeAdminForumReplyDeletePacketLimit { return auth.ErrNativeAdminForumRepliesPending }
	if err := guardNativeAdminDirectBinding(ctx,conn,r.pool.Binding); err != nil { return err }
	var maxPacket int64
	if err := conn.QueryRowContext(ctx,"SELECT @@max_allowed_packet").Scan(&maxPacket); err != nil { return err }
	if maxPacket <= nativeAdminForumReplyDeletePacketLimit { return auth.ErrNativeAdminForumRepliesPending }
	pairs := []struct{table,expected string}{{"user",r.schema.UserDDL},{"wap2_attachment",r.schema.AttachmentDDL},{"wap_bbsre",r.schema.ReplyDDL},{"wap_bbs",r.schema.ForumDDL}}
	if !global { pairs = append(pairs,struct{table,expected string}{"wap_book",r.schema.BookDDL},struct{table,expected string}{"wap_bookre",r.schema.BookReplyDDL}) }
	for _,p := range pairs {
		current,err := nativeAdminForumReplyDeleteDDL(ctx,conn,p.table)
		if err != nil { return err }
		if p.table == "user" {
			if !nativeAdminUserBulkDDLMatches(p.expected,current) || !slices.Equal(nativeDefaultsSchemaColumns(current),r.users) { return auth.ErrNativeAdminForumRepliesPending }
		} else if nativeReplyDDLNormalized(current) != nativeReplyDDLNormalized(strings.ReplaceAll(p.expected,"\r\n","\n")) { return auth.ErrNativeAdminForumRepliesPending }
	}
	return nativeAdminForumReplyDeleteMetadata(ctx,conn,r.pool.Binding.Schema,global)
}

type nativeAdminForumRepliesDeleteLease struct {
	repo *NativeAdminForumRepliesDeleteRepository
	conn *sql.Conn
	ctx context.Context
	cancel context.CancelFunc
	batch auth.NativeAdminForumRepliesAdmission
	closed bool
}

func (r *NativeAdminForumRepliesDeleteRepository) OpenNativeAdminForumReplies(ctx context.Context,request auth.NativeAdminForumRepliesRequest) (auth.NativeAdminForumRepliesLease,error) {
	if r == nil || ctx == nil || request.Command != "del" || !request.Global && !r.scoped { return nil,auth.ErrNativeAdminForumRepliesPending }
	a,err := r.authorizer.AuthorizeNativeAdminForumRepliesBatch(ctx,request); if err != nil { return nil,err }
	if err := a.CommandAllowed(); err != nil { return nil,err }
	if a.Global != request.Global || a.Command != "del" || a.Index != -1 || a.ReplyID != 0 { return nil,auth.ErrNativeAdminForumRepliesDenied }
	conn,leased,cancel,err := r.pool.OpenCommand(ctx)
	if err != nil { cancel(); return nil,err }
	if err := r.guard(leased,conn,a.Global,8192); err != nil { err = errors.Join(err,conn.Close()); cancel(); return nil,err }
	return &nativeAdminForumRepliesDeleteLease{repo:r,conn:conn,ctx:leased,cancel:cancel,batch:a},nil
}

func (l *nativeAdminForumRepliesDeleteLease) Close() error {
	if l == nil || l.closed || l.conn == nil { return auth.ErrNativeAdminForumRepliesPending }
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminForumReplyDeleteAuthority(columns []string,actor,owner []sql.NullString,a auth.NativeAdminForumRepliesAdmission) error {
	if a.Command != "del" { return auth.ErrNativeAdminForumRepliesInput }
	if err := a.CommandAllowed(); err != nil { return err }
	if err := nativeAdminForumReviewAuthority(columns,actor,a.ActorSiteID,a.ActorID,a.Role); err != nil { return err }
	// Unlike review, deletion has no owner.isCheck==1 barrier.
	return nativeAdminForumReviewAuthority(columns,owner,a.SiteID,a.OwnerID,"")
}

func nativeAdminForumReplyDeleteAttachmentRows(ctx context.Context,conn *sql.Conn,a auth.NativeAdminForumRepliesAdmission) (rows [][]sql.NullString,files []string,err error) {
	query,args,err := nativeAdminForumReplyAttachmentSQL(a.Global,a.SiteID,a.ReplyID,false); if err != nil { return nil,nil,err }
	rows,err = nativeAdminForumDeleteRows(ctx,conn,nativeAdminForumDeleteAttachmentColumns,query+" ORDER BY `ID` ASC",args...)
	if err != nil { return nil,nil,err }
	for _,row := range rows {
		for _,i := range []int{0,1,2,3,11} { if !row[i].Valid { return nil,nil,auth.ErrNativeAdminForumRepliesPending }; if _,err := legacy.ParseInt64(row[i].String); err != nil { return nil,nil,err } }
		file := row[8].String
		if len(legacy.TextFromString(file)) < 6 { file = "        " }
		files = append(files,file)
	}
	return rows,files,nil
}

func nativeAdminForumReplyDeleteRawOne(ctx context.Context,conn *sql.Conn,table string,columns []string,id sql.NullString) (out []sql.NullString,err error) {
	switch table { case "wap_bbs","wap_bbsre","wap_book","wap_bookre": default: return nil,auth.ErrNativeAdminForumRepliesPending }
	if ctx == nil || conn == nil || len(columns) == 0 { return nil,auth.ErrNativeAdminForumRepliesPending }
	for _,name := range columns { if !nativeAdminForumReplyDeleteIdentifier.MatchString(name) { return nil,auth.ErrNativeAdminForumRepliesPending } }
	if !id.Valid { return nil,nil }
	rows,err := conn.QueryContext(ctx,"SELECT "+nativeAdminDirectAccountProjection(columns)+" FROM `"+table+"` WHERE `id`=? LIMIT 2",id.String)
	if err != nil { return nil,err }
	defer func(){ err = errors.Join(err,rows.Close()); if err != nil { out = nil } }()
	actual,err := rows.Columns(); if err != nil || !slices.Equal(actual,columns) { return nil,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	for rows.Next() {
		if out != nil { return nil,auth.ErrNativeAdminForumRepliesPending }
		out = make([]sql.NullString,len(columns)); dest := make([]any,len(columns)); for i := range out { dest[i] = &out[i] }
		if err := rows.Scan(dest...); err != nil { return nil,err }
		p := slices.Index(columns,"id"); if p < 0 || out[p] != id { return nil,auth.ErrNativeAdminForumRepliesPending }
	}
	return out,errors.Join(rows.Err(),ctx.Err())
}

type nativeAdminForumReplyDeletePlan struct { query string; args []any; packet int64 }

func (p *nativeAdminForumReplyDeletePlan) cas(alias string,names []string,cells []sql.NullString) error {
	if len(names) != len(cells) { return auth.ErrNativeAdminForumRepliesPending }
	for i,name := range names {
		if !nativeAdminForumReplyDeleteIdentifier.MatchString(name) { return auth.ErrNativeAdminForumRepliesPending }
		p.query += " AND BINARY "+alias+".`"+name+"` <=> BINARY ?"
		p.packet += 64
		if cells[i].Valid {
			if int64(len(cells[i].String)) >= (nativeAdminForumReplyDeletePacketLimit-p.packet)/2 { return auth.ErrNativeAdminForumRepliesPending }
			p.args = append(p.args,cells[i].String); p.packet += int64(len(cells[i].String))*2
		} else { p.args = append(p.args,nil) }
		if p.packet >= nativeAdminForumReplyDeletePacketLimit { return auth.ErrNativeAdminForumRepliesPending }
	}
	return nil
}

func nativeAdminForumReplyDeletePlanStart(table,set string,columns []string,actor,owner []sql.NullString,a auth.NativeAdminForumRepliesAdmission) (p nativeAdminForumReplyDeletePlan,err error) {
	if err := nativeAdminForumReplyDeleteAuthority(columns,actor,owner,a); err != nil { return p,err }
	p.packet = 8192
	if set == "" { p.query = "DELETE t FROM `"+table+"` AS t" } else { p.query = "UPDATE `"+table+"` AS t" }
	p.query += " JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=?"
	if set != "" { p.query += " SET "+set }
	p.query += " WHERE a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	p.args = []any{a.ActorID,a.OwnerID,a.ActorSiteID,a.Role,a.SiteID}
	if err := p.cas("a",columns,actor); err != nil { return p,err }
	if err := p.cas("o",columns,owner); err != nil { return p,err }
	return p,nil
}

func nativeAdminForumReplyDeleteRowsPlan(table string,columns []string,targets [][]sql.NullString,users []string,actor,owner []sql.NullString,a auth.NativeAdminForumRepliesAdmission) (p nativeAdminForumReplyDeletePlan,err error) {
	if table != "wap2_attachment" && table != "wap_bbsre" { return p,auth.ErrNativeAdminForumRepliesPending }
	p,err = nativeAdminForumReplyDeletePlanStart(table,"",users,actor,owner,a); if err != nil { return p,err }
	if table == "wap2_attachment" {
		p.query += " AND t.`book_type`='bbsre' AND t.`book_id`=?"; p.args = append(p.args,a.ReplyID)
		if !a.Global { p.query += " AND t.`siteid`=?"; p.args = append(p.args,a.SiteID) }
	} else { p.query += " AND t.`id`=?"; p.args = append(p.args,a.ReplyID) }
	if len(targets) == 0 { p.query += " AND 1=0" } else {
		p.query += " AND ("
		for i,row := range targets { if i > 0 { p.query += " OR " }; p.query += "(1=1"; if err := p.cas("t",columns,row); err != nil { return p,err }; p.query += ")" }
		p.query += ")"
	}
	p.packet += int64(len(p.query)); if p.packet >= nativeAdminForumReplyDeletePacketLimit { return p,auth.ErrNativeAdminForumRepliesPending }
	return p,nil
}

func nativeAdminForumReplyDeleteCounterPlan(counter,source string,counterColumns,sourceColumns []string,target,sourceRow,actor,owner []sql.NullString,users []string,a auth.NativeAdminForumRepliesAdmission) (p nativeAdminForumReplyDeletePlan,err error) {
	wantCounter,wantSource := "wap_book","wap_bookre"; if a.Global { wantCounter,wantSource = "wap_bbs","wap_bbsre" }
	if counter != wantCounter || source != wantSource { return p,auth.ErrNativeAdminForumRepliesPending }
	p,err = nativeAdminForumReplyDeletePlanStart(counter,"t.`book_re`=t.`book_re`-1",users,actor,owner,a); if err != nil { return p,err }
	// Read the original source only AFTER global-ID reply deletion. The original
	// subquery is retained even when absent; it is not rewritten to before.bookid.
	p.query += " AND t.`id`=(SELECT s.`bookid` FROM `"+source+"` AS s WHERE s.`id`=?"
	p.args = append(p.args,a.ReplyID)
	if sourceRow == nil { p.query += " AND 1=0" } else if err := p.cas("s",sourceColumns,sourceRow); err != nil { return p,err }
	p.query += " LIMIT 1)"
	if target == nil { p.query += " AND 1=0" } else if err := p.cas("t",counterColumns,target); err != nil { return p,err }
	p.packet += int64(len(p.query)); if p.packet >= nativeAdminForumReplyDeletePacketLimit { return p,auth.ErrNativeAdminForumRepliesPending }
	return p,nil
}

func nativeAdminForumReplyDeleteCounterExpected(columns []string,before []sql.NullString) ([]sql.NullString,error) {
	if before == nil { return nil,nil }
	i := slices.Index(columns,"book_re"); if i < 0 || len(before) != len(columns) { return nil,auth.ErrNativeAdminForumRepliesPending }
	after := slices.Clone(before)
	if before[i].Valid {
		n,err := strconv.ParseInt(before[i].String,10,64); if err != nil || n == math.MinInt64 || strconv.FormatInt(n,10) != before[i].String { return nil,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
		after[i].String = strconv.FormatInt(n-1,10)
	}
	return after,nil
}

func (l *nativeAdminForumRepliesDeleteLease) fresh(a auth.NativeAdminForumRepliesAdmission,actor,owner []sql.NullString,packet int64) error {
	r,ctx := l.repo,l.ctx
	if err := r.guard(ctx,l.conn,a.Global,packet); err != nil { return err }
	currentActor,err := nativeAdminDirectReadUserSnapshot(ctx,l.conn,r.users,a.ActorSiteID,a.ActorID); if err != nil { return err }
	currentOwner,err := nativeAdminDirectReadUserSnapshot(ctx,l.conn,r.users,a.SiteID,a.OwnerID); if err != nil { return err }
	if !slices.Equal(actor,currentActor) || !slices.Equal(owner,currentOwner) { return auth.ErrNativeAdminForumRepliesDenied }
	if err := nativeAdminForumReplyDeleteAuthority(r.users,currentActor,currentOwner,a); err != nil { return err }
	return r.authorizer.RevalidateNativeAdminForumReplies(ctx,a)
}

type nativeAdminForumReplyDeleteFileAuthority struct {
	lease *nativeAdminForumRepliesDeleteLease
	admission auth.NativeAdminForumRepliesAdmission
	actor,owner []sql.NullString
	packet int64
}
func (f *nativeAdminForumReplyDeleteFileAuthority) AuthorizeNativeAdminForumRepliesBatch(ctx context.Context,request auth.NativeAdminForumRepliesRequest)(auth.NativeAdminForumRepliesAdmission,error){ return f.lease.repo.authorizer.AuthorizeNativeAdminForumRepliesBatch(ctx,request) }
func (f *nativeAdminForumReplyDeleteFileAuthority) AuthorizeNativeAdminForumRepliesItem(ctx context.Context,index int,id int64)(auth.NativeAdminForumRepliesAdmission,error){ return f.lease.repo.authorizer.AuthorizeNativeAdminForumRepliesItem(ctx,index,id) }
func (f *nativeAdminForumReplyDeleteFileAuthority) RevalidateNativeAdminForumReplies(ctx context.Context,a auth.NativeAdminForumRepliesAdmission)error{
	if ctx == nil || ctx.Err() != nil || a != f.admission || f.lease == nil || f.lease.closed { return auth.ErrNativeAdminForumRepliesDenied }
	return f.lease.fresh(a,f.actor,f.owner,f.packet)
}

func (l *nativeAdminForumRepliesDeleteLease) write(entry *auth.NativeAdminForumRepliesEntry,a auth.NativeAdminForumRepliesAdmission,actor,owner []sql.NullString,p nativeAdminForumReplyDeletePlan,expected int64,count *int64) error {
	if err := l.fresh(a,actor,owner,p.packet); err != nil { return err }
	entry.DatabaseAttempted = true
	result,err := l.conn.ExecContext(l.ctx,p.query,p.args...); if err != nil { return err }
	n,err := result.RowsAffected(); if err != nil { return err }
	*count = n
	if n != expected { return auth.ErrNativeAdminForumRepliesPending }
	return nil
}

func (l *nativeAdminForumRepliesDeleteLease) Apply(parent context.Context,index int,id int64) (entry auth.NativeAdminForumRepliesEntry,err error) {
	entry = auth.NativeAdminForumRepliesEntry{Index:index,ReplyID:id,Command:"del",Stage:"authority"}
	if l == nil || l.closed || l.repo == nil || l.conn == nil || parent == nil || index < 0 || id <= 0 { return entry,auth.ErrNativeAdminForumRepliesPending }
	if err := parent.Err(); err != nil { return entry,err }
	r,ctx := l.repo,l.ctx
	a,err := r.authorizer.AuthorizeNativeAdminForumRepliesItem(ctx,index,id); if err != nil { return entry,err }
	want := l.batch; want.Index,want.ReplyID = index,id
	if a != want { return entry,auth.ErrNativeAdminForumRepliesDenied }
	if err := r.guard(ctx,l.conn,a.Global,8192); err != nil { return entry,err }
	actor,err := nativeAdminDirectReadUserSnapshot(ctx,l.conn,r.users,a.ActorSiteID,a.ActorID); if err != nil { return entry,err }
	owner,err := nativeAdminDirectReadUserSnapshot(ctx,l.conn,r.users,a.SiteID,a.OwnerID); if err != nil { return entry,err }
	if err := nativeAdminForumReplyDeleteAuthority(r.users,actor,owner,a); err != nil { return entry,err }
	entry.Stage = "attachment-list"
	attachments,files,err := nativeAdminForumReplyDeleteAttachmentRows(ctx,l.conn,a); if err != nil { return entry,err }
	// Only this read uses the global ID domain; no display devid predicate.
	readAdmission := a; readAdmission.Global = true
	reply,err := nativeAdminForumRepliesTarget(ctx,l.conn,readAdmission); if err != nil { return entry,err }
	entry.Matched = reply != nil || len(attachments) != 0
	var replyRows [][]sql.NullString; if reply != nil { replyRows = [][]sql.NullString{reply} }
	attachmentPlan,err := nativeAdminForumReplyDeleteRowsPlan("wap2_attachment",nativeAdminForumDeleteAttachmentColumns,attachments,r.users,actor,owner,a); if err != nil { return entry,err }
	replyPlan,err := nativeAdminForumReplyDeleteRowsPlan("wap_bbsre",nativeAdminForumReplyColumns,replyRows,r.users,actor,owner,a); if err != nil { return entry,err }
	if err := l.fresh(a,actor,owner,max(attachmentPlan.packet,replyPlan.packet)); err != nil { return entry,err }
	entry.Stage = "files"
	fileAuthority := &nativeAdminForumReplyDeleteFileAuthority{lease:l,admission:a,actor:actor,owner:owner,packet:max(attachmentPlan.packet,replyPlan.packet)}
	entry.Files,err = r.files.DeleteNativeAdminForumReplyFiles(ctx,a,files,fileAuthority)
	if err != nil || !entry.Files.Confirmed { return entry,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	entry.Stage = "attachments"
	if err := l.write(&entry,a,actor,owner,attachmentPlan,int64(len(attachments)),&entry.AttachmentRows); err != nil { return entry,err }
	afterAttachments,_,err := nativeAdminForumReplyDeleteAttachmentRows(ctx,l.conn,a); if err != nil || len(afterAttachments) != 0 { return entry,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	if err := l.fresh(a,actor,owner,attachmentPlan.packet); err != nil { return entry,err }
	entry.Stage = "reply"
	if err := l.write(&entry,a,actor,owner,replyPlan,int64(len(replyRows)),&entry.ReplyRows); err != nil { return entry,err }
	afterReply,err := nativeAdminForumRepliesTarget(ctx,l.conn,readAdmission); if err != nil || afterReply != nil { return entry,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	if err := l.fresh(a,actor,owner,replyPlan.packet); err != nil { return entry,err }
	entry.Stage = "original-counter-list"
	counter,source := "wap_book","wap_bookre"
	counterColumns := nativeAdminForumReplyDeleteDDLColumns(counter,r.schema.BookDDL)
	sourceColumns := nativeAdminForumReplyDeleteDDLColumns(source,r.schema.BookReplyDDL)
	if a.Global { counter,source = "wap_bbs","wap_bbsre"; counterColumns = nativeAdminForumReplyDeleteDDLColumns(counter,r.schema.ForumDDL); sourceColumns = nativeAdminForumReplyColumns }
	sourceRow,err := nativeAdminForumReplyDeleteRawOne(ctx,l.conn,source,sourceColumns,sql.NullString{String:strconv.FormatInt(id,10),Valid:true}); if err != nil { return entry,err }
	var counterID sql.NullString
	if sourceRow != nil { counterID = sourceRow[slices.Index(sourceColumns,"bookid")] }
	target,err := nativeAdminForumReplyDeleteRawOne(ctx,l.conn,counter,counterColumns,counterID); if err != nil { return entry,err }
	expected,err := nativeAdminForumReplyDeleteCounterExpected(counterColumns,target); if err != nil { return entry,err }
	p,err := nativeAdminForumReplyDeleteCounterPlan(counter,source,counterColumns,sourceColumns,target,sourceRow,actor,owner,r.users,a); if err != nil { return entry,err }
	entry.Stage = "original-counter"
	wantRows := int64(0); if target != nil { wantRows = 1; entry.Matched = true }
	if err := l.write(&entry,a,actor,owner,p,wantRows,&entry.OriginalCounterRows); err != nil { return entry,err }
	afterSource,err := nativeAdminForumReplyDeleteRawOne(ctx,l.conn,source,sourceColumns,sql.NullString{String:strconv.FormatInt(id,10),Valid:true}); if err != nil || !slices.Equal(sourceRow,afterSource) { return entry,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	afterCounter,err := nativeAdminForumReplyDeleteRawOne(ctx,l.conn,counter,counterColumns,counterID); if err != nil || !slices.Equal(expected,afterCounter) { return entry,errors.Join(err,auth.ErrNativeAdminForumRepliesPending) }
	if err := l.fresh(a,actor,owner,p.packet); err != nil { return entry,err }
	entry.Stage,entry.Confirmed = "confirmed",true
	entry.Changed = entry.Matched && (entry.AttachmentRows > 0 || entry.ReplyRows > 0 || entry.Files.Deleted > 0 || !slices.Equal(target,expected))
	return entry,nil
}
