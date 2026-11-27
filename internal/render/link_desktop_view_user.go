package render

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"

	"kelin-go/internal/legacy"
)

var ErrLinkDesktopViewUserRenderPending = errors.New("original desktop viewUser render dependency is pending")
var ErrLinkDesktopViewUserTemplate = errors.New("original desktop viewUser template differs")

//go:embed assets/link-desktop-view-user-aspx.dat
var linkDesktopViewUserASPX []byte

// Values are the seven DataBinder.Eval results already converted to text at
// the original DataBind stage. Rendering must not move that work into the tail.
type LinkDesktopViewUserRow struct {
	BookTitle, BookAuthor, BookDate, BookRe legacy.Text
	BookClick, BookContent, BookPub         legacy.Text
}

type LinkDesktopViewUserPage struct {
	Rows                      []LinkDesktopViewUserRow
	LoadPageTime, CommandType legacy.Text
}

type LinkDesktopViewUserRenderSteps struct {
	// Owns the complete original HtmlForm rendering, including generated hidden
	// state and ClientScript placement. No invented viewstate or script is added.
	HtmlForm func(body legacy.Text) (legacy.Text, error)
}

type linkDesktopViewUserProgram struct{ literals []legacy.Text }

type linkDesktopViewUserTemplateParts struct {
	beforeForm, afterForm, beforeRows legacy.Text
	row, afterRows                    linkDesktopViewUserProgram
}

var linkDesktopViewUserParts, linkDesktopViewUserPartsError = parseLinkDesktopViewUserTemplate(linkDesktopViewUserASPX)

func linkDesktopViewUserTemplateError(part string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopViewUserTemplate, part)
}

func linkDesktopViewUserCompile(source string, markers []string) (linkDesktopViewUserProgram, error) {
	program := linkDesktopViewUserProgram{}
	for _, marker := range markers {
		if strings.Count(source, marker) != 1 {
			return program, linkDesktopViewUserTemplateError("expression " + marker)
		}
		at := strings.Index(source, marker)
		literal := source[:at]
		if strings.Contains(literal, "<%") {
			return program, linkDesktopViewUserTemplateError("expression order")
		}
		program.literals = append(program.literals, legacy.TextFromString(literal))
		source = source[at+len(marker):]
	}
	if strings.Contains(source, "<%") {
		return program, linkDesktopViewUserTemplateError("unhandled expression")
	}
	program.literals = append(program.literals, legacy.TextFromString(source))
	return program, nil
}

