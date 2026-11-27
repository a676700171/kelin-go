package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This entry is intentionally not bound to the HTTP flow until its original
// input/error contract and complete native continuations are qualified.
func (r Users) RegisterManualAdmitted(ctx context.Context, in RegistrationInput, site *auth.SiteInfo) (int64, error) {
	if site == nil {
		return 0, registrationWritePending("registration site profile")
	}
	if r.DB == nil || !database.RegistrationUsesBoundedIO(r.DB) {
		return 0, registrationWritePending("registration connector I/O profile")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	return executeRegistrationSQLSequence(ctx, conn, in, site, registrationSQLContinuations{
		Admit: guardRegistrationSQLSequence, Reward: executeRegistrationReward, Invite: executeRegistrationInvitation,
	})
}

func guardRegistrationWritableSession(ctx context.Context, session registrationInsertSession) error {
	if session == nil {
		return registrationWritePending("registration writable session")
	}
	var transactionReadOnly, serverReadOnly, serverSuperReadOnly int
	if err := session.QueryRowContext(ctx, "SELECT @@session.transaction_read_only,@@global.read_only,@@global.super_read_only").
		Scan(&transactionReadOnly, &serverReadOnly, &serverSuperReadOnly); err != nil {
		return err
	}
	if transactionReadOnly != 0 || serverReadOnly != 0 || serverSuperReadOnly != 0 {
		return registrationWritePending("registration writable session/server")
	}
	return nil
}

// Inspect capabilities, not future literal values or balances. In particular,
// malformed late welcome/referral/invitation SQL must retain the committed
// prefix rather than being evaluated before the original first INSERT.
func guardRegistrationSQLSequence(ctx context.Context, conn *sql.Conn, in RegistrationInput, site auth.SiteInfo) error {
	if conn == nil {
		return registrationWritePending("registration admission connection")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := guardRegistrationWritableSession(ctx, conn); err != nil {
		return err
	}
	if _, err := registrationNameResource(); err != nil {
		return err
	}
	user, err := planRegistrationUserInsert(in)
	if err != nil {
		return err
	}
	if err := guardRegistrationInsert(ctx, conn, user); err != nil {
		return err
	}
	hasReferrer := in.ReferrerID != nil
	if in.ReferrerLiteral != nil {
		hasReferrer, _ = legacy.CLRIsNumericZhCN(legacy.TextFromString(*in.ReferrerLiteral))
	}
	reward := hasReferrer && legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(site.MoneyRegular), 4) != 0
	welcome := len(legacy.TextFromString(site.MailServer).Trim()) != 0
	var catalog string
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&catalog); err != nil {
		return err
	}
	required := registrationPrivilegeInsert | registrationPrivilegeSelect | registrationPrivilegeTrigger
	if reward {
		required |= registrationPrivilegeUpdate
	}
	if err := checkRegistrationSessionPrivileges(ctx, conn, catalog, "user", required); err != nil {
		return err
	}
	if welcome || reward {
		shape, err := planRegistrationSystemMessage(0, 0, 0, "", "", "")
		if err != nil {
			return err
		}
		if err := guardRegistrationInsert(ctx, conn, shape); err != nil {
			return err
		}
	}
	if reward {
		shape, err := planRegistrationFriendInsert(0, 0, 0, "")
		if err != nil {
			return err
		}
		if err := guardRegistrationInsert(ctx, conn, shape); err != nil {
			return err
		}
	}
	if in.InviteMode {
		return guardRegistrationUpdateSession(ctx, conn, "user_regcode")
	}
	return nil
}

func guardRegistrationUpdateSession(ctx context.Context, session registrationInsertSession, table string) error {
	if session == nil || table != "user" && table != "user_regcode" {
		return registrationWritePending("registration UPDATE session/table")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := guardRegistrationWritableSession(ctx, session); err != nil {
		return err
	}
	var mode, zone, client, connection, results, catalog, roles string
	var autocommit int
	if err := session.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").
		Scan(&mode, &zone, &autocommit, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	if !strict || zone != "+08:00" || autocommit != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" {
		return registrationWritePending("registration UPDATE session profile")
	}
	var observed, ddl string
	if err := session.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&observed, &ddl); err != nil {
		return err
	}
	proven := registrationInviteDDLProven(ddl)
	if table == "user" {
		proven = registrationInsertDDLProven(table, ddl)
	}
	if observed != table || !proven {
		return registrationWritePending("registration UPDATE full table profile")
	}
	required := registrationPrivilegeUpdate | registrationPrivilegeSelect | registrationPrivilegeTrigger
	if err := checkRegistrationSessionPrivileges(ctx, session, catalog, table, required); err != nil {
		return err
	}
	var triggers int
	if err := session.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return registrationWritePending("registration UPDATE trigger behavior")
	}
	return nil
}

func executeRegistrationReward(ctx context.Context, conn *sql.Conn, referrerID, money, experience int64) error {
	if conn == nil {
		return registrationWritePending("registration reward connection")
	}
	if err := guardRegistrationUpdateSession(ctx, conn, "user"); err != nil {
		return err
	}
	// One SQL statement preserves nullable sums and atomic BIGINT assignment
	// failure; no Go read/modify/write or sequence-wide transaction is used.
	_, err := conn.ExecContext(ctx, "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))",
		strconv.FormatInt(money, 10), strconv.FormatInt(experience, 10), strconv.FormatInt(referrerID, 10))
	return err
}
