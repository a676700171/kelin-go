package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkUploadAccountingScope = errors.New("friend-link upload accounting scope or path is invalid")

// The caller obtains these identities from the authenticated lifecycle, not
// form fields. ColumnID is retained even though the original quota SQL has a
// site-only predicate and the upload-log module classifier is always 1.
type WAPLinkUploadAccountingScope struct {
	SiteID   int64
	UserID   int64
	ColumnID int64
	IsCheck  int64
}

type WAPLinkUploadLogInput struct {
	Extension    legacy.Text
	SizeKB       int64
	RelativePath string
}

type WAPLinkUploadAccountingStore interface {
	SetMySpace(context.Context, int64) error
	SaveUploadLog(context.Context, WAPLinkUploadLogInput) error
}

// Quota uses the saved page MainBll. LogHandle is the genuine initialized
// WapTool static connection getter; it is evaluated anew at each log call.
type WAPLinkUploadAccounting struct {
	scope     WAPLinkUploadAccountingScope
	main      *WAPUserBLL
	logHandle func() (*WAPBLLConnection, error)
}

var _ WAPLinkUploadAccountingStore = (*WAPLinkUploadAccounting)(nil)

func NewWAPLinkUploadAccounting(scope WAPLinkUploadAccountingScope, main *WAPUserBLL, logHandle func() (*WAPBLLConnection, error)) (*WAPLinkUploadAccounting, error) {
	if scope.SiteID <= 0 || scope.UserID < 0 || scope.ColumnID < 0 || main == nil || logHandle == nil {
		return nil, ErrWAPLinkUploadAccountingScope
	}
	return &WAPLinkUploadAccounting{scope: scope, main: main, logHandle: logHandle}, nil
}

// Preserve SET(new-value), userid-only predicate and the saved MainBll guard.
// Do not replace this with +=, a transaction, or a sum of prior file sizes.
func (o *WAPLinkUploadAccounting) SetMySpace(ctx context.Context, space int64) error {
	if o == nil || ctx == nil || o.main == nil || o.scope.SiteID <= 0 {
		return ErrWAPLinkUploadAccountingScope
	}
	query := "update [user] set myspace=" + strconv.FormatInt(space, 10) + " where userid=" + strconv.FormatInt(o.scope.SiteID, 10)
	return o.main.UpdateSQLAlbumUploadSpace(ctx, legacy.TextFromString(query))
}

func (o *WAPLinkUploadAccounting) logEntry(in WAPLinkUploadLogInput) (auth.WAPAlbumUploadLog, error) {
	if o == nil || o.scope.SiteID <= 0 || o.scope.UserID < 0 || o.scope.ColumnID < 0 || in.SizeKB < 0 {
		return auth.WAPAlbumUploadLog{}, ErrWAPLinkUploadAccountingScope
	}
	prefix := "upload/" + strconv.FormatInt(o.scope.SiteID, 10) + "/"
	name := in.RelativePath
	if !strings.HasPrefix(name, prefix) || len(name) <= len(prefix) || path.Clean(name) != name || strings.ContainsAny(name, "\\:\x00\r\n?#") {
		return auth.WAPAlbumUploadLog{}, ErrWAPLinkUploadAccountingScope
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.TrimRight(part, ". ") != part {
			return auth.WAPAlbumUploadLog{}, ErrWAPLinkUploadAccountingScope
		}
	}
	x := legacy.TextFromString
	extension := in.Extension
	if extension != nil {
		extension = append(legacy.Text{}, extension...)
	}
	return auth.WAPAlbumUploadLog{
		SiteID: x(strconv.FormatInt(o.scope.SiteID, 10)), UserID: x(strconv.FormatInt(o.scope.UserID, 10)),
		ClassID: x("1"), Title: x("友链上传"), Extension: extension,
		Size: x(strconv.FormatInt(in.SizeKB, 10)), Path: x("link/" + name), IsCheck: x(strconv.FormatInt(o.scope.IsCheck, 10)),
	}, nil
}

