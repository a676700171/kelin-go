package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPSMSRegStoragePending = errors.New("original wap_sms_reg storage compatibility is pending")

func smsRegPending(detail string) error {
	return fmt.Errorf("%w: %s", ErrWAPSMSRegStoragePending, detail)
}

type WAPSMSRegBLL struct {
	ctx        context.Context
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) NewSMSRegBLL(ctx context.Context, instance legacy.Text) (*WAPSMSRegBLL, error) {
	if r == nil {
		return nil, smsRegPending("BLL runtime")
	}
	r.smsRegLast.Store(&instance)
	if r.Resolve == nil {
		return nil, smsRegPending("saved DAL connection provider")
	}
	c, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPSMSRegBLL{ctx: ctx, connection: c}, nil
}

func (r *WAPBLLRuntime) LastSMSRegInstance() legacy.Text {
	if r == nil || r.smsRegLast.Load() == nil {
		return legacy.TextFromString("")
	}
	return *r.smsRegLast.Load()
}

func (b *WAPSMSRegBLL) open() (*sql.Conn, context.Context, context.CancelFunc, error) {
	if b == nil {
		return nil, nil, func() {}, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, b.ctx, func() {}, smsRegPending("saved DAL CommandDB")
	}
	conn, err := b.connection.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, b.ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	return conn, ctx, cancel, nil
}

var smsRegColumns = strings.Split("id,siteid,myorder,myorderid,checkCode,isClose,remark,firstName,HangBiaoShi", ",")

const smsRegModelQuery = "SELECT `id`,`siteid`,`myorder`,`myorderid`,`checkCode`,`isClose`,`remark`,`firstName`,`HangBiaoShi` FROM `wap_sms_reg` WHERE `siteid`=? LIMIT 1"

// This typed SqlClient String->BigInt path is not SQL NVARCHAR coercion:
// null becomes DBNull, but empty/space-only input fails rather than becoming0.
func smsRegSiteParameter(site legacy.Text) (any, error) {
	if site == nil {
		return nil, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return nil, &WAPBLLParameterError{Parameter: "@siteid", Cause: err}
	}
	return n, nil
}

