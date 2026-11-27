package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminSiteInfoInvalid = errors.New("invalid native site information request")
var ErrNativeAdminSiteInfoConflict = errors.New("site information owner changed or is ambiguous")
var ErrNativeAdminSiteInfoUnavailable = errors.New("native site information dependency unavailable")
var ErrNativeAdminSiteInfoUnconfirmed = errors.New("site information write unconfirmed; do not retry automatically")

type NativeAdminSiteInfoType struct {
	ID int64
	Name string
}

// No raw owner row, password, SID, SMTP username, or private configuration leaves
// the store. The two historical Mail fields here are the actual form business fields.
type NativeAdminSiteInfo struct {
	SiteID, OwnerID int64
	Revision string
	Fields [12]string
	Space, UsedSpace, EndTime, EndTimeRaw string
	VIP, Audit bool
	Types []NativeAdminSiteInfoType
}

type NativeAdminSiteInfoSaveState string

const (
	NativeAdminSiteInfoNotWritten NativeAdminSiteInfoSaveState = "not_written"
	NativeAdminSiteInfoSaved NativeAdminSiteInfoSaveState = "saved"
	NativeAdminSiteInfoUnchanged NativeAdminSiteInfoSaveState = "unchanged"
	NativeAdminSiteInfoConflict NativeAdminSiteInfoSaveState = "conflict"
	NativeAdminSiteInfoUnconfirmed NativeAdminSiteInfoSaveState = "unconfirmed"
)

type NativeAdminSiteInfoSaveResult struct {
	State NativeAdminSiteInfoSaveState
	Site NativeAdminSiteInfo
	WriteAttempted bool
}

type NativeAdminSiteInfoRepository struct {
	Pool NativeAdminDirectPool
	Now func() time.Time
}

func nativeSiteInfoError(cause error) error {
	return errors.Join(ErrNativeAdminSiteInfoUnavailable, cause)
}

func (r NativeAdminSiteInfoRepository) open(ctx context.Context, command bool) (*sql.Conn, context.Context, context.CancelFunc, []string, error) {
	if r.Now == nil {
		return nil, ctx, func(){}, nil, ErrNativeAdminSiteInfoUnavailable
	}
	var conn *sql.Conn
	var cancel context.CancelFunc
	var err error
	if command {
		conn, ctx, cancel, err = r.Pool.OpenCommand(ctx)
	} else {
		conn, ctx, cancel, err = r.Pool.OpenRead(ctx)
	}
	if err != nil {
		return nil, ctx, cancel, nil, err
	}
	var columns []string
	err = guardWAPUserPersonalWithDDL(ctx, conn, 4096, func(ddl string) bool {
		columns = nativeDefaultsSchemaColumns(ddl)
		return columns != nil
	})
	if err == nil {
		err = guardNativeDefaultsForeignKeys(ctx, conn)
	}
	if err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, ctx, cancel, nil, nativeSiteInfoError(err)
	}
	return conn, ctx, cancel, slices.Clone(columns), nil
}

