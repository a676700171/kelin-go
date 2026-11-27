package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referencePageModelsSQL = "SELECT * FROM `wap_pagemodel` WHERE `siteid`=? AND `ishidden`=1 AND `issystem`=0"

type WAPReferencePageModelBLL struct {
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) LastReferencePageModelInstance() legacy.Text {
	if r != nil {
		if value := r.pageModelLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewReferencePageModelBLL(instance legacy.Text) (*WAPReferencePageModelBLL, error) {
	if r == nil {
		return nil, bllPending("reference PageModel runtime")
	}
	// The BLL static assignment precedes DAL/provider construction, even on
	// failure. Queries keep this constructor's saved provider.
	r.pageModelLast.Store(&instance)
	if r.Resolve == nil {
		return nil, bllPending("reference PageModel connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPReferencePageModelBLL{connection: connection}, nil
}

func referencePageModelCell(column string, value sql.NullString) (any, error) {
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	if column == "addtime" && value.String != "" {
		return bbsListDateCell(value.String, false)
	}
	if !utf8.ValidString(value.String) {
		return nil, bllPending("reference PageModel UTF-16 storage " + column)
	}
	return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
}

// GetListVo implements only the view wrapper's typed site/hidden/system query.
// It neither filters page names nor sorts, truncates or fabricates an empty PM.
func (b *WAPReferencePageModelBLL) GetListVo(ctx context.Context, site int64) ([]*auth.WAPReferencePageModel, error) {
	return b.getListVo(ctx, site, auth.WAPBBSListFormattingZhCN())
}

func (b *WAPReferencePageModelBLL) getListVo(ctx context.Context, site int64, formatting auth.WAPCounterFormatting) ([]*auth.WAPReferencePageModel, error) {
	return b.getListVoSQL(ctx, site, formatting, referencePageModelsSQL)
}

// PageWap's separate GetTopDownCenter query has an ORDER BY absent from view.
func (b *WAPReferencePageModelBLL) GetLayoutListVo(ctx context.Context, site int64) ([]*auth.WAPReferencePageModel, error) {
	return b.getListVoSQL(ctx, site, auth.WAPBBSListFormattingZhCN(), referencePageModelsSQL+" ORDER BY `rank` ASC")
}

func (b *WAPReferencePageModelBLL) getListVoSQL(ctx context.Context, site int64, formatting auth.WAPCounterFormatting, query string) ([]*auth.WAPReferencePageModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return nil, bllPending("saved reference PageModel command pool")
	}
	conn, err := b.connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, query, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var candidates [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		candidates = append(candidates, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	// ExecuteDataset completes the entire fill/close before source model parsing.
	var result []*auth.WAPCounterRow
	for _, cells := range candidates {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			column := strings.ToLower(name)
			if _, exists := row.Cells[column]; exists {
				return nil, bllPending("reference PageModel duplicate column " + name)
			}
			cell, err := referencePageModelCell(column, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[column] = cell
		}
		result = append(result, row)
	}
	return mapReferencePageModelsDataset(auth.NewWAPCounterDataset(result), formatting)
}

func mapReferencePageModelsDataset(data *auth.WAPCounterDataset, formatting auth.WAPCounterFormatting) ([]*auth.WAPReferencePageModel, error) {
	if data == nil {
		return nil, nil
	}
	if data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, nil
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(table.Rows.Values) == 0 {
		return nil, nil
	}
	toString := auth.WAPCounterDatasetSteps(formatting).ToString
	models := make([]*auth.WAPReferencePageModel, 0, len(table.Rows.Values))
	for _, row := range table.Rows.Values {
		if row == nil {
			return nil, legacy.ErrCLRNullString
		}
		cell := func(name string) (legacy.Text, error) {
			value, found := row.Cells[name]
			if !found {
				for column, v := range row.Cells {
					if !viewModelASCIIEqual(column, name) {
						continue
					}
					if found {
						return nil, &auth.WAPBBSListAmbiguousColumnError{Name: name}
					}
					value, found = v, true
				}
			}
			if !found {
				return nil, &auth.WAPCounterDataColumnError{Name: legacy.TextFromString(name)}
			}
			return toString(value)
		}
		model := &auth.WAPReferencePageModel{}
		for _, field := range []struct {
			name   string
			number *int64
			text   *legacy.Text
			date   *legacy.CLRDateTimeValue
		}{
			{name: "id", number: &model.ID}, {name: "siteid", number: &model.SiteID}, {name: "typeid", number: &model.TypeID},
			{name: "pageName", text: &model.PageName}, {name: "HTMLCode", text: &model.HTMLCode}, {name: "part", text: &model.Part},
			{name: "ver", text: &model.Ver}, {name: "keyclassid", text: &model.KeyClassID}, {name: "keyfunction", text: &model.KeyFunction},
			{name: "rank", number: &model.Rank}, {name: "ishidden", number: &model.IsHidden}, {name: "images", text: &model.Images},
			{name: "makeid", number: &model.MakeID}, {name: "addtime", date: &model.AddTime},
			{name: "issystem", number: &model.IsSystem}, {name: "hangbiaoshi", number: &model.HangBiaoShi},
		} {
			text, err := cell(field.name)
			if err != nil {
				return nil, err
			}
			if field.text != nil {
				*field.text = text
				continue
			}
			if len(text) == 0 {
				continue
			}
			// Optional fields evaluate row[name].ToString again before Parse.
			text, err = cell(field.name)
			if err != nil {
				return nil, err
			}
			if field.number != nil {
				if formatting.ParseInt64 == nil {
					return nil, bllPending("reference PageModel Int64 parser")
				}
				*field.number, err = formatting.ParseInt64(text)
			} else {
				if formatting.ParseDate == nil {
					return nil, bllPending("reference PageModel DateTime parser")
				}
				*field.date, err = formatting.ParseDate(text)
			}
			if err != nil {
				return nil, err
			}
		}
		models = append(models, model)
	}
	return models, nil
}
