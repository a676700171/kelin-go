package repository

// Independent original Logout commands; keep their grammar separate from Visit.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func logoutWritePendingCandidate(reason string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPLogoutPending, reason)
}

func planWAPLogoutWriteCandidate(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, fmt.Errorf("%w: original logout token domain: %w", auth.ErrWAPLogoutPending, err)
	}
	if len(literals) != 0 {
		return userVisitWritePlan{}, logoutWritePendingCandidate("logout literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	table := ""
	query := ""
	if p.take("delete") {
		if !p.take("from") || p.ident() != "fcount" {
			return userVisitWritePlan{}, logoutWritePendingCandidate("original logout DELETE table")
		}
		table, query = "fcount", "DELETE FROM `fcount` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	} else if p.take("update") {
		if p.ident() != "user" || !p.take("set") || p.ident() != "sidtimeout" || !p.take("=") || !p.take("null") {
			return userVisitWritePlan{}, logoutWritePendingCandidate("original logout NULL timeout assignment")
		}
		table, query = "user", "UPDATE `user` SET `SidTimeOut`=NULL WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	} else {
		return userVisitWritePlan{}, logoutWritePendingCandidate("original logout statement kind")
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return userVisitWritePlan{}, logoutWritePendingCandidate("original logout userid-only predicate")
	}
	user, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return userVisitWritePlan{}, logoutWritePendingCandidate("canonical Int64 userid or trailing command")
	}
	// Neither original statement filters siteid/IP. Preserve cross-site effect.
	return userVisitWritePlan{table: table, query: query, args: []any{user}}, nil
}

func guardWAPLogoutWriteCandidate(ctx context.Context, conn *sql.Conn, table string) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet int64
	if err := conn.QueryRowContext(ctx, bbsUpdateSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	// Logout evaluates no business clock. Reuse the original no-clock session
	// profile and full mapped DDL/trigger witness, not Visit's clock admission.
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || packet <= 4096 {
		return logoutWritePendingCandidate("strict/autocommit/UTF8/packet profile")
	}
	var err error
	switch table {
	case "fcount":
		err = guardWAPWriteTableMetadata(ctx, conn, table, logoutCommandDDLProven("fcount"), catalog)
	case "user":
		err = guardWAPWriteTableMetadata(ctx, conn, table, logoutCommandDDLProven("user"), catalog)
	default:
		return logoutWritePendingCandidate("original logout mapped table")
	}
	if errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		return fmt.Errorf("%w: %w", auth.ErrWAPLogoutPending, err)
	}
	return err
}

func (c *WAPBLLConnection) ExecuteWAPLogoutNonQueryCandidate(ctx context.Context, command int32, source legacy.Text) error {
	if c == nil || c.CommandDB == nil {
		return logoutWritePendingCandidate("saved WapLogout static CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// ExecuteNonQuery's shared original PrepareCommand sets 120 after Open.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return logoutWritePendingCandidate("original CommandType.Text")
	}
	plan, err := planWAPLogoutWriteCandidate(source)
	if err != nil {
		return err
	}
	if err := guardWAPLogoutWriteCandidate(ctx, conn, plan.table); err != nil {
		return err
	}
	// Engine enforces existing DELETE/UPDATE grants. Do not hide SQL errors or
	// read the ignored Int32 count; zero matches/no-op NULL update still succeed.
	_, err = conn.ExecContext(ctx, plan.query, plan.args...)
	return err
}
