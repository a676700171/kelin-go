package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const smallTypeAddSQL = "INSERT INTO `wap2_smalltype` (`siteid`,`subclassName`,`maker`,`rank`,`systype`) VALUES (?,?,?,?,?)"
const smallTypeAddSessionSQL = bbsUpdateSessionSQL + ",@@session.auto_increment_increment,@@session.auto_increment_offset"

type smallTypeAddPlan struct {
	args        []any
	packetBytes int64
}

func planSmallTypeAdd(command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (smallTypeAddPlan, error) {
	p := smallTypeAddPlan{packetBytes: 4096}
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSmallTypeAddCommand)) || len(parameters) != 5 {
		return p, smallTypeListStoragePending("Add original Text/five-parameter command")
	}
	for i, name := range []string{"siteid", "subclassName", "maker", "rank", "systype"} {
		parameter := parameters[i]
		typ := int32(0)
		if i == 1 || i == 4 {
			typ = 12
		}
		if parameter == nil || parameter.Name.String() != "@"+name || parameter.Type != typ {
			return p, smallTypeListStoragePending("Add original parameter names/types/order")
		}
		if typ == 0 {
			n, ok := parameter.Value.(int64)
			if !ok {
				return p, smallTypeListStoragePending("Add boxed signed BigInt model property")
			}
			p.args = append(p.args, n)
			continue
		}
		text, ok := parameter.Value.(legacy.Text)
		width := 200
		if i == 4 {
			width = 50
		}
		if !ok || text == nil || len(text) > width || !replyAddWellFormed(text) {
			return p, smallTypeListStoragePending("Add required NVARCHAR UTF16 width/surrogate/native-failure identity domain")
		}
		p.args = append(p.args, text.String())
		p.packetBytes += int64(len(text.String()))*2 + 32
	}
	return p, nil
}

func guardSmallTypeAdd(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, smallTypeAddSessionSQL).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	flags := strings.Split(mode, ",")
	if !(slices.Contains(flags, "STRICT_TRANS_TABLES") || slices.Contains(flags, "STRICT_ALL_TABLES")) || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return smallTypeListStoragePending("Add strict/autocommit/UTF8/identity/packet session profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap2_smalltype", smallTypeListDDLProven, catalog); err != nil {
		return fmt.Errorf("%w: Add metadata: %w", auth.ErrWAPSmallTypeListPending, err)
	}
	return nil
}

func (c *WAPBLLConnection) ExecuteWAPSmallTypeAdd(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (any, error) {
	if c == nil || c.CommandDB == nil {
		return nil, smallTypeListStoragePending("saved Add CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planSmallTypeAdd(command, source, parameters)
	if err != nil {
		return nil, err
	}
	if err := guardSmallTypeAdd(ctx, conn, plan.packetBytes); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, smallTypeAddSQL, plan.args...); err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) {
			return nil, fmt.Errorf("%w: Add native SQL/failed-identity domain: %w", auth.ErrWAPSmallTypeListPending, err)
		}
		return nil, err
	}
	// Same no-trigger session after the committed INSERT. No transaction,
	// RowsAffected gate, allocator precheck or compensating identity reservation.
	var identity sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&identity); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !identity.Valid {
		return nil, smallTypeListStoragePending("Add DBNull identity is not a null scalar object")
	}
	return identity.Int64, nil
}
