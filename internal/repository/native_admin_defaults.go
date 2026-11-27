package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminDefaultsInvalid     = errors.New("invalid native defaults request")
	ErrNativeAdminDefaultsConflict    = errors.New("native defaults owner changed or is ambiguous")
	ErrNativeAdminDefaultsUnconfirmed = errors.New("native defaults write is not confirmed; do not retry automatically")
)

// Only this sanitized view reaches the page. Revision binds the owner scope,
// complete Version and raw audit flag; unrelated Visit counters may advance.
type NativeAdminDefaults struct {
	SiteID, OwnerID int64
	Version         legacy.Text
	Params          [auth.NativeAdminDefaultsFieldCount]legacy.Text
	ForceAudit      bool
	Revision        string
	Supported       bool
	Protocol        string
}

type NativeAdminDefaultsSaveState string

const (
	NativeAdminDefaultsNotWritten  NativeAdminDefaultsSaveState = "not_written"
	NativeAdminDefaultsConflict    NativeAdminDefaultsSaveState = "conflict"
	NativeAdminDefaultsUnchanged   NativeAdminDefaultsSaveState = "unchanged"
	NativeAdminDefaultsSaved       NativeAdminDefaultsSaveState = "saved"
	NativeAdminDefaultsUnconfirmed NativeAdminDefaultsSaveState = "unconfirmed"
)

type NativeAdminDefaultsSaveResult struct {
	State          NativeAdminDefaultsSaveState
	Defaults       NativeAdminDefaults
	WriteAttempted bool
}

// SiteID is supplied by the authenticated controller, never by form fields.
type NativeAdminDefaultsRepository struct {
	DB       *sql.DB
	Timeout  time.Duration
	Binding  NativeMemberCommonEffectsBinding
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
}

// Both approved full DDLs have this exact common prefix. The current layout
// adds five columns; no SELECT * or unknown identifier enters a write plan.
var nativeDefaultsOwnerColumns = strings.Split("userid,siteid,username,nickname,password,managerlvl,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,moneyregular,RegTime,LastLoginIP,LastLoginTime,LoginTimes,LockUser,headimg,remark,sitename,siteimg,siteuptip,sitedowntip,siteposition,siterowremark,sitelistflag,sitelist,sitetype,MaxPerPage_Default,MaxPerPage_Content,MaxFileSize,SaveUpFilesPath,UpFileType,CharFilter,UAFilter,SessionTimeout,MailServer,MailServerUserName,MailServerPassWord,sitemoneyname,sitespace,myspace,siteRight,SidTimeOut,lvlNumer,lvlTimeImg,lvlRegular,myBankMoney,myBankTime,chuiNiu,expR,endTime,version,RMB,siteVIP,ZoneCount,HangBiaoShi,isCheck", ",")

var nativeDefaultsLayoutColumns = append(slices.Clone(nativeDefaultsOwnerColumns), "bbsCount", "bbsReCount", "actionTime", "actionState", "TJCount")

const nativeDefaultsVersionColumn = 60
const nativeDefaultsAuditColumn = 65

type nativeDefaultsOwner struct {
	columns []string
	cells   []sql.NullString
}

func nativeDefaultsUnsupported(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrNativeAdminDefaultsUnsupported, stage)
}

func nativeDefaultsInvalid(stage string) error {
	return fmt.Errorf("%w: %s", ErrNativeAdminDefaultsInvalid, stage)
}

func nativeDefaultsSchemaColumns(ddl string) []string {
	if !adminSiteSettingsDDLProven(ddl) {
		return nil
	}
	if userVisitWriteDDLProven(ddl) {
		return nativeDefaultsOwnerColumns
	}
	return nativeDefaultsLayoutColumns
}

func (r NativeAdminDefaultsRepository) directConfigured() bool {
	return r.DB != nil || r.Timeout != 0 || r.Binding != (NativeMemberCommonEffectsBinding{})
}

const nativeDefaultsForeignKeySQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='user') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='user')"

func guardNativeDefaultsForeignKeys(ctx context.Context, conn *sql.Conn) error {
	var foreign int64
	if err := conn.QueryRowContext(ctx, nativeDefaultsForeignKeySQL).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return nativeDefaultsUnsupported("direct owner foreign-key dependencies")
	}
	return nil
}

