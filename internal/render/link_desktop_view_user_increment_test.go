package render

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"kelin-go/internal/legacy"
)

// These fixtures qualify SOURCE fragments only. This wrapper is deliberately
// not described as captured native HtmlForm or generated WebForms state.
func viewUserIncrementForm(body legacy.Text) (legacy.Text, error) {
	out := legacy.TextFromString(`<form data-source-only="yes">`)
	out = append(out, body...)
	return append(out, legacy.TextFromString(`</form>`)...), nil
}

func viewUserIncrementSource(t *testing.T) string {
	t.Helper()
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(linkDesktopViewUserASPX)
	if err != nil {
		t.Fatal(err)
	}
	return string(decoded)
}

func viewUserIncrementRow() LinkDesktopViewUserRow {
	return LinkDesktopViewUserRow{
		BookTitle: legacy.TextFromString("TITLE"), BookAuthor: legacy.TextFromString("AUTHOR"),
		BookDate: legacy.TextFromString("DATE"), BookRe: legacy.TextFromString("RETURN"),
		BookClick: legacy.TextFromString("CLICK"), BookContent: legacy.TextFromString("CONTENT"),
		BookPub: legacy.TextFromString("PUB"),
	}
}

func viewUserIncrementContainsUnits(text, value legacy.Text) bool {
	for i := 0; i+len(value) <= len(text); i++ {
		if slices.Equal(text[i:i+len(value)], value) {
			return true
		}
	}
	return false
}

func TestLinkDesktopViewUserTemplateIncrement(t *testing.T) {
	t.Run("original_cp936_byte_pin", func(t *testing.T) {
		sum := sha256.Sum256(linkDesktopViewUserASPX)
		if len(linkDesktopViewUserASPX) != 9129 || fmt.Sprintf("%X", sum) != "6B25211FBA310A022960784FF642EB84E738EF7755AF336EBD843225DF82CAE7" {
			t.Fatal("original CP936 asset differs")
		}
		encoded, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(viewUserIncrementSource(t)))
		if err != nil || !bytes.Equal(encoded, linkDesktopViewUserASPX) {
			t.Fatal("CP936 asset does not round trip", err)
		}
		if bytes.Count(linkDesktopViewUserASPX, []byte("\r\n")) != 146 || !bytes.HasSuffix(linkDesktopViewUserASPX, []byte("\r\n")) {
			t.Fatal("original line endings differ")
		}
	})
	t.Run("seven_binding_two_inline_slots", func(t *testing.T) {
		if linkDesktopViewUserPartsError != nil {
			t.Fatal(linkDesktopViewUserPartsError)
		}
		if len(linkDesktopViewUserParts.row.literals) != 8 || len(linkDesktopViewUserParts.afterRows.literals) != 3 {
			t.Fatal("source expression layout differs")
		}
		source := viewUserIncrementSource(t)
		if strings.Count(source, "DataBinder.Eval") != 7 || strings.Count(source, "<%=") != 2 {
			t.Fatal("source expression count differs")
		}
	})
}

