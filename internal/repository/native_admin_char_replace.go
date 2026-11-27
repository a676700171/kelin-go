package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrNativeCharReplaceDependencies = errors.New("native replacement dependencies or schema pin unavailable")
var ErrNativeCharReplaceStorage = errors.New("native replacement storage outside verified scope")
var ErrNativeCharReplaceConflict = errors.New("native replacement revision changed")
var ErrNativeCharReplaceUnconfirmed = errors.New("native replacement write result unconfirmed")

type NativeCharReplaceRecord struct {
	Rule auth.NativeCharReplaceRule
	Revision string
}

type NativeCharReplacePage struct {
	Rows []NativeCharReplaceRecord
	Total, Page, Size, Index int64
	Key legacy.Text
}

type NativeCharReplaceMutation struct {
	Record *NativeCharReplaceRecord
	WriteAttempted, Confirmed bool
}

// The fingerprint is captured from CURRENT sys_ad_show metadata, never inferred
// from historical SQL Server types. No guessed default pin is provided.
type NativeAdminCharReplaceRepository struct {
	Pool NativeAdminDirectPool
	SchemaSHA256 string
	MaxScanRows, MaxBatchRows int
	CheckPage func(total, size, page int64) (int64, error)
	Like func(pattern, value legacy.Text) (bool, error)
}

func nativeCharReplaceSHA(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

func (r *NativeAdminCharReplaceRepository) configured() bool {
	return r != nil && r.Pool.ReadDB != nil && r.Pool.Timeout > 0 && nativeAdminDirectBindingValid(r.Pool.Binding) && nativeCharReplaceSHA(r.SchemaSHA256) &&
		r.MaxScanRows > 0 && r.MaxScanRows < int(^uint(0)>>1) && r.MaxBatchRows > 0 && r.CheckPage != nil && r.Like != nil
}

func (r *NativeAdminCharReplaceRepository) Ready() bool {
	return r.configured() && r.Pool.CommandDB != nil && database.LegacyCommandUsesMatchedRows(r.Pool.CommandDB)
}

func (r *NativeAdminCharReplaceRepository) BatchLimit() int {
	if r==nil{return 0};return r.MaxBatchRows
}

func nativeCharReplaceFrame(h hash.Hash, cells []sql.NullString) {
	for _, cell := range cells {
		if !cell.Valid { _, _ = h.Write([]byte("N;")); continue }
		_, _ = fmt.Fprintf(h, "S%d:", len(cell.String))
		_, _ = h.Write([]byte(cell.String))
		_, _ = h.Write([]byte(";"))
	}
}

func nativeCharReplaceCells(ctx context.Context, conn *sql.Conn, query string, arguments ...any) ([][]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, query, arguments...)
	if err != nil { return nil, err }
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil { return nil, err }
	var result [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns)); destinations := make([]any, len(cells))
		for i := range cells { destinations[i] = &cells[i] }
		if err := rows.Scan(destinations...); err != nil { return nil, err }
		result = append(result, cells)
	}
	if err := rows.Err(); err != nil { return nil, err }
	if err := rows.Close(); err != nil { return nil, err }
	return result, nil
}

