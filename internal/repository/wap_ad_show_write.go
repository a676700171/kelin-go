package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const adShowInsertSQL = "INSERT INTO `sys_ad_show` (`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`HangBiaoShi`,`makerID`) VALUES (?,?,?,?,?,?,?,?)"
const adShowUpdateSQL = "UPDATE `sys_ad_show` SET `siteid`=?,`systype`=?,`secondShowTop`=?,`secondShowDown`=?,`threeShowTop`=?,`threeShowDown`=?,`HangBiaoShi`=?,`makerid`=? WHERE `id`=?"

// Derived from the retained nine-column mapping, not a live schema receipt.
// Runtime must match every column/index/default before any write is admitted.
const adShowWriteDDL = "CREATE TABLE `sys_ad_show` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `systype` varchar(20) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `secondShowTop` longtext COLLATE utf8mb4_bin,\n" +
	"  `secondShowDown` longtext COLLATE utf8mb4_bin,\n" +
	"  `threeShowTop` longtext COLLATE utf8mb4_bin,\n" +
	"  `threeShowDown` longtext COLLATE utf8mb4_bin,\n" +
	"  `makerID` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  UNIQUE KEY `PK_id` (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`,`systype`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func adShowWriteDDLMatches(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		tail := userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], "")
		ddl = ddl[:i] + strings.ReplaceAll(tail, "  ", " ")
	}
	return ddl == adShowWriteDDL
}

type adShowWritePlan struct {
	query       string
	args        []any
	packetBytes int64
}

func planAdShowWrite(params []*auth.WAPAdShowWriteParameter, update bool) (adShowWritePlan, error) {
	names := []string{"@siteid", "@systype", "@secondShowTop", "@secondShowDown", "@threeShowTop", "@threeShowDown", "@HangBiaoShi", "@makerID"}
	types := []int32{0, 12, 12, 12, 12, 12, 8, 0}
	if update {
		names = []string{"@id", "@siteid", "@systype", "@secondShowTop", "@secondShowDown", "@threeShowTop", "@threeShowDown", "@HangBiaoShi", "@makerid"}
		types = []int32{0, 0, 12, 12, 12, 12, 12, 8, 0}
	}
	if len(params) != len(names) {
		return adShowWritePlan{}, adShowPending("write exact parameter count")
	}
	converted := make([]any, len(params))
	for i, parameter := range params {
		if parameter == nil {
			return adShowWritePlan{}, legacy.ErrCLRNullString
		}
		if parameter.Name.String() != names[i] || parameter.Type != types[i] {
			return adShowWritePlan{}, adShowPending("write original parameter declaration order")
		}
		switch value := parameter.Value.(type) {
		case int64:
			if types[i] == 12 {
				return adShowWritePlan{}, adShowPending("write NVARCHAR boxed provider type")
			}
			integer, err := replyInt64Provider(value, types[i])
			if err != nil {
				return adShowWritePlan{}, fmt.Errorf("advertisement parameter%d provider: %w", i, err)
			}
			converted[i] = integer
		case legacy.Text:
			if types[i] != 12 || value == nil {
				return adShowWritePlan{}, adShowPending("write prepared string provider type")
			}
			converted[i] = value
		case *auth.WAPCountDBNull:
			if value == nil || types[i] != 12 {
				return adShowWritePlan{}, adShowPending("write prepared DBNull provider type")
			}
		default:
			return adShowWritePlan{}, adShowPending("write typed provider domain")
		}
	}
	plan := adShowWritePlan{query: adShowInsertSQL, packetBytes: 4096}
	// Destination constraints follow all provider slots, so Hang overflow is
	// not hidden by an earlier systype width/null destination failure.
	typeSlot := 1
	if update {
		typeSlot = 2
		plan.query = adShowUpdateSQL
	}
	for i, value := range converted {
		if types[i] != 12 {
			continue
		}
		if value == nil {
			if i == typeSlot {
				return adShowWritePlan{}, adShowPending("write NOT NULL systype destination error domain")
			}
			continue
		}
		text := value.(legacy.Text)
		if !replyAddWellFormed(text) || len(text) > (1<<30)-1 {
			return adShowWritePlan{}, adShowPending("write NVARCHAR/NTEXT UTF16 destination domain")
		}
		if i == typeSlot && len(text) > 20 {
			return adShowWritePlan{}, adShowPending("write NVARCHAR20 destination failure domain")
		}
		converted[i] = text.String()
		plan.packetBytes += int64(len(text.String()))*2 + 32
	}
	plan.args = converted
	if update {
		plan.args = append(converted[1:], converted[0])
	}
	return plan, nil
}

