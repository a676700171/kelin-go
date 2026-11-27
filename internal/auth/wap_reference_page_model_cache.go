package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPReferencePageModelCacheSteps struct {
	ApplicationGet func(legacy.Text) (any, error)
	ApplicationSet func(legacy.Text, any) error
	Instance       func() (legacy.Text, error)
	NewBLL         func(legacy.Text) (any, error)
	GetList        func(any, legacy.Text) ([]*WAPReferencePageModel, error)
}

// The layout/include query is ordered; the earlier bbs/view wrapper's query is
// not. Both share Application[PM+site], so this must not sort a cached list.
func LoadWAPReferencePageModels(site legacy.Text, p WAPReferencePageModelCacheSteps) (models []*WAPReferencePageModel, err error) {
	defer referencePageModeRecover(&err)
	x := legacy.TextFromString
	key := concatWAPGateText(x("PM"), site)
	referencePageModeNeed(p.ApplicationGet != nil, "Application.Get")
	first := referencePageModeMust(p.ApplicationGet(key))
	if wapNullModelReference(first) {
		referencePageModeNeed(p.Instance != nil, "WapTool._InstanceName")
		instance := referencePageModeMust(p.Instance())
		referencePageModeNeed(p.NewBLL != nil, "new wap_PageModel_BLL")
		owner := referencePageModeMust(p.NewBLL(instance))
		number := referencePageModeMust(legacy.ParseCLRInt64ZhCN(site))
		where := referencePageModeMust(legacy.ConcatCLRVisitBoxesZhCN([]any{x("siteid="), number, x(" and ishidden=1 and issystem= 0 order by rank asc")}))
		referencePageModeNeed(p.GetList != nil, "wap_PageModel.GetListVo")
		models = referencePageModeMust(p.GetList(owner, where))
		referencePageModeNeed(p.ApplicationSet != nil, "Application.Set")
		var value any
		if models != nil {
			value = models
		}
		referencePageModeMust(true, p.ApplicationSet(key, value))
		return models, nil
	}
	second := referencePageModeMust(p.ApplicationGet(key))
	if wapNullModelReference(second) {
		return nil, nil
	}
	models, ok := second.([]*WAPReferencePageModel)
	if !ok {
		return nil, fmt.Errorf("%w: Application PM list cast", ErrWAPReferencePageModePending)
	}
	return models, nil
}
