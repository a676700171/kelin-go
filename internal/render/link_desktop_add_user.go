package render

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrLinkDesktopAddUserRenderPending = errors.New("original desktop addUser render dependency is pending")
var ErrLinkDesktopAddUserTemplate = errors.New("original desktop addUser template differs")

//go:embed assets/link-desktop-add-user-aspx.dat
var linkDesktopAddUserASPX []byte

type LinkDesktopAddUserPage struct {
	LoadPageTime legacy.Text
}

type LinkDesktopAddUserRenderSteps struct {
	// Render wrappers call their children exactly once, at the native child
	// rendering stage. HtmlForm owns hidden state and late startup/eventvalidation
	// emission; FreeTextBox may register startup scripts while children render.
	Head                                     func(children func() (legacy.Text, error)) (legacy.Text, error)
	HtmlForm                                 func(children func() (legacy.Text, error)) (legacy.Text, error)
	Title, URL, Category, Editor, Save, Back func() (legacy.Text, error)
	LoadPageTime                             func() (legacy.Text, error)
}

type linkDesktopAddUserProgram struct {
	literals []legacy.Text
}

type linkDesktopAddUserTemplateParts struct {
	beforeHead, headBody, betweenHeadForm, afterForm legacy.Text
	body                                             linkDesktopAddUserProgram
}

var linkDesktopAddUserParts, linkDesktopAddUserPartsError = loadLinkDesktopAddUserTemplate(linkDesktopAddUserASPX)

func linkDesktopAddUserTemplateError(stage string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopAddUserTemplate, stage)
}

func loadLinkDesktopAddUserTemplate(data []byte) (linkDesktopAddUserTemplateParts, error) {
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "310285C0A7971732FA82DF0C11853D827781104F657D14F06067C2B0AAC69753" {
		return linkDesktopAddUserTemplateParts{}, linkDesktopAddUserTemplateError("original UTF8-BOM asset SHA256")
	}
	return parseLinkDesktopAddUserTemplate(data)
}

func parseLinkDesktopAddUserTemplate(data []byte) (linkDesktopAddUserTemplateParts, error) {
	parts := linkDesktopAddUserTemplateParts{}
	if !bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) || !utf8.Valid(data) {
		return parts, linkDesktopAddUserTemplateError("UTF8-BOM input")
	}
	source := string(data[3:])
	for _, directive := range []string{
		`<%@ Page Language="C#" AutoEventWireup="true" Codebehind="addUser.aspx.cs" Inherits="KeLin.WebSite.link.addUser" %>`,
		`<%@ Register Assembly="FreeTextBox" Namespace="FreeTextBoxControls" TagPrefix="FTB" %>`,
	} {
		if strings.Count(source, directive) != 1 {
			return parts, linkDesktopAddUserTemplateError("page directive")
		}
		source = strings.Replace(source, directive, "", 1)
	}
	const headOpen = `<head runat="server">`
	const headClose = `</head>`
	const formOpen = `<form id="form1" runat="server">`
	const formClose = `</form>`
	for _, marker := range []string{headOpen, headClose, formOpen, formClose} {
		if strings.Count(source, marker) != 1 {
			return parts, linkDesktopAddUserTemplateError("head/form marker")
		}
	}
	headStart, headEnd := strings.Index(source, headOpen), strings.Index(source, headClose)
	formStart, formEnd := strings.Index(source, formOpen), strings.Index(source, formClose)
	if headEnd < headStart+len(headOpen) || formStart < headEnd+len(headClose) || formEnd < formStart+len(formOpen) {
		return parts, linkDesktopAddUserTemplateError("head/form order")
	}
	parts.beforeHead = legacy.TextFromString(source[:headStart])
	parts.headBody = legacy.TextFromString(source[headStart+len(headOpen) : headEnd])
	parts.betweenHeadForm = legacy.TextFromString(source[headEnd+len(headClose) : formStart])
	parts.afterForm = legacy.TextFromString(source[formEnd+len(formClose):])
	body := source[formStart+len(formOpen) : formEnd]
	markers := []string{
		`<asp:TextBox ID="tb_title" runat="server" Width="185px"></asp:TextBox>`,
		`<asp:TextBox ID="tb_pub" runat="server" Width="294px"></asp:TextBox>`,
		"<asp:DropDownList ID=\"ddl_type\" runat=\"server\">\r\n                                            </asp:DropDownList>",
		"<FTB:FreeTextBox ID=\"FreeTextBox1\" runat=\"server\" ButtonPath=\"../images/ftb/office2003/\" ImageGalleryPath=\"link/upload\">\r\n                                        </FTB:FreeTextBox>",
		"<asp:Button ID=\"bt_ok\" runat=\"server\" Text=\"保 存\" OnClick=\"bt_ok_Click\" Width=\"70px\"\r\n                                            OnClientClick=\"CheckSave()\"></asp:Button>",
		`<asp:Button ID="Button1" runat="server" Text=" 返 回 " OnClick="Button1_Click" />`,
		`<%=loadpagetime %>`,
	}
	for _, marker := range markers {
		if strings.Count(body, marker) != 1 {
			return parts, linkDesktopAddUserTemplateError("control/expression " + marker)
		}
		at := strings.Index(body, marker)
		literal := body[:at]
		if strings.Contains(literal, "<%") || strings.Contains(literal, "<asp:") || strings.Contains(literal, "<FTB:") {
			return parts, linkDesktopAddUserTemplateError("control/expression order")
		}
		parts.body.literals = append(parts.body.literals, legacy.TextFromString(literal))
		body = body[at+len(marker):]
	}
	parts.body.literals = append(parts.body.literals, legacy.TextFromString(body))
	for _, literal := range append([]legacy.Text{parts.beforeHead, parts.headBody, parts.betweenHeadForm, parts.afterForm}, parts.body.literals...) {
		text := literal.String()
		if strings.Contains(text, "<%") || strings.Contains(text, "<asp:") || strings.Contains(text, "<FTB:") || strings.Contains(text, `runat="server"`) {
			return parts, linkDesktopAddUserTemplateError("unhandled server markup")
		}
	}
	return parts, nil
}

