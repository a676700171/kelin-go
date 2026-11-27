package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeForumPurchaseDependency   = errors.New("native forum purchase dependency unavailable")
	ErrNativeForumPurchaseConflict     = errors.New("native forum purchase snapshot changed or is ambiguous")
	ErrNativeForumPurchaseUnconfirmed  = errors.New("native forum purchase command unconfirmed; retry forbidden")
	ErrNativeForumPurchaseRMBLogSchema = errors.New("latest SaveRMBLog requires a witnessed complete 16-value order schema; old 12-value schema cannot be used")
)

// PasswordConfirm is a real PageWap password-gate adapter, not a form boolean.
// It receives the account reverified on this operation's leased connection.
type NativeForumPurchaseInput struct {
	Identity        *auth.NativeMemberIdentity
	Post            NativeForumPostSnapshot
	Access          auth.NativeForumDetailAccessInput
	IP              string
	PasswordConfirm func(context.Context, *auth.NativeMemberIdentity) (auth.NativeMemberPasswordGateResult, error)
}

type NativeForumPurchaseRepository struct {
	DB      *sql.DB
	Timeout time.Duration
	Binding NativeMemberCommonEffectsBinding
}

type NativeForumPurchaseReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected, InsertID   int64
}

type NativeForumPurchaseResult struct {
	Receipts                          []NativeForumPurchaseReceipt
	ContentAuthorized, RetryForbidden bool
}

type NativeForumPurchaseError struct {
	Stage  string
	Result NativeForumPurchaseResult
	Cause  error
}

func (e *NativeForumPurchaseError) Error() string {
	return fmt.Sprintf("native forum purchase stopped at %s; retry forbidden: %v", e.Stage, e.Cause)
}
func (e *NativeForumPurchaseError) Unwrap() error { return e.Cause }

var nativeForumPurchaseUserColumns = []string{"userid", "siteid", "password", "managerlvl", "LockUser", "SidTimeOut", "money", "RMB", "nickname", "expR"}
var nativeForumPurchaseUserReadSQL = "SELECT " + nativeForumDetailProjection(nativeForumPurchaseUserColumns, nil) + " FROM `user` WHERE `siteid`=? AND `userid`=?"

type nativeForumPurchaseUser struct{ cells []sql.NullString }

