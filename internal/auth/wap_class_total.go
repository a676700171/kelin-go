package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPClassTotalPending = errors.New("original WapTool.setTotal dependency is pending")

type WAPClassTotalSteps struct {
	InstanceName func() (legacy.Text, error)
	NewDAL       func(legacy.Text) (any, error)
	ParseInt64   func(legacy.Text) (int64, error)
	SetTotal     func(any, int64, int64, int64) error
}

// setTotal constructs a fresh class_DAL before parsing either argument.
func SetWAPClassTotal(site, column legacy.Text, total int64, p WAPClassTotalSteps) error {
	if p.InstanceName == nil {
		return fmt.Errorf("%w: WapTool._InstanceName", ErrWAPClassTotalPending)
	}
	instance, err := p.InstanceName()
	if err != nil {
		return err
	}
	if p.NewDAL == nil {
		return fmt.Errorf("%w: class_DAL constructor", ErrWAPClassTotalPending)
	}
	dal, err := p.NewDAL(instance)
	if err != nil {
		return err
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	siteID, err := parse(site)
	if err != nil {
		return err
	}
	classID, err := parse(column)
	if err != nil {
		return err
	}
	if wapNullModelReference(dal) {
		return legacy.ErrCLRNullString
	}
	if p.SetTotal == nil {
		return fmt.Errorf("%w: saved class_DAL.setTotal", ErrWAPClassTotalPending)
	}
	return p.SetTotal(dal, siteID, classID, total)
}

const WAPClassTotalSQL = "update class set total=@total where userid=@siteid and classid=@classid"

type WAPClassTotalParameter struct {
	Name      legacy.Text
	SQLDbType int32
	Value     int64
}

type WAPClassTotalDALSteps struct {
	ExecuteNonQuery func(any, int32, legacy.Text, []*WAPClassTotalParameter) (int64, error)
}

// The original void DAL discards ExecuteNonQuery's affected-row result.
func ExecuteWAPClassTotalDAL(connection any, site, column, total int64, p WAPClassTotalDALSteps) error {
	parameters := []*WAPClassTotalParameter{
		{Name: legacy.TextFromString("@total"), SQLDbType: 0, Value: total},
		{Name: legacy.TextFromString("@siteid"), SQLDbType: 0, Value: site},
		{Name: legacy.TextFromString("@classid"), SQLDbType: 0, Value: column},
	}
	if p.ExecuteNonQuery == nil {
		return fmt.Errorf("%w: DbHelperSQL.ExecuteNonQuery", ErrWAPClassTotalPending)
	}
	_, err := p.ExecuteNonQuery(connection, 1, legacy.TextFromString(WAPClassTotalSQL), parameters)
	return err
}
