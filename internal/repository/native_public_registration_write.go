package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type NativeRegistrationMutation struct {
	// Confirmed acknowledges the command; a bank AffectedKnown= true and
	// Affected=0 never means that a log row was inserted. Invitation's reused
	// original primitive returns no count, so AffectedKnown remains false.
	Stage                         string
	Attempted, Confirmed, Unknown bool
	Affected, Identity            int64
	AffectedKnown                 bool
}

type NativeRegistrationWriteResult struct {
	UserID                  int64
	UserCommitted, Complete bool
	Mutations               []NativeRegistrationMutation
}

// This explicit column uses the already pinned complete user DDL, which
// includes LockUser and TJCount. It does not broaden the old 12-arg plan.
func nativeRegistrationUserPlan(in RegistrationInput, locked bool) (registrationWritePlan, error) {
	plan, err := planRegistrationUserInsert(in)
	if err != nil {
		return plan, err
	}
	plan.query = strings.Replace(plan.query, "remark,RegTime", "remark,LockUser,RegTime", 1)
	plan.query = strings.Replace(plan.query, "VALUES (?,?,?,?,?,?,?,?,?,?,?,?,", "VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,", 1)
	lock := int64(0)
	if locked {
		lock = 1
	}
	plan.args = append(plan.args, lock)
	return plan, nil
}

func nativeRegistrationUserShape(plan registrationWritePlan) bool {
	if len(plan.args) != 13 {
		return false
	}
	lock, ok := plan.args[12].(int64)
	if !ok || lock != 0 && lock != 1 {
		return false
	}
	base := registrationWritePlan{table: plan.table, query: registrationUserInsertQuery(), args: plan.args[:12]}
	want := strings.Replace(base.query, "remark,RegTime", "remark,LockUser,RegTime", 1)
	want = strings.Replace(want, "VALUES (?,?,?,?,?,?,?,?,?,?,?,?,", "VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,", 1)
	return plan.query == want && registrationUserPlanShape(base)
}

type nativeRegistrationWriteSteps struct {
	Admit  func(context.Context) error
	User   func(context.Context, registrationWritePlan) (NativeRegistrationMutation, error)
	Insert func(context.Context, registrationWritePlan) (NativeRegistrationMutation, error)
	Bank   func(context.Context, int64, string, string, string) (NativeRegistrationMutation, error)
	Reward func(context.Context, int64, int64, int64) (NativeRegistrationMutation, error)
	Invite func(context.Context, int64, string) (NativeRegistrationMutation, error)
}

