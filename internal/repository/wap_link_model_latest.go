package repository

import (
	"context"
	"database/sql"
	"slices"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkLatestModelSQL = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi`,`book_img`,`book_file`,`redirectURL` FROM `wap_link` WHERE `id`=? LIMIT 1"

var linkLatestModelColumns = []string{
	"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date",
	"book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi", "book_img", "book_file", "redirectURL",
}

// GetLatestModel reads the original 17 model columns and the three additional
// latest-reference display fields in one saved-pool query. Authorization and
// site/class matching remain the caller's responsibility, as with GetModel.
func (b *WAPLinkBLL) GetLatestModel(ctx context.Context, id int64) (*auth.WAPLinkModel, error) {
	return b.GetLatestModelWithOptions(ctx, id, auth.WAPLinkModelDatasetSteps(auth.WAPCounterFormattingZhCN()))
}

func (b *WAPLinkBLL) GetLatestModelWithOptions(ctx context.Context, id int64, p auth.WAPLinkModelMapperSteps) (*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.NewModel == nil {
		return nil, linkStoragePending("GetLatestModel constructor")
	}
	model, err := p.NewModel()
	if err != nil {
		return nil, err
	}
	data, err := b.connection.QueryWAPLinkLatestModel(ctx, id)
	if err != nil {
		return nil, err
	}
	model, err = auth.MapWAPLinkModelDataset(model, data, p)
	if err != nil || model == nil {
		return model, err
	}
	row := data.Tables.Values[0].Rows.Values[0]
	if row == nil || p.Cell == nil || p.ToString == nil {
		return nil, legacy.ErrCLRNullString
	}
	for _, column := range []string{"book_img", "book_file", "redirectURL"} {
		cell, err := p.Cell(row, column)
		if err != nil {
			return nil, err
		}
		value, err := p.ToString(cell)
		if err != nil {
			return nil, err
		}
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		switch column {
		case "book_img":
			model.Image = value
		case "book_file":
			model.File = value
		case "redirectURL":
			model.RedirectURL = value
		}
	}
	return model, nil
}

func (c *WAPBLLConnection) QueryWAPLinkLatestModel(ctx context.Context, id int64) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, linkStoragePending("GetLatestModel saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if err := guardWAPLinkList(ctx, conn, false); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, linkLatestModelSQL, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, linkLatestModelColumns) {
		return nil, linkStoragePending("GetLatestModel original20 projection")
	}
	var raw [][]sql.NullString
	for rows.Next() {
		cells, targets := make([]sql.NullString, len(names)), make([]any, len(names))
		for i := range cells {
			targets[i] = &cells[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		raw = append(raw, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	result := make([]*auth.WAPCounterRow, 0, len(raw))
	for _, cells := range raw {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			var cell any
			if name == "book_img" || name == "book_file" || name == "redirectURL" {
				cell, err = linkLatestModelTextCell(name, cells[i])
			} else {
				cell, err = linkListCell(name, cells[i])
			}
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}

func linkLatestModelTextCell(column string, value sql.NullString) (any, error) {
	if column != "book_img" && column != "book_file" && column != "redirectURL" {
		return nil, linkStoragePending("GetLatestModel unexpected text column")
	}
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	if !utf8.ValidString(value.String) {
		return nil, linkStoragePending("GetLatestModel UTF16 String materialization")
	}
	return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
}