func nativeForumPurchaseReadUser(ctx context.Context, conn *sql.Conn, siteID, userID int64) (nativeForumPurchaseUser, error) {
	rows, err := nativeCommonRead(ctx, conn, nativeForumPurchaseUserReadSQL, siteID, userID)
	if err != nil {
		return nativeForumPurchaseUser{}, err
	}
	if len(rows) != 1 || !slices.Equal(rows[0].columns, nativeForumPurchaseUserColumns) {
		return nativeForumPurchaseUser{}, ErrNativeForumPurchaseConflict
	}
	for _, cell := range rows[0].values {
		if !cell.Valid || !nativeBankWellFormed(legacy.TextFromString(cell.String)) {
			return nativeForumPurchaseUser{}, ErrNativeForumPurchaseDependency
		}
	}
	for i, wanted := range map[int]int64{0: userID, 1: siteID} {
		n, err := strconv.ParseInt(rows[0].values[i].String, 10, 64)
		if err != nil || n != wanted || strconv.FormatInt(n, 10) != rows[0].values[i].String {
			return nativeForumPurchaseUser{}, ErrNativeForumPurchaseConflict
		}
	}
	for _, i := range []int{4, 6, 9} {
		n, err := strconv.ParseInt(rows[0].values[i].String, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != rows[0].values[i].String {
			return nativeForumPurchaseUser{}, ErrNativeForumPurchaseDependency
		}
	}
	if _, err := legacy.ParseDecimal(rows[0].values[7].String); err != nil {
		return nativeForumPurchaseUser{}, err
	}
	return nativeForumPurchaseUser{cells: slices.Clone(rows[0].values)}, nil
}

func (u nativeForumPurchaseUser) money() int64 {
	n, _ := strconv.ParseInt(u.cells[6].String, 10, 64)
	return n
}
func (u nativeForumPurchaseUser) record() auth.NativeMemberIdentityRecord {
	user, _ := strconv.ParseInt(u.cells[0].String, 10, 64)
	site, _ := strconv.ParseInt(u.cells[1].String, 10, 64)
	lock, _ := strconv.ParseInt(u.cells[4].String, 10, 64)
	return auth.NativeMemberIdentityRecord{SiteID: site, UserID: user, LockUser: lock, Password: legacy.TextFromString(u.cells[2].String), ManagerLevel: legacy.TextFromString(u.cells[3].String), SIDTimeOut: legacy.TextFromString(u.cells[5].String)}
}

type nativeForumPurchaseIdentityStore struct{ row nativeForumPurchaseUser }

func (s nativeForumPurchaseIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	r := s.row.record()
	if r.SiteID != site || r.UserID != user {
		return nil, ErrNativeForumPurchaseConflict
	}
	return &r, nil
}

func nativeForumPurchaseVerifyIdentity(ctx context.Context, identity *auth.NativeMemberIdentity, user nativeForumPurchaseUser) (*auth.NativeMemberIdentity, error) {
	if identity == nil || len(user.cells) != len(nativeForumPurchaseUserColumns) {
		return nil, ErrNativeForumPurchaseDependency
	}
	old, actual := identity.Record(), user.record()
	if old.SiteID != actual.SiteID || old.UserID != actual.UserID || old.LockUser != actual.LockUser || !slices.Equal(old.Password, actual.Password) || !slices.Equal(old.ManagerLevel, actual.ManagerLevel) || !slices.Equal(old.SIDTimeOut, actual.SIDTimeOut) {
		return nil, ErrNativeForumPurchaseConflict
	}
	verified, err := (auth.NativeMemberIdentityService{Store: nativeForumPurchaseIdentityStore{user}}).Verify(ctx, actual.SiteID, identity.SID1())
	if err != nil {
		return nil, err
	}
	if verified.Outcome != auth.NativeMemberIdentityConfirmed || verified.Member == nil {
		return nil, ErrNativeForumPurchaseConflict
	}
	return verified.Member, nil
}

type NativeForumPurchaseOperation struct {
	mu                         sync.Mutex
	conn                       *sql.Conn
	ctx                        context.Context
	cancel                     context.CancelFunc
	used                       bool
	plan                       auth.NativeForumDetailPurchasePlan
	input                      NativeForumPurchaseInput
	binding                    NativeMemberCommonEffectsBinding
	buyer, seller              nativeForumPurchaseUser
	flags                      nativeMemberLoginFlagRow
	flagKey, nextFlag, version string
}

func nativeForumPurchaseProfile(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding) error {
	var server, schema, actor, client, connection, results, zone, roles, mode string
	var auto int
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &schema, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode); err != nil {
		return err
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" || server != binding.ServerUUID || schema != binding.Schema || actor != binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict {
		return ErrNativeForumPurchaseDependency
	}
	return nil
}

func nativeForumPurchaseUserDDL(ddl string) bool {
	return userVisitWriteDDLProven(ddl) || onlineVisitDDLProven("user", ddl)
}
func nativeForumPurchaseFlagDDL(ddl string) bool {
	return fcountVisitWriteDDLProven(ddl) || onlineVisitDDLProven("fcount", ddl)
}

func nativeForumPurchaseMetadata(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding, columns []string) error {
	if err := nativeForumPurchaseProfile(ctx, conn, binding); err != nil {
		return err
	}
	for _, table := range []string{"user", "fcount", "wap_banklog", "wap_bbs"} {
		var proof func(string) bool
		switch table {
		case "user":
			proof = nativeForumPurchaseUserDDL
		case "fcount":
			proof = nativeForumPurchaseFlagDDL
		case "wap_banklog":
			proof = nativeBankLogDDLProven
		case "wap_bbs":
			proof = func(ddl string) bool {
				got, err := nativeForumDetailDDL(ddl)
				return err == nil && slices.Equal(got, columns)
			}
		}
		if err := guardWAPWriteTableMetadata(ctx, conn, table, proof, binding.Schema); err != nil {
			return err
		}
		var foreign int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&foreign); err != nil {
			return err
		}
		if foreign != 0 {
			return ErrNativeForumPurchaseDependency
		}
		privilege := "UPDATE"
		if table == "wap_banklog" {
			privilege = "INSERT"
		} else if table == "wap_bbs" {
			privilege = "SELECT"
		}
		if err := checkMyBankCandidatePrivilege(ctx, conn, table, privilege); err != nil {
			return err
		}
	}
	// Both logs sample this original DATETIME clock after the balance commands.
	var clock string
	if err := conn.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6)").Scan(&clock); err != nil {
		return err
	}
	if clock < "1753-01-01" || clock >= "9999-12-31 23:59:59.998500" {
		return ErrNativeForumPurchaseDependency
	}
	return nil
}

