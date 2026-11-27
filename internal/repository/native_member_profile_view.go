package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberProfileViewDependency = errors.New("native profile display dependency unavailable")

// UADDL is a complete pinned metadata input supplied by the parent, never a
// request parameter. This repository offers only read operations, not writes.
type NativeMemberProfileViewSchema struct{ UADDL string }
type NativeMemberProfileViewRepository struct {
	Pool   NativeAdminDirectPool
	Schema NativeMemberProfileViewSchema
}

// Complete SHOW CREATE TABLE from metadata-cells.json (parent session 1101).
// Only final AUTO_INCREMENT allocation drift is admitted against the capture.
const nativeMemberProfileViewUADDL = "CREATE TABLE `wap2_mobile_ua` (\n  `id` bigint NOT NULL AUTO_INCREMENT,\n  `nameCN` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `nameEN` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `Mode` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `Series` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL,\n  `OSystem` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n  `widthpx` int NOT NULL,\n  `heightpx` int NOT NULL,\n  `version` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n  `ischeck` smallint NOT NULL,\n  `ismodify` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n  `userid` bigint NOT NULL,\n  `siteid` bigint NOT NULL,\n  `rand` bigint NOT NULL,\n  `addtime` datetime(3) NOT NULL,\n  `hangbiaoshi` bigint DEFAULT NULL,\n  `ShowIndex` int NOT NULL DEFAULT '0',\n  `Remark` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n  PRIMARY KEY (`id`)\n) ENGINE=InnoDB AUTO_INCREMENT=2168 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func NewNativeMemberProfileViewRepository(pool NativeAdminDirectPool, schema NativeMemberProfileViewSchema) (NativeMemberProfileViewRepository, error) {
	if pool.ReadDB == nil || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", nativeMemberProfileViewUADDL) || !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", schema.UADDL) {
		return NativeMemberProfileViewRepository{}, ErrNativeMemberProfileViewDependency
	}
	return NativeMemberProfileViewRepository{Pool: pool, Schema: schema}, nil
}

func (r NativeMemberProfileViewRepository) read(ctx context.Context, table string, call func(context.Context, *sql.Conn) error) (err error) {
	if ctx == nil || call == nil || !slices.Contains([]string{"class", "wap2_mobile_ua"}, table) {
		return ErrNativeMemberProfileViewDependency
	}
	conn, leased, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close(), leased.Err()) }()
	var name, ddl string
	if err := conn.QueryRowContext(leased, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != table {
		return ErrNativeMemberProfileViewDependency
	}
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	if table == "class" {
		if !linkReturnClassDDLProven(ddl) {
			return ErrNativeMemberProfileViewDependency
		}
	} else {
		expected := strings.ReplaceAll(r.Schema.UADDL, "\r\n", "\n")
		if !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", nativeMemberProfileViewUADDL) || !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", expected) || !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", ddl) {
			return ErrNativeMemberProfileViewDependency
		}
		for _, column := range []string{"id", "nameCN", "nameEN", "Mode"} {
			if !strings.Contains(expected, "\n  `"+column+"` ") {
				return ErrNativeMemberProfileViewDependency
			}
		}
	}
	return call(leased, conn)
}

func (r NativeMemberProfileViewRepository) IsClassAdmin(ctx context.Context, site int64, userText legacy.Text) (allowed bool, err error) {
	if site <= 0 {
		return false, ErrNativeMemberProfileViewDependency
	}
	if !auth.NativeMemberProfileSourceNumeric(userText) {
		return false, nil
	}
	err = r.read(ctx, "class", func(ctx context.Context, conn *sql.Conn) error {
		rows, e := conn.QueryContext(ctx, nativeMyFileClassAdminSQL, site, "%|"+userText.String()+"|%")
		if e != nil {
			return e
		}
		defer rows.Close()
		columns, e := rows.Columns()
		if e != nil || !slices.Equal(columns, []string{"classid"}) {
			return errors.Join(e, ErrNativeMemberProfileViewDependency)
		}
		if rows.Next() {
			var ignored any
			if e := rows.Scan(&ignored); e != nil {
				return e
			}
			allowed = true
			if rows.Next() {
				return ErrNativeMemberProfileViewDependency
			}
		}
		return errors.Join(rows.Err(), rows.Close())
	})
	if err != nil {
		allowed = false
	}
	return allowed, err
}

// Preserve the source call even when its myMobile field is not consumed by
// UserInfoMore.aspx (which displays PageWap.myua instead).
func (r NativeMemberProfileViewRepository) Mobile(ctx context.Context, idText, lang legacy.Text) (result legacy.Text, err error) {
	result = legacy.Text{}
	if !auth.NativeMemberProfileSourceNumeric(idText) {
		return result, nil
	}
	id, err := legacy.ParseCLRInt64ZhCN(idText)
	if err != nil {
		return nil, err
	}
	err = r.read(ctx, "wap2_mobile_ua", func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT `nameCN`,`nameEN`,`Mode` FROM `wap2_mobile_ua` WHERE `id`=? LIMIT 1", id)
		if e != nil {
			return e
		}
		if len(rows) == 0 {
			return nil
		}
		if len(rows) != 1 {
			return ErrNativeMemberProfileViewDependency
		}
		field := "namecn"
		if lang.String() == "2" {
			field = "nameen"
		}
		name, e := rows[0].text(field)
		if e != nil {
			return e
		}
		mode, e := rows[0].text("mode")
		if e != nil {
			return e
		}
		result = append(append(slices.Clone(name), ' '), mode...)
		return nil
	})
	if err != nil {
		result = nil
	}
	return result, err
}
