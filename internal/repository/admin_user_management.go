package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrAdminUserManagementPending = errors.New("legacy desktop user management operation is pending")

type AdminManagedUser struct {
	UserID, SiteID int64
	Values         map[string]string
	AccessExpiry   *NativeAdminUserAccessExpirySnapshot
}

type AdminUserSearch struct {
	SiteID                                       int64
	Super                                        bool
	Role, State, Username, Nickname              string
	Email, Mobile, QQ                            string
	UserID, Identity, ExpiredDays, RemainingDays *int64
	Page, PageSize                               int
	Sort                                         string
	Ascending                                    bool
}

type AdminUserIdentity struct {
	ID   int64
	Name string
}

var adminUserListColumns = []string{"userid", "siteid", "username", "nickname", "managerlvl", "LockUser", "sex", "RMB", "money", "expr", "mobile", "LastLoginTime", "LoginTimes", "SessionTimeout", "endTime"}
var adminUserProfileColumns = []string{"userid", "siteid", "username", "nickname", "managerlvl", "LockUser", "sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "email", "money", "moneyname", "myBankMoney", "expr", "LoginTimes", "remark", "MailServerUserName", "SessionTimeout", "endTime", "RMB"}
var adminUserWritableColumns = []string{"nickname", "password", "managerlvl", "sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "email", "moneyname", "LockUser", "remark", "MailServerUserName", "myBankMoney", "LoginTimes", "expr", "SessionTimeout"}
var adminUserCardColumns = []string{"ltd", "realname", "nameID", "zhiye", "tel", "mobile", "email", "website", "address", "post", "sale", "bank", "cardnum"}

func adminUserSearchSQL(s AdminUserSearch, columnAdmins []int64) (string, []any, error) {
	where := []string{"1=1"}
	args := []any{}
	add := func(clause string, value any) { where = append(where, clause); args = append(args, value) }
	if !s.Super {
		add("u.siteid=?", s.SiteID)
	}
	switch s.Role {
	case "":
	case "00_01":
		where = append(where, "u.managerlvl IN ('00','01')")
	case "00":
		where = append(where, "u.managerlvl='00'")
	case "01", "02", "03", "04":
		add("u.managerlvl=?", s.Role)
		add("u.siteid=?", s.SiteID)
	case "classadmin":
		add("u.siteid=?", s.SiteID)
		if len(columnAdmins) == 0 {
			where = append(where, "1=0")
		} else {
			where = append(where, "u.userid IN ("+strings.TrimSuffix(strings.Repeat("?,", len(columnAdmins)), ",")+")")
			for _, id := range columnAdmins {
				args = append(args, id)
			}
		}
	default:
		return "", nil, ErrAdminUserManagementPending
	}
	if s.State != "" {
		if s.State != "0" && s.State != "1" {
			return "", nil, ErrAdminUserManagementPending
		}
		add("u.LockUser=?", s.State)
	}
	if s.UserID != nil {
		add("u.userid=?", *s.UserID)
	}
	if s.Identity != nil {
		add("u.SessionTimeout=?", *s.Identity)
	}
	if s.Username != "" {
		where = append(where, "(u.username=? OR u.username=?)")
		args = append(args, s.Username, strconv.FormatInt(s.SiteID, 10)+s.Username)
	}
	if s.Nickname != "" {
		add("u.nickname LIKE ?", "%"+s.Nickname+"%")
	}
	if s.Email != "" {
		add("u.email=?", s.Email)
	}
	if s.Mobile != "" {
		add("u.mobile=?", s.Mobile)
	}
	if s.QQ != "" {
		// The new source uses a suffix LIKE on the combined interest_QQ field.
		add("u.aihao LIKE ?", "%"+s.QQ)
	}
	if s.ExpiredDays != nil {
		add("DATEDIFF(CURRENT_DATE,u.endTime)=?", *s.ExpiredDays)
	}
	if s.RemainingDays != nil {
		add("DATEDIFF(u.endTime,CURRENT_DATE)=?", *s.RemainingDays)
	}
	return strings.Join(where, " AND "), args, nil
}

func scanAdminManagedUser(scanner interface{ Scan(...any) error }, columns []string) (AdminManagedUser, error) {
	var u AdminManagedUser
	cells := make([]sql.NullString, len(columns))
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := scanner.Scan(dest...); err != nil {
		return u, err
	}
	u.Values = make(map[string]string, len(columns))
	for i, col := range columns {
		u.Values[col] = cells[i].String
	}
	var err error
	u.UserID, err = strconv.ParseInt(u.Values["userid"], 10, 64)
	if err != nil {
		return u, fmt.Errorf("desktop user userid conversion: %w", err)
	}
	u.SiteID, err = strconv.ParseInt(u.Values["siteid"], 10, 64)
	if err != nil {
		return u, fmt.Errorf("desktop user siteid conversion: %w", err)
	}
	return u, nil
}

func (r Users) AdminManagedUsers(ctx context.Context, s AdminUserSearch) ([]AdminManagedUser, int, int, error) {
	if s.Page < 1 || s.PageSize < 1 {
		return nil, 0, 0, ErrAdminUserManagementPending
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var admins []int64
	if s.Role == "classadmin" {
		rows, err := r.DB.QueryContext(ctx, "SELECT adminusername FROM `class` WHERE userid=? AND adminusername<>''", s.SiteID)
		if err != nil {
			return nil, 0, 0, err
		}
		for rows.Next() {
			var raw sql.NullString
			if err = rows.Scan(&raw); err != nil {
				rows.Close()
				return nil, 0, 0, err
			}
			for _, token := range strings.Split(raw.String, "|") {
				if strings.TrimSpace(token) == "" {
					continue
				}
				id, e := strconv.ParseInt(strings.TrimSpace(token), 10, 64)
				if e != nil {
					rows.Close()
					return nil, 0, 0, ErrAdminUserManagementPending
				}
				admins = append(admins, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, 0, 0, err
		}
	}
	where, args, err := adminUserSearchSQL(s, admins)
	if err != nil {
		return nil, 0, 0, err
	}
	var total int
	if err = r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `user` u WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, 0, err
	}
	page := s.Page
	last := (total-1)/s.PageSize + 1
	if last < 1 {
		last = 1
	}
	if page > last {
		page = last
	}
	sort := s.Sort
	if sort == "" {
		sort = "userid"
	}
	valid := false
	for _, col := range adminUserListColumns {
		if col == sort {
			valid = true
			break
		}
	}
	if !valid {
		return nil, 0, 0, ErrAdminUserManagementPending
	}
	direction := " DESC"
	if s.Ascending {
		direction = " ASC"
	}
	query := "SELECT " + strings.Join(adminUserListColumns, ",") + " FROM `user` u WHERE " + where + " ORDER BY `" + sort + "`" + direction + " LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), s.PageSize, int64(page-1)*int64(s.PageSize))
	rows, err := r.DB.QueryContext(ctx, query, listArgs...)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	result := []AdminManagedUser{}
	for rows.Next() {
		u, e := scanAdminManagedUser(rows, adminUserListColumns)
		if e != nil {
			return nil, 0, 0, e
		}
		result = append(result, u)
	}
	return result, total, page, rows.Err()
}

func (r Users) AdminUserIdentities(ctx context.Context, siteID int64) ([]AdminUserIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, "SELECT id,subclassname FROM wap2_smallType WHERE siteid=? AND systype='card' ORDER BY id ASC", siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AdminUserIdentity{}
	for rows.Next() {
		var v AdminUserIdentity
		var name sql.NullString
		if err = rows.Scan(&v.ID, &name); err != nil {
			return nil, err
		}
		v.Name = name.String
		result = append(result, v)
	}
	return result, rows.Err()
}

func (r Users) AdminManagedUser(ctx context.Context, id int64) (*AdminManagedUser, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	u, err := scanAdminManagedUser(r.DB.QueryRowContext(ctx, "SELECT "+strings.Join(adminUserProfileColumns, ",")+" FROM `user` WHERE userid=? LIMIT 1", id), adminUserProfileColumns)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

type AdminUserLockResult struct {
	UserID  int64
	Matched bool
}

// Entries contain only confirmed readbacks. FailedIndex is zero-based, or -1.
// Unconfirmed means the failing statement may already have changed storage.
type AdminUserLockBatchResult struct {
	Entries     []AdminUserLockResult
	FailedIndex int
	Unconfirmed bool
}

var ErrAdminUserLockInput = errors.New("invalid managed user selection")
var ErrAdminUserLockUnconfirmed = errors.New("managed user lock result is unconfirmed")

// Preserve ordered, non-transactional writes and stop at the first error.
// Parse each item immediately before its statement, not as an atomic preflight.
func (r Users) SetAdminManagedUserLocks(ctx context.Context, selected string, siteID int64, super, locked bool) (AdminUserLockBatchResult, error) {
	result := AdminUserLockBatchResult{FailedIndex: -1}
	if selected == "" || siteID <= 0 || r.DB == nil {
		return result, ErrAdminUserLockInput
	}
	state := int64(0)
	if locked {
		state = 1
	}
	predicate := "userid=?"
	if !super {
		predicate += " AND siteid=?"
	}
	for index, text := range strings.Split(selected, ",") {
		result.FailedIndex = index
		id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
		if err != nil {
			return result, fmt.Errorf("%w: %w", ErrAdminUserLockInput, err)
		}
		identity := []any{id}
		if !super {
			identity = append(identity, siteID)
		}
		matched, err := r.setAdminManagedUserLock(ctx, predicate, identity, state)
		if err != nil {
			result.Unconfirmed = true
			return result, fmt.Errorf("%w: %w", ErrAdminUserLockUnconfirmed, err)
		}
		result.Entries = append(result.Entries, AdminUserLockResult{UserID: id, Matched: matched})
	}
	result.FailedIndex = -1
	return result, nil
}

func (r Users) setAdminManagedUserLock(ctx context.Context, predicate string, identity []any, state int64) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	args := append([]any{state}, identity...)
	written, err := r.DB.ExecContext(ctx, "UPDATE `user` SET LockUser=? WHERE "+predicate, args...)
	if err != nil {
		return false, err
	}
	changed, err := written.RowsAffected()
	if err != nil || changed < 0 || changed > 1 {
		return false, ErrAdminUserLockUnconfirmed
	}
	rows, err := r.DB.QueryContext(ctx, "SELECT LockUser FROM `user` WHERE "+predicate, identity...)
	if err != nil {
		return false, err
	}
	matched := false
	for rows.Next() {
		var actual sql.NullInt64
		if matched || rows.Scan(&actual) != nil || !actual.Valid || actual.Int64 != state {
			err = ErrAdminUserLockUnconfirmed
			break
		}
		matched = true
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return false, err
	}
	if !matched && changed != 0 {
		return false, ErrAdminUserLockUnconfirmed
	}
	return matched, nil
}

func adminUserUpdateSQL(id int64, changes map[string]any) (string, []any, error) {
	set := []string{}
	args := []any{}
	for _, col := range adminUserWritableColumns {
		if value, ok := changes[col]; ok {
			set = append(set, "`"+col+"`=?")
			args = append(args, value)
		}
	}
	if len(set) != len(changes) || len(set) == 0 {
		return "", nil, ErrAdminUserManagementPending
	}
	args = append(args, id)
	return "UPDATE `user` SET " + strings.Join(set, ",") + " WHERE userid=?", args, nil
}

// Omitted fields, the read-only username, money, RMB and unrelated site settings are
// never rewritten. A blank password never enters the update statement.
func (r Users) SaveAdminManagedUser(ctx context.Context, id int64, changes map[string]any) error {
	q, args, err := adminUserUpdateSQL(id, changes)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err = r.DB.ExecContext(ctx, q, args...)
	return err
}

func (r Users) UpdateAdminManagedUserEndTime(ctx context.Context, siteID, id int64, expiry time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx, "UPDATE `user` SET endTime=? WHERE userid=? AND siteid=?", expiry, id, siteID)
	return err
}

func (r Users) AdminManagedUserCard(ctx context.Context, id int64) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	columns := append(append([]string{}, adminUserCardColumns...), "ishidden")
	cells := make([]sql.NullString, len(columns))
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := r.DB.QueryRowContext(ctx, "SELECT "+strings.Join(columns, ",")+" FROM wap_card WHERE userid=? LIMIT 1", id).Scan(dest...)
	result := map[string]string{}
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for i, col := range columns {
		result[col] = cells[i].String
	}
	return result, nil
}

// UserModify saves the user first and then the card, without a transaction.
// Preserve that partial-write boundary rather than claiming atomic legacy save.
func (r Users) SaveAdminManagedUserCard(ctx context.Context, id int64, card map[string]string, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var count int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap_card WHERE userid=?", id).Scan(&count); err != nil {
		return err
	}
	args := []any{}
	for _, col := range adminUserCardColumns {
		args = append(args, card[col])
	}
	args = append(args, now)
	hidden := card["ishidden"]
	if hidden == "" {
		hidden = "0"
	}
	args = append(args, hidden)
	columns := append(append([]string{}, adminUserCardColumns...), "addtime", "ishidden")
	var query string
	if count == 0 {
		query = "INSERT INTO wap_card (userid," + strings.Join(columns, ",") + ") VALUES (?" + strings.Repeat(",?", len(columns)) + ")"
		args = append([]any{id}, args...)
	} else {
		set := []string{}
		for _, col := range columns {
			set = append(set, "`"+col+"`=?")
		}
		query = "UPDATE wap_card SET " + strings.Join(set, ",") + " WHERE userid=?"
		args = append(args, id)
	}
	_, err := r.DB.ExecContext(ctx, query, args...)
	return err
}