func linkDesktopAddUserWrapper(name string, wrap func(func() (legacy.Text, error)) (legacy.Text, error), render func() (legacy.Text, error)) (legacy.Text, error) {
	if wrap == nil {
		return nil, fmt.Errorf("%w: %s", ErrLinkDesktopAddUserRenderPending, name)
	}
	calls := 0
	var childErr error
	result, err := wrap(func() (legacy.Text, error) {
		calls++
		if calls != 1 {
			childErr = fmt.Errorf("%w: %s repeated child rendering", ErrLinkDesktopAddUserRenderPending, name)
			return nil, childErr
		}
		var out legacy.Text
		out, childErr = render()
		return out, childErr
	})
	if childErr != nil {
		return nil, childErr
	}
	if err != nil {
		return nil, err
	}
	if calls != 1 || len(result) == 0 {
		return nil, fmt.Errorf("%w: %s must render children exactly once", ErrLinkDesktopAddUserRenderPending, name)
	}
	return result, nil
}

// SOURCE literal/control composition, not a claim of native WebForms output,
// state MAC compatibility, or partial Response.Write/flush equivalence.
func RenderLinkDesktopAddUser(page LinkDesktopAddUserPage, steps LinkDesktopAddUserRenderSteps) (legacy.Text, error) {
	if linkDesktopAddUserPartsError != nil {
		return nil, linkDesktopAddUserPartsError
	}
	parts := linkDesktopAddUserParts
	head, err := linkDesktopAddUserWrapper("HtmlHead", steps.Head, func() (legacy.Text, error) {
		return append(legacy.Text{}, parts.headBody...), nil
	})
	if err != nil {
		return nil, err
	}
	form, err := linkDesktopAddUserWrapper("HtmlForm", steps.HtmlForm, func() (legacy.Text, error) {
		callbacks := []func() (legacy.Text, error){steps.Title, steps.URL, steps.Category, steps.Editor, steps.Save, steps.Back, steps.LoadPageTime}
		names := []string{"tb_title", "tb_pub", "ddl_type", "FreeTextBox1", "bt_ok", "Button1", "loadpagetime"}
		out := legacy.Text{}
		for i, callback := range callbacks {
			out = append(out, parts.body.literals[i]...)
			var value legacy.Text
			if i == 6 && callback == nil {
				value = page.LoadPageTime
			} else {
				if callback == nil {
					return nil, fmt.Errorf("%w: %s renderer", ErrLinkDesktopAddUserRenderPending, names[i])
				}
				var err error
				value, err = callback()
				if err != nil {
					return nil, err
				}
			}
			out = append(out, value...)
		}
		return append(out, parts.body.literals[len(callbacks)]...), nil
	})
	if err != nil {
		return nil, err
	}
	out := append(legacy.Text{}, parts.beforeHead...)
	out = append(out, head...)
	out = append(out, parts.betweenHeadForm...)
	out = append(out, form...)
	return append(out, parts.afterForm...), nil
}

type LinkDesktopFreeTextBoxUnit struct {
	Type  int32
	Value float64
}

