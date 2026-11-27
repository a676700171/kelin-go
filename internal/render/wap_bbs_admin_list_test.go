package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bbsAdminListRenderRow struct {
	Tag     string
	Numbers map[string]string
	Texts   map[string]legacy.Text
	Ticks   string
	Kind    int32
}

type bbsAdminListRenderCase struct {
	Name, Exception    string
	Input              map[string]legacy.Text
	Rows               []*bbsAdminListRenderRow
	ReplacementRows    []*bbsAdminListRenderRow `json:"replacement_rows"`
	ClassNull          bool                     `json:"class_null"`
	ClassName          legacy.Text              `json:"class_name"`
	HTMLNull           bool                     `json:"html_null"`
	InitialHTML        legacy.Text              `json:"initial_html"`
	InitialIndex       string                   `json:"initial_index"`
	InitialKK          string                   `json:"initial_kk"`
	InitialPage        string                   `json:"initial_page"`
	WMLNull            bool                     `json:"wml_null"`
	ChangingGetters    bool                     `json:"changing_getters"`
	CountResults       []int                    `json:"count_results"`
	ItemResults        []int                    `json:"item_results"`
	FailureStage       string                   `json:"failure_stage"`
	FailureOccurrence  int                      `json:"failure_occurrence"`
	NullStage          string                   `json:"null_stage"`
	NullOccurrence     int                      `json:"null_occurrence"`
	Mutation           string
	MutationStage      string `json:"mutation_stage"`
	MutationOccurrence int    `json:"mutation_occurrence"`
	Output             legacy.Text
	Events             []bookLockRenderEvent
	Ended              bool
	FinalHTML          legacy.Text `json:"final_html"`
	FinalIndex         string      `json:"final_index"`
	FinalKK            string      `json:"final_kk"`
	FinalPage          string      `json:"final_page"`
	FinalHTTP          legacy.Text `json:"final_http"`
	FinalList          string      `json:"final_list"`
	CountReads         int         `json:"count_reads"`
	ItemReads          int         `json:"item_reads"`
}

func TestWAPBBSAdminListRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_bbs_admin_list_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "013B40E385932E4A9416F1A94958E2B2C23ED23C76E8D5DDCEF68AC32486FBD2" {
		t.Fatal("closed admin-list archive changed", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	closeErr := r.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "2DE88CEEF484F10A7C6B33EF2F3DEAAF81F62C561BC6518E3B840FED89017D9F" {
		t.Fatal("closed admin-list receipt changed", err, closeErr)
	}
	var data struct {
		Manifest struct {
			Version, Cases     int
			Page, Encoding     string
			Framework, Culture string
			Template           string `json:"template_sha256"`
			Audit              struct {
				Original     bool `json:"original_fragments_unchanged"`
				Contiguous   bool `json:"whole_contiguous_inline"`
				Unknown      int  `json:"unknown_calls"`
				Handlers     int
				Instructions int
				Before       legacy.Text `json:"before_utf16"`
				After        legacy.Text `json:"after_utf16"`
				CaseNames    []string    `json:"case_names"`
				BodyHash     string      `json:"original_body_sha256"`
				ILHash       string      `json:"il_sha256"`
				RealBuilder  bool        `json:"real_StringBuilder"`
				RealInt64    bool        `json:"real_Int64_fields"`
				RealDate     bool        `json:"real_DateTime_concat"`
				NoOriginal   bool        `json:"no_original_assembly_loaded"`
				NoWEB        bool        `json:"no_WEB_Clear_End"`
			}
		}
		Cases []bbsAdminListRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "bbs-admin-list" || m.Encoding != "UTF-8 BOM" || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" || m.Cases != 362 || len(data.Cases) != 362 || m.Template != "8D83F081536A89580A5C454A75AB076BC3380A4295F65BB0F8D141EBFFE6284F" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || m.Audit.Instructions != 1970 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) || len(m.Audit.CaseNames) != 362 || m.Audit.BodyHash != "AAE6E9494ECC78D8A477E961CA1215A5F29173FC3E7372BE318B4D46C5270580" || m.Audit.ILHash != "E2B0F657BF048259A9997AA9D96963658367BA11775CF8B6629B21A8C241BFBE" || !m.Audit.RealBuilder || !m.Audit.RealInt64 || !m.Audit.RealDate || !m.Audit.NoOriginal || !m.Audit.NoWEB {
		t.Fatal("admin-list original inline scope differs")
	}
	seen := map[string]bool{}
	for i, c := range data.Cases {
		if seen[c.Name] || c.Name != m.Audit.CaseNames[i] {
			t.Fatal("duplicate or reordered admin-list native case", c.Name)
		}
		seen[c.Name] = true
		t.Run(c.Name, func(t *testing.T) { compareBBSAdminListRenderCase(t, c) })
	}
}

func compareBBSAdminListRenderCase(t *testing.T, c bbsAdminListRenderCase) {
	t.Helper()
	x := legacy.TextFromString
	parse := func(value string) int64 {
		t.Helper()
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal("native Int64 value differs", value, err)
		}
		return n
	}
	num := func(n int64) legacy.Text { return x(strconv.FormatInt(n, 10)) }
	f, common, _ := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{Input: c.Input, WMLNull: c.WMLNull})
	s := &auth.WAPBBSAdminListState{
		WAPLoadBodyState: common.WAPLoadBodyState,
		ERROR:            c.Input["ERROR"], Key: c.Input["key"], LinkTOP: c.Input["linkTOP"], LinkURL: c.Input["linkURL"],
		Index: parse(c.InitialIndex), KK: parse(c.InitialKK), CurrentPage: parse(c.InitialPage),
	}
	s.Class = &auth.WAPClassModel{Name: c.ClassName}
	if c.ClassNull {
		s.Class = nil
	}
	if !c.HTMLNull {
		html := append(legacy.Text{}, c.InitialHTML...)
		s.HTML = &html
	}
	rowData := map[*auth.WAPBBSModel]*bbsAdminListRenderRow{}
	makeList := func(rows []*bbsAdminListRenderRow) *auth.WAPBBSList {
		if rows == nil {
			return nil
		}
		list := &auth.WAPBBSList{Rows: []*auth.WAPBBSModel{}}
		for _, row := range rows {
			var model *auth.WAPBBSModel
			if row != nil {
				model = &auth.WAPBBSModel{
					ID: parse(row.Numbers["id"]), BookClassID: parse(row.Numbers["book_classid"]),
					BookClick: parse(row.Numbers["book_click"]), BookGood: parse(row.Numbers["book_good"]),
					BookTop: parse(row.Numbers["book_top"]), IsCheck: parse(row.Numbers["ischeck"]),
					ClassName: row.Texts["classname"], BookTitle: row.Texts["book_title"], BookAuthor: row.Texts["book_author"],
					BookDate: legacy.CLRDateTimeValue{Ticks: parse(row.Ticks), Kind: row.Kind},
				}
				rowData[model] = row
			}
			list.Rows = append(list.Rows, model)
		}
		return list
	}
	initialList, replacementList := makeList(c.Rows), makeList(c.ReplacementRows)
	s.List = initialList
	counts, getterReads, countReads, itemReads := map[string]int{}, map[string]int{}, 0, 0
	record := func(stage string, values ...legacy.Text) error {
		f.events = append(f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
		counts[stage]++
		if stage == c.MutationStage && counts[stage] == c.MutationOccurrence {
			switch c.Mutation {
			case "html-replace":
				html := append(x("replacement-html:<&"), 0xd800, '>')
				s.HTML = &html
			case "html-null":
				s.HTML = nil
			case "list-replace":
				s.List = replacementList
			case "list-null":
				s.List = nil
			case "page":
				s.CurrentPage = -1 << 63
			case "index":
				s.Index = -1 << 63
			case "kk":
				s.KK = 1<<63 - 1
			case "http":
				s.HTTPStart = append(x("/changed/<&"), 0xdc00, '>', '/')
			default:
				t.Fatal("unknown native mutation", c.Mutation)
			}
		}
		if stage == c.FailureStage && counts[stage] == c.FailureOccurrence {
			return &WAPPersonalRenderError{"System.InvalidOperationException"}
		}
		return nil
	}
	isNull := func(stage string) bool { return stage == c.NullStage && counts[stage] == c.NullOccurrence }
	null := func() error { return &WAPPersonalRenderError{"System.NullReferenceException"} }
	wml := func(value *auth.WAPWMLContext) legacy.Text {
		if value == nil {
			return nil
		}
		return x("wml")
	}
	chrome := WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: WAPBookLockRenderSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if err := record("lang", value); err != nil {
				return nil, err
			}
			if isNull("lang") {
				return nil, nil
			}
			return bookReplyRenderConcat(x("L["), value, x("]")), nil
		},
		Top: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("top", value, wml(w)); err != nil {
				return nil, err
			}
			if isNull("top") {
				return nil, nil
			}
			return bookReplyRenderConcat(x("TOP["), value, x("]")), nil
		},
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("down", wml(w)); err != nil {
				return nil, err
			}
			if isNull("down") {
				return nil, nil
			}
			return x("DOWN"), nil
		},
		Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("convert", value, wml(w)); err != nil {
				return nil, err
			}
			if isNull("convert") {
				return nil, nil
			}
			return bookReplyRenderConcat(x("C["), value, x("]")), nil
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := record("response"); err != nil {
				return nil, err
			}
			if isNull("response") {
				return nil, nil
			}
			return func(value legacy.Text) error {
				if err := record("write", value); err != nil {
					return err
				}
				f.output = append(f.output, value...)
				return nil
			}, nil
		},
		WEB:   func(value legacy.Text) (legacy.Text, error) { return x("forbidden-web"), record("web", value) },
		Clear: func() error { return record("clear") },
		End:   func() error { return record("end") },
	}, VS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if err := record("vs", wml(w)); err != nil {
			return nil, err
		}
		if isNull("vs") {
			return nil, nil
		}
		return x("VS"), nil
	}}
	p := WAPBBSAdminListRenderSteps{WAPMobileAdminRenderSteps: chrome,
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			if err := record("url-encode", value); err != nil {
				return nil, err
			}
			if isNull("url-encode") {
				return nil, nil
			}
			return x(legacy.URLEncode(value)), nil
		},
		ClassText: func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			if model == nil {
				return nil, null()
			}
			if model != s.Class || name != "classname" {
				t.Fatal("unexpected class receiver/getter", name)
			}
			value := model.Name
			return value, record("class-text", x(name), value)
		},
		ListCount: func(list *auth.WAPBBSList) (int, error) {
			if list == nil {
				return 0, null()
			}
			value := len(list.Rows)
			if countReads < len(c.CountResults) {
				value = c.CountResults[countReads]
			}
			countReads++
			return value, record("list-count", num(int64(value)))
		},
		ListItem: func(list *auth.WAPBBSList, index int) (*auth.WAPBBSModel, error) {
			if list == nil {
				return nil, null()
			}
			read := itemReads
			itemReads++
			if err := record("list-item", num(int64(index))); err != nil {
				return nil, err
			}
			selected := index
			if read < len(c.ItemResults) {
				selected = c.ItemResults[read]
			}
			if selected == -1 {
				return nil, nil
			}
			if selected < 0 || selected >= len(list.Rows) {
				return nil, &WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}
			}
			return list.Rows[selected], nil
		},
		BookNumber: func(model *auth.WAPBBSModel, name string) (int64, error) {
			if model == nil {
				return 0, null()
			}
			row, ok := rowData[model]
			if !ok {
				t.Fatal("unknown book receiver")
			}
			value, ok := row.Numbers[name]
			if !ok {
				t.Fatal("unexpected number getter", name)
			}
			key := row.Tag + ":" + name
			getterReads[key]++
			n := parse(value)
			if c.ChangingGetters && (name == "id" || name == "book_classid") {
				n += int64(getterReads[key]-1) * 1000
			}
			return n, record("book-number", x(row.Tag), x(name), num(n))
		},
		BookText: func(model *auth.WAPBBSModel, name string) (legacy.Text, error) {
			if model == nil {
				return nil, null()
			}
			row, ok := rowData[model]
			if !ok {
				t.Fatal("unknown book receiver")
			}
			value, ok := row.Texts[name]
			if !ok {
				t.Fatal("unexpected text getter", name)
			}
			return value, record("book-text", x(row.Tag), x(name), value)
		},
		BookDate: func(model *auth.WAPBBSModel, name string) (legacy.CLRDateTimeValue, error) {
			if model == nil {
				return legacy.CLRDateTimeValue{}, null()
			}
			row, ok := rowData[model]
			if !ok || name != "book_date" {
				t.Fatal("unexpected book date receiver/getter", name)
			}
			return model.BookDate, record("book-date", x(row.Tag), x(name), num(model.BookDate.Ticks), num(int64(model.BookDate.Kind)))
		},
	}
	// The real Framework Int64/DateTime concatenation is compared to production leaves.
	ended, err := RenderWAPBBSAdminList(s, p)
	kind := ""
	if err != nil {
		var typed *WAPPersonalRenderError
		if !errors.As(err, &typed) {
			t.Fatal("unexpected non-standalone error", err)
		}
		kind = typed.Kind
	}
	finalList := ""
	if s.List != nil {
		switch s.List {
		case initialList:
			finalList = "initial"
		case replacementList:
			finalList = "replacement"
		default:
			t.Fatal("unexpected final list identity")
		}
	}
	var html legacy.Text
	if s.HTML != nil {
		html = *s.HTML
	}
	if kind != c.Exception || ended != c.Ended || countReads != c.CountReads || itemReads != c.ItemReads || (s.HTML == nil) != (c.FinalHTML == nil) || !slices.Equal(html, c.FinalHTML) || s.Index != parse(c.FinalIndex) || s.KK != parse(c.FinalKK) || s.CurrentPage != parse(c.FinalPage) || !slices.Equal(s.HTTPStart, c.FinalHTTP) || finalList != c.FinalList || !slices.Equal(f.output, c.Output) || !reflect.DeepEqual(f.events, c.Events) {
		t.Fatalf("admin-list full template mismatch: ended=%v/%v error=%q/%q counts=%d/%d items=%d/%d htmlNull=%v/%v html=%q/%q index=%d/%s kk=%d/%s page=%d/%s http=%q/%q list=%q/%q output=%q/%q events=%v/%v", ended, c.Ended, kind, c.Exception, countReads, c.CountReads, itemReads, c.ItemReads, s.HTML == nil, c.FinalHTML == nil, html.String(), c.FinalHTML.String(), s.Index, c.FinalIndex, s.KK, c.FinalKK, s.CurrentPage, c.FinalPage, s.HTTPStart.String(), c.FinalHTTP.String(), finalList, c.FinalList, f.output.String(), c.Output.String(), f.events, c.Events)
	}
}
