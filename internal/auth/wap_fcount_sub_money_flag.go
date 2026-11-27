package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPFcountSubMoneyFlagPending = errors.New("original getFcountSubMoneyFlag reached dependency is pending")

type WAPFcountSubMoneyFlagSteps struct {
	ParseInt64     func(legacy.Text) (int64, error)
	Int64Text      func(int64) (legacy.Text, error)
	ObservedConcat func(legacy.Text) error
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
}

func wapFcountSubMoneyFlagPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPFcountSubMoneyFlagPending, stage)
}

func GetWAPFcountSubMoneyFlag(site, user, ip legacy.Text, p WAPFcountSubMoneyFlagSteps) (legacy.Text, error) {
	if p.ParseInt64 == nil {
		return nil, wapFcountSubMoneyFlagPending("Int64.Parse site")
	}
	siteNumber, err := p.ParseInt64(site)
	if err != nil {
		return nil, err
	}
	userNumber, err := p.ParseInt64(user)
	if err != nil {
		return nil, err
	}
	// Both values are parsed/boxed before object-array Concat formats either.
	if p.Int64Text == nil {
		return nil, wapFcountSubMoneyFlagPending("boxed Int64.ToString site")
	}
	siteText, err := p.Int64Text(siteNumber)
	if err != nil {
		return nil, err
	}
	userText, err := p.Int64Text(userNumber)
	if err != nil {
		return nil, err
	}
	sql := concatWAPGateText(legacy.TextFromString("select SubMoneyFlag from fcount where fip='"), ip,
		legacy.TextFromString("' and fuserid="), siteText, legacy.TextFromString(" and userid="), userText)
	if p.ObservedConcat != nil {
		if err := p.ObservedConcat(sql); err != nil {
			return nil, err
		}
	}
	if p.Connection == nil {
		return nil, wapFcountSubMoneyFlagPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return nil, err
	}
	if p.ExecuteDataset == nil {
		return nil, wapFcountSubMoneyFlagPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, sql)
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(data) {
		return legacy.Text{}, nil
	}
	getRows := func() (any, error) {
		if p.Tables == nil {
			return nil, wapFcountSubMoneyFlagPending("DataSet.Tables")
		}
		tables, err := p.Tables(data)
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(tables) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Table == nil {
			return nil, wapFcountSubMoneyFlagPending("DataTableCollection[0]")
		}
		table, err := p.Table(tables, 0)
		if err != nil {
			return nil, err
		}
		if wapNullModelReference(table) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Rows == nil {
			return nil, wapFcountSubMoneyFlagPending("DataTable.Rows")
		}
		return p.Rows(table)
	}
	rows, err := getRows()
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(rows) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Count == nil {
		return nil, wapFcountSubMoneyFlagPending("DataRowCollection.Count")
	}
	count, err := p.Count(rows)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return legacy.Text{}, nil
	}
	rows, err = getRows()
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(rows) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Row == nil {
		return nil, wapFcountSubMoneyFlagPending("DataRowCollection[0]")
	}
	row, err := p.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(row) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Cell == nil {
		return nil, wapFcountSubMoneyFlagPending("DataRow[SubMoneyFlag]")
	}
	cell, err := p.Cell(row, legacy.TextFromString("SubMoneyFlag"))
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(cell) {
		return nil, legacy.ErrCLRNullString
	}
	if p.ToString == nil {
		return nil, wapFcountSubMoneyFlagPending("Object.ToString")
	}
	return p.ToString(cell)
}
