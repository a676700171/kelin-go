package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

// SerializeWAPReferenceClassListJSON matches the selected package's Newtonsoft
// 4.0.5 defaults and original class_Model property order, not Go struct order.
func SerializeWAPReferenceClassListJSON(rows *WAPClassList) (legacy.Text, error) {
	return serializeWAPReferenceClassListJSON(rows, func(model *WAPClassModel) (legacy.CLRDateTimeValue, error) {
		// GetChildList's constructor and SQL DateTime values are Unspecified.
		return legacy.CLRBusinessDateTime(model.Created, 0)
	})
}

func serializeWAPReferenceClassListJSON(rows *WAPClassList, date func(*WAPClassModel) (legacy.CLRDateTimeValue, error)) (legacy.Text, error) {
	if rows == nil {
		return legacy.TextFromString("null"), nil
	}
	out := legacy.Text{'['}
	for i, m := range rows.Rows {
		if i != 0 {
			out = append(out, ',')
		}
		if m == nil {
			out = append(out, 'n', 'u', 'l', 'l')
			continue
		}
		out = append(out, '{')
		fields := []struct {
			name string
			n    *int64
			t    *legacy.Text
		}{
			{"total", &m.Total, nil}, {"classid", &m.ClassID, nil}, {"childid", &m.ParentID, nil}, {"userid", &m.UserID, nil},
			{"classname", nil, &m.Name}, {"typeid", &m.TypeID, nil}, {"position", nil, &m.Position},
			{"smallimg", nil, &m.SmallImg}, {"siteimg", nil, &m.SiteImg}, {"sitelist", &m.SiteList, nil},
			{"siterowremark", nil, &m.RowRemark}, {"sitedowntip", nil, &m.DownTip}, {"hits", &m.Hits, nil},
			{"articlenum", &m.ArticleNum, nil}, {"adminusername", nil, &m.Admin}, {"introduce", nil, &m.Introduce},
			{"rank", &m.Rank, nil}, {"creatdate", nil, nil}, {"ismodel", &m.IsModel, nil}, {"ishidden", &m.IsHidden, nil},
			{"password", nil, &m.Password}, {"needMoney", nil, &m.NeedMoney}, {"subMoney", nil, &m.SubMoney},
			{"allowUser", nil, &m.AllowUser}, {"topicID", nil, &m.TopicID}, {"bbsFace", nil, &m.BBSFace},
			{"bbsType", nil, &m.BBSType}, {"HangBiaoShi", &m.HangBiaoShi, nil}, {"typeName", nil, &m.TypeName}, {"typePath", nil, &m.TypePath},
		}
		for j, field := range fields {
			if j != 0 {
				out = append(out, ',')
			}
			out = appendReferenceJSONString(out, legacy.TextFromString(field.name))
			out = append(out, ':')
			switch {
			case field.n != nil:
				out = append(out, legacy.TextFromString(strconv.FormatInt(*field.n, 10))...)
			case field.t != nil:
				out = appendReferenceJSONString(out, *field.t)
			default:
				value, err := date(m)
				if err != nil {
					return nil, err
				}
				encoded, err := referenceJSONDate(value)
				if err != nil {
					return nil, err
				}
				out = append(out, encoded...)
			}
		}
		out = append(out, '}')
	}
	return append(out, ']'), nil
}

func appendReferenceJSONString(out, value legacy.Text) legacy.Text {
	if value == nil {
		return append(out, 'n', 'u', 'l', 'l')
	}
	out = append(out, '"')
	const hex = "0123456789abcdef"
	for _, unit := range value {
		switch unit {
		case '"', '\\':
			out = append(out, '\\', unit)
		case '\b':
			out = append(out, '\\', 'b')
		case '\f':
			out = append(out, '\\', 'f')
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		default:
			if unit < 32 || unit == 0x85 || unit == 0x2028 || unit == 0x2029 {
				out = append(out, '\\', 'u', uint16(hex[unit>>12]), uint16(hex[(unit>>8)&15]), uint16(hex[(unit>>4)&15]), uint16(hex[unit&15]))
			} else {
				// Keep lone surrogates until the original response encoder runs.
				out = append(out, unit)
			}
		}
	}
	return append(out, '"')
}

func referenceJSONDate(value legacy.CLRDateTimeValue) (legacy.Text, error) {
	if err := value.Validate(); err != nil {
		return nil, err
	}
	ticks := value.Ticks
	if value.Kind != 1 {
		// The captured Windows China Standard Time has no historical DST/LMT.
		// Do not substitute the host timezone or IANA Shanghai's older offsets.
		ticks -= 288000000000
		if ticks < 0 {
			ticks = 0
		}
	}
	ms := (ticks - 621355968000000000) / 10000
	out := `"\/Date(` + strconv.FormatInt(ms, 10)
	if value.Kind != 1 {
		out += "+0800"
	}
	return legacy.TextFromString(out + `)\/"`), nil
}
