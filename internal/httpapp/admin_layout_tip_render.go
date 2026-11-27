package httpapp

import (
	"errors"
	"fmt"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrAdminLayoutTipTemplate = errors.New("original Admin AddTop/AddDown template is unsupported")

type adminLayoutTipTemplatePart struct {
	text legacy.Text
	slot string
}

// AdminLayoutTipTemplate renders only the ASPX stage, after Page_Load returns.
// It neither loads reference files nor checks permissions, stores data or writes
// the success script already emitted by LoadAdminLayoutTip.
type AdminLayoutTipTemplate struct {
	parts []adminLayoutTipTemplatePart
}

func ParseAdminLayoutTipTemplate(originalCP936 []byte, down bool) (*AdminLayoutTipTemplate, error) {
	decoded, err := legacy.DecodeBytes(originalCP936, "cp936")
	if err != nil {
		return nil, err
	}
	page := "AddTop"
	if down {
		page = "AddDown"
	}
	directive := `<%@ Page Language="C#" AutoEventWireup="true" validateRequest="false" CodeBehind="` + page + `.aspx.cs" Inherits="KeLin.WebSite.admin.` + page + `" %>`
	body := decoded.String()
	if !strings.HasPrefix(body, directive) {
		return nil, fmt.Errorf("%w: %s Page directive", ErrAdminLayoutTipTemplate, page)
	}
	// Remove only the directive, not its surrounding original line separators.
	body = body[len(directive):]
	result := &AdminLayoutTipTemplate{}
	counts := map[string]int{"base.SiteId": 0, "classid": 0, "top": 0}
	for {
		start := strings.Index(body, "<%")
		if start < 0 {
			result.parts = append(result.parts, adminLayoutTipTemplatePart{text: legacy.TextFromString(body)})
			break
		}
		result.parts = append(result.parts, adminLayoutTipTemplatePart{text: legacy.TextFromString(body[:start])})
		body = body[start+2:]
		end := strings.Index(body, "%>")
		if end < 0 || !strings.HasPrefix(body, "=") {
			return nil, fmt.Errorf("%w: unknown server block", ErrAdminLayoutTipTemplate)
		}
		slot := strings.TrimSpace(body[1:end])
		if _, ok := counts[slot]; !ok {
			return nil, fmt.Errorf("%w: unknown expression %q", ErrAdminLayoutTipTemplate, slot)
		}
		counts[slot]++
		result.parts = append(result.parts, adminLayoutTipTemplatePart{slot: slot})
		body = body[end+2:]
	}
	for slot, count := range counts {
		if count != 1 {
			return nil, fmt.Errorf("%w: %s expression count %d", ErrAdminLayoutTipTemplate, slot, count)
		}
	}
	return result, nil
}

func (p *AdminLayoutTipTemplate) Render(state *auth.AdminLayoutTipState, siteID legacy.Text) (legacy.Text, error) {
	if p == nil || len(p.parts) == 0 {
		return nil, ErrAdminLayoutTipTemplate
	}
	if state == nil {
		return nil, legacy.ErrCLRNullString
	}
	output := legacy.Text{}
	for _, part := range p.parts {
		value := part.text
		switch part.slot {
		case "base.SiteId":
			value = siteID
		case "classid":
			value = state.ClassID
		case "top":
			value = state.Top
		}
		// Response.Write(string) emits null as empty and does not HTML-escape.
		// Append units directly so posted text is never reparsed as a template.
		output = append(output, value...)
	}
	return output, nil
}
