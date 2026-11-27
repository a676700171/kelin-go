package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func readAdminLayoutTipTemplate(t *testing.T, down bool) []byte {
	t.Helper()
	name, hash := "AddTop", "3A3F943D4E38FDC8B242A59B5603C4BEEB644100D1B898597827C6ED10E038C8"
	if down {
		name, hash = "AddDown", "FA2152D8DEE4C2F9D5B6463E16989BD50AE214EA425B8B833FB0F2D5C050266E"
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "Admin", name+".aspx"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original AddTop/AddDown ASPX bytes changed")
	}
	return raw
}

// The expectation splits the original raw CP936 bytes at the three known
// expression markers, independently of the production server-block parser.
func expectedAdminLayoutTipText(t *testing.T, raw []byte, state *auth.AdminLayoutTipState, siteID legacy.Text) legacy.Text {
	t.Helper()
	end := bytes.Index(raw, []byte("%>"))
	if end < 0 {
		t.Fatal("original Page directive is absent")
	}
	raw = raw[end+2:]
	out := legacy.Text{}
	for _, field := range []struct {
		marker string
		value  legacy.Text
	}{
		{"<%=base.SiteId %>", siteID},
		{"<%=classid%>", state.ClassID},
		{"<%=top%>", state.Top},
	} {
		at := bytes.Index(raw, []byte(field.marker))
		if at < 0 {
			t.Fatal("original expression marker is absent", field.marker)
		}
		prefix, err := legacy.DecodeBytes(raw[:at], "cp936")
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, prefix...)
		out = append(out, field.value...)
		raw = raw[at+len(field.marker):]
	}
	tail, err := legacy.DecodeBytes(raw, "cp936")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, tail...)
}