func nativeForumPurchasePost(ctx context.Context, conn *sql.Conn, snapshot NativeForumPostSnapshot) error {
	if len(snapshot.columns) == 0 || len(snapshot.columns) != len(snapshot.cells) {
		return ErrNativeForumPurchaseDependency
	}
	p := snapshot.Post
	query := "SELECT " + nativeForumDetailProjection(snapshot.columns, nativeForumDetailDates) + " FROM `wap_bbs` WHERE `userid`=? AND `id`=? AND `book_classid`=?"
	rows, err := nativeCommonRead(ctx, conn, query, p.SiteID, p.ID, p.ClassID)
	if err != nil {
		return err
	}
	if len(rows) != 1 || !slices.Equal(rows[0].columns, snapshot.columns) || !slices.Equal(rows[0].values, snapshot.cells) {
		return ErrNativeForumPurchaseConflict
	}
	mapped, err := nativeForumDetailMap(rows[0], snapshot.binding)
	if err != nil || mapped.Post != snapshot.Post {
		return ErrNativeForumPurchaseConflict
	}
	return nil
}

func (r NativeForumPurchaseRepository) OpenPurchase(ctx context.Context, plan auth.NativeForumDetailPurchasePlan, input NativeForumPurchaseInput) (*NativeForumPurchaseOperation, error) {
	// This is intentionally before leasing a connection or invoking a gate. The
	// available witness describes only the old order shape, not SaveRMBLog.
	if plan.Currency == auth.NativeForumDetailRMB {
		return nil, ErrNativeForumPurchaseRMBLogSchema
	}
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || !database.LegacyCommandUsesMatchedRows(r.DB) || input.Post.binding != r.Binding || input.Identity == nil || input.PasswordConfirm == nil || plan.Currency != auth.NativeForumDetailCoins || plan.Price < 0 || !plan.PasswordRequired || plan.OrderIDRequired || plan.SiteID <= 0 || plan.PostID <= 0 || plan.BuyerID <= 0 || !nativeBankWellFormed(legacy.TextFromString(input.IP)) || len(legacy.TextFromString(input.IP)) > 30 {
		return nil, ErrNativeForumPurchaseDependency
	}
	identity := input.Identity.Record()
	if identity.SiteID != plan.SiteID || identity.UserID != plan.BuyerID || input.Post.Post.SiteID != plan.SiteID || input.Post.Post.ID != plan.PostID {
		return nil, ErrNativeForumPurchaseConflict
	}
	sellerID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(plan.SellerIDText))
	if err != nil || sellerID <= 0 || sellerID == plan.BuyerID && !plan.Inline {
		return nil, ErrNativeForumPurchaseDependency
	}
	flag := "BBSNEED" + strconv.FormatInt(plan.PostID, 10)
	if plan.Flag != flag {
		return nil, ErrNativeForumPurchaseDependency
	}
	key, err := nativeMemberLoginFlagKey(plan.SiteID, plan.BuyerID, input.IP)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	op := &NativeForumPurchaseOperation{conn: conn, ctx: ctx, cancel: cancel, plan: plan, input: input, binding: r.Binding, flagKey: key}
	fail := func(err error) (*NativeForumPurchaseOperation, error) { _ = op.Close(); return nil, err }
	if err := nativeForumPurchaseMetadata(ctx, conn, r.Binding, input.Post.columns); err != nil {
		return fail(err)
	}
	if err := nativeForumPurchasePost(ctx, conn, input.Post); err != nil {
		return fail(err)
	}
	op.buyer, err = nativeForumPurchaseReadUser(ctx, conn, plan.SiteID, plan.BuyerID)
	if err != nil {
		return fail(err)
	}
	verified, err := nativeForumPurchaseVerifyIdentity(ctx, input.Identity, op.buyer)
	if err != nil {
		return fail(err)
	}
	op.seller, err = nativeForumPurchaseReadUser(ctx, conn, plan.SiteID, sellerID)
	if err != nil {
		return fail(err)
	}
	if len(legacy.TextFromString(op.buyer.cells[8].String)) > 50 || !nativeBankWellFormed(legacy.TextFromString(op.buyer.cells[8].String)) {
		return fail(ErrNativeForumPurchaseDependency)
	}
	if op.buyer.money() < plan.Price || sellerID != plan.BuyerID && op.seller.money() > math.MaxInt64-plan.Price {
		return fail(ErrNativeForumPurchaseConflict)
	}
	row, err := readNativeMemberLoginFlag(ctx, conn, plan.SiteID, plan.BuyerID, key)
	if err != nil {
		return fail(err)
	}
	if row == nil {
		return fail(ErrNativeForumPurchaseConflict)
	}
	op.flags = *row
	var version sql.NullString
	if err := nativeBankOneRow(ctx, conn, "SELECT `version` FROM `user` WHERE `userid`=?", []string{"version"}, []any{&version}, plan.SiteID); err != nil {
		return fail(err)
	}
	if !version.Valid {
		return fail(ErrNativeForumPurchaseDependency)
	}
	op.version = version.String
	access := input.Access
	post := input.Post.Post
	access.SiteID, access.PostID, access.PostSiteID, access.PostClassID = plan.SiteID, plan.PostID, post.SiteID, post.ClassID
	access.PostFound, access.UserID, access.AuthorID = true, plan.BuyerID, post.AuthorID.String
	access.CheckState, access.LockState, access.ViewType, access.ViewMoney = post.Check.Int64, post.Lock.Int64, post.ViewType.Int64, post.ViewMoney.Int64
	access.Content, access.SiteVersion = legacy.TextFromString(post.Content.String), legacy.TextFromString(op.version)
	access.Money = op.buyer.money()
	access.Experience, _ = strconv.ParseInt(op.buyer.cells[9].String, 10, 64)
	access.RMB, err = legacy.ParseDecimal(op.buyer.cells[7].String)
	if err != nil {
		return fail(err)
	}
	old := ""
	if row.cells[nativeMemberLoginFlagValueColumn].Valid {
		old = row.cells[nativeMemberLoginFlagValueColumn].String
	}
	access.FcountFlags = legacy.TextFromString(old)
	access.BuyConfirmed = true
	expected, err := auth.PlanNativeForumDetailAccess(access)
	if err != nil {
		return fail(err)
	}
	if expected.Purchase == nil || *expected.Purchase != plan {
		return fail(ErrNativeForumPurchaseConflict)
	}
	op.nextFlag = old + plan.Flag + ","
	if len(legacy.TextFromString(op.nextFlag)) > 1073741823 {
		return fail(ErrNativeForumPurchaseDependency)
	}
	if err := op.preflightPackets(ctx); err != nil {
		return fail(err)
	}
	gate, err := input.PasswordConfirm(ctx, verified)
	if err != nil {
		return fail(err)
	}
	if gate.Outcome != auth.NativeMemberPasswordGranted && gate.Outcome != auth.NativeMemberPasswordBypassed {
		return fail(ErrNativeForumPurchaseDependency)
	}
	// Gate adapters may touch the session or flags; detect every change before
	// giving the caller an executable operation, then repeat at Execute entry.
	if err := op.recheck(ctx, false); err != nil {
		return fail(err)
	}
	return op, nil
}