// Each successful command is independently committed. Receipts retain the
// exact prefix; an error never compensates, retries, or creates a retry form.
func nativeRegistrationWriteSequence(ctx context.Context, in RegistrationInput, site *auth.SiteInfo, locked bool, steps nativeRegistrationWriteSteps) (out NativeRegistrationWriteResult, err error) {
	if site == nil || steps.Admit == nil || steps.User == nil {
		return out, auth.ErrNativeRegistrationPending
	}
	config := *site
	gift := len(legacy.TextFromString(config.MailServerPassWord).Trim()) != 0 && config.MailServerPassWord != "0"
	welcome := len(legacy.TextFromString(config.MailServer).Trim()) != 0
	referral := in.ReferrerID != nil
	rawReferrer := ""
	if in.ReferrerLiteral != nil {
		rawReferrer = *in.ReferrerLiteral
		referral, err = legacy.CLRIsNumericZhCN(legacy.TextFromString(rawReferrer))
		if err != nil {
			return out, err
		}
	}
	money := legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(config.MoneyRegular), 4)
	experience := legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(config.LvlRegular), 4)
	reward := referral && money != 0
	if (gift || reward) && steps.Bank == nil || (welcome || reward) && steps.Insert == nil || reward && steps.Reward == nil || in.InviteMode && steps.Invite == nil {
		return out, auth.ErrNativeRegistrationPending
	}
	plan, err := nativeRegistrationUserPlan(in, locked)
	if err != nil {
		return out, err
	}
	if err := steps.Admit(ctx); err != nil {
		return out, err
	}
	run := func(stage string, call func() (NativeRegistrationMutation, error)) error {
		mutation, e := call()
		mutation.Stage = stage
		out.Mutations = append(out.Mutations, mutation)
		if e != nil {
			return e
		}
		if !mutation.Confirmed || mutation.Unknown {
			return auth.ErrNativeRegistrationPending
		}
		return nil
	}
	if err := run("user", func() (NativeRegistrationMutation, error) { return steps.User(ctx, plan) }); err != nil {
		if len(out.Mutations) != 0 {
			out.UserID, out.UserCommitted = out.Mutations[0].Identity, out.Mutations[0].Confirmed && !out.Mutations[0].Unknown
		}
		return out, err
	}
	out.UserID, out.UserCommitted = out.Mutations[0].Identity, true
	if out.UserID <= 0 {
		return out, auth.ErrNativeRegistrationPending
	}
	if gift {
		if err := run("gift-bank", func() (NativeRegistrationMutation, error) {
			return steps.Bank(ctx, out.UserID, "\u6ce8\u518c\u9001\u5e01", config.MailServerPassWord, "\u6ce8\u518c\u4f1a\u5458\u9001\u5e01")
		}); err != nil {
			return out, err
		}
	}
	if welcome {
		p, e := planRegistrationSystemMessage(in.SiteID, in.SiteID, out.UserID, config.Nickname, config.SiteName+" \u6b22\u8fce\u60a8\uff01", config.MailServer)
		if e != nil {
			return out, e
		}
		if err := run("welcome", func() (NativeRegistrationMutation, error) { return steps.Insert(ctx, p) }); err != nil {
			return out, err
		}
	}
	if reward {
		id := int64(0)
		if in.ReferrerLiteral != nil {
			id, err = registrationReferrerIntegerLiteral(rawReferrer)
			if err != nil {
				return out, err
			}
		} else {
			id = *in.ReferrerID
		}
		if err := run("referral-reward", func() (NativeRegistrationMutation, error) { return steps.Reward(ctx, id, money, experience) }); err != nil {
			return out, err
		}
		if err := run("referral-bank", func() (NativeRegistrationMutation, error) {
			return steps.Bank(ctx, id, "\u63a8\u8350\u5956\u52b1", strconv.FormatInt(money, 10), "\u63a8\u8350\u4e86\u4f1a\u5458ID"+strconv.FormatInt(out.UserID, 10))
		}); err != nil {
			return out, err
		}
		p, e := planRegistrationFriendInsert(in.SiteID, id, out.UserID, in.Nickname)
		if e != nil {
			return out, e
		}
		if err := run("referral-friend", func() (NativeRegistrationMutation, error) { return steps.Insert(ctx, p) }); err != nil {
			return out, err
		}
		title := "\u65b0\u4f1a\u5458 " + in.Nickname + " \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f97" + strconv.FormatInt(money, 10) + "\u4e2a" + config.SiteMoneyName + "\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a" + strconv.FormatInt(experience, 10)
		p, e = planRegistrationSystemMessage(in.SiteID, in.SiteID, id, config.Nickname, title, "\u63a8\u8350\u6210\u529f")
		if e != nil {
			return out, e
		}
		if err := run("referral-message", func() (NativeRegistrationMutation, error) { return steps.Insert(ctx, p) }); err != nil {
			return out, err
		}
	}
	if in.InviteMode {
		if err := run("invitation", func() (NativeRegistrationMutation, error) { return steps.Invite(ctx, out.UserID, in.RegCode) }); err != nil {
			return out, err
		}
	}
	out.Complete = true
	return out, nil
}

type NativeRegistrationDirectStore struct{ Users Users }

func (r NativeRegistrationDirectStore) nativeRegistrationConnection(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if r.Users.DB == nil || r.Users.Timeout <= 0 || !database.RegistrationUsesBoundedIO(r.Users.DB) {
		return nil, ctx, func() {}, auth.ErrNativeRegistrationPending
	}
	bounded, cancel := context.WithTimeout(ctx, r.Users.Timeout)
	conn, err := r.Users.DB.Conn(bounded)
	if err != nil {
		cancel()
		return nil, ctx, func() {}, err
	}
	var client, connection, results, zone, catalog, roles string
	var autocommit int
	if err := conn.QueryRowContext(bounded, "SELECT @@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,@@session.time_zone,@@session.autocommit,DATABASE(),CURRENT_ROLE()").Scan(&client, &connection, &results, &zone, &autocommit, &catalog, &roles); err != nil {
		_ = conn.Close()
		cancel()
		return nil, ctx, func() {}, err
	}
	if client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || autocommit != 1 || catalog == "" || roles != "NONE" {
		_ = conn.Close()
		cancel()
		return nil, ctx, func() {}, auth.ErrNativeRegistrationPending
	}
	return conn, bounded, cancel, nil
}

