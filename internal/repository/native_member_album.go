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
	"kelin-go/internal/legacy"
)

type NativeMemberAlbumRepository struct {
	Pool                NativeAdminDirectPool
	Schema              map[string]string
	LowerCaseTableNames int64
	NameModeCaptured    bool
	// Exact source-qualified CREATE VIEW and actual SHOW CREATE VIEW capture.
	// Absence is pending; the repository never invents a replacement JOIN.
	AlbumView                                                 string
	ClassViewName, ClassView                                  string
	AlbumViewCharacterSetClient, AlbumViewCollationConnection string
	ClassViewCharacterSetClient, ClassViewCollationConnection string
	ObserveViewReadAdmission                                  func(NativeMemberAlbumViewReadAdmission)
}

var nativeAlbumTables = []string{"wap_album", "wap_albumSubject", "wap_albumre", "user", "class", "user_lock", "fcount", "sys_wap_files", "sys_ad_show", "wap_action", "wap_banklog"}
var nativeAlbumPhotoFields = strings.Split("id,userid,book_classid,book_title,book_author,book_ext,book_size,book_img,book_file,book_content,book_re,book_click,book_date,ischeck,ishidden,smalltype,makerid,HangBiaoShi", ",")
var nativeAlbumCategoryFields = strings.Split("id,siteid,userid,subjectname,subjectlognum,ordernum,ischeck,HangBiaoShi", ",")
var nativeAlbumReplyFields = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,ischeck,HangBiaoShi", ",")
var _ auth.NativeAlbumMutationStore = NativeMemberAlbumRepository{}