func nativeForumPurchasePacketFits(query string, args []any, maximum int64) bool {
	// Conservative COM_STMT_PREPARE/EXECUTE framing and per-value encoding
	// allowance. Text is sent as UTF-8 parameters, never interpolated SQL.
	size := int64(len(query)) + 1024 + int64(len(args))*32
	for _, arg := range args {
		if text, ok := arg.(string); ok {
			size += int64(len(text))
		}
		if size >= maximum {
			return false
		}
	}
	return maximum > 1024 && size < maximum
}

func (o *NativeForumPurchaseOperation) preflightPackets(ctx context.Context) error {
	var maximum int64
	if err := o.conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&maximum); err != nil {
		return err
	}
	query, args := o.flagCommand()
	if !nativeForumPurchasePacketFits(query, args, maximum) {
		return ErrNativeForumPurchaseDependency
	}
	for _, buyer := range []bool{true, false} {
		query, args, _, _ := o.balanceCommand(buyer)
		if !nativeForumPurchasePacketFits(query, args, maximum) {
			return ErrNativeForumPurchaseDependency
		}
		query, args, _ = o.logCommand(buyer)
		if !nativeForumPurchasePacketFits(query, args, maximum) {
			return ErrNativeForumPurchaseDependency
		}
	}
	return nil
}

func (o *NativeForumPurchaseOperation) Close() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.used = true
	if o.cancel != nil {
		o.cancel()
	}
	if o.conn == nil {
		return nil
	}
	err := o.conn.Close()
	o.conn = nil
	return err
}

