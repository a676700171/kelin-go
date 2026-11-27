package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var nativeAlbumLogFields = []string{"id", "userid", "username", "book_classid", "book_title", "book_ext", "book_size", "book_file", "ischeck"}

func (r NativeMemberAlbumRepository) UpdateAlbumSpace(ctx context.Context, scope auth.NativeAlbumScope, space int64) (out auth.NativeAlbumReceipt, err error) {
	out.Stage, out.ID = "album-upload-space", scope.SiteID
	if !auth.NativeAlbumScopeValid(scope) {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, "user")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user")
	query := "SELECT `userid`,`myspace` FROM " + table + " WHERE `userid`=? ORDER BY `userid`"
	before, e := nativeCommonRead(ctx, c, query, scope.SiteID)
	if e != nil {
		return out, e
	}
	if len(before) > 1 {
		return out, auth.ErrNativeMemberAlbum
	}
	if len(before) == 1 && (!slices.Equal(before[0].columns, []string{"userid", "myspace"}) || len(before[0].values) != 2) {
		return out, auth.ErrNativeMemberAlbum
	}
	// Preserve the source's userid-only site-account predicate. Do not add
	// ActorID, change this to the uploader, or silently sum file increments.
	out.Attempted = true
	result, e := c.ExecContext(ctx, "UPDATE "+table+" SET `myspace`=? WHERE `userid`=?", space, scope.SiteID)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != int64(len(before)) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	after, e := nativeCommonRead(ctx, c, query, scope.SiteID)
	if e != nil || len(after) != len(before) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	if len(after) == 1 && (!slices.Equal(after[0].columns, []string{"userid", "myspace"}) || len(after[0].values) != 2 || after[0].values[0] != before[0].values[0] || after[0].values[1] != (sql.NullString{String: strconv.FormatInt(space, 10), Valid: true})) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.ReadBackVerified = true
	return out, nil
}

func (r NativeMemberAlbumRepository) InsertAlbumUploadLog(ctx context.Context, scope auth.NativeAlbumScope, entry auth.WAPAlbumUploadLog) (auth.NativeAlbumReceipt, error) {
	if !auth.NativeAlbumScopeValid(scope) || entry.SiteID.String() != strconv.FormatInt(scope.SiteID, 10) || entry.UserID.String() != strconv.FormatInt(scope.ActorID, 10) || entry.ClassID.String() != "1" {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	if entry.Extension == nil {
		return auth.NativeAlbumReceipt{}, legacy.ErrCLRNullString
	}
	if entry.Size.String() == "0" {
		entry.Size = legacy.TextFromString("1")
	}
	values := []legacy.Text{entry.SiteID, entry.UserID, entry.ClassID, entry.Title, entry.Extension.Replace(".", ""), entry.Size, entry.Path, entry.IsCheck}
	args, _, err := albumUploadLogParameters(values)
	if err != nil {
		return auth.NativeAlbumReceipt{}, err
	}
	// Latest SHA-pinned WapTool uses precisely eight columns. Its SQL does
	// not assign book_date; the captured table default remains authoritative.
	return r.insert(ctx, scope, "album-upload-log", "sys_wap_files", nativeAlbumLogFields, args)
}

func (r NativeMemberAlbumRepository) AlbumUploadLock(ctx context.Context, scope auth.NativeAlbumScope) (value int64, err error) {
	if !auth.NativeAlbumScopeValid(scope) {
		return 0, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "user_lock")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("user_lock")
	query := "SELECT `lockdate`,DATE_FORMAT(`operdate`,'%Y-%m-%d %H:%i:%s.%f') AS `operdate`,DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d') AS `today` FROM " + table + " WHERE `siteid`=? AND (`classid`=? OR `classid`=0) AND `lockuserid`=?"
	rows, e := nativeCommonRead(ctx, c, query, scope.SiteID, scope.ClassID, scope.ActorID)
	if e != nil {
		return 0, e
	}
	// Source has no ORDER BY. Multiple original physical first-row winners
	// are not replaced with newest/longest lock or arbitrary LIMIT 1.
	if len(rows) > 1 {
		return 0, auth.ErrNativeMemberAlbum
	}
	if len(rows) == 0 {
		return -1, nil
	}
	row := rows[0]
	if !slices.Equal(row.columns, []string{"lockdate", "operdate", "today"}) || len(row.values) != 3 || !row.values[0].Valid || !row.values[1].Valid || !row.values[2].Valid {
		return 0, auth.ErrNativeMemberAlbum
	}
	lock, e := strconv.ParseInt(row.values[0].String, 10, 64)
	if e != nil {
		return 0, e
	}
	added, e := replyGuardDateAdd(row.values[1].String, lock)
	if e != nil {
		return 0, e
	}
	today, e := time.Parse("2006-01-02", row.values[2].String)
	if e != nil {
		return 0, e
	}
	days := replyGuardCivilDay(added) - replyGuardCivilDay(today)
	if lock == 0 {
		return 0, nil
	}
	if days == 0 {
		return -1, nil
	}
	return days, nil
}
