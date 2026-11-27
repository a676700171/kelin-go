package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

// These are literal results from the admitted read lease, including unsuccessful
// attempts. An error is not a view definition and must never become one.
type NativeMemberAlbumMetadataResult struct {
	RequestedName, PhysicalName, Statement, ActualName, Definition string
	CharacterSetClient, CollationConnection                        string
	Cause                                                          error
}
type NativeMemberAlbumMetadataCapture struct {
	Binding              NativeMemberCommonEffectsBinding
	LowerCaseTableNames  int64
	NameModeCaptured     bool
	NameModeStatement    string
	Tables               []NativeMemberAlbumMetadataResult
	AlbumView            NativeMemberAlbumMetadataResult
	ClassViewAttempts    []NativeMemberAlbumMetadataResult
	CoreError, ViewError error
}

func nativeAlbumCaptureTable(ctx context.Context, c *sql.Conn, r NativeMemberAlbumRepository, name string) NativeMemberAlbumMetadataResult {
	out := NativeMemberAlbumMetadataResult{RequestedName: name}
	table, e := r.table(name)
	if e != nil {
		out.Cause = e
		return out
	}
	out.PhysicalName, e = r.physicalName(name)
	if e != nil {
		out.Cause = e
		return out
	}
	out.Statement = "SHOW CREATE TABLE " + table
	out.Cause = c.QueryRowContext(ctx, out.Statement).Scan(&out.ActualName, &out.Definition)
	if out.Cause == nil && (out.ActualName != out.PhysicalName || !strings.HasPrefix(out.Definition, "CREATE TABLE `"+out.PhysicalName+"` (")) {
		out.Cause = auth.ErrNativeMemberAlbum
	}
	return out
}
func nativeAlbumCaptureView(ctx context.Context, c *sql.Conn, r NativeMemberAlbumRepository, name string) NativeMemberAlbumMetadataResult {
	out := NativeMemberAlbumMetadataResult{RequestedName: name}
	table, e := r.table(name)
	if e != nil {
		out.Cause = e
		return out
	}
	out.PhysicalName, e = r.physicalName(name)
	if e != nil {
		out.Cause = e
		return out
	}
	out.Statement = "SHOW CREATE VIEW " + table
	out.Cause = c.QueryRowContext(ctx, out.Statement).Scan(&out.ActualName, &out.Definition, &out.CharacterSetClient, &out.CollationConnection)
	if out.Cause == nil && (out.ActualName != out.PhysicalName || out.Definition == "" || out.CharacterSetClient == "" || out.CollationConnection == "") {
		out.Cause = auth.ErrNativeMemberAlbum
	}
	return out
}
func nativeAlbumMissingView(e error) bool {
	var mysqlError *mysql.MySQLError
	return errors.As(e, &mysqlError) && mysqlError.Number == 1146
}

// Capture all 11 real table DDLs and both real view definitions/results. Only a
// literal MySQL 1146 for the exact mode0 ClassSystypeView request permits
// the historical lowercase spelling attempt. Captured mode1 uses its physical
// lowercase name directly; a failure never starts another spelling search.
// View failures remain explicit diagnostics, not an all-application startup
// failure: a reached view branch rechecks its current SQL result and will fail
// with that real error or require recapture before accepting a new definition.
// The returned error is only binding/lease/core-table/close failure. Callers must
// retain capture.ViewError and its exact attempts when reporting route status.
func CaptureNativeMemberAlbumRepository(ctx context.Context, pool NativeAdminDirectPool) (r NativeMemberAlbumRepository, capture NativeMemberAlbumMetadataCapture, err error) {
	r = NativeMemberAlbumRepository{Pool: pool, Schema: map[string]string{}, ClassViewName: "ClassSystypeView"}
	capture.Binding = pool.Binding
	c, lease, cancel, e := pool.OpenRead(ctx)
	if e != nil {
		capture.CoreError = e
		return r, capture, e
	}
	defer func() {
		closeError := c.Close()
		cancel()
		capture.CoreError = errors.Join(capture.CoreError, closeError)
		err = capture.CoreError
	}()
	capture.NameModeStatement = nativeAlbumNameModeSQL
	if e := c.QueryRowContext(lease, nativeAlbumNameModeSQL).Scan(&capture.LowerCaseTableNames); e != nil {
		capture.CoreError = e
		return r, capture, e
	}
	r.LowerCaseTableNames = capture.LowerCaseTableNames
	if r.LowerCaseTableNames != 0 && r.LowerCaseTableNames != 1 {
		capture.CoreError = auth.ErrNativeMemberAlbum
		return r, capture, capture.CoreError
	}
	r.NameModeCaptured, capture.NameModeCaptured = true, true
	classPhysical, e := r.physicalName("ClassSystypeView")
	if e != nil {
		capture.CoreError = e
		return r, capture, e
	}
	r.ClassViewName = classPhysical
	for _, name := range nativeAlbumTables {
		result := nativeAlbumCaptureTable(lease, c, r, name)
		capture.Tables = append(capture.Tables, result)
		if result.Cause != nil {
			capture.CoreError = errors.Join(capture.CoreError, fmt.Errorf("capture %s: %w", name, result.Cause))
		} else {
			r.Schema[name] = result.Definition
		}
	}
	capture.AlbumView = nativeAlbumCaptureView(lease, c, r, "wap_album_view")
	if capture.AlbumView.Cause == nil {
		r.AlbumView = capture.AlbumView.Definition
		r.AlbumViewCharacterSetClient = capture.AlbumView.CharacterSetClient
		r.AlbumViewCollationConnection = capture.AlbumView.CollationConnection
	} else {
		capture.ViewError = errors.Join(capture.ViewError, fmt.Errorf("capture wap_album_view: %w", capture.AlbumView.Cause))
	}
	selected := nativeAlbumCaptureView(lease, c, r, r.ClassViewName)
	capture.ClassViewAttempts = append(capture.ClassViewAttempts, selected)
	if r.LowerCaseTableNames == 0 && selected.RequestedName == "ClassSystypeView" && nativeAlbumMissingView(selected.Cause) {
		r.ClassViewName = "classsystypeview"
		selected = nativeAlbumCaptureView(lease, c, r, r.ClassViewName)
		capture.ClassViewAttempts = append(capture.ClassViewAttempts, selected)
	}
	if selected.Cause == nil {
		r.ClassView = selected.Definition
		r.ClassViewCharacterSetClient = selected.CharacterSetClient
		r.ClassViewCollationConnection = selected.CollationConnection
	} else {
		capture.ViewError = errors.Join(capture.ViewError, fmt.Errorf("capture %s: %w", r.ClassViewName, selected.Cause))
	}
	if capture.CoreError == nil {
		capture.CoreError = r.ValidateNativeAlbumConfiguration()
	}
	return r, capture, capture.CoreError
}