// Exported only to define the exact pending metadata capture protocol. It does
// not bless an arbitrary fingerprint or create command-pool qualification.
func NativeCharReplaceSchemaFingerprint(ctx context.Context, conn *sql.Conn, schema string) (string, error) {
	queries := []string{
		"SELECT TABLE_NAME,ENGINE,TABLE_COLLATION,ROW_FORMAT,CREATE_OPTIONS FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY TABLE_NAME",
		"SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY ORDINAL_POSITION",
		"SELECT INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME,SUB_PART,COLLATION,INDEX_TYPE,NULLABLE FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' ORDER BY INDEX_NAME,SEQ_IN_INDEX",
	}
	h := sha256.New()
	var columns, indexes [][]sql.NullString
	for i, query := range queries {
		cells, err := nativeCharReplaceCells(ctx, conn, query, schema)
		if err != nil { return "", err }
		if i == 0 && (len(cells) != 1 || len(cells[0]) != 5 || cells[0][1].String != "InnoDB") { return "", ErrNativeCharReplaceStorage }
		if i == 1 { columns = cells }; if i == 2 { indexes = cells }
		_, _ = fmt.Fprintf(h, "Q%d:%d;", i, len(cells))
		for _, row := range cells { nativeCharReplaceFrame(h, row) }
	}
	if len(columns) != 9 { return "", ErrNativeCharReplaceStorage }
	expected := []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "makerID", "HangBiaoShi"}
	for i, column := range columns {
		if len(column) != 9 || !strings.EqualFold(column[1].String, expected[i]) || column[8].String != "" || strings.Contains(column[5].String, "GENERATED") { return "", ErrNativeCharReplaceStorage }
	}
	if !strings.Contains(columns[0][5].String, "auto_increment") { return "", ErrNativeCharReplaceStorage }
	uniqueID := false
	for i, index := range indexes {
		if len(index) != 8 { return "", ErrNativeCharReplaceStorage }
		onlyColumn := (i == 0 || indexes[i-1][0].String != index[0].String) && (i+1 == len(indexes) || indexes[i+1][0].String != index[0].String)
		if onlyColumn && index[1].String == "0" && index[2].String == "1" && strings.EqualFold(index[3].String, "id") && !index[4].Valid { uniqueID = true }
	}
	if !uniqueID { return "", ErrNativeCharReplaceStorage }
	var triggers, foreignKeys int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE='sys_ad_show'", schema).Scan(&triggers); err != nil { return "", err }
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE (TABLE_SCHEMA=? AND TABLE_NAME='sys_ad_show' AND REFERENCED_TABLE_NAME IS NOT NULL) OR (REFERENCED_TABLE_SCHEMA=? AND REFERENCED_TABLE_NAME='sys_ad_show')", schema, schema).Scan(&foreignKeys); err != nil { return "", err }
	if triggers != 0 || foreignKeys != 0 { return "", ErrNativeCharReplaceStorage }
	_, _ = h.Write([]byte("triggers=0;foreignkeys=0;"))
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (r *NativeAdminCharReplaceRepository) guard(ctx context.Context, conn *sql.Conn) error {
	if !r.configured() { return ErrNativeCharReplaceDependencies }
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil { return err }
	pin, err := NativeCharReplaceSchemaFingerprint(ctx, conn, r.Pool.Binding.Schema)
	if err != nil { return err }; if pin != r.SchemaSHA256 { return ErrNativeCharReplaceStorage }
	return nil
}

var nativeCharReplaceColumnNames = []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "makerID", "HangBiaoShi"}
const nativeCharReplaceProjection = "`id`,`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`makerID`,`HangBiaoShi`"

func nativeCharReplaceRecord(siteID int64, cells []sql.NullString) (NativeCharReplaceRecord, error) {
	if len(cells) != 9 { return NativeCharReplaceRecord{}, ErrNativeCharReplaceStorage }
	for _, cell := range cells { if cell.Valid && !utf8.ValidString(cell.String) { return NativeCharReplaceRecord{}, ErrNativeCharReplaceStorage } }
	var rule auth.NativeCharReplaceRule
	for _, field := range []struct{ index int; value *int64; optional bool }{{0,&rule.ID,false},{1,&rule.SiteID,false},{7,&rule.MakerID,true},{8,&rule.HangBiaoShi,true}} {
		if field.optional && cells[field.index].String == "" { continue }
		value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[field.index].String))
		if err != nil { return NativeCharReplaceRecord{}, err }; *field.value = value
	}
	if rule.ID <= 0 || rule.SiteID != siteID { return NativeCharReplaceRecord{}, ErrNativeCharReplaceStorage }
	typeKey, err := adShowTypeKey(cells[2].String)
	if err != nil || typeKey != "charreplace" { return NativeCharReplaceRecord{}, ErrNativeCharReplaceStorage }
	rule.SysType = cells[2].String
	rule.Old, rule.New = legacy.TextFromString(cells[3].String), legacy.TextFromString(cells[4].String)
	rule.ThreeTop, rule.ThreeDown = legacy.TextFromString(cells[5].String), legacy.TextFromString(cells[6].String)
	h := sha256.New(); _, _ = fmt.Fprintf(h, "site=%d;", siteID); nativeCharReplaceFrame(h, cells)
	return NativeCharReplaceRecord{Rule: rule, Revision: hex.EncodeToString(h.Sum(nil))}, nil
}

func nativeCharReplaceRead(ctx context.Context, conn *sql.Conn, siteID, id int64) (NativeCharReplaceRecord, []sql.NullString, error) {
	rows, err := nativeCharReplaceCells(ctx, conn, "SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? AND `id`=?", siteID, id)
	if err != nil { return NativeCharReplaceRecord{}, nil, err }
	if len(rows) != 1 { return NativeCharReplaceRecord{}, nil, ErrNativeCharReplaceStorage }
	record, err := nativeCharReplaceRecord(siteID, rows[0])
	return record, rows[0], err
}