func nativeSiteInfoRevision(siteID int64, owner *nativeDefaultsOwner) string {
	h := sha256.New()
	nativeDefaultsHashBytes(h, "kelin-go:native-admin-site-info:v1")
	nativeDefaultsHashBytes(h, strconv.FormatInt(siteID, 10))
	for i, column := range owner.columns {
		nativeDefaultsHashBytes(h, column)
		if owner.cells[i].Valid {
			_, _ = h.Write([]byte{1})
			nativeDefaultsHashBytes(h, owner.cells[i].String)
		} else {
			_, _ = h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func nativeSiteInfoCell(owner *nativeDefaultsOwner, name string) (sql.NullString, error) {
	i := slices.IndexFunc(owner.columns, func(column string) bool { return strings.EqualFold(column, name) })
	if i < 0 || i >= len(owner.cells) {
		return sql.NullString{}, ErrNativeAdminSiteInfoUnavailable
	}
	cell := owner.cells[i]
	if cell.Valid && !utf8.ValidString(cell.String) {
		return sql.NullString{}, ErrNativeAdminSiteInfoUnavailable
	}
	return cell, nil
}

func nativeSiteInfoProjectedInt64(owner *nativeDefaultsOwner, name string, optional bool) (int64, error) {
	cell, err := nativeSiteInfoCell(owner, name)
	if err != nil { return 0, err }
	if optional && cell.String == "" { return 0, nil }
	value, err := legacy.ParseInt64(cell.String)
	if err != nil { return 0, nativeSiteInfoError(err) }
	return value, nil
}

func nativeSiteInfoView(siteID int64, owner *nativeDefaultsOwner, now time.Time) (NativeAdminSiteInfo, error) {
	view := NativeAdminSiteInfo{SiteID: siteID, OwnerID: siteID, Revision: nativeSiteInfoRevision(siteID, owner)}
	read := func(name string) (string, error) {
		cell, err := nativeSiteInfoCell(owner, name)
		return cell.String, err
	}
	names := auth.NativeAdminSiteInfoFieldNames()
	for i, name := range names {
		if name == "IPFilter" { continue }
		value, err := read(name)
		if err != nil { return NativeAdminSiteInfo{}, err }
		view.Fields[i] = value
	}
	for _, name := range []string{"LockUser"} {
		cell, err := nativeSiteInfoCell(owner, name)
		if err != nil { return NativeAdminSiteInfo{}, err }
		if cell.Valid && cell.String != "" {
			if _, err := strconv.ParseInt(cell.String, 10, 64); err != nil { return NativeAdminSiteInfo{}, nativeSiteInfoError(err) }
		}
		if name == "LockUser" && cell.String == "1" { return NativeAdminSiteInfo{}, ErrNativeAdminSiteInfoConflict }
	}
	// Match the optional numeric projection of GetWAPSiteInfo. Keep the raw
	// cells untouched for exact revision/CAS and write readback.
	if view.Fields[2] == "" {
		view.Fields[2] = "0"
	}
	// The existing site-info projection clamps display content below 100. Raw
	// cells remain untouched for CAS and exact write readback.
	content, err := nativeSiteInfoProjectedInt64(owner, "MaxPerPage_Content", true)
	if err != nil { return NativeAdminSiteInfo{}, err }
	if content < 100 { content = 100 }
	view.Fields[3] = strconv.FormatInt(content, 10)
	for _, field := range []struct { name string; index int; optional bool }{
		{"MaxPerPage_Default", 2, true},
		{"MaxFileSize", 4, false},
		{"sitetype", 11, false},
	} {
		value, err := nativeSiteInfoProjectedInt64(owner, field.name, field.optional)
		if err != nil { return NativeAdminSiteInfo{}, err }
		view.Fields[field.index] = strconv.FormatInt(value, 10)
	}
	if split := strings.Split(view.Fields[7], "_"); len(split) > 1 {
		view.Fields[7], view.Fields[8] = split[0], split[1]
	}
	space, err := nativeSiteInfoProjectedInt64(owner, "sitespace", false)
	if err != nil { return NativeAdminSiteInfo{}, err }
	view.Space = strconv.FormatInt(space, 10)
	used, err := nativeSiteInfoProjectedInt64(owner, "myspace", false)
	if err != nil { return NativeAdminSiteInfo{}, err }
	view.UsedSpace = strconv.FormatInt(used, 10)
	vip, err := read("siteVIP")
	if err != nil { return NativeAdminSiteInfo{}, err }
	view.VIP = vip == "1"
	audit, err := nativeSiteInfoProjectedInt64(owner, "isCheck", true)
	if err != nil { return NativeAdminSiteInfo{}, err }
	version, err := read("version")
	if err != nil { return NativeAdminSiteInfo{}, err }
	parts := strings.Split(version, "|")
	view.Audit = audit == 1 || len(parts) > 30 && parts[30] == "1"
	end, err := read("endTime")
	if err != nil { return NativeAdminSiteInfo{}, err }
	view.EndTimeRaw = end
	view.EndTime = "无期限"
	if end != "" {
		date, err := nativeAdminDirectRawDate(end)
		if err != nil { return NativeAdminSiteInfo{}, nativeSiteInfoError(err) }
		value, err := legacy.CLRBusinessDateTime(date, 0)
		if err != nil { return NativeAdminSiteInfo{}, err }
		if value.Ticks != 0 {
			today, err := time.ParseInLocation("2006-01-02", siteLookupDay(now), legacy.Shanghai())
			if err != nil { return NativeAdminSiteInfo{}, err }
			midnight := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, legacy.Shanghai())
			left, err := legacy.CLRBusinessDateTime(midnight, 0)
			if err != nil { return NativeAdminSiteInfo{}, err }
			right, err := legacy.CLRBusinessDateTime(today, 0)
			if err != nil { return NativeAdminSiteInfo{}, err }
			ticks, err := legacy.CLRDateTimeSubtract(left, right)
			if err != nil { return NativeAdminSiteInfo{}, err }
			view.EndTime = date.Format("2006-01-02") + "(" + strconv.FormatInt(ticks/864000000000, 10) + "天)"
		}
	}
	return view, nil
}

const nativeSiteInfoTypesSQL = "SELECT CAST(`ID` AS BINARY) AS `ID`,CAST(`classname` AS BINARY) AS `classname`,CAST(`rank` AS BINARY) AS `rank` FROM `sitetype` ORDER BY `rank` ASC"

func readNativeSiteInfoTypes(ctx context.Context, conn *sql.Conn) ([]NativeAdminSiteInfoType, error) {
	rows, err := conn.QueryContext(ctx, nativeSiteInfoTypesSQL)
	if err != nil { return nil, err }
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"ID", "classname", "rank"}) {
		return nil, nativeSiteInfoError(err)
	}
	var result []NativeAdminSiteInfoType
	for rows.Next() {
		var cells [3]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2]); err != nil { return nil, err }
		var numbers [2]int64
		for n, i := range []int{0, 2} {
			if !cells[i].Valid { return nil, ErrNativeAdminSiteInfoUnavailable }
			value, err := legacy.ParseInt64(cells[i].String)
			if err != nil { return nil, err }
			numbers[n] = value
		}
		if cells[1].Valid && !utf8.ValidString(cells[1].String) { return nil, ErrNativeAdminSiteInfoUnavailable }
		result = append(result, NativeAdminSiteInfoType{ID: numbers[0], Name: cells[1].String})
	}
	if err := rows.Err(); err != nil { return nil, err }
	if err := rows.Close(); err != nil { return nil, err }
	return result, nil
}

