package httpapp

import (
	"fmt"
	"strings"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapIndexEditPart struct {
	text legacy.Text
	kind string
}

type WapIndexEditTemplate struct{ parts []wapIndexEditPart }

func ParseWapIndexEditTemplate(cp936 []byte) (*WapIndexEditTemplate, error) {
	decoded, err := legacy.DecodeBytes(cp936, "cp936")
	if err != nil {
		return nil, err
	}
	const directive = `<%@ Page Language="C#" AutoEventWireup="true" CodeBehind="WapIndexEdit.aspx.cs" Inherits="KeLin.WebSite.admin.WapIndexEdit" %>`
	body := decoded.String()
	if !strings.HasPrefix(body, directive) {
		return nil, ErrAdminPreviewTemplate
	}
	body = body[len(directive):]
	page := &WapIndexEditTemplate{}
	counts := map[string]int{}
	for {
		start := strings.Index(body, "<%")
		if start < 0 {
			page.parts = append(page.parts, wapIndexEditPart{text: legacy.TextFromString(body)})
			break
		}
		page.parts = append(page.parts, wapIndexEditPart{text: legacy.TextFromString(body[:start])})
		body = body[start+2:]
		end := strings.Index(body, "%>")
		if end < 0 {
			return nil, ErrAdminPreviewTemplate
		}
		token := strings.Join(strings.Fields(body[:end]), "")
		kind := ""
		switch token {
		case "=myCss":
			kind = "css"
		case "=classid", "=this.classid":
			kind = "classid"
		case "=childid", "=this.childid":
			kind = "childid"
		case "=classVo.classname":
			kind = "classname"
		case "=base.SiteId":
			kind = "siteid"
		case "=base.http_start":
			kind = "http-start"
		case "=base.SID":
			kind = "sid"
		case "=strShowHtml":
			kind = "html"
		default:
			return nil, fmt.Errorf("%w: WapIndexEdit server block", ErrAdminPreviewTemplate)
		}
		counts[kind]++
		page.parts = append(page.parts, wapIndexEditPart{kind: kind})
		body = body[end+2:]
	}
	for kind, want := range map[string]int{"css": 1, "classid": 6, "childid": 2, "classname": 1, "siteid": 2, "http-start": 1, "sid": 1, "html": 1} {
		if counts[kind] != want {
			return nil, ErrAdminPreviewTemplate
		}
	}
	return page, nil
}

type WapIndexEditRenderSteps struct {
	SiteID, SID, HTTPStart func() (legacy.Text, error)
	BuilderText            func(*auth.WAPTextBuffer) (legacy.Text, error)
	ClassName              func(*auth.WAPClassModel) (legacy.Text, error)
	Write                  func(legacy.Text) error
}

// Writes stay segmented: a later property failure cannot erase reached static
// output. Field/property reads occur anew at each original expression marker.
func (p *WapIndexEditTemplate) Render(state *auth.WapIndexEditState, steps WapIndexEditRenderSteps) error {
	if p == nil || steps.Write == nil {
		return ErrAdminPreviewTemplate
	}
	write := func(text legacy.Text) error {
		if text != nil {
			text = append(legacy.Text{}, text...)
		}
		return steps.Write(text)
	}
	for _, part := range p.parts {
		if part.kind == "" {
			if err := write(part.text); err != nil {
				return err
			}
			continue
		}
		var text legacy.Text
		var err error
		read := func(get func() (legacy.Text, error)) (legacy.Text, error) {
			if get == nil {
				return nil, ErrAdminPreviewTemplate
			}
			return get()
		}
		switch part.kind {
		case "css":
			if state == nil {
				return legacy.ErrCLRNullString
			}
			// ASPX Response.Write(object) ignores null instead of dereferencing it.
			if state.CSS != nil {
				if steps.BuilderText != nil {
					text, err = steps.BuilderText(state.CSS)
				} else {
					text = append(legacy.Text{}, state.CSS.Text...)
				}
			}
		case "classid", "childid", "html":
			if state == nil {
				return legacy.ErrCLRNullString
			}
			switch part.kind {
			case "classid":
				text = state.ClassID
			case "childid":
				text = state.ChildID
			case "html":
				text = state.ShowHTML
			}
		case "classname":
			if state == nil || state.Class == nil {
				return legacy.ErrCLRNullString
			}
			if steps.ClassName != nil {
				text, err = steps.ClassName(state.Class)
			} else {
				text = state.Class.Name
			}
		case "siteid":
			text, err = read(steps.SiteID)
		case "http-start":
			text, err = read(steps.HTTPStart)
		case "sid":
			text, err = read(steps.SID)
		default:
			return ErrAdminPreviewTemplate
		}
		if err != nil {
			return err
		}
		if err := write(text); err != nil {
			return err
		}
	}
	return nil
}

var wapIndexEditCompiled struct {
	once sync.Once
	page *WapIndexEditTemplate
	err  error
}

func originalWapIndexEditTemplate() (*WapIndexEditTemplate, error) {
	wapIndexEditCompiled.once.Do(func() {
		raw, err := originalWapIndexEditBytes()
		if err != nil {
			wapIndexEditCompiled.err = err
			return
		}
		wapIndexEditCompiled.page, wapIndexEditCompiled.err = ParseWapIndexEditTemplate(raw)
	})
	return wapIndexEditCompiled.page, wapIndexEditCompiled.err
}
