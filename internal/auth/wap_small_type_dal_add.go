package auth

import (
	"math"

	"kelin-go/internal/legacy"
)

const WAPSmallTypeAddCommand = "insert into wap2_smallType(siteid,subclassName,maker,rank,systype) values (@siteid,@subclassName,@maker,@rank,@systype);select @@IDENTITY"

type WAPSmallTypeDALAddSteps struct {
	Value         func(*WAPSmallTypeModel, string) (any, error)
	Connection    func() (any, error)
	ExecuteScalar func(any, int32, legacy.Text, []*WAPSmallTypeParameter) (any, error)
	ConvertInt32  func(any) (int32, error)
}

func WAPSmallTypeAdd(model *WAPSmallTypeModel, p WAPSmallTypeDALAddSteps) (int32, error) {
	names := []string{"siteid", "subclassName", "maker", "rank", "systype"}
	types := []int32{0, 12, 0, 0, 12}
	parameters := make([]*WAPSmallTypeParameter, len(names))
	for i, name := range names {
		parameters[i] = &WAPSmallTypeParameter{Name: legacy.TextFromString("@" + name), Type: types[i]}
	}
	value := p.Value
	if value == nil {
		value = func(m *WAPSmallTypeModel, name string) (any, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "siteid":
				return m.SiteID, nil
			case "subclassName":
				return m.SubclassName, nil
			case "maker":
				return m.Maker, nil
			case "rank":
				return m.Rank, nil
			default:
				return m.SysType, nil
			}
		}
	}
	for i, name := range names {
		v, err := value(model, name)
		if err != nil {
			return 0, err
		}
		parameters[i].Value = v
	}
	if p.Connection == nil || p.ExecuteScalar == nil {
		return 0, smallTypeListPending("saved Add scalar command")
	}
	saved, err := p.Connection()
	if err != nil {
		return 0, err
	}
	scalar, err := p.ExecuteScalar(saved, 1, legacy.TextFromString(WAPSmallTypeAddCommand), parameters)
	if err != nil {
		return 0, err
	}
	if scalar == nil {
		return 1, nil
	}
	if p.ConvertInt32 != nil {
		return p.ConvertInt32(scalar)
	}
	// The witnessed identity decimal is integral. Do not truncate an unknown
	// scalar or check the allocator before the original post-commit conversion.
	n, ok := scalar.(int64)
	if !ok {
		return 0, smallTypeListPending("Add nonnull identity scalar conversion domain")
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(n), nil
}