func (r NativeAdminDefaultsRepository) open(ctx context.Context, command bool) (*sql.Conn, context.Context, context.CancelFunc, []string, error) {
	if ctx == nil {
		return nil, ctx, func() {}, nil, nativeDefaultsInvalid("request context")
	}
	if r.directConfigured() {
		if r.Runtime != nil || len(r.Instance) != 0 {
			return nil, ctx, func() {}, nil, nativeDefaultsUnsupported("ambiguous direct/provider mode")
		}
		pool := NativeAdminDirectPool{ReadDB: r.DB, CommandDB: r.DB, Timeout: r.Timeout, Binding: r.Binding}
		var conn *sql.Conn
		var cancel context.CancelFunc
		var err error
		if command {
			conn, ctx, cancel, err = pool.OpenCommand(ctx)
		} else {
			conn, ctx, cancel, err = pool.OpenRead(ctx)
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
			return nil, ctx, cancel, nil, err
		}
		return conn, ctx, cancel, slices.Clone(columns), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return nil, ctx, cancel, nil, nativeDefaultsUnsupported("native provider")
	}
	connection, err := r.Runtime.Resolve(r.Instance)
	if err != nil {
		return nil, ctx, cancel, nil, err
	}
	if connection == nil || connection.CommandDB == nil {
		return nil, ctx, cancel, nil, nativeDefaultsUnsupported("native CommandDB")
	}
	conn, err := connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, ctx, cancel, nil, err
	}
	var columns []string
	err = guardWAPUserPersonalWithDDL(ctx, conn, 4096, func(ddl string) bool {
		columns = nativeDefaultsSchemaColumns(ddl)
		return columns != nil
	})
	if err != nil {
		_ = conn.Close()
		return nil, ctx, cancel, nil, err
	}
	return conn, ctx, cancel, slices.Clone(columns), nil
}

func nativeDefaultsReadSQL(columns []string) string {
	projection := make([]string, len(columns))
	for i, column := range columns {
		// Binary projection bypasses parseTime and numeric/string formatting;
		// these exact bytes are used again in the complete null-safe CAS.
		projection[i] = "CAST(`" + column + "` AS BINARY) AS `" + column + "`"
	}
	return "SELECT " + strings.Join(projection, ",") + " FROM `user` WHERE `userid`=? AND `siteid`=?"
}