func (r NativeMemberAlbumRepository) table(name string) (string, error) {
	if !nativeAdminDirectBindingValid(r.Pool.Binding) || strings.ContainsAny(r.Pool.Binding.Schema, "`\x00\\/") {
		return "", auth.ErrNativeMemberAlbum
	}
	physical, e := r.physicalName(name)
	if e != nil {
		return "", e
	}
	return "`" + r.Pool.Binding.Schema + "`.`" + physical + "`", nil
}
func (r NativeMemberAlbumRepository) open(ctx context.Context, write bool, tables ...string) (*sql.Conn, context.Context, func() error, error) {
	var c *sql.Conn
	var cancel context.CancelFunc
	var e error
	if write {
		c, ctx, cancel, e = r.Pool.OpenCommand(ctx)
	} else {
		c, ctx, cancel, e = r.Pool.OpenRead(ctx)
	}
	if e != nil {
		return nil, ctx, func() error { return nil }, e
	}
	close := func() error { defer cancel(); return c.Close() }
	for _, name := range tables {
		table, e := r.table(name)
		if e != nil {
			return nil, ctx, func() error { return nil }, errors.Join(e, close())
		}
		physical, e := r.physicalName(name)
		if e != nil {
			return nil, ctx, func() error { return nil }, errors.Join(e, close())
		}
		var actual, ddl string
		if name == "wap_album_view" || name == "ClassSystypeView" || name == "classsystypeview" {
			var charset, collation string
			expected, expectedCharset, expectedCollation := r.AlbumView, r.AlbumViewCharacterSetClient, r.AlbumViewCollationConnection
			if name != "wap_album_view" {
				classPhysical, classError := r.physicalName(r.ClassViewName)
				if classError != nil || classPhysical != physical {
					return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberAlbum, classError, close())
				}
				expected, expectedCharset, expectedCollation = r.ClassView, r.ClassViewCharacterSetClient, r.ClassViewCollationConnection
			}
			if e := c.QueryRowContext(ctx, "SHOW CREATE VIEW "+table).Scan(&actual, &ddl, &charset, &collation); e != nil {
				if nativeAlbumViewReadFallbackAllowed(write, e) {
					if metadataError := r.admitViewReadAfterShowDenied(ctx, c, physical, e); metadataError == nil {
						continue
					} else {
						return nil, ctx, func() error { return nil }, errors.Join(metadataError, close())
					}
				}
				return nil, ctx, func() error { return nil }, errors.Join(e, close())
			}
			if expected == "" || expectedCharset == "" || expectedCollation == "" || actual != physical || ddl != expected || charset != expectedCharset || collation != expectedCollation {
				return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberAlbum, close())
			}
			continue
		}
		expected := r.Schema[name]
		if expected == "" || !strings.HasPrefix(expected, "CREATE TABLE `"+physical+"` (") {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberAlbum, close())
		}
		if e := c.QueryRowContext(ctx, "SHOW CREATE TABLE "+table).Scan(&actual, &ddl); e != nil {
			return nil, ctx, func() error { return nil }, errors.Join(e, close())
		}
		if actual != physical || userVisitWriteAutoIncrement.ReplaceAllString(ddl, "") != userVisitWriteAutoIncrement.ReplaceAllString(expected, "") {
			return nil, ctx, func() error { return nil }, errors.Join(auth.ErrNativeMemberAlbum, close())
		}
		if write {
			if e := r.guardCommandEffects(ctx, c, name); e != nil {
				return nil, ctx, func() error { return nil }, errors.Join(e, close())
			}
		}
	}
	return c, ctx, close, nil
}
func (r NativeMemberAlbumRepository) guardCommandEffects(ctx context.Context, conn *sql.Conn, logicalName string) error {
	physical, e := r.physicalName(logicalName)
	if e != nil {
		return e
	}
	var effects int64
	query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
	if e := conn.QueryRowContext(ctx, query, r.Pool.Binding.Schema, physical, r.Pool.Binding.Schema, physical, r.Pool.Binding.Schema, physical).Scan(&effects); e != nil {
		return e
	}
	if effects != 0 {
		return auth.ErrNativeMemberAlbum
	}
	return nil
}
func nativeAlbumProjection(fields []string) string {
	out := make([]string, len(fields))
	for i, name := range fields {
		out[i] = "`" + name + "` AS `" + name + "`"
		if name == "book_date" {
			out[i] = "DATE_FORMAT(`book_date`,'%Y-%m-%d %H:%i:%s.%f') AS `book_date`"
		}
		if name == "redate" {
			out[i] = "DATE_FORMAT(`redate`,'%Y-%m-%d %H:%i:%s') AS `redate`"
		}
	}
	return strings.Join(out, ",")
}
func nativeAlbumReferenceRow(row nativeCommonRow, fields []string) (referenceUserInfoRow, error) {
	if !slices.Equal(row.columns, fields) || len(row.values) != len(fields) {
		return nil, auth.ErrNativeMemberAlbum
	}
	out := make(referenceUserInfoRow, len(fields))
	for i, name := range fields {
		out[strings.ToLower(name)] = row.values[i]
	}
	return out, nil
}
func nativeAlbumReadScope(s auth.NativeAlbumScope) bool {
	return s.SiteID > 0 && s.ActorID >= 0 && s.ClassID >= 0
}
func (r NativeMemberAlbumRepository) ReadAlbumPhoto(ctx context.Context, s auth.NativeAlbumScope, id int64) (out *auth.WAPAlbumBook, err error) {
	if !nativeAlbumReadScope(s) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_album")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_album")
	rows, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(nativeAlbumPhotoFields)+" FROM "+table+" WHERE `id`=? LIMIT 2", id)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) != 1 {
		return nil, auth.ErrNativeMemberAlbum
	}
	row, e := nativeAlbumReferenceRow(rows[0], nativeAlbumPhotoFields)
	if e != nil {
		return nil, e
	}
	return mapAlbumBook(row)
}
func (r NativeMemberAlbumRepository) ReadAlbumCategory(ctx context.Context, s auth.NativeAlbumScope, id int64) (out *auth.WAPAlbumListSubject, err error) {
	if !nativeAlbumReadScope(s) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_albumSubject")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_albumSubject")
	rows, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(nativeAlbumCategoryFields)+" FROM "+table+" WHERE `id`=? LIMIT 2", id)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) != 1 {
		return nil, auth.ErrNativeMemberAlbum
	}
	row, e := nativeAlbumReferenceRow(rows[0], nativeAlbumCategoryFields)
	if e != nil {
		return nil, e
	}
	return mapAlbumListSubject(row)
}
func (r NativeMemberAlbumRepository) ReadAlbumCategories(ctx context.Context, s auth.NativeAlbumScope, target int64) (out []*auth.WAPAlbumListSubject, err error) {
	if !nativeAlbumReadScope(s) {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_albumSubject")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_albumSubject")
	rows, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(nativeAlbumCategoryFields)+" FROM "+table+" WHERE `siteid`=? AND `userid`=? ORDER BY `ordernum` ASC,`HangBiaoShi` ASC LIMIT 100", s.SiteID, target)
	if e != nil {
		return nil, e
	}
	for _, raw := range rows {
		row, e := nativeAlbumReferenceRow(raw, nativeAlbumCategoryFields)
		if e != nil {
			return nil, e
		}
		item, e := mapAlbumListSubject(row)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, nil
}
func nativeAlbumCell(value any) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	switch n := value.(type) {
	case string:
		return sql.NullString{String: n, Valid: true}
	case int64:
		return sql.NullString{String: strconv.FormatInt(n, 10), Valid: true}
	default:
		return sql.NullString{}
	}
}
func nativeAlbumCellsEqual(got []sql.NullString, want []any) bool {
	if len(got) != len(want) {
		return false
	}
	for i, value := range want {
		if got[i] != nativeAlbumCell(value) {
			return false
		}
	}
	return true
}
func nativeAlbumDateArgument(v any) any {
	value, ok := v.(string)
	if !ok {
		return v
	}
	if !strings.Contains(value, ".") {
		return value + ".000000"
	}
	parts := strings.SplitN(value, ".", 2)
	if len(parts[1]) < 6 {
		return parts[0] + "." + parts[1] + strings.Repeat("0", 6-len(parts[1]))
	}
	return value
}
func (r NativeMemberAlbumRepository) insert(ctx context.Context, s auth.NativeAlbumScope, stage, name string, fields []string, args []any) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = stage
	if !auth.NativeAlbumScopeValid(s) || len(args) != len(fields)-1 {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, name)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table(name)
	if e := guardWAPVisitInsertIdentity(ctx, c); e != nil {
		return out, e
	}
	columns := make([]string, len(args))
	for i, name := range fields[1:] {
		columns[i] = "`" + name + "`"
	}
	query := "INSERT INTO " + table + " (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(args)), ",") + ")"
	out.Attempted = true
	result, e := c.ExecContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != 1 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	out.ID, e = result.LastInsertId()
	if e != nil || out.ID <= 0 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	rows, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(fields)+" FROM "+table+" WHERE `id`=?", out.ID)
	if e != nil || len(rows) != 1 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	want := append([]any{out.ID}, args...)
	for i, name := range fields {
		if name == "book_date" {
			want[i] = nativeAlbumDateArgument(want[i])
		}
	}
	if !slices.Equal(rows[0].columns, fields) || !nativeAlbumCellsEqual(rows[0].values, want) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.Committed, out.ReadBackVerified = true, true
	// Original DAL converts @@IDENTITY to Int32 after INSERT has committed.
	if stage != "album-upload-log" && out.ID > math.MaxInt32 {
		return out, legacy.ErrCLROverflow
	}
	return out, nil
}
func (r NativeMemberAlbumRepository) replace(ctx context.Context, s auth.NativeAlbumScope, stage, name string, fields []string, id int64, where string, scopeArgs []any, values []any) (out auth.NativeAlbumReceipt, err error) {
	out.Stage, out.ID = stage, id
	if !auth.NativeAlbumScopeValid(s) {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, name)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table(name)
	selectSQL := "SELECT " + nativeAlbumProjection(fields) + " FROM " + table + " WHERE " + where + " ORDER BY `id`"
	before, e := nativeCommonRead(ctx, c, selectSQL, scopeArgs...)
	if e != nil {
		return out, e
	}
	query := "DELETE FROM " + table + " WHERE " + where
	args := slices.Clone(scopeArgs)
	if values != nil {
		if len(values) != len(fields)-1 {
			return out, auth.ErrNativeMemberAlbum
		}
		set := make([]string, len(values))
		for i, name := range fields[1:] {
			set[i] = "`" + name + "`=?"
		}
		query = "UPDATE " + table + " SET " + strings.Join(set, ",") + " WHERE " + where
		args = append(slices.Clone(values), args...)
	}
	out.Attempted = true
	result, e := c.ExecContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != int64(len(before)) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	for _, old := range before {
		if !slices.Equal(old.columns, fields) || len(old.values) != len(fields) {
			return out, auth.ErrNativeMemberAlbum
		}
		rowID, e := strconv.ParseInt(old.values[0].String, 10, 64)
		if e != nil {
			return out, e
		}
		after, e := nativeCommonRead(ctx, c, "SELECT "+nativeAlbumProjection(fields)+" FROM "+table+" WHERE `id`=?", rowID)
		if e != nil {
			return out, e
		}
		if values == nil {
			if len(after) != 0 {
				return out, auth.ErrNativeMemberAlbum
			}
			continue
		}
		want := append([]any{rowID}, values...)
		for i, name := range fields {
			if name == "book_date" {
				want[i] = nativeAlbumDateArgument(want[i])
			}
		}
		if len(after) != 1 || !slices.Equal(after[0].columns, fields) || !nativeAlbumCellsEqual(after[0].values, want) {
			return out, auth.ErrNativeMemberAlbum
		}
	}
	if values == nil {
		remaining, e := nativeCommonRead(ctx, c, selectSQL, scopeArgs...)
		if e != nil || len(remaining) != 0 {
			return out, errors.Join(auth.ErrNativeMemberAlbum, e)
		}
	}
	out.Committed, out.ReadBackVerified = true, true
	return out, nil
}
func nativeAlbumCategoryArguments(m *auth.WAPAlbumListSubject) ([]any, error) {
	if m == nil || m.Name != nil && !replyAddWellFormed(m.Name) || m.OrderNum < math.MinInt32 || m.OrderNum > math.MaxInt32 || m.SubjectLogNum < math.MinInt32 || m.SubjectLogNum > math.MaxInt32 || m.HangBiaoShi < math.MinInt32 || m.HangBiaoShi > math.MaxInt32 {
		return nil, auth.ErrNativeMemberAlbum
	}
	var name any
	if m.Name != nil {
		name = m.Name.String()
	}
	return []any{m.SiteID, m.UserID, name, m.SubjectLogNum, m.OrderNum, m.IsCheck, m.HangBiaoShi}, nil
}
func (r NativeMemberAlbumRepository) InsertAlbumCategory(ctx context.Context, s auth.NativeAlbumScope, m *auth.WAPAlbumListSubject) (auth.NativeAlbumReceipt, error) {
	if m == nil || m.SiteID != s.SiteID || m.UserID != s.ActorID {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbumOwner
	}
	args, e := nativeAlbumCategoryArguments(m)
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	return r.insert(ctx, s, "album-category-add", "wap_albumSubject", nativeAlbumCategoryFields, args)
}
func (r NativeMemberAlbumRepository) UpdateAlbumCategory(ctx context.Context, s auth.NativeAlbumScope, m *auth.WAPAlbumListSubject) (auth.NativeAlbumReceipt, error) {
	if m == nil || m.SiteID != s.SiteID || m.UserID != s.ActorID {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbumOwner
	}
	args, e := nativeAlbumCategoryArguments(m)
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	return r.replace(ctx, s, "album-category-edit", "wap_albumSubject", nativeAlbumCategoryFields, m.ID, "`siteid`=? AND `userid`=? AND `id`=?", []any{s.SiteID, s.ActorID, m.ID}, args)
}
func (r NativeMemberAlbumRepository) DeleteAlbumCategories(ctx context.Context, s auth.NativeAlbumScope, id *int64) (auth.NativeAlbumReceipt, error) {
	where := "`siteid`=? AND `userid`=?"
	args := []any{s.SiteID, s.ActorID}
	record := int64(0)
	if id != nil {
		record = *id
		where += " AND `id`=?"
		args = append(args, *id)
	}
	return r.replace(ctx, s, "album-category-delete", "wap_albumSubject", nativeAlbumCategoryFields, record, where, args, nil)
}
func (r NativeMemberAlbumRepository) InsertAlbumPhoto(ctx context.Context, s auth.NativeAlbumScope, m *auth.WAPAlbumBook) (auth.NativeAlbumReceipt, error) {
	if m == nil || m.UserID != s.SiteID || m.MakerID != s.ActorID {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbumOwner
	}
	args, _, e := albumUploadAddParameters(m)
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	return r.insert(ctx, s, "album-photo-insert", "wap_album", nativeAlbumPhotoFields, args)
}
func (r NativeMemberAlbumRepository) UpdateAlbumPhoto(ctx context.Context, s auth.NativeAlbumScope, m *auth.WAPAlbumBook) (auth.NativeAlbumReceipt, error) {
	if m == nil {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	args, e := nativeAlbumUpdateParameters(m)
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	return r.replace(ctx, s, "album-photo-update", "wap_album", nativeAlbumPhotoFields, m.ID, "`id`=?", []any{m.ID}, args)
}
func nativeAlbumUpdateParameters(m *auth.WAPAlbumBook) ([]any, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	// Latest Update's last SqlParameter is INT, whereas Add uses SMALLINT.
	// All earlier provider conversions retain Add's verified order/types.
	copy := *m
	copy.IsHidden = 0
	args, _, e := albumUploadAddParameters(&copy)
	if e != nil {
		return nil, e
	}
	if _, e := replyInt64Provider(m.IsHidden, 8); e != nil {
		return nil, e
	}
	args[13] = m.IsHidden
	return args, nil
}
func (r NativeMemberAlbumRepository) DeleteAlbumPhoto(ctx context.Context, s auth.NativeAlbumScope, id int64) (auth.NativeAlbumReceipt, error) {
	return r.replace(ctx, s, "album-photo-delete", "wap_album", nativeAlbumPhotoFields, id, "`userid`=? AND `makerid`=? AND `id`=?", []any{s.SiteID, s.ActorID, id}, nil)
}
func (r NativeMemberAlbumRepository) InsertAlbumReply(ctx context.Context, s auth.NativeAlbumScope, m *auth.WAPAlbumReply) (auth.NativeAlbumReceipt, error) {
	if m == nil || m.UserID != s.ActorID || m.DeviceID.String() != strconv.FormatInt(s.SiteID, 10) || m.ClassID != s.ClassID {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	args, _, e := albumCommentParameters(m)
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	return r.insert(ctx, s, "album-reply-insert", "wap_albumre", nativeAlbumReplyFields, args)
}
func (r NativeMemberAlbumRepository) IncrementAlbumCounter(ctx context.Context, s auth.NativeAlbumScope, id int64, reply bool) (out auth.NativeAlbumReceipt, err error) {
	field := "book_click"
	out.Stage = "album-click"
	if reply {
		field = "book_re"
		out.Stage = "album-reply-counter"
	}
	out.ID = id
	if !nativeAlbumReadScope(s) {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, "wap_album")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_album")
	query := "SELECT `id`,`" + field + "` AS `counter` FROM " + table + " WHERE `userid`=? AND `id`=?"
	before, e := nativeCommonRead(ctx, c, query, s.SiteID, id)
	if e != nil {
		return out, e
	}
	if len(before) > 1 {
		return out, auth.ErrNativeMemberAlbum
	}
	var want sql.NullString
	if len(before) == 1 {
		if !slices.Equal(before[0].columns, []string{"id", "counter"}) {
			return out, auth.ErrNativeMemberAlbum
		}
		want = before[0].values[1]
		if want.Valid {
			n, e := strconv.ParseInt(want.String, 10, 64)
			if e != nil || n == math.MaxInt64 {
				return out, auth.ErrNativeMemberAlbum
			}
			want.String = strconv.FormatInt(n+1, 10)
		}
	}
	out.Attempted = true
	result, e := c.ExecContext(ctx, "UPDATE "+table+" SET `"+field+"`=CAST(`"+field+"` AS DECIMAL(38,0))+1 WHERE `userid`=? AND `id`=?", s.SiteID, id)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != int64(len(before)) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	after, e := nativeCommonRead(ctx, c, query, s.SiteID, id)
	if e != nil || len(after) != len(before) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	if len(after) == 1 && (!slices.Equal(after[0].columns, []string{"id", "counter"}) || after[0].values[1] != want) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.Committed, out.ReadBackVerified = true, true
	return out, nil
}
func (r NativeMemberAlbumRepository) SetAlbumAvatar(ctx context.Context, s auth.NativeAlbumScope, image legacy.Text) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-avatar"
	out.ID = s.ActorID
	if !auth.NativeAlbumScopeValid(s) || image == nil || !replyAddWellFormed(image) {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, "user")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user")
	var before sql.NullString
	if e := c.QueryRowContext(ctx, "SELECT `headimg` FROM "+table+" WHERE `userid`=?", s.ActorID).Scan(&before); e != nil {
		return out, e
	}
	out.Attempted = true
	result, e := c.ExecContext(ctx, "UPDATE "+table+" SET `headimg`=? WHERE `userid`=?", image.String(), s.ActorID)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows > 1 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	var after sql.NullString
	if e := c.QueryRowContext(ctx, "SELECT `headimg` FROM "+table+" WHERE `userid`=?", s.ActorID).Scan(&after); e != nil {
		return out, e
	}
	if after != nativeAlbumCell(image.String()) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.Committed, out.ReadBackVerified = true, true
	return out, nil
}
