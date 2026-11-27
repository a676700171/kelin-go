package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

type WAPReferenceAncestorParameter struct {
	Name  legacy.Text
	Type  int32
	Value int64
}

type WAPReferenceAncestorSteps struct {
	NewParameter   func(legacy.Text, int32) (*WAPReferenceAncestorParameter, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
}

func (r *WAPCacheRuntime) ReferenceClassAncestorSteps(ctx context.Context) WAPReferenceAncestorSteps {
	return WAPReferenceAncestorSteps{
		Formatting: WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return r.ConnectionHandle() },
		ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error) {
			reader, ok := owner.(interface {
				QueryWAPReferenceAncestors(context.Context, int32, legacy.Text, []*WAPReferenceAncestorParameter) (*WAPCounterDataset, error)
			})
			if !ok {
				return nil, ErrWAPReferencePageModePending
			}
			return reader.QueryWAPReferenceAncestors(ctx, command, source, parameters)
		},
	}
}

// Source count1 returns only the supplied parent. Higher counts query the
// parent's ancestors, excluding that initial parent; class is unused.
func GetWAPReferenceClassAncestors(site legacy.Text, count int32, class, parent legacy.Text, p WAPReferenceAncestorSteps) (result legacy.Text, err error) {
	defer referencePageModeRecover(&err)
	x := legacy.TextFromString
	if count == 1 {
		return concatWAPGateText(parent, x(";")), nil
	}
	result = x("")
	current := parent
	count--
	for i := int32(0); i < count; i++ {
		parameters := make([]*WAPReferenceAncestorParameter, 2)
		for j, item := range []struct {
			name  string
			value legacy.Text
		}{{"@siteid", site}, {"@classid", current}} {
			var parameter *WAPReferenceAncestorParameter
			if p.NewParameter != nil {
				parameter = referencePageModeMust(p.NewParameter(x(item.name), 0))
			} else {
				parameter = &WAPReferenceAncestorParameter{Name: x(item.name), Type: 0}
			}
			value := referencePageModeMust(legacy.ParseCLRInt64ZhCN(item.value))
			if parameter == nil {
				return nil, legacy.ErrCLRNullString
			}
			parameter.Value = value
			parameters[j] = parameter
		}
		referencePageModeNeed(p.Connection != nil, "WapTool._ConnStr")
		owner := referencePageModeMust(p.Connection())
		referencePageModeNeed(p.ExecuteDataset != nil, "ancestor ExecuteDataset")
		data := referencePageModeMust(p.ExecuteDataset(owner, 1, x("select top 1 childid from [class] where userid=@siteid and classid=@classid"), parameters))
		if data == nil || referencePageModeMust(wapBBSPreNextRowCount(data, p.Formatting)) == 0 {
			break
		}
		reader := wapBBSPreNextRun{p: WAPBBSPreNextSteps{Formatting: p.Formatting}}
		current = referencePageModeMust(reader.cell(data, "childid"))
		result = concatWAPGateText(result, current, x(";"))
		if textEqual(current, "0") {
			break
		}
	}
	return result, nil
}
