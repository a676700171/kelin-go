package repository

import (
	"context"
	"database/sql"
	"errors"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const nativePageLayoutModelsSQL = "SELECT `id`,`siteid`,`typeid`,`pageName`,`HTMLCode`,`part`,`ver`,`keyclassid`,`keyfunction`,`rank` FROM `wap_pagemodel` WHERE `siteid`=? AND `ishidden`=1 AND `issystem`=0 ORDER BY `rank` ASC"

var ErrNativePageLayoutModelsSource = errors.New("native page layout model source is invalid")

// GetNativePageLayoutModels supplies only the fields used by the native layout
// selector. Equal ranks retain database row order; no ID tie-breaker is added.
func (r Users) GetNativePageLayoutModels(ctx context.Context, siteID int64) ([]*auth.WAPReferencePageModel, error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || siteID <= 0 {
		return nil, ErrNativePageLayoutModelsSource
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, nativePageLayoutModelsSQL, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*auth.WAPReferencePageModel
	for rows.Next() {
		model := &auth.WAPReferencePageModel{IsHidden: 1}
		var name, source, part, ver, class, function sql.NullString
		if err := rows.Scan(&model.ID, &model.SiteID, &model.TypeID, &name, &source, &part, &ver, &class, &function, &model.Rank); err != nil {
			return nil, err
		}
		if model.SiteID != siteID {
			return nil, ErrNativePageLayoutModelsSource
		}
		for _, field := range []struct {
			cell sql.NullString
			text *legacy.Text
		}{
			{name, &model.PageName}, {source, &model.HTMLCode}, {part, &model.Part},
			{ver, &model.Ver}, {class, &model.KeyClassID}, {function, &model.KeyFunction},
		} {
			if !utf8.ValidString(field.cell.String) {
				return nil, ErrNativePageLayoutModelsSource
			}
			// DBNull.ToString is an empty, non-null CLR string in the source getter.
			*field.text = legacy.TextFromString(field.cell.String)
		}
		result = append(result, model)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}