func TestLinkDesktopViewUserRawIncrement(t *testing.T) {
	t.Run("seven_raw_values_command_and_timer", func(t *testing.T) {
		row := LinkDesktopViewUserRow{
			BookTitle: legacy.TextFromString("<b>T&</b>"), BookAuthor: legacy.TextFromString("AUTHOR'\""),
			BookDate: legacy.TextFromString("1/2/2026 03:04:05"), BookRe: legacy.TextFromString("+0002"),
			BookClick: legacy.TextFromString("0009"), BookContent: legacy.TextFromString("INTRO\r\n[br]<i>C</i>"),
			BookPub: legacy.TextFromString(`<a href="x">RAW URL</a>`),
		}
		page := LinkDesktopViewUserPage{Rows: []LinkDesktopViewUserRow{row}, LoadPageTime: legacy.TextFromString("-1,25"), CommandType: legacy.TextFromString(`CHECK"&'`)}
		out, err := RenderLinkDesktopViewUser(page, LinkDesktopViewUserRenderSteps{HtmlForm: viewUserIncrementForm})
		if err != nil {
			t.Fatal(err)
		}
		body := out.String()
		for _, raw := range []string{"<b>T&</b>", "AUTHOR'\"", "1/2/2026 03:04:05", "+0002", "0009", "INTRO\r\n[br]<i>C</i>", `<a href="x">RAW URL</a>`, `value="CHECK"&'"`, "-1,25"} {
			if !strings.Contains(body, raw) {
				t.Fatalf("raw source value lost: %q", raw)
			}
		}
		if strings.Contains(body, "&lt;b&gt;") || strings.Contains(body, "__VIEWSTATE") || strings.Contains(body, "alert(") {
			t.Fatal("invented encoding, state, or startup script")
		}
	})
	t.Run("data_is_not_reparsed_as_template", func(t *testing.T) {
		row := viewUserIncrementRow()
		row.BookTitle = legacy.TextFromString(`<%=loadpagetime %><%# DataBinder.Eval(Container.DataItem,"book_pub")%>`)
		row.BookContent = legacy.TextFromString(`<asp:Repeater>literal</asp:Repeater></form>`)
		out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{Rows: []LinkDesktopViewUserRow{row}, LoadPageTime: legacy.TextFromString("TIMER")}, LinkDesktopViewUserRenderSteps{HtmlForm: viewUserIncrementForm})
		if err != nil || !viewUserIncrementContainsUnits(out, row.BookTitle) || !viewUserIncrementContainsUnits(out, row.BookContent) {
			t.Fatal("dynamic raw data was reinterpreted", err)
		}
	})
	t.Run("lone_surrogates_preserved_until_encoding", func(t *testing.T) {
		row := viewUserIncrementRow()
		row.BookTitle = legacy.Text{0xd800, 'A', 0xdc00}
		page := LinkDesktopViewUserPage{Rows: []LinkDesktopViewUserRow{row}, CommandType: legacy.Text{'C', 0xdfff}, LoadPageTime: legacy.Text{0xd801, 'T'}}
		out, err := RenderLinkDesktopViewUser(page, LinkDesktopViewUserRenderSteps{HtmlForm: viewUserIncrementForm})
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []legacy.Text{row.BookTitle, page.CommandType, page.LoadPageTime} {
			if !viewUserIncrementContainsUnits(out, value) {
				t.Fatalf("UTF-16 units changed: %04X", value)
			}
		}
	})
}

func TestLinkDesktopViewUserRowsIncrement(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []LinkDesktopViewUserRow
	}{{"nil_rows", nil}, {"empty_rows", []LinkDesktopViewUserRow{}}} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{Rows: tc.rows, CommandType: nil, LoadPageTime: legacy.Text{}}, LinkDesktopViewUserRenderSteps{HtmlForm: viewUserIncrementForm})
			if err != nil {
				t.Fatal(err)
			}
			body := out.String()
			for _, literal := range []string{"history.go(-1)", `id="bt_return"`, `id="CommandType" name="CommandType" value=""`, `id="hidHangBiaoShis" name="hidHangBiaoShis"`, `charset=gb2312`, `/NetImages/main_title_01.gif`, `/NetCSS/style.css`} {
				if !strings.Contains(body, literal) {
					t.Fatalf("empty repeater lost shell: %q", literal)
				}
			}
			for _, removed := range []string{"<%@", "<%#", "<%=", "<asp:Repeater", "<ItemTemplate>", `runat="server"`, `_ctPostSubject`} {
				if strings.Contains(body, removed) {
					t.Fatalf("server construct or item retained without rows: %q", removed)
				}
			}
			if !strings.HasSuffix(body, "</html>\r\n") {
				t.Fatal("source trailing CRLF lost")
			}
		})
	}
}

func TestLinkDesktopViewUserSourceBodyIncrement(t *testing.T) {
	t.Run("two_rows_and_exact_form_children", func(t *testing.T) {
		source := viewUserIncrementSource(t)
		start := strings.Index(source, `<form id="form1" runat="server">`) + len(`<form id="form1" runat="server">`)
		body := source[start : strings.Index(source[start:], "</form>")+start]
		open := strings.Index(body, `<asp:Repeater ID="TopRepeater" runat="server">`)
		close := strings.Index(body, "</asp:Repeater>")
		itemStart := strings.Index(body, "<ItemTemplate>") + len("<ItemTemplate>")
		item := body[itemStart:strings.Index(body, "</ItemTemplate>")]
		rowOne, rowTwo := viewUserIncrementRow(), viewUserIncrementRow()
		rowTwo.BookTitle = legacy.TextFromString("TITLE TWO")
		items := ""
		for _, row := range []LinkDesktopViewUserRow{rowOne, rowTwo} {
			part := item
			for _, value := range []struct{ name, value string }{
				{"book_title", row.BookTitle.String()}, {"book_author", row.BookAuthor.String()}, {"book_date", row.BookDate.String()},
				{"book_re", row.BookRe.String()}, {"book_click", row.BookClick.String()}, {"book_content", row.BookContent.String()}, {"book_pub", row.BookPub.String()},
			} {
				part = strings.Replace(part, `<%# DataBinder.Eval(Container.DataItem,"`+value.name+`")%>`, value.value, 1)
			}
			items += part
		}
		expected := body[:open] + items + body[close+len("</asp:Repeater>"):]
		expected = strings.Replace(expected, "<%=loadpagetime %>", "TIME", 1)
		expected = strings.Replace(expected, "<%=strCommandType%>", "CoMmAnD", 1)
		calls := 0
		_, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{Rows: []LinkDesktopViewUserRow{rowOne, rowTwo}, LoadPageTime: legacy.TextFromString("TIME"), CommandType: legacy.TextFromString("CoMmAnD")}, LinkDesktopViewUserRenderSteps{HtmlForm: func(children legacy.Text) (legacy.Text, error) {
			calls++
			if !reflect.DeepEqual(children, legacy.TextFromString(expected)) {
				t.Fatal("original form child fragments differ")
			}
			return viewUserIncrementForm(children)
		}})
		if err != nil || calls != 1 {
			t.Fatal("required HtmlForm seam differs", calls, err)
		}
	})
}