func (o *NativeForumPurchaseOperation) recheck(ctx context.Context, marked bool) error {
	if err := nativeForumPurchaseProfile(ctx, o.conn, o.binding); err != nil {
		return err
	}
	if err := nativeForumPurchasePost(ctx, o.conn, o.input.Post); err != nil {
		return err
	}
	for _, pair := range []struct {
		user nativeForumPurchaseUser
		id   int64
	}{{o.buyer, o.plan.BuyerID}, {o.seller, o.seller.record().UserID}} {
		got, err := nativeForumPurchaseReadUser(ctx, o.conn, o.plan.SiteID, pair.id)
		if err != nil {
			return err
		}
		if !slices.Equal(got.cells, pair.user.cells) {
			return ErrNativeForumPurchaseConflict
		}
	}
	if _, err := nativeForumPurchaseVerifyIdentity(ctx, o.input.Identity, o.buyer); err != nil {
		return err
	}
	row, err := readNativeMemberLoginFlag(ctx, o.conn, o.plan.SiteID, o.plan.BuyerID, o.flagKey)
	if err != nil {
		return err
	}
	wanted := o.flags
	if marked {
		wanted.cells[nativeMemberLoginFlagValueColumn] = sql.NullString{String: o.nextFlag, Valid: true}
	}
	if row == nil || row.cells != wanted.cells {
		return ErrNativeForumPurchaseConflict
	}
	var version sql.NullString
	if err := nativeBankOneRow(ctx, o.conn, "SELECT `version` FROM `user` WHERE `userid`=?", []string{"version"}, []any{&version}, o.plan.SiteID); err != nil {
		return err
	}
	if !version.Valid || version.String != o.version {
		return ErrNativeForumPurchaseConflict
	}
	return nil
}

func nativeForumPurchaseCAS(columns []string, alias string, dates map[string]bool) (string, []int) {
	conditions := make([]string, len(columns))
	indices := make([]int, len(columns))
	for i, name := range columns {
		column := alias + "`" + name + "`"
		if dates[name] {
			column = "DATE_FORMAT(" + column + ",'%Y-%m-%d %H:%i:%s.%f')"
		}
		conditions[i] = "BINARY " + column + " <=> BINARY ?"
		indices[i] = i
	}
	return strings.Join(conditions, " AND "), indices
}

func nativeForumPurchaseValues(cells []sql.NullString) []any {
	args := make([]any, len(cells))
	for i, cell := range cells {
		if cell.Valid {
			args[i] = cell.String
		}
	}
	return args
}

func (o *NativeForumPurchaseOperation) postOnlyScope() (string, []any) {
	condition, _ := nativeForumPurchaseCAS(o.input.Post.columns, "p.", nativeForumDetailDates)
	query := "EXISTS (SELECT 1 FROM `wap_bbs` AS p WHERE p.`userid`=? AND p.`id`=? AND p.`book_classid`=? AND " + condition + ")"
	args := []any{o.plan.SiteID, o.plan.PostID, o.input.Post.Post.ClassID}
	args = append(args, nativeForumPurchaseValues(o.input.Post.cells)...)
	return query, args
}

func (o *NativeForumPurchaseOperation) postScope() (string, []any) {
	query, args := o.postOnlyScope()
	query += " AND EXISTS (SELECT 1 FROM `user` AS s WHERE s.`userid`=? AND BINARY s.`version` <=> BINARY ?)"
	return query, append(args, o.plan.SiteID, o.version)
}

func (o *NativeForumPurchaseOperation) accountScope() (string, []any) {
	conditions := make([]string, 0, 2)
	args := []any{}
	for _, user := range []nativeForumPurchaseUser{o.buyer, o.seller} {
		condition, _ := nativeForumPurchaseCAS(nativeForumPurchaseUserColumns, "a.", nil)
		conditions = append(conditions, "EXISTS (SELECT 1 FROM `user` AS a WHERE a.`siteid`=? AND a.`userid`=? AND "+condition+")")
		args = append(args, o.plan.SiteID, user.record().UserID)
		args = append(args, nativeForumPurchaseValues(user.cells)...)
	}
	return strings.Join(conditions, " AND "), args
}

func (o *NativeForumPurchaseOperation) flagCommand() (string, []any) {
	conditions := []string{"`fuserid`=?", "`userid`=?"}
	for _, name := range nativeMemberLoginFlagColumns {
		column := "`" + name + "`"
		if name == "ftime" {
			column = "DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s')"
		}
		conditions = append(conditions, "BINARY "+column+" <=> BINARY ?")
	}
	scope, scopeArgs := o.postScope()
	accounts, accountArgs := o.accountScope()
	args := []any{o.nextFlag, o.plan.SiteID, o.plan.BuyerID}
	args = append(args, nativeForumPurchaseValues(o.flags.cells[:])...)
	args = append(args, scopeArgs...)
	args = append(args, accountArgs...)
	return "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE " + strings.Join(conditions, " AND ") + " AND " + scope + " AND " + accounts, args
}

