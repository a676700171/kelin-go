package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPIDNamePending = errors.New("original GetIDName/class-admin dependency is pending")

// CLR string equality distinguishes null from empty, including the 00/01
// site/user comparisons and 02's two != empty tests.
func wapIDNameEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func GetWAPIDName(site, user, manager, lang legacy.Text, isClassAdmin func(legacy.Text, legacy.Text) (bool, error)) (legacy.Text, error) {
	t := legacy.TextFromString
	var title string
	switch {
	case textEqual(manager, "01"):
		if wapIDNameEqual(site, user) {
			title = "\u7ad9\u957f|\u7ad9\u9577|Webmaster"
		} else {
			title = "\u526f\u7ad9\u957f|\u526f\u7ad9\u9577|Webmaster"
		}
	case textEqual(manager, "00"):
		if wapIDNameEqual(site, user) {
			title = "\u8d85\u7ea7\u7ba1\u7406\u5458|\u8d85\u7d1a\u7ba1\u7406\u54e1|Super Admin"
		} else {
			title = "\u526f\u8d85\u7ea7\u7ba1\u7406\u5458|\u526f\u8d85\u7d1a\u7ba1\u7406\u54e1|Super Admin"
		}
	case textEqual(manager, "03"):
		title = "\u603b\u7f16\u8f91|\u7e3d\u7de8\u8f2f|Editor In Chief"
	case textEqual(manager, "04"):
		title = "\u603b\u7248\u4e3b|\u7e3d\u7248\u4e3b|Super Moderator"
	case textEqual(manager, "02"):
		ordinary, err := GetWAPLang(t("\u666e\u901a|\u666e\u901a|Normal"), lang)
		if err != nil {
			return nil, err
		}
		if !textEqual(user, "") && !textEqual(site, "") {
			if isClassAdmin == nil {
				return nil, fmt.Errorf("%w: isClassAdmin", ErrWAPIDNamePending)
			}
			allowed, err := isClassAdmin(site, user)
			if err != nil {
				return nil, err
			}
			if allowed {
				return GetWAPLang(t("\u680f\u76ee\u7ba1\u7406\u5458(\u7248\u4e3b)|\u6b04\u76ee\u7ba1\u7406\u54e1(\u7248\u4e3b)|Column Master"), lang)
			}
		}
		return ordinary, nil
	default:
		return legacy.Text{}, nil
	}
	return GetWAPLang(t(title), lang)
}

type WAPClassAdminSteps struct {
	IsNumeric      func(legacy.Text) (bool, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCounterDataset, error)
	Dataset        WAPCounterMapperSteps
}

func IsWAPClassAdmin(site, user legacy.Text, p WAPClassAdminSteps) (result bool, err error) {
	defer wapBookActionRecover(&err)
	need := func(ok bool, stage string) {
		if !ok {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPIDNamePending, stage)})
		}
	}
	reference := func(value any) {
		if wapNullModelReference(value) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(numeric(user)) {
		return false, nil
	}
	need(p.Connection != nil, "saved WapTool._ConnStr")
	owner := wapBookActionMust(p.Connection())
	t := legacy.TextFromString
	sql := concatWAPGateText(t("select top 1 classid from [class] where userid="), site, t(" and adminusername is not null and adminusername<>'' and  '|'+adminusername+'|' like '%|"), user, t("|%'"))
	need(p.ExecuteDataset != nil, "DbHelperSQL.ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, sql))
	if data == nil {
		return false, nil
	}
	need(p.Dataset.Tables != nil, "DataSet.Tables")
	tables := wapBookActionMust(p.Dataset.Tables(data))
	reference(tables)
	need(p.Dataset.Table != nil, "Tables[0]")
	table := wapBookActionMust(p.Dataset.Table(tables, 0))
	reference(table)
	need(p.Dataset.Rows != nil, "DataTable.Rows")
	rows := wapBookActionMust(p.Dataset.Rows(table))
	reference(rows)
	need(p.Dataset.Count != nil, "Rows.Count")
	return wapBookActionMust(p.Dataset.Count(rows)) > 0, nil
}
