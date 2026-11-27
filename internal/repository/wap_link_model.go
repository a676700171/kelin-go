package repository

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkModelSQL = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi` FROM `wap_link` WHERE `id`=? LIMIT 1"

var linkModelColumns = []string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi"}

func (b *WAPLinkBLL) GetModel(ctx context.Context, id int64) (*auth.WAPLinkModel, error) {
	return b.GetModelWithOptions(ctx, id, auth.WAPLinkModelDatasetSteps(auth.WAPCounterFormattingZhCN()))
}
func (b *WAPLinkBLL) GetModelWithOptions(ctx context.Context, id int64, p auth.WAPLinkModelMapperSteps) (*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.NewModel == nil {
		return nil, linkStoragePending("GetModel constructor")
	}
	model, err := p.NewModel()
	if err != nil {
		return nil, err
	}
	data, err := b.connection.QueryWAPLinkModel(ctx, id)
	if err != nil {
		return nil, err
	}
	return auth.MapWAPLinkModelDataset(model, data, p)
}

// The saved DAL reads only the original17 base columns with an id-only TOP1.
// No List view/class/daily joins, hidden coalescing or site filter is added.
func (c *WAPBLLConnection) QueryWAPLinkModel(ctx context.Context, id int64) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, linkStoragePending("GetModel saved command pool")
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
	rows, err := conn.QueryContext(ctx, linkModelSQL, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, linkModelColumns) {
		return nil, linkStoragePending("GetModel original17 projection")
	}
	var raw [][]sql.NullString
	for rows.Next() {
		cells, targets := make([]sql.NullString, 17), make([]any, 17)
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
	var result []*auth.WAPCounterRow
	for _, cells := range raw {
		row := &auth.WAPCounterRow{Cells: make(map[string]any, 17)}
		for i, name := range names {
			cell, err := linkListCell(name, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}