func nativeForumPurchaseExec(ctx context.Context, conn *sql.Conn, receipt *NativeForumPurchaseReceipt, query string, args ...any) error {
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if receipt.Affected != 1 {
		return ErrNativeForumPurchaseUnconfirmed
	}
	return nil
}

func (o *NativeForumPurchaseOperation) mark(ctx context.Context, receipt *NativeForumPurchaseReceipt) error {
	query, args := o.flagCommand()
	if err := nativeForumPurchaseExec(ctx, o.conn, receipt, query, args...); err != nil {
		return err
	}
	row, err := readNativeMemberLoginFlag(ctx, o.conn, o.plan.SiteID, o.plan.BuyerID, o.flagKey)
	if err != nil {
		return err
	}
	wanted := o.flags
	wanted.cells[nativeMemberLoginFlagValueColumn] = sql.NullString{String: o.nextFlag, Valid: true}
	if row == nil || row.cells != wanted.cells {
		return ErrNativeForumPurchaseUnconfirmed
	}
	receipt.Confirmed = true
	return nil
}

func (o *NativeForumPurchaseOperation) balanceCommand(buyer bool) (string, []any, nativeForumPurchaseUser, int64) {
	user := o.seller
	var target int64
	if buyer {
		user = o.buyer
		target = user.money() - o.plan.Price
	} else {
		target = user.money() + o.plan.Price
	}
	condition, _ := nativeForumPurchaseCAS(nativeForumPurchaseUserColumns, "u.", nil)
	scope, scopeArgs := o.postOnlyScope()
	// A self JOIN, not a subquery on the UPDATE target, keeps this statement
	// valid on MySQL while atomically comparing the real site version.
	query := "UPDATE `user` AS u JOIN `user` AS s ON s.`userid`=? AND BINARY s.`version` <=> BINARY ? SET u.`money`=? WHERE u.`siteid`=? AND u.`userid`=? AND " + condition + " AND " + scope
	args := []any{o.plan.SiteID, o.version, target, o.plan.SiteID, user.record().UserID}
	args = append(args, nativeForumPurchaseValues(user.cells)...)
	args = append(args, scopeArgs...)
	return query, args, user, target
}

func (o *NativeForumPurchaseOperation) balance(ctx context.Context, receipt *NativeForumPurchaseReceipt, buyer bool) error {
	query, args, user, target := o.balanceCommand(buyer)
	if err := nativeForumPurchaseExec(ctx, o.conn, receipt, query, args...); err != nil {
		return err
	}
	wanted := nativeForumPurchaseUser{cells: slices.Clone(user.cells)}
	wanted.cells[6] = sql.NullString{String: strconv.FormatInt(target, 10), Valid: true}
	actual, err := nativeForumPurchaseReadUser(ctx, o.conn, o.plan.SiteID, user.record().UserID)
	if err != nil {
		return err
	}
	if !slices.Equal(actual.cells, wanted.cells) {
		return ErrNativeForumPurchaseUnconfirmed
	}
	if buyer {
		o.buyer = wanted
	} else {
		o.seller = wanted
	}
	if o.plan.BuyerID == o.seller.record().UserID {
		o.buyer = wanted
		o.seller = wanted
	}
	receipt.Confirmed = true
	return nil
}

func nativeForumPurchaseLogTerms(plan auth.NativeForumDetailPurchasePlan, buyer bool) (action, amount, remark string) {
	id := strconv.FormatInt(plan.PostID, 10)
	price := strconv.FormatInt(plan.Price, 10)
	if buyer {
		return "\u8d2d\u4e70\u5e16\u5b50", "-" + price, "\u8d2d\u4e70\u5e16\u5b50[ID:" + id + "]"
	}
	return "\u5e16\u5b50\u8d5a\u5e01", price, "\u64cd\u4f5c\u4eba\u8d2d\u4e70\u4f60\u7684\u5e16\u5b50[ID:" + id + "]"
}