func parseLinkDesktopViewUserTemplate(data []byte) (linkDesktopViewUserTemplateParts, error) {
	parts := linkDesktopViewUserTemplateParts{}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(data)
	if err != nil {
		return parts, fmt.Errorf("%w: CP936 decode: %w", ErrLinkDesktopViewUserTemplate, err)
	}
	source := string(decoded)
	for _, directive := range []string{
		`<%@ Page Language="C#" AutoEventWireup="true" Codebehind="viewUser.aspx.cs" Inherits="KeLin.WebSite.link.viewUser" %>`,
		`<%@ Register Assembly="AspNetPager" Namespace="Wuqi.Webdiyer" TagPrefix="webdiyer" %>`,
	} {
		if strings.Count(source, directive) != 1 {
			return parts, linkDesktopViewUserTemplateError("page directive")
		}
		source = strings.Replace(source, directive, "", 1)
	}
	if strings.Count(source, `<head runat="server">`) != 1 {
		return parts, linkDesktopViewUserTemplateError("head")
	}
	source = strings.Replace(source, `<head runat="server">`, "<head>", 1)
	const formOpen = `<form id="form1" runat="server">`
	const formClose = `</form>`
	if strings.Count(source, formOpen) != 1 || strings.Count(source, formClose) != 1 {
		return parts, linkDesktopViewUserTemplateError("HtmlForm")
	}
	formStart := strings.Index(source, formOpen)
	formEnd := strings.Index(source, formClose)
	if formEnd < formStart+len(formOpen) {
		return parts, linkDesktopViewUserTemplateError("HtmlForm order")
	}
	parts.beforeForm = legacy.TextFromString(source[:formStart])
	parts.afterForm = legacy.TextFromString(source[formEnd+len(formClose):])
	body := source[formStart+len(formOpen) : formEnd]
	const repeaterOpen = `<asp:Repeater ID="TopRepeater" runat="server">`
	const repeaterClose = `</asp:Repeater>`
	if strings.Count(body, repeaterOpen) != 1 || strings.Count(body, repeaterClose) != 1 {
		return parts, linkDesktopViewUserTemplateError("TopRepeater")
	}
	repeaterStart := strings.Index(body, repeaterOpen)
	repeaterEnd := strings.Index(body, repeaterClose)
	if repeaterEnd < repeaterStart+len(repeaterOpen) {
		return parts, linkDesktopViewUserTemplateError("TopRepeater order")
	}
	beforeRows := body[:repeaterStart]
	if strings.Contains(beforeRows, "<%") {
		return parts, linkDesktopViewUserTemplateError("before TopRepeater expression")
	}
	parts.beforeRows = legacy.TextFromString(beforeRows)
	inside := body[repeaterStart+len(repeaterOpen) : repeaterEnd]
	const itemOpen = `<ItemTemplate>`
	const itemClose = `</ItemTemplate>`
	if strings.Count(inside, itemOpen) != 1 || strings.Count(inside, itemClose) != 1 {
		return parts, linkDesktopViewUserTemplateError("ItemTemplate")
	}
	itemStart, itemEnd := strings.Index(inside, itemOpen), strings.Index(inside, itemClose)
	if itemEnd < itemStart+len(itemOpen) || strings.TrimSpace(inside[:itemStart]) != "" || strings.TrimSpace(inside[itemEnd+len(itemClose):]) != "" {
		return parts, linkDesktopViewUserTemplateError("ItemTemplate contents")
	}
	parts.row, err = linkDesktopViewUserCompile(inside[itemStart+len(itemOpen):itemEnd], []string{
		`<%# DataBinder.Eval(Container.DataItem,"book_title")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_author")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_date")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_re")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_click")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_content")%>`,
		`<%# DataBinder.Eval(Container.DataItem,"book_pub")%>`,
	})
	if err != nil {
		return parts, err
	}
	parts.afterRows, err = linkDesktopViewUserCompile(body[repeaterEnd+len(repeaterClose):], []string{
		`<%=loadpagetime %>`, `<%=strCommandType%>`,
	})
	if err != nil {
		return parts, err
	}
	if strings.Contains(source[:formStart], "<%") || strings.Contains(source[formEnd+len(formClose):], "<%") {
		return parts, linkDesktopViewUserTemplateError("outside HtmlForm expression")
	}
	return parts, nil
}

func appendLinkDesktopViewUserProgram(out legacy.Text, program linkDesktopViewUserProgram, values []legacy.Text) legacy.Text {
	for i, value := range values {
		out = append(out, program.literals[i]...)
		out = append(out, value...)
	}
	return append(out, program.literals[len(values)]...)
}

// Renders logical SOURCE fragments, not a claimed native WebForms Write trace.
// Raw values remain UTF-16 until the caller's actual response encoding boundary.
func RenderLinkDesktopViewUser(page LinkDesktopViewUserPage, steps LinkDesktopViewUserRenderSteps) (legacy.Text, error) {
	if linkDesktopViewUserPartsError != nil {
		return nil, linkDesktopViewUserPartsError
	}
	if steps.HtmlForm == nil {
		return nil, fmt.Errorf("%w: HtmlForm/ClientScript renderer", ErrLinkDesktopViewUserRenderPending)
	}
	parts := linkDesktopViewUserParts
	body := append(legacy.Text{}, parts.beforeRows...)
	for _, row := range page.Rows {
		body = appendLinkDesktopViewUserProgram(body, parts.row, []legacy.Text{
			row.BookTitle, row.BookAuthor, row.BookDate, row.BookRe,
			row.BookClick, row.BookContent, row.BookPub,
		})
	}
	body = appendLinkDesktopViewUserProgram(body, parts.afterRows, []legacy.Text{page.LoadPageTime, page.CommandType})
	form, err := steps.HtmlForm(body)
	if err != nil {
		return nil, err
	}
	if len(form) == 0 {
		return nil, fmt.Errorf("%w: empty HtmlForm fragment", ErrLinkDesktopViewUserRenderPending)
	}
	out := append(legacy.Text{}, parts.beforeForm...)
	out = append(out, form...)
	return append(out, parts.afterForm...), nil
}