func (r NativeAdminSiteInfoRepository) readOnLease(ctx context.Context, conn *sql.Conn, columns []string, siteID int64) (NativeAdminSiteInfo, *nativeDefaultsOwner, error) {
	owner, err := readNativeDefaultsOwner(ctx, conn, columns, siteID)
	if err != nil { return NativeAdminSiteInfo{}, nil, nativeSiteInfoError(err) }
	view, err := nativeSiteInfoView(siteID, owner, r.Now())
	if err != nil { return NativeAdminSiteInfo{}, nil, err }
	view.Types, err = readNativeSiteInfoTypes(ctx, conn)
	return view, owner, err
}

func (r NativeAdminSiteInfoRepository) Read(ctx context.Context, siteID int64) (view NativeAdminSiteInfo, err error) {
	if siteID <= 0 { return view, ErrNativeAdminSiteInfoInvalid }
	conn, ctx, cancel, columns, err := r.open(ctx, false)
	defer cancel()
	if err != nil { return view, err }
	defer func(){
		if closeErr := conn.Close(); closeErr != nil { view, err = NativeAdminSiteInfo{}, errors.Join(err, closeErr) }
	}()
	view, _, err = r.readOnLease(ctx, conn, columns, siteID)
	if err != nil { view = NativeAdminSiteInfo{} }
	return view, err
}

func nativeSiteInfoUpdate(old *nativeDefaultsOwner, plan wapBaseSiteInfoPlan) (string, []any, int64, []sql.NullString, error) {
	expected := slices.Clone(old.cells)
	args := slices.Clone(plan.args)
	predicates := []string{"`siteid`=?"}
	args = append(args, old.cells[1].String)
	packet := plan.packetBytes
	for i, name := range wapBaseSiteInfoNames[:11] {
		column := slices.IndexFunc(old.columns, func(value string) bool { return strings.EqualFold(value, name) })
		if column < 0 { return "", nil, 0, nil, ErrNativeAdminSiteInfoUnavailable }
		cell := sql.NullString{}
		switch value := plan.args[i].(type) {
		case string: cell = sql.NullString{String: value, Valid: true}
		case int64: cell = sql.NullString{String: strconv.FormatInt(value, 10), Valid: true}
		case nil:
		default: return "", nil, 0, nil, ErrNativeAdminSiteInfoInvalid
		}
		expected[column] = cell
	}
	for i, column := range old.columns {
		predicates = append(predicates, "BINARY `" + column + "` <=> BINARY ?")
		if old.cells[i].Valid {
			args = append(args, old.cells[i].String)
			packet += int64(len(old.cells[i].String))*2 + 32
		} else { args = append(args, nil); packet += 32 }
	}
	query := plan.query + " AND " + strings.Join(predicates, " AND ")
	return query, args, packet + int64(len(query)), expected, nil
}

func nativeSiteInfoCleanup(result NativeAdminSiteInfoSaveResult, err, closeErr error) (NativeAdminSiteInfoSaveResult, error) {
	if closeErr == nil { return result, err }
	err = errors.Join(err, closeErr)
	result.Site = NativeAdminSiteInfo{}
	if result.WriteAttempted {
		result.State = NativeAdminSiteInfoUnconfirmed
		err = errors.Join(ErrNativeAdminSiteInfoUnconfirmed, err)
	}
	return result, err
}

