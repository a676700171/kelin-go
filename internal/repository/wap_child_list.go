package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapChildListColumns = "a.classid,a.classname,a.typeid,a.siterowremark,a.ishidden,a.smallimg,a.`rank`,a.typename,a.typepath"
const wapChildListQuery = "SELECT " + wapChildListColumns + " FROM (" + classInfoView + ") AS a WHERE a.userid=? AND a.childid=? ORDER BY a.`rank` ASC"

var ErrWAPChildRankTie = errors.New("original child-list rank tie requires a verified ordering adapter")

// GetWAPChildList is the nine-column GetChildList projection, not GetModel.
// No rows means a null list, which controls homepage module navigation.
func (r Users) GetWAPChildList(ctx context.Context, site, column int64) ([]*auth.WAPClassModel, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, wapChildListQuery, site, column)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var data [][9]sql.NullString
	for rows.Next() {
		var cells [9]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		data = append(data, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// ExecuteDataset finishes loading the entire result before any model setter.
	// A late query failure must outrank an earlier cell-conversion failure.
	var result []*auth.WAPClassModel
	for _, cells := range data {
		var values [9]legacy.Text
		for i := range cells {
			values[i] = legacy.TextFromString(cells[i].String)
		}
		model, err := decodeWAPChildRow(values, nil)
		if err != nil {
			return nil, err
		}
		result = append(result, model)
	}
	for i := 1; i < len(result); i++ {
		previous, current := data[i-1][6], data[i][6]
		if previous.Valid == current.Valid && (!previous.Valid || result[i-1].Rank == result[i].Rank) {
			// SQL Server and MySQL need not choose the same order within rank ties.
			// Do not invent an id tie-breaker or return a partial homepage list.
			return nil, ErrWAPChildRankTie
		}
	}
	return result, nil
}

func decodeWAPChildRow(cells [9]legacy.Text, observe func(string, legacy.Text)) (*auth.WAPClassModel, error) {
	model := auth.NewWAPClassModel()
	fields := []struct {
		name     string
		number   *int64
		text     *legacy.Text
		required bool
	}{
		{name: "classid", number: &model.ClassID, required: true},
		{name: "classname", text: &model.Name},
		{name: "typeid", number: &model.TypeID},
		{name: "siterowremark", text: &model.RowRemark},
		{name: "ishidden", number: &model.IsHidden},
		{name: "smallimg", text: &model.SmallImg},
		{name: "rank", number: &model.Rank},
		{name: "typeName", text: &model.TypeName},
		{name: "typePath", text: &model.TypePath},
	}
	for i, field := range fields {
		if field.number != nil {
			if len(cells[i]) == 0 && !field.required {
				continue
			}
			value, err := legacy.ParseInt64(cells[i].String())
			if err != nil {
				return nil, &ClassInfoColumnError{Column: field.name, Cause: err}
			}
			*field.number = value
			if observe != nil {
				observe(field.name, legacy.TextFromString(strconv.FormatInt(value, 10)))
			}
		} else {
			*field.text = slices.Clone(cells[i])
			if observe != nil {
				observe(field.name, *field.text)
			}
		}
	}
	return model, nil
}
