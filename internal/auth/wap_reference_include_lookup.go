package auth

import (
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

type WAPReferenceIncludeLookupSteps struct {
	CacheGet    func(legacy.Text) (any, error)
	CacheInsert func(legacy.Text, legacy.Text, time.Time) error
	// Models owns the exact Application.Get/miss-load/Set or second-hit-Get
	// sequence and must share the same original PM list with the page lifecycle.
	Models      func(legacy.Text) ([]*WAPReferencePageModel, error)
	Now         func() (time.Time, error)
	Int64Text   func(int64) (legacy.Text, error)
	ModelText   func(*WAPReferencePageModel, string) (legacy.Text, error)
	ModelNumber func(*WAPReferencePageModel, string) (int64, error)
}

func referenceIncludeEqual(left, right legacy.Text) bool {
	return (left == nil) == (right == nil) && slices.Equal(left, right)
}

func referenceIncludeModelText(model *WAPReferencePageModel, name string, p WAPReferenceIncludeLookupSteps) legacy.Text {
	if model == nil {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	if p.ModelText != nil {
		return referenceIncludeMust(p.ModelText(model, name))
	}
	switch name {
	case "pageName":
		return model.PageName
	case "ver":
		return model.Ver
	default:
		return model.HTMLCode
	}
}

// LookupWAPReferenceInclude is source GetTopDownCenterInclude. Cache keys are
// raw and case-sensitive; only the model pageName is trimmed. Misses are not
// cached, and the first matching row wins regardless of its HTMLCode content.
func LookupWAPReferenceInclude(file, ver, site legacy.Text, typeID int64, p WAPReferenceIncludeLookupSteps) (result legacy.Text, err error) {
	defer referenceIncludeRecover(&result, &err)
	toText := p.Int64Text
	if toText == nil {
		toText = legacy.FormatCLRMembershipInt64ZhCN
	}
	number := referenceIncludeMust(toText(typeID))
	x := legacy.TextFromString
	key := concatWAPGateText(x("PageWap.Include."), site, x("."), ver, x("."), number, x("."), file)
	referenceIncludeNeed(p.CacheGet != nil, "HttpRuntime.Cache.Get")
	cached := referenceIncludeMust(p.CacheGet(key))
	if value, ok := cached.(legacy.Text); ok && value != nil {
		return value, nil
	}
	referenceIncludeNeed(p.Models != nil, "Application PM list")
	models := referenceIncludeMust(p.Models(site))
	for n := 0; models != nil && n < len(models); n++ {
		name := referenceIncludeModelText(models[n], "pageName", p)
		if name == nil {
			return nil, legacy.ErrCLRNullString
		}
		if !referenceIncludeEqual(name.Trim(), file) {
			continue
		}
		version := referenceIncludeModelText(models[n], "ver", p)
		if !referenceIncludeEqual(version, ver) {
			continue
		}
		if models[n] == nil {
			return nil, legacy.ErrCLRNullString
		}
		modelType := models[n].TypeID
		if p.ModelNumber != nil {
			modelType = referenceIncludeMust(p.ModelNumber(models[n], "typeid"))
		}
		if modelType != typeID {
			continue
		}
		value := referenceIncludeModelText(models[n], "HTMLCode", p)
		referenceIncludeNeed(p.Now != nil, "DateTime.Now")
		now := referenceIncludeMust(p.Now())
		expires := now.Add(5 * time.Minute)
		if now.Year() < 1 || now.Year() > 9999 || expires.Year() < 1 || expires.Year() > 9999 {
			return nil, legacy.ErrLegacyDateRange
		}
		referenceIncludeNeed(p.CacheInsert != nil, "HttpRuntime.Cache.Insert")
		referenceIncludeMust(true, p.CacheInsert(key, value, expires))
		return value, nil
	}
	return legacy.Text{}, nil
}
