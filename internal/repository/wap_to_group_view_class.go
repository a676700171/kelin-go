package repository

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var toGroupViewClassWhere = regexp.MustCompile(`^ userid=\s*([+-]?[0-9]+)\s* and allowuser is not null and allowuser<>'' (?: and '\|'\+allowuser\+'\|' like '%\|(-?[0-9]+)\|%')?$`)
var toGroupViewAllowUserASCII = regexp.MustCompile(`^[0-9| -]*$`)

const toGroupViewClassCountCandidatesSQL = "SELECT `classid`,`allowUser` FROM `class` WHERE `userid`=?"
const toGroupViewClassListCandidatesSQL = "SELECT c.classid,c.childid,c.userid,c.classname,c.typeid,c.`position`,c.smallimg,c.siteimg,c.sitelist,c.siterowremark,c.sitedowntip,c.hits,c.articlenum,c.adminusername,c.introduce,c.`rank`,c.creatdate,c.ismodel,c.ishidden,c.password,c.needMoney,c.subMoney,c.allowUser,c.topicID,c.bbsFace,c.bbsType,s.typename,s.typepath,s.`type`,s.remark,c.HangBiaoShi,c.total" + classTreeJoin + " WHERE c.userid=? ORDER BY c.classid DESC,c.HangBiaoShi ASC"

type toGroupViewClassFilter struct {
	site     int64
	identity string
	all      bool
}

type toGroupViewClassListPlan struct {
	filter      toGroupViewClassFilter
	first, last int64
}

func toGroupViewClassStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPToGroupViewClassPending, stage)
}

func planToGroupViewClassWhere(where legacy.Text) (toGroupViewClassFilter, error) {
	var filter toGroupViewClassFilter
	parts := toGroupViewClassWhere.FindStringSubmatch(where.String())
	if parts == nil {
		return filter, toGroupViewClassStoragePending("exact page-owned class WHERE")
	}
	var err error
	filter.site, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return filter, toGroupViewClassStoragePending("raw site SQL BIGINT literal")
	}
	filter.all, filter.identity = parts[2] == "", parts[2]
	if !filter.all {
		n, err := strconv.ParseInt(filter.identity, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != filter.identity {
			return filter, toGroupViewClassStoragePending("canonical parsed identity LIKE literal")
		}
	}
	return filter, nil
}

// Native and owned MySQL verification cover the ASCII identity domain only.
func toGroupViewClassAllowUserCandidate(value string, filter toGroupViewClassFilter) (bool, error) {
	if len(legacy.TextFromString(value)) > 500 || !toGroupViewAllowUserASCII.MatchString(value) {
		return false, toGroupViewClassStoragePending("unproved allowUser NVARCHAR500/LIKE collation")
	}
	if strings.TrimRight(value, " ") == "" {
		return false, nil
	}
	return filter.all || strings.Contains("|"+value+"|", "|"+filter.identity+"|"), nil
}

func planToGroupViewClassList(command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (toGroupViewClassListPlan, error) {
	var plan toGroupViewClassListPlan
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPToGroupViewClassListSQL)) || len(parameters) != 10 {
		return plan, toGroupViewClassStoragePending("Text/ten original procedure parameters")
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, p := range parameters {
		if p == nil || p.Type != types[i] || !slices.Equal(p.Name, legacy.TextFromString(names[i])) {
			return plan, toGroupViewClassStoragePending("original parameter names/types/order")
		}
	}
	for i, want := range []string{"ClassSystypeView", "*", "classid", ""} {
		text, err := smallTypeListVarChar(parameters[i].Value, 255)
		if err != nil || text.String() != want {
			return plan, toGroupViewClassStoragePending("exact view/full projection/classid order/empty stat")
		}
	}
	var numbers [3]int64
	for i := range numbers {
		n, ok := parameters[i+4].Value.(int64)
		if !ok || n < math.MinInt32 || n > math.MaxInt32 {
			return plan, toGroupViewClassStoragePending("boxed Int64 to SQL Int/native-error domain")
		}
		numbers[i] = n
	}
	recount, ok := parameters[7].Value.(int32)
	if !ok || recount != 0 {
		return plan, toGroupViewClassStoragePending("boxed Int32 recount zero")
	}
	direction, ok := parameters[8].Value.(int32)
	if !ok || direction != 1 {
		return plan, toGroupViewClassStoragePending("page-owned boxed Bit descending one")
	}
	where, err := smallTypeListVarChar(parameters[9].Value, 1000)
	if err != nil {
		return plan, toGroupViewClassStoragePending("procedure WHERE VarChar1000/CP936")
	}
	plan.filter, err = planToGroupViewClassWhere(where)
	if err != nil {
		return plan, err
	}
	plan.first = numbers[1] * numbers[2]
	delta := plan.first - numbers[0]
	plan.last = numbers[1]
	if delta > 0 {
		plan.last -= delta
	}
	if plan.first < 0 || plan.first > math.MaxInt32 || delta < math.MinInt32 || delta > math.MaxInt32 || plan.last < 0 || plan.last > math.MaxInt32 {
		return plan, toGroupViewClassStoragePending("SQL Int arithmetic/negative TOP native-error domain")
	}
	return plan, nil
}

// Preserve both TOP windows even when the independently counted class rows exceed the joined view rows.
func toGroupViewClassWindow[T any](ordered []T, first, last int64) []T {
	end := min(int64(len(ordered)), first)
	start := max(int64(0), end-last)
	return ordered[start:end]
}

func (b *WAPClassBLL) ToGroupViewGetListCount(where legacy.Text) (int32, error) {
	return b.ToGroupViewGetListCountControlled(where, auth.WAPToGroupViewClassDALSteps{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (b *WAPClassBLL) ToGroupViewGetListCountControlled(where legacy.Text, p auth.WAPToGroupViewClassDALSteps) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.connection, nil }
	if p.ExecuteScalar == nil {
		p.ExecuteScalar = func(owner any, command int32, source legacy.Text) (any, error) {
			c, ok := owner.(*WAPBLLConnection)
			if !ok {
				return nil, toGroupViewClassStoragePending("saved class count receiver")
			}
			return c.queryToGroupViewClassCount(b.ctx, command, source)
		}
	}
	return auth.WAPToGroupViewClassGetListCount(where, p)
}

func (b *WAPClassBLL) ToGroupViewGetListVo(size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPClassList, error) {
	return b.ToGroupViewGetListVoControlled(size, page, where, fields, order, total, direction, auth.WAPToGroupViewClassDALSteps{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (b *WAPClassBLL) ToGroupViewGetListVoControlled(size, page int64, where, fields, order legacy.Text, total int64, direction int32, p auth.WAPToGroupViewClassDALSteps) (*auth.WAPClassList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.connection, nil }
	if p.ExecuteDataset == nil {
		p.ExecuteDataset = func(owner any, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
			c, ok := owner.(*WAPBLLConnection)
			if !ok {
				return nil, toGroupViewClassStoragePending("saved class list receiver")
			}
			return c.queryToGroupViewClassList(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPToGroupViewClassGetListVo(size, page, where, fields, order, total, direction, p)
}

func (c *WAPBLLConnection) queryToGroupViewClassCount(ctx context.Context, command int32, source legacy.Text) (any, error) {
	return c.queryToGroupViewClassCountCandidate(ctx, command, source)
}

func (c *WAPBLLConnection) queryToGroupViewClassList(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
	return c.queryToGroupViewClassListCandidate(ctx, command, source, parameters)
}
