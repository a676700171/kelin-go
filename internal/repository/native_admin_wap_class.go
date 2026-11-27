package repository

import (
	"context"
	"database/sql"
	"errors"

	"kelin-go/internal/legacy"
)

const nativeAdminWAPClassAllowlistSQL = "SELECT systype FROM systype_siteid WHERE siteid=? LIMIT 1"
const nativeAdminWAPClassModulesSQL = "SELECT a.typeid,a.typename,a.typepath FROM systype a INNER JOIN `user` b ON a.createuserid=b.userid WHERE b.managerlvl='00' ORDER BY a.rank ASC"
const nativeAdminWAPClassModifySQL = "UPDATE `class` SET `classname`=?,`typeid`=?,`adminusername`=?,`ismodel`=?,`ishidden`=?,`password`=?,`needmoney`=?,`submoney`=?,`allowuser`=?,`rank`=? WHERE `userid`=? AND `classid`=?"

// Latest systype_DAL.GetListVoALL sets exactly these three model properties.
// It is not sitetype_DAL or desktop AddClass's category/template DTO.
type NativeAdminWAPClassModule struct {
	TypeID int64
	Name   string
	Path   string
}

type NativeAdminWAPClassModifyInput struct {
	SiteID, ClassID                 int64
	Name, AdminUsername, Password   string
	NeedMoney, SubMoney, AllowUser  string
	TypeID, IsModel, IsHidden, Rank int64
}

type NativeAdminWAPClassModifyResult struct {
	Started, Completed, RetryForbidden bool
}

// This exact existing-row UPDATE never invokes creatdate's default. Keep the
// complete qualified class witness and trigger gate local to this one writer.
func nativeAdminWAPClassModifyDDLProven(ddl string) bool {
	return toGroupViewClassReadDDLProven(ddl)
}

func (r NativeAdminClassRepository) ReadWAPModuleAllowlist(ctx context.Context, site int64) (string, error) {
	if site <= 0 {
		return "", ErrNativeAdminClass
	}
	conn, scoped, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return "", err
	}
	defer cancel()
	defer conn.Close()
	return nativeAdminWAPModuleAllowlistOnLease(scoped, conn, site)
}

func nativeAdminWAPModuleAllowlistOnLease(ctx context.Context, conn *sql.Conn, site int64) (string, error) {
	var cell sql.NullString
	err := conn.QueryRowContext(ctx, nativeAdminWAPClassAllowlistSQL, site).Scan(&cell)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return cell.String, err
}

// The original DAL returns null, not a new empty list, when there are no rows.
func (r NativeAdminClassRepository) ReadWAPModules(ctx context.Context) ([]NativeAdminWAPClassModule, error) {
	conn, scoped, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	return nativeAdminWAPModulesOnLease(scoped, conn)
}

func nativeAdminWAPModulesOnLease(ctx context.Context, conn *sql.Conn) (out []NativeAdminWAPClassModule, err error) {
	rows, err := conn.QueryContext(ctx, nativeAdminWAPClassModulesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, path sql.NullString
		if err := rows.Scan(&id, &name, &path); err != nil {
			return nil, err
		}
		// DataRow DBNull.ToString is empty; Int64.Parse(empty) still fails.
		n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(id.String))
		if err != nil {
			return nil, err
		}
		out = append(out, NativeAdminWAPClassModule{TypeID: n, Name: name.String, Path: path.String})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return out, nil
}

func (r NativeAdminClassRepository) ModifyWAPClass(ctx context.Context, in NativeAdminWAPClassModifyInput) (NativeAdminWAPClassModifyResult, error) {
	var out NativeAdminWAPClassModifyResult
	if in.SiteID <= 0 || in.ClassID < 0 {
		return out, ErrNativeAdminClass
	}
	conn, scoped, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	if err := guardWAPWriteTableMetadata(scoped, conn, "class", nativeAdminWAPClassModifyDDLProven, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	return nativeAdminWAPClassModifyOnLease(scoped, conn, in)
}

func nativeAdminWAPClassModifyOnLease(ctx context.Context, conn *sql.Conn, in NativeAdminWAPClassModifyInput) (NativeAdminWAPClassModifyResult, error) {
	out := NativeAdminWAPClassModifyResult{Started: true, RetryForbidden: true}
	// Original ExecuteScalar has no selected scalar and ignores its result. Do
	// not call LastInsertId/RowsAffected or require a matched row after UPDATE.
	_, err := conn.ExecContext(ctx, nativeAdminWAPClassModifySQL, in.Name, in.TypeID, in.AdminUsername, in.IsModel, in.IsHidden, in.Password, in.NeedMoney, in.SubMoney, in.AllowUser, in.Rank, in.SiteID, in.ClassID)
	out.Completed = err == nil
	return out, err
}