func TestAdminLayoutTipTemplateStaticBytesAndOriginalUI(t *testing.T) {
	for _, down := range []bool{false, true} {
		name, action, title := "AddTop", "addTop.aspx", "\u9876\u90e8\u4fe1\u606f"
		if down {
			name, action, title = "AddDown", "AddDown.aspx", "\u5e95\u90e8\u4fe1\u606f"
		}
		t.Run(name, func(t *testing.T) {
			raw := readAdminLayoutTipTemplate(t, down)
			parsed, err := ParseAdminLayoutTipTemplate(raw, down)
			if err != nil {
				t.Fatal(err)
			}
			output, err := parsed.Render(&auth.AdminLayoutTipState{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := legacy.EncodeSQLVarCharCP936(output)
			if err != nil {
				t.Fatal(err)
			}
			want := bytes.Clone(raw[bytes.Index(raw, []byte("%>"))+2:])
			for _, token := range []string{"<%=base.SiteId %>", "<%=classid%>", "<%=top%>"} {
				want = bytes.ReplaceAll(want, []byte(token), nil)
			}
			if !bytes.Equal(encoded, want) {
				t.Fatal("static template bytes, CP936 characters or original line separators changed")
			}
			body := output.String()
			for _, original := range []string{
				"<title>" + title + "</title>",
				`<meta http-equiv="Content-Type" content="text/html; charset=gb2312">`,
				`<link href="../NetCSS/style.css" rel="stylesheet" type="text/css">`,
				`<form name="form1" action="` + action + `" method="post">`,
				`<input name="Action" type="hidden" id="Action" value="add">`,
				`<iframe id="frame1" src="ubb.aspx" frameborder="0" height="280" scrolling="yes" width="100%">`,
				`strtemp.replace(/\r\n/ig, "[br]")`,
				`strtemp.replace(/\[br\]/ig, "\r\n")`,
				`document.selection.createRange().duplicate()`,
				`/admin/EditView.aspx?siteid=&sid=-2-0-0-0-500`,
			} {
				if !strings.Contains(body, original) {
					t.Fatal("original form/JavaScript/iframe markup was changed", original)
				}
			}
			if strings.Contains(body, "<%") || strings.Contains(body, "runat=") || strings.Contains(body, "accept-charset") {
				t.Fatal("Page directive leaked or server controls/new UX were fabricated")
			}
		})
	}
}

func TestAdminLayoutTipTemplateRawUTF16IsNotEscapedOrReparsed(t *testing.T) {
	for _, down := range []bool{false, true} {
		raw := readAdminLayoutTipTemplate(t, down)
		parsed, err := ParseAdminLayoutTipTemplate(raw, down)
		if err != nil {
			t.Fatal(err)
		}
		state := &auth.AdminLayoutTipState{
			ClassID: legacy.TextFromString(`0"<%=top%>`),
			Top:     append(legacy.TextFromString(`</textarea><script>raw('&amp;');</script><%=classid%>`), 0xd800, 0, 0xdc00),
		}
		siteID := legacy.TextFromString(`1000&x="'<%=top%>`)
		beforeTop, beforeClass, beforeSite := append(legacy.Text{}, state.Top...), append(legacy.Text{}, state.ClassID...), append(legacy.Text{}, siteID...)
		output, err := parsed.Render(state, siteID)
		if err != nil || !reflect.DeepEqual(output, expectedAdminLayoutTipText(t, raw, state, siteID)) {
			t.Fatal("raw expression units were escaped, normalized or reparsed", err)
		}
		if !reflect.DeepEqual(state.Top, beforeTop) || !reflect.DeepEqual(state.ClassID, beforeClass) || !reflect.DeepEqual(siteID, beforeSite) {
			t.Fatal("rendering mutated Page_Load state")
		}
		output[0] = 'x'
		again, err := parsed.Render(state, siteID)
		if err != nil || !reflect.DeepEqual(again, expectedAdminLayoutTipText(t, raw, state, siteID)) {
			t.Fatal("render output aliases the reusable template", err)
		}
	}
}

func TestAdminLayoutTipTemplateOriginalCoreResultsContinueAfterWrite(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "auth", "testdata", "csharp_admin_layout_tip.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "794724D994D46E288C92D7C9F8C5724D194C61F5ED3148BA4DC353B4BC80807D" {
		t.Fatal("original Page_Load evidence missing or changed", err)
	}
	var fixture struct {
		Pages []struct {
			Page  string
			Cases []struct {
				Input        struct{ SiteID legacy.Text }
				Exception    *string
				ClassID, Top legacy.Text
				Operations   []struct {
					Name   string
					Values []legacy.Text
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Pages) != 2 {
		t.Fatal("original Page_Load cases are incomplete", err)
	}
	for _, page := range fixture.Pages {
		down := page.Page == "AddDown"
		if len(page.Cases) != 57 || !down && page.Page != "AddTop" {
			t.Fatal("original Page_Load case bound changed")
		}
		templateBytes := readAdminLayoutTipTemplate(t, down)
		parsed, err := ParseAdminLayoutTipTemplate(templateBytes, down)
		if err != nil {
			t.Fatal(err)
		}
		for n, c := range page.Cases {
			if c.Exception != nil {
				continue
			}
			t.Run(fmt.Sprintf("%s/%d", page.Page, n), func(t *testing.T) {
				state := &auth.AdminLayoutTipState{ClassID: c.ClassID, Top: c.Top}
				form, err := parsed.Render(state, c.Input.SiteID)
				if err != nil {
					t.Fatal(err)
				}
				prefix := legacy.Text{}
				for _, op := range c.Operations {
					if op.Name == "write" {
						if len(op.Values) != 1 {
							t.Fatal("original Response.Write shape changed")
						}
						prefix = append(prefix, op.Values[0]...)
					}
				}
				response := append(append(legacy.Text{}, prefix...), form...)
				want := append(append(legacy.Text{}, prefix...), expectedAdminLayoutTipText(t, templateBytes, state, c.Input.SiteID)...)
				if !reflect.DeepEqual(response, want) || len(form) == 0 {
					t.Fatal("original core result did not continue into the full ASPX form")
				}
				if len(prefix) != 0 && !strings.Contains(response.String(), "</script>\r\n<html>") {
					t.Fatal("save script order/form continuation changed")
				}
			})
		}
	}
}

func TestAdminLayoutTipTemplateRejectsMissingOrUnknownServerCode(t *testing.T) {
	raw := readAdminLayoutTipTemplate(t, false)
	for _, input := range [][]byte{
		nil,
		bytes.Replace(raw, []byte("<%=top%>"), []byte(""), 1),
		bytes.Replace(raw, []byte("<%=top%>"), []byte("<%=unknown%>"), 1),
		bytes.Replace(raw, []byte("<%=top%>"), []byte("<%Response.End();%>"), 1),
		append(bytes.Clone(raw), []byte("<%=top%>")...),
		append(bytes.Clone(raw), []byte("<%=top")...),
	} {
		if _, err := ParseAdminLayoutTipTemplate(input, false); !errors.Is(err, ErrAdminLayoutTipTemplate) {
			t.Fatal("unsupported server template was accepted", err)
		}
	}
	if _, err := ParseAdminLayoutTipTemplate(raw, true); !errors.Is(err, ErrAdminLayoutTipTemplate) {
		t.Fatal("AddTop was accepted as AddDown", err)
	}
	if _, err := (*AdminLayoutTipTemplate)(nil).Render(&auth.AdminLayoutTipState{}, nil); !errors.Is(err, ErrAdminLayoutTipTemplate) {
		t.Fatal("missing template was accepted", err)
	}
	parsed, err := ParseAdminLayoutTipTemplate(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsed.Render(nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing page state was replaced", err)
	}
}
