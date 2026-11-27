package repository

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"sync"
)

var ErrNativeMemberUserInfo = errors.New("native member space operation unavailable or unconfirmed")

//go:embed native_member_userinfo_schema.json
var nativeMemberUserInfoSchemaJSON []byte

type nativeUserInfoSchemaCell struct {
	Valid bool   `json:"valid"`
	Text  string `json:"text"`
}
type nativeUserInfoTableSchema struct {
	Type    string                       `json:"type"`
	DDL     string                       `json:"ddl"`
	Columns []string                     `json:"columns"`
	Rows    [][]nativeUserInfoSchemaCell `json:"rows"`
}

var nativeUserInfoSchemaOnce sync.Once
var nativeUserInfoSchemaTables map[string]nativeUserInfoTableSchema
var nativeUserInfoSchemaError error

func nativeUserInfoSchema(table string) (nativeUserInfoTableSchema, error) {
	nativeUserInfoSchemaOnce.Do(func() {
		nativeUserInfoSchemaError = json.Unmarshal(nativeMemberUserInfoSchemaJSON, &nativeUserInfoSchemaTables)
	})
	witness, ok := nativeUserInfoSchemaTables[table]
	if nativeUserInfoSchemaError != nil || !ok {
		return witness, ErrNativeMemberUserInfo
	}
	return witness, nil
}

// Views have no CREATE VIEW privilege in the captured actor. Admit only the
// observed VIEW type and every actual result-column metadata cell, read-only.
func guardNativeMemberUserInfoSchema(ctx context.Context, conn *sql.Conn, table string, command bool) error {
	witness, err := nativeUserInfoSchema(table)
	if err != nil {
		return err
	}
	if witness.Type == "BASE TABLE" {
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			return err
		}
		if name != table || !nativeMemberCapturedTableDDLMatches(table, ddl) {
			return ErrNativeMemberUserInfo
		}
	} else if witness.Type == "VIEW" && !command {
		var typ string
		if err := conn.QueryRowContext(ctx, "SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table).Scan(&typ); err != nil {
			return err
		}
		if typ != "VIEW" {
			return ErrNativeMemberUserInfo
		}
		rows, err := nativeCommonRead(ctx, conn, "SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", table)
		if err != nil {
			return err
		}
		if len(rows) != len(witness.Rows) {
			return ErrNativeMemberUserInfo
		}
		for i, row := range rows {
			if !slices.Equal(row.columns, witness.Columns) || len(row.values) != len(witness.Rows[i]) {
				return ErrNativeMemberUserInfo
			}
			for j, value := range row.values {
				want := witness.Rows[i][j]
				if value.Valid != want.Valid || value.String != want.Text {
					return ErrNativeMemberUserInfo
				}
			}
		}
	} else {
		return ErrNativeMemberUserInfo
	}
	if command {
		// The complete metadata capture witnessed zero trigger and FK rows.
		var triggers, fks int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&triggers); err != nil {
			return err
		}
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE (TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND REFERENCED_TABLE_NAME IS NOT NULL) OR (REFERENCED_TABLE_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&fks); err != nil {
			return err
		}
		if triggers != 0 || fks != 0 {
			return ErrNativeMemberUserInfo
		}
	}
	return nil
}

type NativeMemberUserInfoRepository struct{ Pool NativeAdminDirectPool }

func NewNativeMemberUserInfoRepository(pool NativeAdminDirectPool) (NativeMemberUserInfoRepository, error) {
	if pool.ReadDB == nil || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) {
		return NativeMemberUserInfoRepository{}, ErrNativeMemberUserInfo
	}
	return NativeMemberUserInfoRepository{Pool: pool}, nil
}

func (r NativeMemberUserInfoRepository) with(ctx context.Context, command bool, tables []string, call func(context.Context, *sql.Conn) error) (err error) {
	if ctx == nil || call == nil || len(tables) == 0 {
		return ErrNativeMemberUserInfo
	}
	for _, table := range tables {
		if _, err := nativeUserInfoSchema(table); err != nil {
			return err
		}
	}
	var conn *sql.Conn
	var leased context.Context
	var cancel context.CancelFunc
	if command {
		conn, leased, cancel, err = r.Pool.OpenCommand(ctx)
	} else {
		conn, leased, cancel, err = r.Pool.OpenRead(ctx)
	}
	defer cancel()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close(), leased.Err()) }()
	for _, table := range tables {
		if err := guardNativeMemberUserInfoSchema(leased, conn, table, command); err != nil {
			return err
		}
	}
	return call(leased, conn)
}