func guardAdShowWrite(ctx context.Context, conn *sql.Conn, plan adShowWritePlan, insert bool) error {
	var mode, zone, client, encoding, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, linkAddSessionSQL).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || catalog == "" || plan.packetBytes >= packet || insert && (increment != 1 || offset != 1) {
		return adShowPending("write session/packet/identity profile")
	}
	var observed, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `sys_ad_show`").Scan(&observed, &ddl); err != nil {
		return err
	}
	if observed != "sys_ad_show" || !adShowWriteDDLMatches(ddl) {
		return adShowPending("write complete mapped sys_ad_show DDL")
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	visible, escapedVisible := false, false
	quotedCatalog := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escaped := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escapedScope := "`" + strings.ReplaceAll(escaped, "`", "``") + "`.*"
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return adShowPending("write partial revoke visibility")
		}
		parts := strings.SplitN(grant, " ON ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") {
			continue
		}
		scope := strings.SplitN(parts[1], " TO ", 2)
		if len(scope) != 2 {
			continue
		}
		direct := scope[0] == "*.*" || scope[0] == quotedCatalog+".*" || scope[0] == quotedCatalog+".`sys_ad_show`"
		for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") {
			trigger := strings.TrimSpace(privilege) == "TRIGGER" || strings.TrimSpace(privilege) == "ALL PRIVILEGES"
			visible = visible || direct && trigger
			escapedVisible = escapedVisible || scope[0] == escapedScope && trigger
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !visible && escapedVisible {
		var partial int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partial); err != nil {
			return err
		}
		visible = partial == 0
	}
	if !visible {
		return adShowPending("write no existing trigger metadata visibility")
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='sys_ad_show'").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return adShowPending("write sys_ad_show trigger behavior")
	}
	if insert {
		if _, err := conn.ExecContext(ctx, "SET SESSION information_schema_stats_expiry=0"); err != nil {
			return err
		}
		var allocator sql.NullInt64
		if err := conn.QueryRowContext(ctx, "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='sys_ad_show' AND TABLE_TYPE='BASE TABLE'").Scan(&allocator); err != nil {
			return err
		}
		if !allocator.Valid || allocator.Int64 <= 0 || allocator.Int64 >= math.MaxInt64 {
			return adShowPending("write positive BIGINT identity allocator domain")
		}
	}
	return nil
}

type adShowWriteConnection struct {
	pool *sql.DB
	conn *sql.Conn
	ctx  context.Context
}

type adShowWriteCommand struct {
	connection *adShowWriteConnection
	ctx        context.Context
	cancel     context.CancelFunc
	params     []*auth.WAPAdShowWriteParameter
	update     bool
}

func adShowWriteSteps(ctx context.Context, c *WAPBLLConnection) auth.WAPAdShowWriteSteps {
	return auth.WAPAdShowWriteSteps{
		NewConnection: func() (any, error) {
			if c == nil || c.CommandDB == nil || ctx == nil {
				return nil, adShowPending("write saved provider constructor")
			}
			return &adShowWriteConnection{pool: c.CommandDB, ctx: ctx}, nil
		},
		Open: func(owner any) error {
			connection := owner.(*adShowWriteConnection)
			var err error
			connection.conn, err = connection.pool.Conn(connection.ctx)
			return err
		},
		NewCommand: func() (any, error) { return &adShowWriteCommand{}, nil },
		Prepare: func(owner, lease any, source legacy.Text, timeout int32) error {
			command := owner.(*adShowWriteCommand)
			command.connection = lease.(*adShowWriteConnection)
			if timeout != 120 {
				return adShowPending("write command timeout")
			}
			switch source.String() {
			case auth.WAPAdShowAddSourceSQL:
			case auth.WAPAdShowUpdateSourceSQL:
				command.update = true
			default:
				return adShowPending("write original command text")
			}
			command.ctx, command.cancel = context.WithTimeout(command.connection.ctx, 120*time.Second)
			return nil
		},
		Attach: func(owner any, parameter *auth.WAPAdShowWriteParameter) error {
			command := owner.(*adShowWriteCommand)
			command.params = append(command.params, parameter)
			return nil
		},
		ExecuteScalar: func(owner any) (any, error) {
			command := owner.(*adShowWriteCommand)
			plan, err := planAdShowWrite(command.params, false)
			if err != nil {
				return nil, err
			}
			conn := command.connection.conn
			if err := guardAdShowWrite(command.ctx, conn, plan, true); err != nil {
				return nil, err
			}
			if _, err := conn.ExecContext(command.ctx, plan.query, plan.args...); err != nil {
				return nil, err
			}
			var identity sql.NullInt64
			if err := conn.QueryRowContext(command.ctx, "SELECT LAST_INSERT_ID()").Scan(&identity); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return nil, nil
				}
				return nil, err
			}
			if !identity.Valid {
				return &auth.WAPCountDBNull{}, nil
			}
			return identity.Int64, nil
		},
		ExecuteNonQuery: func(owner any) (int32, error) {
			command := owner.(*adShowWriteCommand)
			plan, err := planAdShowWrite(command.params, true)
			if err != nil {
				return 0, err
			}
			conn := command.connection.conn
			if err := guardAdShowWrite(command.ctx, conn, plan, false); err != nil {
				return 0, err
			}
			result, err := conn.ExecContext(command.ctx, plan.query, plan.args...)
			if err != nil {
				return 0, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return 0, err
			}
			return auth.ConvertWAPLinkListInt32(n)
		},
		Clear: func(owner any) error { owner.(*adShowWriteCommand).params = nil; return nil },
		DisposeCommand: func(owner any) error {
			command := owner.(*adShowWriteCommand)
			if command.cancel != nil {
				command.cancel()
			}
			return nil
		},
		DisposeConnection: func(owner any) error {
			connection := owner.(*adShowWriteConnection)
			if connection.conn != nil {
				return connection.conn.Close()
			}
			return nil
		},
	}
}

func (b *WAPAdShowBLL) Add(model *auth.WAPAdShowModel) (int32, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	dal := b.dal
	return auth.AddWAPAdShowModel(model, adShowWriteSteps(b.ctx, dal.connection))
}

func (b *WAPAdShowBLL) Update(model *auth.WAPAdShowModel) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	dal := b.dal
	return auth.UpdateWAPAdShowModel(model, adShowWriteSteps(b.ctx, dal.connection))
}