func (r *NativeAdminCharReplaceRepository) Read(ctx context.Context, siteID, id int64) (record NativeCharReplaceRecord, err error) {
	if !r.configured() || siteID <= 0 || id <= 0 { return record, ErrNativeCharReplaceDependencies }
	conn, bounded, cancel, err := r.Pool.OpenRead(ctx); if err != nil { return record, err }; defer cancel()
	defer func(){err = errors.Join(err, conn.Close())}()
	if err = r.guard(bounded, conn); err != nil { return record, err }
	record, _, err = nativeCharReplaceRead(bounded, conn, siteID, id)
	return record, err
}

func (r *NativeAdminCharReplaceRepository) List(ctx context.Context, siteID, requestedPage int64, key legacy.Text) (page NativeCharReplacePage, err error) {
	if !r.configured() || siteID <= 0 || !auth.NativeCharReplaceTextValid(key) { return page, ErrNativeCharReplaceDependencies }
	conn, bounded, cancel, err := r.Pool.OpenRead(ctx); if err != nil { return page, err }; defer cancel()
	defer func(){err = errors.Join(err, conn.Close())}()
	if err = r.guard(bounded, conn); err != nil { return page, err }
	rows, err := nativeCharReplaceCells(bounded, conn, "SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? LIMIT ?", siteID,r.MaxScanRows+1)
	if err != nil { return page, err }; if len(rows) > r.MaxScanRows { return page, ErrNativeCharReplaceStorage }
	var filtered []NativeCharReplaceRecord
	for _, cells := range rows {
		if len(cells) != 9 { return page, ErrNativeCharReplaceStorage }
		typeKey, typeErr := adShowTypeKey(cells[2].String); if typeErr != nil { return page, typeErr }; if typeKey != "charreplace" { continue }
		record, readErr := nativeCharReplaceRecord(siteID, cells); if readErr != nil { return page, readErr }
		if len(key.Trim()) != 0 {
			pattern := legacy.TextFromString("%"+key.String()+"%")
			oldMatch,newMatch:=false,false
			var matchErr error
			if cells[3].Valid {oldMatch,matchErr=r.Like(pattern,record.Rule.Old);if matchErr!=nil{return page,matchErr}}
			if cells[4].Valid {newMatch,matchErr=r.Like(pattern,record.Rule.New);if matchErr!=nil{return page,matchErr}}
			if !oldMatch && !newMatch { continue }
		}
		filtered = append(filtered, record)
	}
	// Captured source UP_GetRecordByPageOrder uses id DESC for OrderType=1.
	// A unique-id guard makes its secondary HangBiaoShi ordering immaterial.
	sort.Slice(filtered, func(i,j int) bool{return filtered[i].Rule.ID > filtered[j].Rule.ID})
	page = NativeCharReplacePage{Total:int64(len(filtered)), Size:30, Key:legacy.TextFromString(key.String())}
	page.Page, err = r.CheckPage(page.Total,page.Size,requestedPage); if err != nil { return page, err }
	if page.Page < 0 || page.Total > 0 && (page.Page < 1 || page.Page > (page.Total+29)/30) { return page, ErrNativeCharReplaceStorage }
	page.Index = 30*(page.Page-1)
	if page.Total != 0 { start:=int(page.Index); end:=start+30; if end>len(filtered){end=len(filtered)}; page.Rows=filtered[start:end] }
	return page, nil
}

func nativeCharReplaceValues(rule auth.NativeCharReplaceRule) []any {
	return []any{rule.SiteID,rule.SysType,rule.Old.String(),rule.New.String(),rule.ThreeTop.String(),rule.ThreeDown.String(),rule.HangBiaoShi,rule.MakerID}
}

