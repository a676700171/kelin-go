package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func titleWMLTestIndex(source, search legacy.Text) (int, error) {
	for i := 0; i+len(search) <= len(source); i++ {
		if slices.Equal(source[i:i+len(search)], search) {
			return i, nil
		}
	}
	return -1, nil
}

func TestWAPTitleWMLVersionFirstRowAndRewriteOrder(t *testing.T) {
	text := legacy.TextFromString
	for _, version := range []legacy.Text{nil, text(""), text("0"), text("1"), text("01"), text("2"), text("3")} {
		first, second := text("CARD WML BODY"), text("body=Body CARD WmL")
		data := &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{
			{"book_content": first, "book_content2": second},
			{"book_content": nil, "book_content2": nil},
		}}}
		firstBefore, secondBefore := slices.Clone(first), slices.Clone(second)
		var calls []string
		value, err := GetWAPTitleWML(version, text(" +00305\t"), text("unused-sid"), WAPTitleWMLSteps{
			Query: func(sql legacy.Text) (*WAPTitleDataset, error) {
				calls = append(calls, "query")
				if sql.String() != "select book_content,book_content2 from [wap_wml] where id= +00305\t" {
					t.Fatal("original ID literal/projection/site scope changed", sql)
				}
				return data, nil
			},
			IndexOf: func(source, search legacy.Text) (int, error) {
				calls = append(calls, "index")
				want := "body=Body c*a*r*d w*m*l"
				if version.String() == "1" {
					want = "c*a*r*d w*m*l BODY"
				}
				if source.String() != want || search.String() != "body=" {
					t.Fatal("body marker was checked before original Regex rewrites", source, search)
				}
				return titleWMLTestIndex(source, search)
			},
		})
		want := "body=Body c*a*r*d w*m*l"
		if version.String() == "1" {
			want = "c*a*r*d w*m*l b*o*d*y"
		}
		if err != nil || value.String() != want || !reflect.DeepEqual(calls, []string{"query", "index"}) {
			t.Fatal("a3 version/first-row/regex semantics differ", version, value, err, calls)
		}
		if !reflect.DeepEqual(first, firstBefore) || !reflect.DeepEqual(second, secondBefore) || len(data.Tables[0]) != 2 {
			t.Fatal("original a3 does not mutate or Clear its DataSet")
		}
	}
}

func TestWAPTitleWMLNumericShortcutAndDatasetBoundaries(t *testing.T) {
	text := legacy.TextFromString
	for _, id := range []legacy.Text{nil, text(""), text(" "), text("305x"), text("1.0"), text("9223372036854775808")} {
		got, err := GetWAPTitleWML(nil, id, nil, WAPTitleWMLSteps{})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("nonnumeric selector reached dependencies", id, got, err)
		}
	}
	for _, tc := range []struct {
		name string
		data *WAPTitleDataset
		want error
	}{
		{"nil-dataset", nil, nil},
		{"no-tables", &WAPTitleDataset{}, ErrWAPTitleIndex},
		{"empty-table", &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{}}}, nil},
		{"missing-column", &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{}}}}, ErrWAPTitleColumn},
		{"null-string", &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"book_content2": nil}}}}, legacy.ErrCLRNullString},
		{"dbnull-string", &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"book_content2": legacy.Text{}, "book_content": nil}}}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queries, indexes := 0, 0
			got, err := GetWAPTitleWML(text("3"), text("305"), nil, WAPTitleWMLSteps{
				Query: func(legacy.Text) (*WAPTitleDataset, error) { queries++; return tc.data, nil },
				IndexOf: func(source, search legacy.Text) (int, error) {
					indexes++
					if source == nil || len(source) != 0 || search.String() != "body=" {
						t.Fatal("empty-content branch differs")
					}
					return -1, nil
				},
			})
			if queries != 1 || !errors.Is(err, tc.want) {
				t.Fatal("dataset boundary error/query differs", queries, err)
			}
			if tc.want == nil && (got == nil || len(got) != 0 || indexes != 1) {
				t.Fatal("empty dataset skipped the original rewrite/search", got, indexes)
			}
			if tc.want != nil && (got != nil || indexes != 0) {
				t.Fatal("failed dataset accessed later content", got, indexes)
			}
		})
	}
}

func TestWAPTitleWMLCultureBoundaryAndUTF16(t *testing.T) {
	text := legacy.TextFromString
	source := append(legacy.Text{0xd800, 0}, text("[sid] CARD CARDcard WML BODY BODY=")...)
	source = append(source, 0xdc00)
	data := &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"book_content2": source}}}}
	before := slices.Clone(source)
	for _, found := range []int{-1, 0} {
		got, err := GetWAPTitleWML(text("3"), text("305"), text("never-substitute"), WAPTitleWMLSteps{
			Query:   func(legacy.Text) (*WAPTitleDataset, error) { return data, nil },
			IndexOf: func(legacy.Text, legacy.Text) (int, error) { return found, nil },
		})
		middle := "[sid] c*a*r*d c*a*r*dc*a*r*d w*m*l BODY BODY="
		if found < 0 {
			middle = "[sid] c*a*r*d c*a*r*dc*a*r*d w*m*l b*o*d*y b*o*d*y="
		}
		want := append(legacy.Text{0xd800, 0}, text(middle)...)
		want = append(want, 0xdc00)
		if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(source, before) {
			t.Fatal("UTF-16, SID, case-sensitive culture marker or input ownership changed", got, err)
		}
	}
}

func TestWAPTitleWMLFailuresRemainFailures(t *testing.T) {
	text := legacy.TextFromString
	stop := errors.New("query failure")
	for _, at := range []string{"query", "index", "missing-query", "missing-index"} {
		p := WAPTitleWMLSteps{
			Query:   func(legacy.Text) (*WAPTitleDataset, error) { return nil, nil },
			IndexOf: titleWMLTestIndex,
		}
		want := stop
		switch at {
		case "query":
			p.Query = func(legacy.Text) (*WAPTitleDataset, error) { return nil, stop }
			p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { t.Fatal("query failure continued"); return 0, nil }
		case "index":
			p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, stop }
		case "missing-query":
			p.Query, want = nil, ErrWAPTitlePending
		case "missing-index":
			p.IndexOf, want = nil, ErrWAPTitlePending
		}
		got, err := GetWAPTitleWML(nil, text("305"), nil, p)
		if got != nil || !errors.Is(err, want) {
			t.Fatal("a3 failure became successful empty content", at, got, err)
		}
	}
}
