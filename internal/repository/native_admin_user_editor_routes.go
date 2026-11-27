package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminUserEditorRoutesStorage = errors.New("native identity definition storage is unavailable or ambiguous")

type NativeAdminUserEditorRoutesRepository struct {
	Pool     NativeAdminDirectPool
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
}

func (r NativeAdminUserEditorRoutesRepository) smallType(ctx context.Context) (*WAPSmallTypeBLL, error) {
	if r.Runtime == nil || r.Instance == nil {
		return nil, ErrNativeAdminUserEditorRoutesStorage
	}
	return r.Runtime.NewSmallTypeBLL(ctx, r.Instance)
}

func (r NativeAdminUserEditorRoutesRepository) ListNativeAdminIdentityTypes(ctx context.Context, siteID int64) ([]*auth.WAPSmallTypeModel, error) {
	bll, err := r.smallType(ctx)
	if err != nil {
		return nil, err
	}
	where := legacy.TextFromString(" siteid = " + strconv.FormatInt(siteID, 10) + " and systype='card'")
	list, err := bll.GetListVo(100, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 0)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	return list.Rows, nil
}

func (r NativeAdminUserEditorRoutesRepository) NativeAdminIdentityType(ctx context.Context, id int64) (*auth.WAPSmallTypeModel, error) {
	bll, err := r.smallType(ctx)
	if err != nil {
		return nil, err
	}
	return bll.GetModel(id)
}

func (r NativeAdminUserEditorRoutesRepository) AddNativeAdminIdentityType(ctx context.Context, model *auth.WAPSmallTypeModel) (int32, error) {
	bll, err := r.smallType(ctx)
	if err != nil {
		return 0, err
	}
	return bll.Add(model)
}

func (r NativeAdminUserEditorRoutesRepository) UpdateNativeAdminIdentityType(ctx context.Context, model *auth.WAPSmallTypeModel) error {
	bll, err := r.smallType(ctx)
	if err != nil {
		return err
	}
	return bll.Update(model)
}

func (r NativeAdminUserEditorRoutesRepository) DeleteNativeAdminIdentityType(ctx context.Context, siteID, id int64) error {
	if r.Runtime == nil || r.Instance == nil {
		return ErrNativeAdminUserEditorRoutesStorage
	}
	bll, err := r.Runtime.NewUserBLL(r.Instance)
	if err != nil {
		return err
	}
	_, err = bll.UpdateSQLSmallTypeDelete(ctx, legacy.TextFromString("delete  from wap2_smallType where siteid="+strconv.FormatInt(siteID, 10)+" and systype='card' and id="+strconv.FormatInt(id, 10)))
	return err
}

// The latest source additionally calls GetModel(string site/card_info).
// The current saved BLL lacks that overload. This narrow real query reuses its
// complete read metadata guard; ambiguous unordered TOP-1 remains pending.
func (r NativeAdminUserEditorRoutesRepository) NativeAdminIdentityInfo(ctx context.Context, siteID int64) (model *auth.WAPSmallTypeModel, err error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	bll, err := r.smallType(ctx)
	if err != nil || bll == nil || bll.dal == nil || bll.dal.connection == nil || bll.dal.connection.CommandDB == nil {
		return nil, errors.Join(ErrNativeAdminUserEditorRoutesStorage, err)
	}
	conn, err := bll.dal.connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, "SELECT `id`,`siteid`,`subclassName`,`maker`,`rank`,`systype` FROM `wap2_smalltype` WHERE `siteid`=?", siteID)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, smallTypeListColumns[:6]) {
		return nil, errors.Join(ErrNativeAdminUserEditorRoutesStorage, err)
	}
	for rows.Next() {
		var cells [6]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2], &cells[3], &cells[4], &cells[5]); err != nil {
			return nil, err
		}
		if !cells[5].Valid || !utf8.ValidString(cells[5].String) || len(legacy.TextFromString(cells[5].String)) > 50 {
			return nil, ErrNativeAdminUserEditorRoutesStorage
		}
		key, err := wapVuserComparisonKey(cells[5].String)
		if err != nil {
			return nil, errors.Join(ErrNativeAdminUserEditorRoutesStorage, err)
		}
		if key != "card_info" {
			continue
		}
		if model != nil || !cells[2].Valid || !utf8.ValidString(cells[2].String) || len(legacy.TextFromString(cells[2].String)) > 200 {
			return nil, ErrNativeAdminUserEditorRoutesStorage
		}
		var values [4]int64
		for i, index := range []int{0, 1, 3, 4} {
			values[i], err = smallTypeListNumber(cells[index])
			if err != nil {
				return nil, err
			}
		}
		if values[1] != siteID {
			return nil, ErrNativeAdminUserEditorRoutesStorage
		}
		model = &auth.WAPSmallTypeModel{ID: values[0], SiteID: values[1], Maker: values[2], Rank: values[3],
			SubclassName: legacy.TextFromString(cells[2].String), SysType: legacy.TextFromString(cells[5].String)}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNativeAdminUserEditorRoutesStorage, err)
	}
	return model, nil
}