func (r NativeAdminSiteInfoRepository) Save(ctx context.Context, siteID int64, revision string, input auth.NativeAdminSiteInfoInput) (result NativeAdminSiteInfoSaveResult, err error) {
	result.State = NativeAdminSiteInfoNotWritten
	digest, revisionErr := hex.DecodeString(revision)
	if siteID <= 0 || revisionErr != nil || len(digest) != sha256.Size { return result, ErrNativeAdminSiteInfoInvalid }
	parameters, err := auth.NormalizeNativeAdminSiteInfo(legacy.TextFromString(strconv.FormatInt(siteID, 10)), input)
	if err != nil { return result, err }
	plan, err := planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters)
	if err != nil { return result, errors.Join(ErrNativeAdminSiteInfoInvalid, err) }
	if id, ok := plan.args[11].(int64); !ok || id != siteID { return result, ErrNativeAdminSiteInfoInvalid }
	conn, ctx, cancel, columns, err := r.open(ctx, true)
	defer cancel()
	if err != nil { return result, err }
	defer func(){ result, err = nativeSiteInfoCleanup(result, err, conn.Close()) }()
	return r.saveOnLease(ctx, conn, columns, siteID, revision, plan)
}

func (r NativeAdminSiteInfoRepository) saveOnLease(ctx context.Context, conn *sql.Conn, columns []string, siteID int64, revision string, plan wapBaseSiteInfoPlan) (NativeAdminSiteInfoSaveResult, error) {
	result := NativeAdminSiteInfoSaveResult{State: NativeAdminSiteInfoNotWritten}
	current, old, err := r.readOnLease(ctx, conn, columns, siteID)
	if err != nil { return result, err }
	if current.Revision != revision { result.State = NativeAdminSiteInfoConflict; return result, ErrNativeAdminSiteInfoConflict }
	query, args, packet, expected, err := nativeSiteInfoUpdate(old, plan)
	if err != nil { return result, err }
	if slices.Equal(expected, old.cells) { result.State, result.Site = NativeAdminSiteInfoUnchanged, current; return result, nil }
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil { return result, err }
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool { return slices.Equal(nativeDefaultsSchemaColumns(ddl), columns) }); err != nil { return result, err }
	if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil { return result, err }
	result.WriteAttempted = true
	fail := func(cause error)(NativeAdminSiteInfoSaveResult, error){ result.State, result.Site = NativeAdminSiteInfoUnconfirmed, NativeAdminSiteInfo{}; return result, errors.Join(ErrNativeAdminSiteInfoUnconfirmed, cause) }
	write, err := conn.ExecContext(ctx, query, args...)
	if err != nil { return fail(err) }
	count, err := write.RowsAffected()
	if err != nil { return fail(err) }
	if count == 0 { result.State = NativeAdminSiteInfoConflict; return result, ErrNativeAdminSiteInfoConflict }
	if count != 1 || count > math.MaxInt32 { return fail(ErrNativeAdminSiteInfoConflict) }
	fresh, owner, err := r.readOnLease(ctx, conn, columns, siteID)
	if err != nil { return fail(err) }
	if !slices.Equal(owner.cells, expected) || fresh.Revision == revision { return fail(ErrNativeAdminSiteInfoConflict) }
	result.State, result.Site = NativeAdminSiteInfoSaved, fresh
	return result, nil
}

func NativeAdminSiteInfoExpectedFields(siteID int64, input auth.NativeAdminSiteInfoInput) ([12]string, error) {
	var fields [12]string
	if siteID <= 0 { return fields, ErrNativeAdminSiteInfoInvalid }
	parameters, err := auth.NormalizeNativeAdminSiteInfo(legacy.TextFromString(strconv.FormatInt(siteID, 10)), input)
	if err != nil { return fields, err }
	plan, err := planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters)
	if err != nil { return fields, errors.Join(ErrNativeAdminSiteInfoInvalid, err) }
	order := []int{0, 9, 1, 2, 3, 4, 5, 6, -1, 7, 8, 10}
	for i, index := range order {
		if index < 0 { continue }
		if plan.args[index] != nil { fields[i] = fmt.Sprint(plan.args[index]) }
	}
	if value, err := strconv.ParseInt(fields[3],10,64); err == nil && value < 100 { fields[3] = "100" }
	if split := strings.Split(fields[7], "_"); len(split) > 1 { fields[7], fields[8] = split[0], split[1] }
	return fields, nil
}
