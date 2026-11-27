package auth

import (
	"context"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPTitleWMLSteps struct {
	Query   func(legacy.Text) (*WAPTitleDataset, error)
	IndexOf WAPCultureIndexOf
}

type WAPTitleWMLConnection interface {
	QueryTitleWML(context.Context, legacy.Text) (*WAPTitleDataset, error)
}

func titleWMLPending(stage string) error {
	return fmt.Errorf("%w: getwml %s", ErrWAPTitlePending, stage)
}

// The original a(string,string,string) uses the static _ConnStr, not the
// current page's user BLL or mutable InstanceName. Resolve it at the query.
func (r *WAPCacheRuntime) GetTitleWML(ctx context.Context, ver, id, sid legacy.Text, index WAPCultureIndexOf) (legacy.Text, error) {
	return GetWAPTitleWML(ver, id, sid, WAPTitleWMLSteps{
		IndexOf: index,
		Query: func(source legacy.Text) (*WAPTitleDataset, error) {
			connection, err := r.ConnectionHandle()
			if err != nil {
				return nil, err
			}
			reader, ok := connection.(WAPTitleWMLConnection)
			if !ok {
				return nil, titleWMLPending("resolved _ConnStr")
			}
			return reader.QueryTitleWML(ctx, source)
		},
	})
}

// SID is deliberately unused. The original selects by ID alone, reads only
// the first row, and has no local catch, Clear, recursion or HTML escaping.
func GetWAPTitleWML(ver, id, _ legacy.Text, p WAPTitleWMLSteps) (legacy.Text, error) {
	numeric, err := legacy.CLRIsNumericZhCN(id)
	if err != nil {
		return nil, err
	}
	if !numeric {
		return legacy.Text{}, nil
	}
	if p.Query == nil {
		return nil, titleWMLPending("ExecuteDataset")
	}
	source := concatWAPGateText(legacy.TextFromString("select book_content,book_content2 from [wap_wml] where id="), id)
	data, err := p.Query(source)
	if err != nil {
		return nil, err
	}
	content := legacy.Text{}
	if data != nil {
		if len(data.Tables) == 0 {
			return nil, ErrWAPTitleIndex
		}
		if len(data.Tables[0]) != 0 {
			column := "book_content2"
			if textEqual(ver, "1") {
				column = "book_content"
			}
			var exists bool
			content, exists = data.Tables[0][0][column]
			if !exists {
				return nil, ErrWAPTitleColumn
			}
			if content == nil {
				return nil, legacy.ErrCLRNullString
			}
		}
	}
	for _, word := range []string{"card", "wml"} {
		content, err = replaceTitleWMLWord(content, word)
		if err != nil {
			return nil, err
		}
	}
	if p.IndexOf == nil {
		return nil, titleWMLPending("body marker culture search")
	}
	index, err := p.IndexOf(content, legacy.TextFromString("body="))
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return replaceTitleWMLWord(content, "body")
	}
	return content, nil
}

// These three Regex.IgnoreCase patterns are fixed literal words. Match with
// the captured CLR zh-CN casing but copy original UTF-16 units outside matches.
func replaceTitleWMLWord(source legacy.Text, word string) (legacy.Text, error) {
	var replacement string
	switch word {
	case "card":
		replacement = "c*a*r*d"
	case "wml":
		replacement = "w*m*l"
	case "body":
		replacement = "b*o*d*y"
	default:
		return nil, titleWMLPending("literal Regex pattern")
	}
	lower, err := legacy.CLRLowerZhCN(source)
	if err != nil {
		return nil, fmt.Errorf("%w: Regex casing: %w", ErrWAPTitlePending, err)
	}
	if len(lower) != len(source) {
		return nil, titleWMLPending("Regex casing width")
	}
	pattern, value := legacy.TextFromString(word), legacy.TextFromString(replacement)
	result := make(legacy.Text, 0, len(source))
	for i := 0; i < len(source); {
		if i+len(pattern) <= len(source) && slices.Equal(lower[i:i+len(pattern)], pattern) {
			result = append(result, value...)
			i += len(pattern)
		} else {
			result = append(result, source[i])
			i++
		}
	}
	return result, nil
}