func guardNativeRegistrationSelected(ctx context.Context, conn *sql.Conn, in RegistrationInput, site auth.SiteInfo, locked bool) error {
	if err := guardRegistrationSQLSequence(ctx, conn, in, site); err != nil {
		return err
	}
	plan, err := nativeRegistrationUserPlan(in, locked)
	if err != nil || !nativeRegistrationUserShape(plan) {
		return errors.Join(auth.ErrNativeRegistrationPending, err)
	}
	if err := guardRegistrationInsert(ctx, conn, plan); err != nil {
		return err
	}
	gift := len(legacy.TextFromString(site.MailServerPassWord).Trim()) != 0 && site.MailServerPassWord != "0"
	referral := in.ReferrerID != nil
	if in.ReferrerLiteral != nil {
		referral, err = legacy.CLRIsNumericZhCN(legacy.TextFromString(*in.ReferrerLiteral))
		if err != nil {
			return err
		}
	}
	reward := referral && legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(site.MoneyRegular), 4) != 0
	if reward {
		if err := guardRegistrationUpdateSession(ctx, conn, "user"); err != nil {
			return err
		}
	}
	if gift || reward {
		if err := guardWAPVisitWrite(ctx, conn, "wap_banklog", nativeBankLogDDLProven); err != nil {
			return err
		}
		if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_banklog", "INSERT"); err != nil {
			return err
		}
	}
	return nil
}

