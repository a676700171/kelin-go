package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Reference sys_ad_show_DAL.GetListVo, not the retained TOP 1 forum-ad lookup.
// Site filtering stays in SQL; systype uses the established source CI_AS key.
func (b *WAPAdShowBLL) GetReferenceBookListTitleRules(where legacy.Text) ([]*auth.WAPAdShowModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return nil, adShowPending("reference title saved DAL provider")
	}
	conn, err := c.CommandDB.Conn(b.ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(b.ctx, 120*time.Second)
	defer cancel()
	site, err := referenceBookListTitleSite(where)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, "SELECT * FROM `sys_ad_show` WHERE `siteid`=?", site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result []*auth.WAPAdShowModel
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		get := func(name string) (sql.NullString, error) {
			index := -1
			for i, column := range columns {
				if strings.EqualFold(column, name) {
					if index >= 0 {
						return sql.NullString{}, adShowPending("reference title ambiguous column " + name)
					}
					index = i
				}
			}
			if index < 0 {
				return sql.NullString{}, adShowPending("reference title missing column " + name)
			}
			return cells[index], nil
		}
		typ, err := get("systype")
		if err != nil {
			return nil, err
		}
		if !typ.Valid {
			continue
		}
		key, err := adShowTypeKey(typ.String)
		if err != nil {
			return nil, err
		}
		if key != "charreplace" {
			continue
		}
		model, err := mapReferenceBookListTitleRule(get)
		if err != nil {
			return nil, err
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

func referenceBookListTitleSite(where legacy.Text) (int64, error) {
	if where == nil {
		return 0, adShowPending("reference title condition")
	}
	value, ok := strings.CutPrefix(where.String(), " systype='charReplace' and  siteid=")
	if !ok {
		return 0, adShowPending("reference title predicate")
	}
	site, err := strconv.ParseInt(value, 10, 64)
	if err != nil || strconv.FormatInt(site, 10) != value {
		return 0, adShowPending("reference title canonical site literal")
	}
	return site, nil
}

func mapReferenceBookListTitleRule(get func(string) (sql.NullString, error)) (*auth.WAPAdShowModel, error) {
	m := auth.NewWAPAdShowModel()
	for _, f := range []struct {
		name string
		text *legacy.Text
		num  *int64
	}{
		{"id", nil, &m.ID}, {"siteid", nil, &m.SiteID}, {"systype", &m.SysType, nil},
		{"secondShowTop", &m.SecondShowTop, nil}, {"secondShowDown", &m.SecondShowDown, nil},
		{"threeShowTop", &m.ThreeShowTop, nil}, {"threeShowDown", &m.ThreeShowDown, nil},
		{"makerid", nil, &m.MakerID},
	} {
		v, err := get(f.name)
		if err != nil {
			return nil, err
		}
		// DataRow DBNull.ToString() is the empty string, not a null string.
		text := v.String
		if !v.Valid {
			text = ""
		}
		if f.text != nil {
			if !utf8.ValidString(text) {
				return nil, adShowPending("reference title UTF-16 mapping")
			}
			*f.text = legacy.TextFromString(text)
			continue
		}
		if f.name == "makerid" && text == "" {
			continue
		}
		if f.name == "makerid" {
			v, err = get(f.name)
			if err != nil {
				return nil, err
			}
			text = v.String
			if !v.Valid {
				text = ""
			}
		}
		n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
		if err != nil {
			return nil, err
		}
		*f.num = n
	}
	return m, nil
}