// A persisted flag is only the FIRST command, not proof that all five commands
// succeeded. Existing-flag rendering must additionally call this reader; a
// missing, old negative seller log, or ambiguous pair never unlocks content.
// Changed prices/nicknames fail closed rather than guessing historic values.
func (r NativeForumPurchaseRepository) ConfirmPurchasedContent(ctx context.Context, plan auth.NativeForumDetailPurchasePlan, input NativeForumPurchaseInput) (bool, error) {
	if plan.Currency == auth.NativeForumDetailRMB {
		return false, ErrNativeForumPurchaseRMBLogSchema
	}
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || input.Identity == nil || input.Post.binding != r.Binding || plan.Currency != auth.NativeForumDetailCoins || plan.Price < 0 || plan.SiteID <= 0 || plan.PostID <= 0 || plan.BuyerID <= 0 || plan.Flag != "BBSNEED"+strconv.FormatInt(plan.PostID, 10) || input.Post.Post.ID != plan.PostID || input.Post.Post.SiteID != plan.SiteID || input.Post.Post.AuthorID.String != plan.SellerIDText {
		return false, ErrNativeForumPurchaseDependency
	}
	sellerID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(plan.SellerIDText))
	if err != nil || sellerID <= 0 {
		return false, ErrNativeForumPurchaseDependency
	}
	key, err := nativeMemberLoginFlagKey(plan.SiteID, plan.BuyerID, input.IP)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if err := nativeForumPurchaseMetadata(ctx, conn, r.Binding, input.Post.columns); err != nil {
		return false, err
	}
	if err := nativeForumPurchasePost(ctx, conn, input.Post); err != nil {
		return false, err
	}
	buyer, err := nativeForumPurchaseReadUser(ctx, conn, plan.SiteID, plan.BuyerID)
	if err != nil {
		return false, err
	}
	if _, err := nativeForumPurchaseVerifyIdentity(ctx, input.Identity, buyer); err != nil {
		return false, err
	}
	if _, err := nativeForumPurchaseReadUser(ctx, conn, plan.SiteID, sellerID); err != nil {
		return false, err
	}
	flag, err := readNativeMemberLoginFlag(ctx, conn, plan.SiteID, plan.BuyerID, key)
	if err != nil {
		return false, err
	}
	if flag == nil || !flag.cells[nativeMemberLoginFlagValueColumn].Valid || !strings.Contains(flag.cells[nativeMemberLoginFlagValueColumn].String, plan.Flag) {
		return false, nil
	}
	return nativeForumPurchaseConfirmedLogs(ctx, conn, plan, buyer.cells[8].String, input.IP, sellerID)
}

const nativeForumPurchaseConfirmedLogReadSQL = "SELECT `id`,`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,CAST(`addtime` AS CHAR) AS `log_time`,`HangBiaoShi` FROM `wap_banklog` WHERE `siteid`=? AND `opera_userid`=? AND ((`userid`=? AND BINARY `actionName`=BINARY ? AND BINARY `money`=BINARY ? AND BINARY `remark`=BINARY ?) OR (`userid`=? AND BINARY `actionName`=BINARY ? AND BINARY `money`=BINARY ? AND BINARY `remark`=BINARY ?)) ORDER BY `id` LIMIT 3"

func nativeForumPurchaseConfirmedLogs(ctx context.Context, conn *sql.Conn, plan auth.NativeForumDetailPurchasePlan, nickname, ip string, sellerID int64) (bool, error) {
	columns := []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}
	buyerAction, buyerAmount, buyerRemark := nativeForumPurchaseLogTerms(plan, true)
	sellerAction, sellerAmount, sellerRemark := nativeForumPurchaseLogTerms(plan, false)
	rows, err := nativeCommonRead(ctx, conn, nativeForumPurchaseConfirmedLogReadSQL, plan.SiteID, plan.BuyerID, plan.BuyerID, buyerAction, buyerAmount, buyerRemark, sellerID, sellerAction, sellerAmount, sellerRemark)
	if err != nil {
		return false, err
	}
	if len(rows) != 2 {
		return false, nil
	}
	var ids [2]int64
	for i, row := range rows {
		if !slices.Equal(row.columns, columns) || len(row.values) != len(columns) {
			return false, ErrNativeForumPurchaseDependency
		}
		user, action, amount, remark := plan.BuyerID, buyerAction, buyerAmount, buyerRemark
		if i == 1 {
			user, action, amount, remark = sellerID, sellerAction, sellerAmount, sellerRemark
		}
		wanted := map[int]string{1: strconv.FormatInt(plan.SiteID, 10), 2: strconv.FormatInt(user, 10), 3: action, 4: amount, 6: strconv.FormatInt(plan.BuyerID, 10), 7: nickname, 8: remark, 9: ip}
		for cell, value := range wanted {
			if !row.values[cell].Valid || row.values[cell].String != value {
				return false, nil
			}
		}
		if !row.values[0].Valid || !row.values[5].Valid || !row.values[10].Valid || row.values[11].Valid {
			return false, nil
		}
		ids[i], err = strconv.ParseInt(row.values[0].String, 10, 64)
		if err != nil || ids[i] <= 0 || strconv.FormatInt(ids[i], 10) != row.values[0].String {
			return false, ErrNativeForumPurchaseDependency
		}
		balance, err := strconv.ParseInt(row.values[5].String, 10, 64)
		if err != nil || strconv.FormatInt(balance, 10) != row.values[5].String || row.values[10].String < "1753-01-01" || row.values[10].String >= "9999-12-31 23:59:59.998500" {
			return false, ErrNativeForumPurchaseDependency
		}
	}
	if ids[1] <= ids[0] || rows[1].values[10].String < rows[0].values[10].String {
		return false, nil
	}
	return true, nil
}

