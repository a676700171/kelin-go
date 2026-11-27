package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapPrivateMessageHelperSteps struct {
	Ensure     func() error
	Connection func() (any, error)
	Query      func(any, legacy.Text) (*auth.WAPCountDataset, error)
	IsNumeric  func(legacy.Text) (bool, error)
	ParseInt64 func(legacy.Text) (int64, error)
	Int64Text  func(int64) (legacy.Text, error)
}

type wapPrivateMessageHelperConnection interface {
	QueryWAPPrivateMessageHelper(context.Context, legacy.Text) (*auth.WAPCountDataset, error)
}

func (f LegacyFlow) privateMessageHelperSteps(ctx context.Context) wapPrivateMessageHelperSteps {
	return wapPrivateMessageHelperSteps{
		Ensure: func() error {
			if f.WAPCache == nil {
				return auth.ErrWAPMessageListAddPending
			}
			return f.WAPCache.Ensure()
		},
		Connection: func() (any, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPMessageListAddPending
			}
			return f.WAPCache.ConnectionHandle()
		},
		Query: func(owner any, source legacy.Text) (*auth.WAPCountDataset, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			connection, ok := owner.(wapPrivateMessageHelperConnection)
			if !ok {
				return nil, auth.ErrWAPMessageListAddPending
			}
			return connection.QueryWAPPrivateMessageHelper(ctx, source)
		},
		IsNumeric: legacy.CLRIsNumericZhCN, ParseInt64: legacy.ParseCLRInt64ZhCN,
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
	}
}

func privateMessageHelperInit(p wapPrivateMessageHelperSteps) error {
	if p.Ensure == nil {
		return auth.ErrWAPMessageListAddPending
	}
	return p.Ensure()
}

func privateMessageHelperOwner(p wapPrivateMessageHelperSteps) (any, error) {
	if p.Connection == nil {
		return nil, auth.ErrWAPMessageListAddPending
	}
	return p.Connection()
}

func privateMessageHelperQuery(p wapPrivateMessageHelperSteps, owner any, source legacy.Text) (*auth.WAPCountDataset, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.Query == nil {
		return nil, auth.ErrWAPMessageListAddPending
	}
	return p.Query(owner, source)
}

func privateMessageHelperParse(p wapPrivateMessageHelperSteps, value legacy.Text) (int64, error) {
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return parse(value)
}

func privateMessageHelperFormat(p wapPrivateMessageHelperSteps, value int64) (legacy.Text, error) {
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return format(value)
}

func privateMessageConcat(values ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, value := range values {
		result = append(result, value...)
	}
	return result
}

func privateMessageHelperRows(data *auth.WAPCountDataset, tableCheck bool) (*auth.WAPCountRows, error) {
	if data == nil {
		return nil, nil
	}
	if data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		if tableCheck {
			return nil, nil
		}
		return nil, &auth.WAPCountDataIndexError{Collection: "tables", Index: 0}
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	return table.Rows, nil
}

func privateMessageHelperCell(row *auth.WAPCountRow, name string) (legacy.Text, error) {
	if row == nil {
		return nil, legacy.ErrCLRNullString
	}
	cell, ok := row.Cells[name]
	if !ok {
		return nil, &auth.WAPCountDataColumnError{Name: legacy.TextFromString(name)}
	}
	// COUNT(id) is SQL Int32; ordinary bigint and nullable string cells use the
	// established CLR boxed-value formatter without changing DBNull to null.
	if number, ok := cell.(*auth.WAPCounterInt32); ok {
		if number == nil {
			return nil, legacy.ErrCLRNullString
		}
		return legacy.FormatCLRMembershipInt64ZhCN(int64(number.Value))
	}
	return auth.WAPCountDatasetSteps(legacy.FormatCLRMembershipInt64ZhCN).ToString(cell)
}

