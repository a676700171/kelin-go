package repository

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func planWAPLinkAdminListPage(source legacy.Text, params []*auth.WAPLinkListParameter) (wapLinkListPlan, error) {
	return planWAPLinkAdminListPageForScope(source, params, planLinkAdminListPredicate)
}

func planWAPLinkAdminList00Page(source legacy.Text, params []*auth.WAPLinkListParameter) (wapLinkListPlan, error) {
	return planWAPLinkAdminListPageForScope(source, params, planLinkAdminList00Predicate)
}

func planWAPLinkAdminListPageForScope(source legacy.Text, params []*auth.WAPLinkListParameter, planPredicate func(legacy.Text) (linkListPredicate, error)) (wapLinkListPlan, error) {
	var zero wapLinkListPlan
	if !slices.Equal(source, legacy.TextFromString(auth.WAPLinkListPageCommand)) || len(params) != 10 {
		return zero, linkListStoragePending("Admin 10-parameter Text command")
	}
	names := [10]string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := [10]int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	want := [4]string{"wap_link_view", "*", "id", ""}
	var numbers [3]int32
	var where legacy.Text
	for i, p := range params {
		if p == nil || !slices.Equal(p.Name, legacy.TextFromString(names[i])) || p.Type != types[i] {
			return zero, linkListStoragePending("Admin parameter metadata " + names[i])
		}
		switch i {
		case 0, 1, 2, 3:
			raw, ok := p.Value.(legacy.Text)
			if !ok || raw == nil {
				return zero, linkListStoragePending("Admin null/non-string VarChar " + names[i])
			}
			converted, err := legacy.SQLVarCharCP936(raw)
			if err != nil {
				return zero, err
			}
			if !slices.Equal(converted, legacy.TextFromString(want[i])) {
				return zero, linkListStoragePending("Admin fixed VarChar " + names[i])
			}
		case 4, 5, 6:
			n, err := linkListIntParameter(names[i], p.Value)
			if err != nil {
				return zero, err
			}
			numbers[i-4] = n
		case 7, 8:
			n, ok := p.Value.(*auth.WAPCounterInt32)
			if !ok || n == nil || i == 7 && n.Value != 0 || i == 8 && n.Value != 1 {
				return zero, linkListStoragePending("Admin recount/direction box")
			}
		case 9:
			raw, ok := p.Value.(legacy.Text)
			if !ok || raw == nil {
				return zero, linkListStoragePending("Admin null where binding")
			}
			wire, err := legacy.EncodeSQLVarCharCP936(raw)
			if err != nil {
				return zero, err
			}
			if len(wire) > 1000 {
				return zero, linkListStoragePending("Admin procedure varchar(1000) truncation")
			}
			where, err = legacy.DecodeBytes(wire, "cp936")
			if err != nil {
				return zero, err
			}
		}
	}
	first, last, err := linkListWindow(numbers[0], numbers[1], numbers[2])
	if err != nil {
		return zero, err
	}
	predicate, err := planPredicate(where)
	if err != nil {
		return zero, err
	}
	forward, reverse, err := linkListOrders(legacy.TextFromString("id"))
	if err != nil {
		return zero, err
	}
	base := "SELECT " + linkListProjection() + " FROM (" + linkListViewSQL() + ") AS `wap_link_view` WHERE " + predicate.clause + " ORDER BY " + forward
	if predicate.search != nil {
		if first == 0 || last == 0 {
			base += " LIMIT 0"
		}
		return wapLinkListPlan{query: base, args: predicate.args, first: first, last: last, search: predicate.search}, nil
	}
	inner := base + " LIMIT " + strconv.FormatInt(int64(first), 10)
	middle := "SELECT * FROM (" + inner + ") AS `link_first` ORDER BY " + reverse + " LIMIT " + strconv.FormatInt(int64(last), 10)
	return wapLinkListPlan{query: "SELECT * FROM (" + middle + ") AS `link_last` ORDER BY " + forward, args: predicate.args, first: first, last: last}, nil
}