func readNativeDefaultsOwner(ctx context.Context, conn *sql.Conn, columns []string, siteID int64) (*nativeDefaultsOwner, error) {
	rows, err := conn.QueryContext(ctx, nativeDefaultsReadSQL(columns), siteID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actual, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(actual, columns) {
		return nil, nativeDefaultsUnsupported("complete owner projection")
	}
	var owner *nativeDefaultsOwner
	for rows.Next() {
		if owner != nil {
			return nil, ErrNativeAdminDefaultsConflict
		}
		owner = &nativeDefaultsOwner{columns: slices.Clone(columns), cells: make([]sql.NullString, len(columns))}
		dest := make([]any, len(owner.cells))
		for i := range dest {
			dest[i] = &owner.cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for _, column := range []int{0, 1} {
			value := owner.cells[column]
			id, err := strconv.ParseInt(value.String, 10, 64)
			if !value.Valid || err != nil || id != siteID || strconv.FormatInt(id, 10) != value.String {
				return nil, ErrNativeAdminDefaultsConflict
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, ErrNativeAdminDefaultsConflict
	}
	return owner, nil
}

func nativeDefaultsHashBytes(h hash.Hash, value string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = h.Write(size[:])
	_, _ = h.Write([]byte(value))
}

func nativeDefaultsRevision(siteID int64, owner *nativeDefaultsOwner) string {
	h := sha256.New()
	nativeDefaultsHashBytes(h, "kelin-go:native-admin-defaults:v1")
	nativeDefaultsHashBytes(h, strconv.FormatInt(siteID, 10))
	for _, i := range []int{0, 1, nativeDefaultsVersionColumn, nativeDefaultsAuditColumn} {
		column := owner.columns[i]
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

func nativeDefaultsView(siteID int64, owner *nativeDefaultsOwner) (NativeAdminDefaults, error) {
	view := NativeAdminDefaults{SiteID: siteID, OwnerID: siteID, Revision: nativeDefaultsRevision(siteID, owner)}
	audit := owner.cells[nativeDefaultsAuditColumn]
	if audit.Valid {
		n, err := strconv.ParseInt(audit.String, 10, 16)
		if err != nil || strconv.FormatInt(n, 10) != audit.String {
			return view, nativeDefaultsUnsupported("owner IsCheckSite")
		}
		// The full owner decoder maps the raw isCheck column to IsCheckSite.
		view.ForceAudit = n == 1
	}
	version := owner.cells[nativeDefaultsVersionColumn]
	if !version.Valid || !utf8.ValidString(version.String) {
		return view, nativeDefaultsUnsupported("stored Version NULL or Unicode")
	}
	view.Version = legacy.TextFromString(version.String)
	fields := strings.Split(version.String, "|")
	switch len(fields) {
	case auth.NativeAdminDefaults33FieldCount:
		view.Protocol = "33"
	case auth.NativeAdminDefaultsFieldCount:
		view.Protocol = "67"
	default:
		return view, nativeDefaultsUnsupported("stored Version requires a complete known 33 or 67 protocol; no automatic expansion")
	}
	for i, field := range fields {
		view.Params[i] = legacy.TextFromString(field)
	}
	if view.Version.String() != version.String || len(view.Version) > auth.NativeAdminDefaultsMaxUTF16Units {
		return view, nativeDefaultsUnsupported("stored Version lossless UTF16 length")
	}
	view.Supported = true
	return view, nil
}

func (r NativeAdminDefaultsRepository) Read(ctx context.Context, siteID int64) (view NativeAdminDefaults, err error) {
	if siteID <= 0 {
		return NativeAdminDefaults{}, nativeDefaultsInvalid("authenticated site")
	}
	conn, ctx, cancel, columns, err := r.open(ctx, false)
	defer cancel()
	if err != nil {
		return NativeAdminDefaults{}, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && r.directConfigured() {
			view = NativeAdminDefaults{}
			err = errors.Join(err, closeErr)
		}
	}()
	owner, err := readNativeDefaultsOwner(ctx, conn, columns, siteID)
	if err != nil {
		return NativeAdminDefaults{}, err
	}
	return nativeDefaultsView(siteID, owner)
}

func nativeDefaultsUpdate(owner *nativeDefaultsOwner, version string) (string, []any, int64) {
	predicates := []string{"`userid`=?", "`siteid`=?"}
	args := []any{version, owner.cells[0].String, owner.cells[1].String}
	packet := int64(4096 + len(version)*2)
	for i, column := range owner.columns {
		predicates = append(predicates, "BINARY `"+column+"` <=> BINARY ?")
		value := owner.cells[i]
		if value.Valid {
			args = append(args, value.String)
			packet += int64(len(value.String))*2 + 32
		} else {
			args = append(args, nil)
			packet += 32
		}
	}
	query := "UPDATE `user` SET `version`=? WHERE " + strings.Join(predicates, " AND ")
	return query, args, packet + int64(len(query))
}

func nativeDefaultsUnconfirmed(cause error) error {
	return fmt.Errorf("%w: %w", ErrNativeAdminDefaultsUnconfirmed, cause)
}

func (r NativeAdminDefaultsRepository) Save(ctx context.Context, siteID int64, revision string, input auth.NativeAdminDefaultsInput) (result NativeAdminDefaultsSaveResult, err error) {
	result = NativeAdminDefaultsSaveResult{State: NativeAdminDefaultsNotWritten}
	if siteID <= 0 {
		return result, nativeDefaultsInvalid("authenticated site")
	}
	if digest, err := hex.DecodeString(revision); err != nil || len(digest) != sha256.Size {
		return result, nativeDefaultsInvalid("complete Version/owner/audit revision is required")
	}
	conn, ctx, cancel, columns, err := r.open(ctx, true)
	defer cancel()
	if err != nil {
		return result, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && r.directConfigured() {
			result, err = nativeDefaultsCleanupFailure(result, err, closeErr)
		}
	}()
	return r.saveOnLease(ctx, conn, columns, siteID, revision, input)
}

func nativeDefaultsCleanupFailure(result NativeAdminDefaultsSaveResult, err, closeErr error) (NativeAdminDefaultsSaveResult, error) {
	if closeErr == nil {
		return result, err
	}
	err = errors.Join(err, closeErr)
	if result.WriteAttempted {
		result.State = NativeAdminDefaultsUnconfirmed
		err = nativeDefaultsUnconfirmed(err)
	}
	return result, err
}

// The public Save admits the actual command pool before entering this lease.
// Keeping the state machine separate also permits exact detached SQL tests
// without manufacturing CLIENT_FOUND_ROWS provenance for a mock connector.
func (r NativeAdminDefaultsRepository) saveOnLease(ctx context.Context, conn *sql.Conn, columns []string, siteID int64, revision string, input auth.NativeAdminDefaultsInput) (NativeAdminDefaultsSaveResult, error) {
	result := NativeAdminDefaultsSaveResult{State: NativeAdminDefaultsNotWritten}
	old, err := readNativeDefaultsOwner(ctx, conn, columns, siteID)
	if err != nil {
		if errors.Is(err, ErrNativeAdminDefaultsConflict) {
			result.State = NativeAdminDefaultsConflict
		}
		return result, err
	}
	result.Defaults, err = nativeDefaultsView(siteID, old)
	if err != nil {
		return result, err
	}
	if revision != result.Defaults.Revision {
		result.State = NativeAdminDefaultsConflict
		return result, ErrNativeAdminDefaultsConflict
	}
	input.ForceAudit = result.Defaults.ForceAudit
	var normalizedVersion legacy.Text
	switch result.Defaults.Protocol {
	case "33":
		oldInput := auth.NativeAdminDefaults33Input{ForceAudit: input.ForceAudit}
		copy(oldInput.Params[:], input.Params[:33])
		normalized, err := auth.NormalizeNativeAdminDefaults33(oldInput)
		if err != nil {
			return result, err
		}
		normalizedVersion = normalized.Version
	case "67":
		input.Params[64] = result.Defaults.Params[64]
		normalized, err := auth.NormalizeNativeAdminDefaults(input)
		if err != nil {
			return result, err
		}
		if !slices.Equal(normalized.Params[64], result.Defaults.Params[64]) {
			return result, nativeDefaultsUnsupported("server par64 must remain byte-exact")
		}
		normalizedVersion = normalized.Version
	default:
		return result, nativeDefaultsUnsupported("unknown defaults protocol")
	}
	version := normalizedVersion.String()
	if version == old.cells[nativeDefaultsVersionColumn].String {
		result.State = NativeAdminDefaultsUnchanged
		return result, nil
	}
	query, args, packet := nativeDefaultsUpdate(old, version)
	if r.directConfigured() {
		if err := guardNativeAdminDirectBinding(ctx, conn, r.Binding); err != nil {
			return result, err
		}
	}
	// The CAS includes longtext fields. Recheck the complete guard with the
	// actual packet budget, not just the bounded 4000-unit new Version.
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool {
		return slices.Equal(nativeDefaultsSchemaColumns(ddl), columns)
	}); err != nil {
		return result, err
	}
	if r.directConfigured() {
		if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil {
			return result, err
		}
	}
	result.WriteAttempted = true
	write, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		result.State = NativeAdminDefaultsUnconfirmed
		return result, nativeDefaultsUnconfirmed(err)
	}
	count, err := write.RowsAffected()
	if err != nil {
		result.State = NativeAdminDefaultsUnconfirmed
		return result, nativeDefaultsUnconfirmed(err)
	}
	if count == 0 {
		result.State = NativeAdminDefaultsConflict
		return result, ErrNativeAdminDefaultsConflict
	}
	if count != 1 {
		result.State = NativeAdminDefaultsUnconfirmed
		return result, nativeDefaultsUnconfirmed(ErrNativeAdminDefaultsConflict)
	}
	fresh, err := readNativeDefaultsOwner(ctx, conn, columns, siteID)
	if err == nil {
		expected := slices.Clone(old.cells)
		expected[nativeDefaultsVersionColumn] = sql.NullString{String: version, Valid: true}
		if !slices.Equal(fresh.cells, expected) {
			err = ErrNativeAdminDefaultsConflict
		}
	}
	if err == nil {
		result.Defaults, err = nativeDefaultsView(siteID, fresh)
	}
	if err != nil {
		result.State = NativeAdminDefaultsUnconfirmed
		return result, nativeDefaultsUnconfirmed(err)
	}
	result.State = NativeAdminDefaultsSaved
	return result, nil
}