func (r NativeRegistrationDirectStore) CheckNativeRegistrationCapabilities(ctx context.Context, in RegistrationInput, site *auth.SiteInfo, locked bool) error {
	if site == nil || site.SiteID != in.SiteID {
		return auth.ErrNativeRegistrationPending
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	defer conn.Close()
	return guardNativeRegistrationSelected(bounded, conn, in, *site, locked)
}

func (r NativeRegistrationDirectStore) CreateNativeRegistration(ctx context.Context, in RegistrationInput, site *auth.SiteInfo, locked bool) (NativeRegistrationWriteResult, error) {
	if site == nil || site.SiteID != in.SiteID {
		return NativeRegistrationWriteResult{}, auth.ErrNativeRegistrationPending
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return NativeRegistrationWriteResult{}, err
	}
	defer cancel()
	defer conn.Close()
	return nativeRegistrationWriteSequence(bounded, in, site, locked, nativeRegistrationWriteSteps{
		Admit: func(ctx context.Context) error { return guardNativeRegistrationSelected(ctx, conn, in, *site, locked) },
		User: func(ctx context.Context, p registrationWritePlan) (NativeRegistrationMutation, error) {
			return nativeRegistrationInsertUser(ctx, conn, p)
		},
		Insert: func(ctx context.Context, p registrationWritePlan) (NativeRegistrationMutation, error) {
			return nativeRegistrationContinuation(ctx, conn, p)
		},
		Bank: func(ctx context.Context, id int64, action, money, remark string) (NativeRegistrationMutation, error) {
			return nativeRegistrationBank(ctx, conn, in.SiteID, id, action, money, remark, in.IP)
		},
		Reward: func(ctx context.Context, id, money, experience int64) (NativeRegistrationMutation, error) {
			if err := guardRegistrationUpdateSession(ctx, conn, "user"); err != nil {
				return NativeRegistrationMutation{}, err
			}
			return nativeRegistrationExec(ctx, conn, "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`TJCount`=CAST(`TJCount` AS DECIMAL(38,0))+1 WHERE `userid`=CAST(? AS DECIMAL(38,0))", strconv.FormatInt(money, 10), strconv.FormatInt(experience, 10), strconv.FormatInt(id, 10))
		},
		Invite: func(ctx context.Context, id int64, code string) (NativeRegistrationMutation, error) {
			if err := guardRegistrationUpdateSession(ctx, conn, "user_regcode"); err != nil {
				return NativeRegistrationMutation{}, err
			}
			out := NativeRegistrationMutation{Attempted: true, Unknown: true}
			// Reuse the original qualified CI_AS complete-range lock + atomic
			// UPDATE primitive; do not substitute MySQL general_ci. That API
			// does not return a row count, so no count is manufactured here.
			err := executeRegistrationInvitation(ctx, conn, in.SiteID, id, code)
			if err == nil {
				out.Confirmed, out.Unknown = true, false
			}
			return out, err
		},
	})
}

func nativeRegistrationExec(ctx context.Context, conn *sql.Conn, query string, args ...any) (out NativeRegistrationMutation, err error) {
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.Attempted, out.Unknown = true, true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	if result == nil {
		return out, auth.ErrNativeRegistrationPending
	}
	out.Affected, err = result.RowsAffected()
	if err != nil || out.Affected < 0 {
		return out, errors.Join(auth.ErrNativeRegistrationPending, err)
	}
	out.Confirmed, out.Unknown, out.AffectedKnown = true, false, true
	return out, nil
}

func nativeRegistrationInsertUser(ctx context.Context, conn *sql.Conn, plan registrationWritePlan) (out NativeRegistrationMutation, err error) {
	if conn == nil || !nativeRegistrationUserShape(plan) {
		return out, auth.ErrNativeRegistrationPending
	}
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return out, err
	}
	committing := false
	defer func() {
		if !committing {
			rollbackErr := tx.Rollback()
			if rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()
	conflict, err := registrationLockedUsernameConflict(ctx, tx, plan.args[1].(string))
	if err != nil {
		return out, err
	}
	if conflict {
		return out, registrationWritePending("locked duplicate username")
	}
	if len(legacy.TextFromString(plan.args[1].(string))) == 11 {
		conflict, err = registrationLockedUsernameConflict(ctx, tx, strconv.FormatInt(plan.args[0].(int64), 10)+plan.args[1].(string))
		if err != nil {
			return out, err
		}
		if conflict {
			return out, registrationWritePending("locked eleven-unit alias")
		}
	}
	if err := guardRegistrationInsertSession(ctx, tx, plan); err != nil {
		return out, err
	}
	out.Attempted = true
	result, err := tx.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return out, err
	}
	identityErr := auth.ErrNativeRegistrationPending
	if result != nil {
		out.Identity, identityErr = result.LastInsertId()
		if identityErr == nil && out.Identity <= 0 {
			identityErr = auth.ErrNativeRegistrationPending
		}
	}
	committing, out.Unknown = true, true
	if err := tx.Commit(); err != nil {
		return out, errors.Join(errRegistrationUserCommitUnknown, err, identityErr)
	}
	out.Confirmed, out.Unknown, out.Affected, out.AffectedKnown = true, false, 1, true
	if identityErr != nil {
		return out, identityErr
	}
	var id, site, lock int64
	var name, password string
	if err := nativeBankOneRow(ctx, conn, "SELECT `userid`,`siteid`,`username`,`password`,`LockUser` FROM `user` WHERE `userid`=?", []string{"userid", "siteid", "username", "password", "LockUser"}, []any{&id, &site, &name, &password, &lock}, out.Identity); err != nil {
		return out, err
	}
	if id != out.Identity || site != plan.args[0] || name != plan.args[1] || password != plan.args[3] || lock != plan.args[12] {
		return out, auth.ErrNativeRegistrationPending
	}
	return out, nil
}

func nativeRegistrationContinuation(ctx context.Context, conn *sql.Conn, plan registrationWritePlan) (NativeRegistrationMutation, error) {
	if !registrationContinuationInsertPlanShape(plan) {
		return NativeRegistrationMutation{}, auth.ErrNativeRegistrationPending
	}
	if err := guardRegistrationInsert(ctx, conn, plan); err != nil {
		return NativeRegistrationMutation{}, err
	}
	result, err := nativeRegistrationExec(ctx, conn, plan.query, plan.args...)
	if err == nil && result.Affected != 1 {
		return result, auth.ErrNativeRegistrationPending
	}
	return result, err
}

func nativeRegistrationBank(ctx context.Context, conn *sql.Conn, siteID, userID int64, action, money, remark, ip string) (out NativeRegistrationMutation, err error) {
	if err := guardWAPVisitWrite(ctx, conn, "wap_banklog", nativeBankLogDDLProven); err != nil {
		return out, err
	}
	if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_banklog", "INSERT"); err != nil {
		return out, err
	}
	left := func(s string, n int) string {
		units := legacy.TextFromString(s)
		return units[:min(n, len(units))].String()
	}
	texts := []string{left(action, 10), money, "\u7cfb\u7edf", left(remark, 200), ip}
	widths := []int{10, 20, 50, 200, 30}
	for i := range texts {
		texts[i], err = registrationQuotedText(texts[i], widths[i])
		if err != nil {
			return out, err
		}
	}
	// INSERT SELECT reads the affected user's current balance inside SQL; an
	// absent site-local referrer records Affected=0, never a fictitious log ID.
	out, err = nativeRegistrationExec(ctx, conn, nativeBankLogInsertSQL, siteID, userID, texts[0], texts[1], siteID, texts[2], texts[3], texts[4], userID, siteID)
	if err == nil && out.Affected > 1 {
		return out, auth.ErrNativeRegistrationPending
	}
	return out, err
}