// Latest WapTool static evidence: 7E4B0DDD32190563CDC4CD3A2E94508846E88FFC86EBA84E04ECC349991AE9DC,
// SaveUploadFileToLog lines 8228-8260. Eight columns; book_date is not assigned.
// The generic/album nine-column owner remains untouched.
const wapLinkUploadLogInsertSQL = "INSERT INTO `sys_wap_files` (`userid`,`username`,`book_classid`,`book_title`,`book_ext`,`book_size`,`book_file`,`ischeck`) VALUES (?,?,?,?,?,?,?,?)"

type WAPLinkUploadLogException struct{ Cause error }

func (e *WAPLinkUploadLogException) Error() string { return "SaveUploadFileToLog: " + e.Cause.Error() }
func (e *WAPLinkUploadLogException) Unwrap() error { return e.Cause }
func (*WAPLinkUploadLogException) CLRType() string { return "System.Exception" }

// The source logger does not evaluate a business clock. Retain the existing
// strict/autocommit/charset/packet/full-DDL/trigger guards, without inventing
// an INSERT timestamp or its date-range precondition.
func guardWAPLinkUploadLog(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	var mode, zone, client, encoding, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packetBytes >= packet {
		return fmt.Errorf("%w: link upload log strict/autocommit/charset/packet profile", auth.ErrWAPLinkPending)
	}
	return guardWAPWriteTableMetadata(ctx, conn, "sys_wap_files", albumUploadLogDDLProven, catalog)
}

// Transform arguments before reading the real static handle; defer provider
// validation until after Open, matching the common logger's error ordering.
func saveWAPLinkUploadLog(ctx context.Context, entry auth.WAPAlbumUploadLog, handle func() (*WAPBLLConnection, error)) (err error) {
	defer func() {
		if err != nil {
			err = &WAPLinkUploadLogException{Cause: err}
		}
	}()
	if entry.Size.String() == "0" {
		entry.Size = legacy.TextFromString("1")
	}
	if entry.Extension == nil {
		return legacy.ErrCLRNullString
	}
	ext := entry.Extension.Replace(".", "")
	values := []legacy.Text{entry.SiteID, entry.UserID, entry.ClassID, entry.Title, ext.Replace(".", ""), entry.Size, entry.Path, entry.IsCheck}
	if handle == nil {
		return ErrWAPLinkUploadAccountingScope
	}
	c, err := handle()
	if err != nil {
		return err
	}
	conn, ctx, cancel, err := (&WAPReferenceUserInfoBLL{connection: c}).open(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	args, packetBytes, err := albumUploadLogParameters(values)
	if err != nil {
		return err
	}
	if err := guardWAPLinkUploadLog(ctx, conn, packetBytes); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, wapLinkUploadLogInsertSQL, args...)
	return err
}

func (o *WAPLinkUploadAccounting) SaveUploadLog(ctx context.Context, in WAPLinkUploadLogInput) error {
	if ctx == nil || o == nil || o.logHandle == nil {
		return ErrWAPLinkUploadAccountingScope
	}
	entry, err := o.logEntry(in)
	if err != nil {
		return err
	}
	return saveWAPLinkUploadLog(ctx, entry, o.logHandle)
}

// The Add page invokes quota first, then log, then the separate SaveAs owner.
// There is no Begin/Commit/Rollback and no success/durability receipt. A later
// log error propagates without undoing the already-returned quota operation.
func WriteWAPLinkUploadAccounting(ctx context.Context, store WAPLinkUploadAccountingStore, space int64, in WAPLinkUploadLogInput) error {
	if ctx == nil || store == nil {
		return ErrWAPLinkUploadAccountingScope
	}
	if err := store.SetMySpace(ctx, space); err != nil {
		return fmt.Errorf("friend-link upload myspace: %w", err)
	}
	if err := store.SaveUploadLog(ctx, in); err != nil {
		return fmt.Errorf("friend-link upload log after myspace: %w", err)
	}
	return nil
}