func (o *NativeForumPurchaseOperation) logCommand(buyer bool) (string, []any, nativeForumPurchaseUser) {
	user := o.seller
	if buyer {
		user = o.buyer
	}
	action, amount, remark := nativeForumPurchaseLogTerms(o.plan, buyer)
	query := nativeBankLogInsertSQL
	// The INSERT SELECT itself compares the account, source post and site
	// version, so a read/insert race never logs an unrelated final balance.
	condition, _ := nativeForumPurchaseCAS(nativeForumPurchaseUserColumns, "", nil)
	scope, scopeArgs := o.postScope()
	query += " AND " + condition + " AND " + scope
	args := []any{o.plan.SiteID, user.record().UserID, action, amount, o.plan.BuyerID, o.buyer.cells[8].String, remark, o.input.IP, user.record().UserID, o.plan.SiteID}
	args = append(args, nativeForumPurchaseValues(user.cells)...)
	args = append(args, scopeArgs...)
	return query, args, user
}

func (o *NativeForumPurchaseOperation) log(ctx context.Context, receipt *NativeForumPurchaseReceipt, buyer bool) error {
	query, args, user := o.logCommand(buyer)
	action, amount, remark := nativeForumPurchaseLogTerms(o.plan, buyer)
	receipt.Attempted = true
	result, err := o.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		if err == nil {
			err = ErrNativeForumPurchaseUnconfirmed
		}
		return err
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		if err == nil {
			err = ErrNativeForumPurchaseUnconfirmed
		}
		return err
	}
	var cells [12]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := nativeBankOneRow(ctx, o.conn, nativeBankLogReadSQL, []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}, dest, receipt.InsertID); err != nil {
		return err
	}
	wanted := []string{strconv.FormatInt(receipt.InsertID, 10), strconv.FormatInt(o.plan.SiteID, 10), user.cells[0].String, action, amount, user.cells[6].String, strconv.FormatInt(o.plan.BuyerID, 10), o.buyer.cells[8].String, remark, o.input.IP}
	for i, value := range wanted {
		if !cells[i].Valid || cells[i].String != value {
			return ErrNativeForumPurchaseUnconfirmed
		}
	}
	if !cells[10].Valid || cells[10].String < "1753-01-01" || cells[10].String >= "9999-12-31 23:59:59.998500" || cells[11].Valid {
		return ErrNativeForumPurchaseUnconfirmed
	}
	receipt.Confirmed = true
	return nil
}

// Execute preserves the five independent original autocommit commands. A
// failed/uncertain command leaves prior receipts intact and consumes the whole
// operation; no transaction, compensating debit, or automatic retry is added.
func (o *NativeForumPurchaseOperation) Execute(ctx context.Context) (result NativeForumPurchaseResult, err error) {
	result.RetryForbidden = true
	if o == nil {
		return result, ErrNativeForumPurchaseDependency
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.used || o.conn == nil {
		return result, ErrNativeForumPurchaseUnconfirmed
	}
	o.used = true
	if ctx == nil {
		return result, ErrNativeForumPurchaseDependency
	}
	command, cancel := context.WithCancel(o.ctx)
	stop := context.AfterFunc(ctx, cancel)
	defer func() { stop(); cancel() }()
	if err := command.Err(); err != nil {
		return result, err
	}
	if err := o.recheck(command, false); err != nil {
		return result, err
	}
	for index, stage := range o.plan.RequiredStages() {
		receipt := NativeForumPurchaseReceipt{Stage: stage}
		if index > 0 {
			err = o.recheck(command, true)
		}
		if err == nil {
			switch index {
			case 0:
				err = o.mark(command, &receipt)
			case 1:
				err = o.balance(command, &receipt, true)
			case 2:
				err = o.balance(command, &receipt, false)
			case 3:
				err = o.log(command, &receipt, true)
			case 4:
				err = o.log(command, &receipt, false)
			default:
				err = ErrNativeForumPurchaseDependency
			}
		}
		result.Receipts = append(result.Receipts, receipt)
		if err != nil {
			return result, &NativeForumPurchaseError{Stage: stage, Result: result, Cause: err}
		}
	}
	result.ContentAuthorized = true
	return result, nil
}