func TestLinkDesktopViewUserBoundaryIncrement(t *testing.T) {
	t.Run("missing_html_form_stays_pending", func(t *testing.T) {
		out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{}, LinkDesktopViewUserRenderSteps{})
		if out != nil || !errors.Is(err, ErrLinkDesktopViewUserRenderPending) {
			t.Fatal("missing native form was invented", err)
		}
	})
	t.Run("form_error_propagates", func(t *testing.T) {
		failure := errors.New("SOURCE form failure")
		out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{}, LinkDesktopViewUserRenderSteps{HtmlForm: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("IGNORED"), failure }})
		if out != nil || err != failure {
			t.Fatal("form error replaced or treated as success", err)
		}
	})
	t.Run("empty_form_fragment_stays_pending", func(t *testing.T) {
		out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{}, LinkDesktopViewUserRenderSteps{HtmlForm: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }})
		if out != nil || !errors.Is(err, ErrLinkDesktopViewUserRenderPending) {
			t.Fatal("unavailable form silently dropped page children", err)
		}
	})
}

func TestLinkDesktopViewUserIsolationIncrement(t *testing.T) {
	t.Run("form_children_do_not_alias_template_or_values", func(t *testing.T) {
		row := viewUserIncrementRow()
		titleBefore := append(legacy.Text{}, row.BookTitle...)
		var secondBody legacy.Text
		for attempt := 0; attempt < 2; attempt++ {
			_, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{Rows: []LinkDesktopViewUserRow{row}}, LinkDesktopViewUserRenderSteps{HtmlForm: func(body legacy.Text) (legacy.Text, error) {
				if len(body) == 0 || body[0] != '\r' {
					t.Fatal("previous callback mutated shared template")
				}
				secondBody = append(legacy.Text{}, body...)
				body[0] = 'X'
				return viewUserIncrementForm(body)
			}})
			if err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(row.BookTitle, titleBefore) || !viewUserIncrementContainsUnits(secondBody, titleBefore) {
			t.Fatal("raw row value was aliased")
		}
	})
	t.Run("returned_output_does_not_alias_form_fragment", func(t *testing.T) {
		var retained legacy.Text
		out, err := RenderLinkDesktopViewUser(LinkDesktopViewUserPage{}, LinkDesktopViewUserRenderSteps{HtmlForm: func(body legacy.Text) (legacy.Text, error) {
			retained, _ = viewUserIncrementForm(body)
			return retained, nil
		}})
		if err != nil || len(retained) == 0 {
			t.Fatal(err)
		}
		before := append(legacy.Text{}, out...)
		retained[0] = 'X'
		if !reflect.DeepEqual(out, before) {
			t.Fatal("returned form buffer remained mutable through caller")
		}
	})
}

func TestLinkDesktopViewUserParserIncrement(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"missing_directive", `<%@ Register Assembly="AspNetPager" Namespace="Wuqi.Webdiyer" TagPrefix="webdiyer" %>`, ""},
		{"missing_head", `<head runat="server">`, `<head>`},
		{"missing_form", `<form id="form1" runat="server">`, `<form>`},
		{"missing_repeater", `<asp:Repeater ID="TopRepeater" runat="server">`, `<asp:Repeater>`},
		{"missing_item", `<ItemTemplate>`, `<OtherTemplate>`},
		{"unknown_expression", `<table id="Table1" width="100%" class="TABLE6">`, `<%=UNKNOWN%><table id="Table1" width="100%" class="TABLE6">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(viewUserIncrementSource(t), tc.from, tc.to, 1)
			encoded, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(changed))
			if err != nil {
				t.Fatal(err)
			}
			_, err = parseLinkDesktopViewUserTemplate(encoded)
			if !errors.Is(err, ErrLinkDesktopViewUserTemplate) {
				t.Fatal("changed source silently accepted", err)
			}
		})
	}
}