func privateMessageExistUser(site, to legacy.Text, p wapPrivateMessageHelperSteps) (bool, error) {
	if err := privateMessageHelperInit(p); err != nil {
		return false, err
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	ok, err := numeric(to)
	if err != nil || !ok {
		return false, err
	}
	owner, err := privateMessageHelperOwner(p)
	if err != nil {
		return false, err
	}
	s, err := privateMessageHelperParse(p, site)
	if err != nil {
		return false, err
	}
	siteText, err := privateMessageHelperFormat(p, s)
	if err != nil {
		return false, err
	}
	u, err := privateMessageHelperParse(p, to)
	if err != nil {
		return false, err
	}
	userText, err := privateMessageHelperFormat(p, u)
	if err != nil {
		return false, err
	}
	query := privateMessageConcat(legacy.TextFromString("SELECT top 1 userid from [user] where siteid="), siteText, legacy.TextFromString(" and userid="), userText)
	data, err := privateMessageHelperQuery(p, owner, query)
	if err != nil {
		return false, err
	}
	rows, err := privateMessageHelperRows(data, false)
	return rows != nil && len(rows.Values) > 0, err
}

func privateMessageExistNotFriends(site, user, to legacy.Text, p wapPrivateMessageHelperSteps) (bool, error) {
	if err := privateMessageHelperInit(p); err != nil {
		return false, err
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	ok, err := numeric(to)
	if err != nil || !ok {
		return false, err
	}
	owner, err := privateMessageHelperOwner(p)
	if err != nil {
		return false, err
	}
	query := privateMessageConcat(legacy.TextFromString("select top 1 id from wap_friends where friendtype=1 and siteid="), site, legacy.TextFromString(" and userid="), to, legacy.TextFromString(" and frienduserid="), user)
	data, err := privateMessageHelperQuery(p, owner, query)
	if err != nil {
		return false, err
	}
	rows, err := privateMessageHelperRows(data, false)
	return rows != nil && len(rows.Values) > 0, err
}

func privateMessageGetMyAllFriend(site, user legacy.Text, p wapPrivateMessageHelperSteps) (legacy.Text, error) {
	return privateMessageIDList(site, user, false, p)
}

func privateMessageGetAllAdmin(site legacy.Text, p wapPrivateMessageHelperSteps) (legacy.Text, error) {
	return privateMessageIDList(site, nil, true, p)
}

func privateMessageIDList(site, user legacy.Text, admin bool, p wapPrivateMessageHelperSteps) (legacy.Text, error) {
	if err := privateMessageHelperInit(p); err != nil {
		return nil, err
	}
	owner, err := privateMessageHelperOwner(p)
	if err != nil {
		return nil, err
	}
	s, err := privateMessageHelperParse(p, site)
	if err != nil {
		return nil, err
	}
	siteText, err := privateMessageHelperFormat(p, s)
	if err != nil {
		return nil, err
	}
	name := "adminusername"
	query := privateMessageConcat(legacy.TextFromString("select adminusername from [class] where adminusername<>'' and adminusername is not null and userid="), siteText)
	if !admin {
		name = "frienduserid"
		u, err := privateMessageHelperParse(p, user)
		if err != nil {
			return nil, err
		}
		userText, err := privateMessageHelperFormat(p, u)
		if err != nil {
			return nil, err
		}
		query = privateMessageConcat(legacy.TextFromString("select frienduserid from wap_friends where siteid="), siteText, legacy.TextFromString(" and userid="), userText, legacy.TextFromString(" and friendtype=0"))
	}
	data, err := privateMessageHelperQuery(p, owner, query)
	if err != nil {
		return nil, err
	}
	rows, err := privateMessageHelperRows(data, true)
	if err != nil {
		return nil, err
	}
	result := legacy.Text{}
	if rows != nil {
		for _, row := range rows.Values {
			text, err := privateMessageHelperCell(row, name)
			if err != nil {
				return nil, err
			}
			result = privateMessageConcat(result, text, legacy.TextFromString("."))
		}
	}
	if admin {
		result = result.Replace("|", ".")
	}
	return result, nil
}

func privateMessageCheckSendMSGCount(site, user legacy.Text, p wapPrivateMessageHelperSteps) (int64, error) {
	if err := privateMessageHelperInit(p); err != nil {
		return 0, err
	}
	owner, err := privateMessageHelperOwner(p)
	if err != nil {
		return 0, err
	}
	s, err := privateMessageHelperParse(p, site)
	if err != nil {
		return 0, err
	}
	siteText, err := privateMessageHelperFormat(p, s)
	if err != nil {
		return 0, err
	}
	u, err := privateMessageHelperParse(p, user)
	if err != nil {
		return 0, err
	}
	userText, err := privateMessageHelperFormat(p, u)
	if err != nil {
		return 0, err
	}
	query := privateMessageConcat(legacy.TextFromString("select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) < 1) and siteid="), siteText, legacy.TextFromString(" and userid="), userText, legacy.TextFromString(" and isnew=1"))
	data, err := privateMessageHelperQuery(p, owner, query)
	if err != nil {
		return 0, err
	}
	rows, err := privateMessageHelperRows(data, false)
	if err != nil || rows == nil || len(rows.Values) == 0 {
		return 0, err
	}
	text, err := privateMessageHelperCell(rows.Values[0], "n")
	if err != nil {
		return 0, err
	}
	return privateMessageHelperParse(p, text)
}