// Plain consumer order is deliberately the provider order: the latest DAL's
// unpaged GetListVo has no ORDER BY. Admin list sorting must not leak here.
func (r *NativeAdminCharReplaceRepository) ReplacementRules(ctx context.Context,siteID int64)(result []*auth.WAPAdShowModel,err error){
	if !r.configured()||siteID<=0{return nil,ErrNativeCharReplaceDependencies}
	conn,bounded,cancel,err:=r.Pool.OpenRead(ctx);if err!=nil{return nil,err};defer cancel()
	defer func(){err=errors.Join(err,conn.Close())}()
	if err=r.guard(bounded,conn);err!=nil{return nil,err}
	rows,err:=nativeCharReplaceCells(bounded,conn,"SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? LIMIT ?",siteID,r.MaxScanRows+1)
	if err!=nil{return nil,err};if len(rows)>r.MaxScanRows{return nil,ErrNativeCharReplaceStorage}
	for _,cells:=range rows{
		if len(cells)!=9{return nil,ErrNativeCharReplaceStorage}
		typeKey,typeErr:=adShowTypeKey(cells[2].String);if typeErr!=nil{return nil,typeErr};if typeKey!="charreplace"{continue}
		record,readErr:=nativeCharReplaceRecord(siteID,cells);if readErr!=nil{return nil,readErr}
		model:=auth.NewWAPAdShowModel();rule:=record.Rule
		model.ID,model.SiteID,model.MakerID,model.HangBiaoShi=rule.ID,rule.SiteID,rule.MakerID,rule.HangBiaoShi
		model.SysType=legacy.TextFromString(rule.SysType)
		model.SecondShowTop,model.SecondShowDown=slices.Clone(rule.Old),slices.Clone(rule.New)
		model.ThreeShowTop,model.ThreeShowDown=slices.Clone(rule.ThreeTop),slices.Clone(rule.ThreeDown)
		result=append(result,model)
	}
	return result,nil
}

func nativeCharReplaceReadbackEqual(model auth.NativeCharReplaceRule,cells []sql.NullString) bool {
	values:=[]string{strconv.FormatInt(model.ID,10),strconv.FormatInt(model.SiteID,10),model.SysType,model.Old.String(),model.New.String(),model.ThreeTop.String(),model.ThreeDown.String(),strconv.FormatInt(model.MakerID,10),strconv.FormatInt(model.HangBiaoShi,10)}
	if len(cells)!=len(values){return false}
	for i,value:=range values{if !cells[i].Valid||cells[i].String!=value{return false}}
	return true
}

func nativeCharReplaceCAS(cells []sql.NullString) (string, []any) {
	var clauses []string; arguments:=make([]any,0,len(cells))
	for i, cell := range cells {
		clauses=append(clauses,"CAST(`"+nativeCharReplaceColumnNames[i]+"` AS BINARY) <=> CAST(? AS BINARY)")
		if cell.Valid {arguments=append(arguments,cell.String)} else {arguments=append(arguments,nil)}
	}
	return strings.Join(clauses," AND "),arguments
}

func nativeCharReplaceCommandClose(conn *sql.Conn, result *NativeCharReplaceMutation, err *error) {
	if closeErr:=conn.Close(); closeErr!=nil {
		if result.WriteAttempted { result.Confirmed=false; *err=errors.Join(*err,ErrNativeCharReplaceUnconfirmed,closeErr) } else { *err=errors.Join(*err,closeErr) }
	}
}

func (r *NativeAdminCharReplaceRepository) Add(ctx context.Context, siteID,userID int64, old,replacement legacy.Text) (result NativeCharReplaceMutation, err error) {
	model,err:=auth.NativeCharReplaceAddModel(siteID,userID,old,replacement); if err!=nil{return result,err}
	if !r.Ready(){return result,ErrNativeCharReplaceDependencies}
	conn,bounded,cancel,err:=r.Pool.OpenCommand(ctx);if err!=nil{return result,err};defer cancel();defer nativeCharReplaceCommandClose(conn,&result,&err)
	return r.addOnLease(bounded,conn,model)
}