type LinkDesktopFreeTextBoxDownlevelSteps struct {
	Mode                       func() (int32, error)
	ID, ViewStateText, Message func() (legacy.Text, error)
	IntProperty                func(name string) (int32, error)
	UnitProperty               func(name string) (LinkDesktopFreeTextBoxUnit, error)
	Int32ToString              func(int32) (legacy.Text, error)
	DoubleToString             func(float64) (legacy.Text, error)
	Int32Parse                 func(legacy.Text) (int32, error)
}

// Mirrors original WriteDownlevelHtml RVA43632. In particular this uses raw
// ViewStateText, not get_Text, and the hidden value replaces quotes only.
func RenderLinkDesktopFreeTextBoxDownlevel(p LinkDesktopFreeTextBoxDownlevelSteps) (legacy.Text, error) {
	pending := func(stage string) error {
		return fmt.Errorf("%w: FreeTextBox %s", ErrLinkDesktopAddUserRenderPending, stage)
	}
	if p.Mode == nil {
		return nil, pending("DownlevelMode")
	}
	mode, err := p.Mode()
	if err != nil {
		return nil, err
	}
	if mode < 1 || mode > 3 {
		return legacy.Text{}, nil
	}
	read := func(get func() (legacy.Text, error), name string) (legacy.Text, error) {
		if get == nil {
			return nil, pending(name)
		}
		value, err := get()
		if value == nil {
			return nil, err
		}
		return append(legacy.Text{}, value...), err
	}
	out := legacy.Text{}
	appendText := func(value legacy.Text) { out = append(out, value...) }
	appendLiteral := func(value string) { appendText(legacy.TextFromString(value)) }
	if mode == 1 || mode == 2 {
		get, name := p.ViewStateText, "ViewStateText"
		if mode == 2 {
			get, name = p.Message, "DownlevelMessage"
		}
		value, err := read(get, name)
		if err != nil {
			return nil, err
		}
		appendText(value)
		appendLiteral(`<input type="hidden" name="`)
		id, err := read(p.ID, "ID")
		if err != nil {
			return nil, err
		}
		appendText(id)
		appendLiteral(`" id="`)
		id, err = read(p.ID, "ID")
		if err != nil {
			return nil, err
		}
		appendText(id)
		appendLiteral(`" value="`)
		value, err = read(p.ViewStateText, "ViewStateText")
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, pending("ViewStateText must be the nonnull original getter result")
		}
		appendText(value.Replace("\"", "&quot;"))
		appendLiteral(`">`)
		return out, nil
	}
	appendLiteral(`<textarea id="`)
	id, err := read(p.ID, "ID")
	if err != nil {
		return nil, err
	}
	appendText(id)
	appendLiteral(`" name="`)
	id, err = read(p.ID, "ID")
	if err != nil {
		return nil, err
	}
	appendText(id)
	appendLiteral(`"`)
	for _, dimension := range []struct {
		property, unit, attribute string
		divisor                   int32
		fallback                  string
	}{
		{"DownlevelColumns", "Width", " COLS=", 10, "40"},
		{"DownlevelRows", "Height", " ROWS=", 20, "7"},
	} {
		if p.IntProperty == nil {
			return nil, pending(dimension.property)
		}
		count, err := p.IntProperty(dimension.property)
		if err != nil {
			return nil, err
		}
		var formatted legacy.Text
		if count > 0 {
			count, err = p.IntProperty(dimension.property)
			if err != nil {
				return nil, err
			}
			if p.Int32ToString == nil {
				return nil, pending("Int32.ToString")
			}
			formatted, err = p.Int32ToString(count)
			if err != nil {
				return nil, err
			}
		} else {
			if p.UnitProperty == nil {
				return nil, pending(dimension.unit)
			}
			unit, err := p.UnitProperty(dimension.unit)
			if err != nil {
				return nil, err
			}
			if unit.Type == 1 {
				unit, err = p.UnitProperty(dimension.unit)
				if err != nil {
					return nil, err
				}
				if p.DoubleToString == nil {
					return nil, pending("Double.ToString")
				}
				text, err := p.DoubleToString(unit.Value)
				if err != nil {
					return nil, err
				}
				if p.Int32Parse == nil {
					return nil, pending("Int32.Parse")
				}
				count, err = p.Int32Parse(text)
				if err != nil {
					return nil, err
				}
				if p.Int32ToString == nil {
					return nil, pending("Int32.ToString")
				}
				formatted, err = p.Int32ToString(count / dimension.divisor)
				if err != nil {
					return nil, err
				}
			} else {
				formatted = legacy.TextFromString(dimension.fallback)
			}
		}
		appendLiteral(dimension.attribute)
		appendText(formatted)
	}
	appendLiteral(">")
	value, err := read(p.ViewStateText, "ViewStateText")
	if err != nil {
		return nil, err
	}
	appendText(value)
	appendLiteral("</TEXTAREA>")
	return out, nil
}
