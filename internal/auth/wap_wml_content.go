package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPWMLContentPending = errors.New("original four-argument GetWMLContent dependency is pending")

type WAPWMLContentModel struct {
	ID, UserID, ClassID int64
	Content, Content2   legacy.Text
}

type WAPWMLContentList struct{ Values []*WAPWMLContentModel }

type WAPWMLContentSteps struct {
	IsNumeric func(legacy.Text) (bool, error)
	NewBLL    func(legacy.Text) (any, error)
	List      func(any, legacy.Text) (*WAPWMLContentList, error)
}

func wmlContentNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPWMLContentPending, stage)})
	}
}

// This exact-key clear is not ClearData's cultural substring removal.
// Static initialization stays outside the original method's catch.
func (r *WAPCacheRuntime) ClearWMLContent(key legacy.Text) error {
	if err := r.Ensure(); err != nil {
		return err
	}
	if textEqual(key, "0") {
		_ = r.WML.Load().Clear()
	} else {
		_, _ = r.WML.Load().Remove(key)
	}
	return nil
}

func (r *WAPCacheRuntime) GetWMLContent(ver, id, sid, site legacy.Text, p WAPWMLContentSteps) (out legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	x := legacy.TextFromString
	wmlContentNeed(p.IsNumeric != nil, "IsNumeric")
	if !wapBookActionMust(p.IsNumeric(id)) || !wapBookActionMust(p.IsNumeric(site)) {
		return x(""), nil
	}
	siteID := wapBookActionMust(legacy.ParseCLRInt64ZhCN(site))
	value, _, err := r.WML.Load().TryGet(site)
	if err != nil {
		return nil, err
	}
	if value == nil {
		instance := wapBookActionMust(r.InstanceName())
		wmlContentNeed(p.NewBLL != nil, "wap_wml_BLL constructor")
		owner := wapBookActionMust(p.NewBLL(instance))
		condition := x(" ischeck=0 and (userid=1000 or userid=" + strconv.FormatInt(siteID, 10) + ")")
		if wapNullModelReference(owner) {
			return nil, legacy.ErrCLRNullString
		}
		wmlContentNeed(p.List != nil, "wap_wml_BLL.GetListVo")
		value = wapBookActionMust(p.List(owner, condition))
		if err := r.ClearWMLContent(site); err != nil {
			return nil, err
		}
		if err := r.WML.Load().Add(site, value); err != nil {
			return nil, err
		}
	}
	if value != nil {
		for i := 0; i < len(value.Values); i++ {
			if value.Values[i] == nil {
				return nil, legacy.ErrCLRNullString
			}
			if textEqual(id, strconv.FormatInt(value.Values[i].ID, 10)) && !textEqual(ver, "1") {
				return value.Values[i].Content2, nil
			}
			if textEqual(id, strconv.FormatInt(value.Values[i].ID, 10)) {
				return value.Values[i].Content, nil
			}
		}
	}
	return x(""), nil
}