// Post-admission helper; detached tests must not call it a qualified pool test.
func (r *NativeAdminCharReplaceRepository) addOnLease(bounded context.Context,conn *sql.Conn,model auth.NativeCharReplaceRule)(result NativeCharReplaceMutation,err error){
	if err=r.guard(bounded,conn);err!=nil{return result,err}
	result.WriteAttempted=true
	write,err:=conn.ExecContext(bounded,"INSERT INTO `sys_ad_show` (`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`HangBiaoShi`,`makerID`) VALUES (?,?,?,?,?,?,?,?)",nativeCharReplaceValues(model)...)
	if err!=nil{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	affected,err:=write.RowsAffected();if err!=nil||affected!=1{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	id,err:=write.LastInsertId();if err!=nil||id<=0{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	model.ID=id
	after,afterCells,err:=nativeCharReplaceRead(bounded,conn,model.SiteID,id)
	if err!=nil||!auth.NativeCharReplaceRuleEqual(model,after.Rule)||!nativeCharReplaceReadbackEqual(model,afterCells){return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	result.Record,result.Confirmed=&after,true
	return result,nil
}

func (r *NativeAdminCharReplaceRepository) Modify(ctx context.Context,siteID,id int64,revision string,old,replacement legacy.Text)(result NativeCharReplaceMutation,err error){
	return r.change(ctx,siteID,id,revision,old,replacement,false)
}

func (r *NativeAdminCharReplaceRepository) Delete(ctx context.Context,siteID,id int64,revision string)(result NativeCharReplaceMutation,err error){
	return r.change(ctx,siteID,id,revision,nil,nil,true)
}

func (r *NativeAdminCharReplaceRepository) change(ctx context.Context,siteID,id int64,revision string,old,replacement legacy.Text,remove bool)(result NativeCharReplaceMutation,err error){
	if !r.Ready()||siteID<=0||id<=0||!nativeCharReplaceSHA(revision){return result,ErrNativeCharReplaceDependencies}
	if !remove && (!auth.NativeCharReplaceTextValid(old)||!auth.NativeCharReplaceTextValid(replacement)||len(old.Trim())==0){return result,auth.ErrNativeCharReplaceRequired}
	conn,bounded,cancel,err:=r.Pool.OpenCommand(ctx);if err!=nil{return result,err};defer cancel();defer nativeCharReplaceCommandClose(conn,&result,&err)
	return r.changeOnLease(bounded,conn,siteID,id,revision,old,replacement,remove)
}

// Post-admission helper; the public method admits the actual matched command pool.
func (r *NativeAdminCharReplaceRepository) changeOnLease(bounded context.Context,conn *sql.Conn,siteID,id int64,revision string,old,replacement legacy.Text,remove bool)(result NativeCharReplaceMutation,err error){
	if err=r.guard(bounded,conn);err!=nil{return result,err}
	current,cells,err:=nativeCharReplaceRead(bounded,conn,siteID,id);if err!=nil{return result,err}
	if current.Revision!=revision{return result,ErrNativeCharReplaceConflict}
	query:="DELETE FROM `sys_ad_show` WHERE `siteid`=? AND `id`=?";arguments:=[]any{siteID,id}
	var expected auth.NativeCharReplaceRule
	if !remove{
		expected,err=auth.NativeCharReplaceModifyModel(current.Rule,old,replacement);if err!=nil{return result,err}
		query="UPDATE `sys_ad_show` SET `siteid`=?,`systype`=?,`secondShowTop`=?,`secondShowDown`=?,`threeShowTop`=?,`threeShowDown`=?,`HangBiaoShi`=?,`makerid`=? WHERE `siteid`=? AND `id`=?"
		arguments=append(nativeCharReplaceValues(expected),siteID,id)
	}
	cas,casArguments:=nativeCharReplaceCAS(cells);query+=" AND "+cas;arguments=append(arguments,casArguments...)
	if err=r.guard(bounded,conn);err!=nil{return result,err}
	result.WriteAttempted=true
	write,err:=conn.ExecContext(bounded,query,arguments...);if err!=nil{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	affected,err:=write.RowsAffected();if err!=nil{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	if affected==0{return result,ErrNativeCharReplaceConflict};if affected!=1{return result,ErrNativeCharReplaceUnconfirmed}
	if remove{
		rows,readErr:=nativeCharReplaceCells(bounded,conn,"SELECT "+nativeCharReplaceProjection+" FROM `sys_ad_show` WHERE `siteid`=? AND `id`=?",siteID,id)
		if readErr!=nil||len(rows)!=0{return result,errors.Join(ErrNativeCharReplaceUnconfirmed,readErr)}
		result.Confirmed=true;return result,nil
	}
	after,afterCells,err:=nativeCharReplaceRead(bounded,conn,siteID,id)
	if err!=nil||!auth.NativeCharReplaceRuleEqual(expected,after.Rule)||!nativeCharReplaceReadbackEqual(expected,afterCells){return result,errors.Join(ErrNativeCharReplaceUnconfirmed,err)}
	result.Record,result.Confirmed=&after,true;return result,nil
}

// Cache invalidation is deliberately the existing shared Application Set(key,nil),
// not a new private map or a second replacement engine.
func NativeCharReplaceInvalidate(application *auth.WAPApplicationState,siteID int64) error {
	if application==nil{return ErrNativeCharReplaceDependencies}
	key,err:=auth.NativeCharReplaceCacheKey(siteID);if err!=nil{return err}
	return application.Set(key,nil)
}

func NativeCharReplaceParseNumber(value legacy.Text,fallback int64,int32Domain bool)(int64,error){
	if len(value)==0{return fallback,nil}
	n,err:=legacy.ParseCLRInt64ZhCN(value);if err!=nil{return 0,err}
	if int32Domain&&(n < -2147483648 || n > 2147483647){return 0,auth.ErrNativeCharReplaceInput}
	return n,nil
}

