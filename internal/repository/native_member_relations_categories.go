package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"

	"kelin-go/internal/auth"
)

// Category management already has original auth leaves. These independent
// storage operations are ready for its frontend ABI, without a new template.
func (r NativeMemberRelationsRepository) AddCategory(ctx context.Context, owner *auth.NativeMemberRelationOwner, model *auth.WAPFavoriteSubject) (NativeMemberRelationReceipt, error) {
	return r.writeCategory(ctx, owner, model, false)
}
func (r NativeMemberRelationsRepository) ModifyCategory(ctx context.Context, owner *auth.NativeMemberRelationOwner, model *auth.WAPFavoriteSubject) (NativeMemberRelationReceipt, error) {
	return r.writeCategory(ctx, owner, model, true)
}

func (r NativeMemberRelationsRepository) writeCategory(ctx context.Context, owner *auth.NativeMemberRelationOwner, model *auth.WAPFavoriteSubject, update bool) (out NativeMemberRelationReceipt, err error) {
	if model == nil || !owner.Owns(model.SiteID, model.UserID) {
		return out, auth.ErrNativeMemberRelations
	}
	values, err := snapshotFavoriteSubjectWrite(model, update)
	if err != nil {
		return out, err
	}
	operation := "INSERT"
	out.Operation = "goadd"
	if update {
		operation = "UPDATE"
		out.Operation, out.RecordID = "gomod", model.ID
	}
	err = r.run(ctx, owner, "favsubject", operation, func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		plan, err := planFavoritesWrite(values, true, update)
		if err != nil {
			return err
		}
		if err := guardFavoritesWrite(ctx, conn, true, plan.packetBytes); err != nil {
			return err
		}
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, plan.query, plan.args...); err != nil {
			return favoritesWriteError(err)
		}
		out.Committed = true
		if !update {
			if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&out.RecordID); err != nil {
				return err
			}
		}
		if out.RecordID <= 0 {
			return auth.ErrNativeMemberRelations
		}
		rows, err := favoritesRows(ctx, conn, true, "SELECT "+favoriteSubjectProjection+" FROM `favsubject` WHERE `id`=? LIMIT 1", out.RecordID)
		if err != nil || len(rows) != 1 {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		actual, err := mapFavoriteSubject(rows[0], true)
		if err != nil {
			return err
		}
		expected := *model
		expected.ID = out.RecordID
		if !reflect.DeepEqual(actual, &expected) {
			return auth.ErrNativeMemberRelations
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) DeleteCategories(ctx context.Context, owner *auth.NativeMemberRelationOwner, id int64, all bool) (out NativeMemberRelationReceipt, err error) {
	out.Operation, out.RecordID = "godel", id
	if all {
		out.Operation = "godelall"
	}
	err = r.run(ctx, owner, "favsubject", "DELETE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		where, args := "`siteid`=? AND `userid`=?", []any{site, user}
		if !all {
			where += " AND `id`=?"
			args = append(args, id)
		}
		out.Attempted = true
		// Source never cascades into favdetail or reassigns its category IDs.
		if _, err := conn.ExecContext(ctx, "DELETE FROM `favsubject` WHERE "+where, args...); err != nil {
			return err
		}
		out.Committed = true
		var count int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `favsubject` WHERE "+where, args...).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return auth.ErrNativeMemberRelations
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}