func (b *WAPSMSRegBLL) queryModel(command int32, source legacy.Text, parameters []*auth.WAPSMSRegParameter) (*auth.WAPCountDataset, error) {
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSMSRegGetModelSQL)) || len(parameters) != 1 || parameters[0] == nil || parameters[0].Name.String() != "@siteid" || parameters[0].Type != 0 {
		return nil, smsRegPending("original GetModel command/parameter")
	}
	site, ok := parameters[0].Value.(legacy.Text)
	if !ok && parameters[0].Value != nil {
		return nil, smsRegPending("raw GetModel String value")
	}
	id, err := smsRegSiteParameter(site)
	if err != nil {
		return nil, err
	}
	// No ORDER BY, unique-site assumption or reuse of Users' registration read.
	rows, err := conn.QueryContext(ctx, smsRegModelQuery, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, smsRegColumns) {
		return nil, smsRegPending("nine-column GetModel projection")
	}
	var data []*auth.WAPCountRow
	for rows.Next() {
		values := make([]sql.NullString, len(names))
		dest := make([]any, len(names))
		for i := range dest {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := &auth.WAPCountRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			var cell any = &auth.WAPCountDBNull{}
			if values[i].Valid {
				cell = &auth.WAPCountString{Value: legacy.TextFromString(values[i].String)}
			}
			row.Cells[name] = cell
		}
		data = append(data, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(data), nil
}

func (b *WAPSMSRegBLL) GetModel(site legacy.Text) (*auth.WAPSMSRegModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPSMSRegGetModel(site, auth.WAPSMSRegDatasetSteps{
		Connection: func() (any, error) { return b.connection, nil },
		ExecuteDataset: func(_ any, command int32, source legacy.Text, p []*auth.WAPSMSRegParameter) (*auth.WAPCountDataset, error) {
			return b.queryModel(command, source, p)
		},
	})
}

var smsRegWriteNames = []string{"siteid", "myorder", "myorderid", "checkCode", "isClose", "remark", "firstname", "HangBiaoShi"}

func snapshotSMSRegParameters(m *auth.WAPSMSRegModel, update bool) ([]any, error) {
	names := smsRegWriteNames
	if update {
		names = append([]string{"id"}, names...)
	}
	values := make([]any, 0, len(names))
	for _, name := range names {
		v, err := m.Get(name)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	return values, nil
}

type smsRegMutationPlan struct {
	query       string
	args        []any
	packetBytes int64
}

const smsRegInsertQuery = "INSERT INTO `wap_sms_reg` (`siteid`,`myorder`,`myorderid`,`checkCode`,`isClose`,`remark`,`firstName`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?)"
const smsRegUpdateQuery = "UPDATE `wap_sms_reg` SET `siteid`=?,`myorder`=?,`myorderid`=?,`checkCode`=?,`isClose`=?,`remark`=?,`firstName`=?,`HangBiaoShi`=? WHERE `id`=?"

func planSMSRegMutation(values []any, update bool) (smsRegMutationPlan, error) {
	names := smsRegWriteNames
	if update {
		names = append([]string{"id"}, names...)
	}
	p := smsRegMutationPlan{query: smsRegInsertQuery, packetBytes: 4096}
	if len(values) != len(names) {
		return p, smsRegPending("typed parameter width")
	}
	// All provider numeric conversions occur before SQL column constraints.
	for i, name := range names {
		if name == "isClose" || name == "HangBiaoShi" {
			v, ok := values[i].(int64)
			if !ok {
				return p, smsRegPending("Int parameter type")
			}
			if v < math.MinInt32 || v > math.MaxInt32 {
				return p, &WAPBLLParameterError{Parameter: "@" + name, Cause: legacy.ErrCLROverflow}
			}
		}
	}
	for i, name := range names {
		limit := map[string]int{"myorder": 50, "checkCode": 20, "remark": 200, "firstname": 10}[name]
		if limit != 0 {
			v, ok := values[i].(legacy.Text)
			if !ok {
				return p, smsRegPending("NVARCHAR parameter type")
			}
			if v == nil {
				if name == "myorder" || name == "checkCode" {
					return p, smsRegPending("NOT NULL write failure/identity domain")
				}
				p.args = append(p.args, nil)
				continue
			}
			if len(v) > limit || !replyAddWellFormed(v) {
				return p, smsRegPending("NVARCHAR UTF16 length/surrogate/write failure domain")
			}
			p.args = append(p.args, v.String())
			p.packetBytes += int64(len(v.String()))*2 + 32
			continue
		}
		v, ok := values[i].(int64)
		if !ok {
			return p, smsRegPending("numeric parameter type")
		}
		if (name == "isClose" || name == "HangBiaoShi") && (v < math.MinInt32 || v > math.MaxInt32) {
			return p, &WAPBLLParameterError{Parameter: "@" + name, Cause: legacy.ErrCLROverflow}
		}
		p.args = append(p.args, v)
	}
	if update {
		p.query = smsRegUpdateQuery
		// Original provider conversion visits id first; SQL binds it last.
		p.args = append(p.args[1:], p.args[0])
	}
	return p, nil
}

// Full live read-only DDL from sms-reg-readonly-7eb9..., not a new schema.
const smsRegWitnessedDDL = "CREATE TABLE `wap_sms_reg` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `myorder` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `myorderid` bigint NOT NULL,\n" +
	"  `checkCode` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `isClose` int NOT NULL DEFAULT '0',\n" +
	"  `remark` varchar(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `firstName` varchar(10) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_sms_siteid` (`siteid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func smsRegDDLProven(ddl string) bool {
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return strings.Join(lines, "\n") == smsRegWitnessedDDL
}

const smsRegSessionQuery = bbsUpdateSessionSQL + ",@@session.auto_increment_increment,@@session.auto_increment_offset"

func guardSMSRegMutation(ctx context.Context, conn *sql.Conn, packetBytes int64) error {
	return guardSMSRegMutationWithDDL(ctx, conn, packetBytes, smsRegDDLProven)
}

func guardSMSRegMutationWithDDL(ctx context.Context, conn *sql.Conn, packetBytes int64, ddlProven func(string) bool) error {
	var mode, zone, client, connection, results, catalog, roles string
	var auto, packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, smsRegSessionQuery).Scan(&mode, &zone, &auto, &client, &connection, &results, &catalog, &roles, &packet, &increment, &offset); err != nil {
		return err
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" || increment != 1 || offset != 1 || packetBytes >= packet {
		return smsRegPending("strict/autocommit/UTF8/identity/packet session profile")
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "wap_sms_reg", ddlProven, catalog); err != nil {
		return fmt.Errorf("%w: %w", ErrWAPSMSRegStoragePending, err)
	}
	return nil
}

func (b *WAPSMSRegBLL) mutate(m *auth.WAPSMSRegModel, update bool) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	// Model getters/Value assignments precede Open; coercion follows Open.
	values, err := snapshotSMSRegParameters(m, update)
	if err != nil {
		return 0, err
	}
	conn, ctx, cancel, err := b.open()
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	p, err := planSMSRegMutation(values, update)
	if err != nil {
		return 0, err
	}
	if err := guardSMSRegMutation(ctx, conn, p.packetBytes); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, p.query, p.args...); err != nil {
		var sqlError *mysql.MySQLError
		if errors.As(err, &sqlError) && (sqlError.Number == 1048 || sqlError.Number == 1062 || sqlError.Number == 1264 || sqlError.Number == 1406) {
			return 0, fmt.Errorf("%w: SQL failure/identity allocation/native exception are not adapted: %w", ErrWAPSMSRegStoragePending, err)
		}
		return 0, err
	}
	if update {
		return 0, nil // void, including zero affected rows.
	}
	// Same session, after the INSERT committed; no transaction or row-count test.
	var identity sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&identity); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 1, nil // ExecuteScalar null object, not a DBNull row.
		}
		return 0, err
	}
	if !identity.Valid {
		return 0, smsRegPending("unexpected DBNull identity scalar, not null object")
	}
	if identity.Int64 < math.MinInt32 || identity.Int64 > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(identity.Int64), nil
}

func (b *WAPSMSRegBLL) Add(m *auth.WAPSMSRegModel) (int32, error) {
	return b.mutate(m, false)
}

func (b *WAPSMSRegBLL) Update(m *auth.WAPSMSRegModel) error {
	_, err := b.mutate(m, true)
	return err
}
