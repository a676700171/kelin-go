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

// This adapter is specific to admin_WapReg: no public registration admission,
// invite consumption, IP interval check, or Card creation belongs to this path.
type NativeAdminUserAddRepository struct {
	Pool NativeAdminDirectPool
}

type NativeAdminUserAddWriteResult struct {
	UserID    int64
	User      *AdminManagedUser
	Attempted bool
	Completed bool
}

func NativeAdminUserAddSiteIntegerLiteral(raw string) (int64, error) {
	return registrationReferrerIntegerLiteral(raw)
}

func (r NativeAdminUserAddRepository) AdminUserAddPolicy(ctx context.Context, siteID int64) (RegistrationConfig, error) {
	if siteID <= 0 {
		return RegistrationConfig{}, registrationWritePending("admin registration policy binding")
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return RegistrationConfig{}, err
	}
	defer cancel()
	defer conn.Close()
	var p RegistrationConfig
	var filter sql.NullString
	if err := nativeAdminUserAddReadSchema(ctx, conn, "domainname", nativeAdminDomainDDLProven); err != nil {
		return p, err
	}
	if err := conn.QueryRowContext(ctx, "SELECT length,filter FROM domainname WHERE ID=1 LIMIT 1").Scan(&p.MinimumUsernameSize, &filter); err != nil {
		return p, err
	}
	p.UsernameFilter = filter.String
	p.IsClose, p.FirstName = 1, "\u65b0\u4f1a\u5458"
	var order, code, remark, first sql.NullString
	if err := nativeAdminUserAddReadSchema(ctx, conn, "wap_sms_reg", nativeRegistrationPolicyDDLProven); err != nil {
		return p, err
	}
	err = conn.QueryRowContext(ctx, "SELECT isClose,myorder,myorderid,checkCode,remark,firstName FROM wap_sms_reg WHERE siteid=? ORDER BY id LIMIT 1", siteID).
		Scan(&p.IsClose, &order, &p.MyOrderID, &code, &remark, &first)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.MyOrder, p.CheckCode, p.Remark, p.FirstName = order.String, code.String, remark.String, first.String
	return p, nil
}

func (r NativeAdminUserAddRepository) RegistrationNameExists(ctx context.Context, username string) (bool, error) {
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	defer conn.Close()
	if err := nativeAdminUserAddReadSchema(ctx, conn, "user", adminSiteSettingsDDLProven); err != nil {
		return false, err
	}
	return queryRegistrationNameExists(ctx, conn, registrationUsernameCandidates, username)
}

func (r NativeAdminUserAddRepository) RegistrationNicknameExists(ctx context.Context, siteID int64, nickname string) (bool, error) {
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	defer conn.Close()
	if err := nativeAdminUserAddReadSchema(ctx, conn, "user", adminSiteSettingsDDLProven); err != nil {
		return false, err
	}
	return queryRegistrationNameExists(ctx, conn, registrationNicknameCandidates, nickname, siteID)
}

func nativeAdminUserAddReadSchema(ctx context.Context, conn *sql.Conn, table string, proven func(string) bool) error {
	if conn == nil || proven == nil || table != "user" && table != "domainname" && table != "wap_sms_reg" {
		return registrationWritePending("admin registration read metadata")
	}
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != table || !proven(ddl) {
		return registrationWritePending("admin registration full read DDL")
	}
	return nil
}

// InsertUser captures the new identity before Reward runs. The admin-only
// BankLog is between the reward UPDATE and friends INSERT, not after the chain.
func executeNativeAdminUserAddSequence(ctx context.Context, in RegistrationInput, site *auth.SiteInfo, steps registrationWriteSteps,
	bankLog func(context.Context, int64, int64, int64) error) (int64, error) {
	if in.InviteMode || in.RegCode != "" || steps.InsertUser == nil || site == nil {
		return 0, registrationWritePending("admin registration sequence shape")
	}
	hasReferrer := in.ReferrerID != nil
	if in.ReferrerLiteral != nil {
		hasReferrer, _ = legacy.CLRIsNumericZhCN(legacy.TextFromString(*in.ReferrerLiteral))
	}
	reward := hasReferrer && legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(site.MoneyRegular), 4) != 0
	if reward && (bankLog == nil || steps.Reward == nil) {
		return 0, registrationWritePending("admin referral BankLog binding")
	}
	var created int64
	insertUser := steps.InsertUser
	steps.InsertUser = func(ctx context.Context, plan registrationWritePlan) (int64, error) {
		var err error
		created, err = insertUser(ctx, plan)
		return created, err
	}
	if reward {
		rewardStep := steps.Reward
		steps.Reward = func(ctx context.Context, referrer, money, experience int64) error {
			if err := rewardStep(ctx, referrer, money, experience); err != nil {
				return err
			}
			return bankLog(ctx, referrer, money, created)
		}
	}
	return executeRegistrationWriteSequence(ctx, in, site, steps)
}

func (r NativeAdminUserAddRepository) AddAdminUser(ctx context.Context, in RegistrationInput, site *auth.SiteInfo) (out NativeAdminUserAddWriteResult, err error) {
	if r.Pool.ReadDB == nil || !database.RegistrationUsesBoundedIO(r.Pool.ReadDB) || site == nil || in.InviteMode || in.RegCode != "" {
		return out, registrationWritePending("admin registration bounded connector")
	}
	plan, err := planRegistrationUserInsert(in)
	if err != nil {
		return out, err
	}
	// Public and admin registration use the existing bounded read connector.
	// OpenRead revalidates the actual binding on this same lease before DML.
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	steps := registrationWriteSteps{
		Admit: func(ctx context.Context, in RegistrationInput, source auth.SiteInfo) error {
			if err := guardRegistrationSQLSequence(ctx, conn, in, source); err != nil {
				return err
			}
			hasReferrer := in.ReferrerID != nil
			if in.ReferrerLiteral != nil {
				hasReferrer, _ = legacy.CLRIsNumericZhCN(legacy.TextFromString(*in.ReferrerLiteral))
			}
			if hasReferrer && legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(source.MoneyRegular), 4) != 0 {
				return guardNativeAdminReferralLog(ctx, conn)
			}
			return nil
		},
		InsertUser: func(ctx context.Context, plan registrationWritePlan) (int64, error) {
			out.Attempted = true
			result, err := executeRegistrationUserCommand(ctx, conn, plan)
			if err == nil && result.Commit != registrationUserCommitConfirmed {
				err = errRegistrationUserCommitUnknown
			}
			return result.Identity, err
		},
		Insert: func(ctx context.Context, plan registrationWritePlan) error {
			return executeRegistrationContinuationInsert(ctx, conn, plan)
		},
		Reward: func(ctx context.Context, referrer, money, experience int64) error {
			return executeRegistrationReward(ctx, conn, referrer, money, experience)
		},
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out.Completed = false
		}
	}()
	out.UserID, err = executeNativeAdminUserAddSequence(ctx, in, site, steps, func(ctx context.Context, referrer, money, created int64) error {
		if err := guardNativeAdminReferralLog(ctx, conn); err != nil {
			return err
		}
		// PageWap.SaveBankLog copies the post-reward cash balance, including
		// NULL and a zero-row same-site miss. It does not log the bank balance.
		_, err := conn.ExecContext(ctx, nativeBankLogInsertSQL, in.SiteID, referrer, "\u63a8\u8350\u9001\u5e01", strconv.FormatInt(money, 10),
			in.SiteID, "\u7cfb\u7edf", "\u63a8\u8350\u4f1a\u5458"+strconv.FormatInt(created, 10), in.IP, referrer, in.SiteID)
		return err
	})
	if err != nil {
		return out, err
	}
	// Readback is a distinct confirmation, never a replay or compensation.
	user, err := nativeAdminUserAddReadback(ctx, conn, out.UserID, plan)
	if err != nil {
		return out, err
	}
	out.User = &user
	out.Completed = true
	return out, nil
}

func nativeAdminUserAddReadback(ctx context.Context, conn *sql.Conn, id int64, plan registrationWritePlan) (AdminManagedUser, error) {
	if ctx == nil || conn == nil || id <= 0 || !registrationUserPlanShape(plan) {
		return AdminManagedUser{}, registrationWritePending("admin new member readback dependencies")
	}
	query := "SELECT `" + strings.Join(adminUserProfileColumns, "`,`") + "` FROM `user` WHERE `userid`=?"
	user, err := scanAdminManagedUser(conn.QueryRowContext(ctx, query, id), adminUserProfileColumns)
	if err != nil {
		return AdminManagedUser{}, err
	}
	var password, ip string
	var maxPage int64
	if err := conn.QueryRowContext(ctx, "SELECT password,lastloginip,maxperpage_content FROM `user` WHERE userid=?", id).Scan(&password, &ip, &maxPage); err != nil {
		return AdminManagedUser{}, err
	}
	if err := nativeAdminUserAddConfirmReadback(id, user, plan, password, ip, maxPage); err != nil {
		return AdminManagedUser{}, err
	}
	return user, nil
}

func nativeAdminUserAddConfirmReadback(id int64, user AdminManagedUser, plan registrationWritePlan, password, ip string, maxPage int64) error {
	if id <= 0 || user.UserID != id || !registrationUserPlanShape(plan) || user.SiteID != plan.args[0].(int64) ||
		password != plan.args[3].(string) || ip != plan.args[9].(string) || maxPage != plan.args[10].(int64) {
		return registrationWritePending("admin new member readback identity/credential/source fields")
	}
	// Cash can legitimately change in the subsequent referral UPDATE when TJ
	// equals the newly allocated ID. The receipt does not claim its balance.
	for _, field := range []struct {
		name  string
		index int
	}{{"siteid", 0}, {"username", 1}, {"nickname", 2}, {"managerlvl", 4}, {"sex", 5}, {"mobile", 6}, {"email", 7}, {"remark", 11}} {
		want := ""
		switch value := plan.args[field.index].(type) {
		case string:
			want = value
		case int64:
			want = strconv.FormatInt(value, 10)
		default:
			return registrationWritePending("admin new member readback plan type")
		}
		if value, exists := user.Values[field.name]; !exists || value != want {
			return registrationWritePending("admin new member readback " + field.name)
		}
	}
	return nil
}

func guardNativeAdminReferralLog(ctx context.Context, conn *sql.Conn) error {
	if err := guardWAPVisitWrite(ctx, conn, "wap_banklog", nativeBankLogDDLProven); err != nil {
		return err
	}
	return checkMyBankCandidatePrivilege(ctx, conn, "wap_banklog", "INSERT")
}
