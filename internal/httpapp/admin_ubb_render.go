package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"kelin-go/internal/legacy"
)

var ErrAdminPreviewTemplate = errors.New("original admin preview template dependency is unsupported")

type adminUBBPart struct {
	text legacy.Text
	kind string
}

type AdminUBBTemplate struct{ parts []adminUBBPart }

// The two ASPX conditions remain separate evaluations during rendering.
func ParseAdminUBBTemplate(cp936 []byte) (*AdminUBBTemplate, error) {
	decoded, err := legacy.DecodeBytes(cp936, "cp936")
	if err != nil {
		return nil, err
	}
	body := decoded.String()
	const directive = `<%@ Page Language="C#" AutoEventWireup="true" Codebehind="ubb.aspx.cs" Inherits="KeLin.WebSite.admin.ubb" %>`
	if !strings.HasPrefix(body, directive) {
		return nil, fmt.Errorf("%w: UBB Page directive", ErrAdminPreviewTemplate)
	}
	body = body[len(directive):]
	result := &AdminUBBTemplate{}
	phase, conditions, hosts := 0, 0, 0
	for {
		at := strings.Index(body, "<%")
		if at < 0 {
			result.parts = append(result.parts, adminUBBPart{text: legacy.TextFromString(body)})
			break
		}
		result.parts = append(result.parts, adminUBBPart{text: legacy.TextFromString(body[:at])})
		body = body[at+2:]
		end := strings.Index(body, "%>")
		if end < 0 {
			return nil, ErrAdminPreviewTemplate
		}
		token := strings.Join(strings.Fields(body[:end]), "")
		part := adminUBBPart{}
		switch token {
		case `if(GetRequestValue("types")!="WEB"){`:
			if phase != 0 {
				return nil, ErrAdminPreviewTemplate
			}
			phase, part.kind = 1, "if"
			conditions++
		case `}else{`:
			if phase != 1 {
				return nil, ErrAdminPreviewTemplate
			}
			phase, part.kind = 2, "else"
		case `}`:
			if phase != 2 {
				return nil, ErrAdminPreviewTemplate
			}
			phase, part.kind = 0, "end"
		case `=this.http_start`:
			part.kind = "host"
			hosts++
		default:
			return nil, fmt.Errorf("%w: UBB server block", ErrAdminPreviewTemplate)
		}
		result.parts = append(result.parts, part)
		body = body[end+2:]
	}
	if phase != 0 || conditions != 2 || hosts != 1 {
		return nil, fmt.Errorf("%w: UBB block shape", ErrAdminPreviewTemplate)
	}
	return result, nil
}

type AdminUBBRenderSteps struct {
	GetRequestValue func(legacy.Text) (legacy.Text, error)
	HTTPStart       func() (legacy.Text, error)
	Write           func(legacy.Text) error
}

func (p *AdminUBBTemplate) Render(steps AdminUBBRenderSteps) error {
	if p == nil || steps.Write == nil {
		return ErrAdminPreviewTemplate
	}
	active := true
	for _, part := range p.parts {
		switch part.kind {
		case "if":
			if steps.GetRequestValue == nil {
				return ErrAdminPreviewTemplate
			}
			value, err := steps.GetRequestValue(legacy.TextFromString("types"))
			if err != nil {
				return err
			}
			active = !slices.Equal(value, legacy.TextFromString("WEB"))
		case "else":
			active = !active
		case "end":
			active = true
		case "host":
			if active {
				if steps.HTTPStart == nil {
					return ErrAdminPreviewTemplate
				}
				value, err := steps.HTTPStart()
				if err != nil {
					return err
				}
				if err := steps.Write(value); err != nil {
					return err
				}
			}
		default:
			if active {
				if err := steps.Write(part.text); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

var adminUBBCompiled struct {
	once sync.Once
	page *AdminUBBTemplate
	err  error
}

func originalAdminUBBTemplate() (*AdminUBBTemplate, error) {
	adminUBBCompiled.once.Do(func() {
		raw, err := originalAdminPreviewBytes("ubb")
		if err != nil {
			adminUBBCompiled.err = err
			return
		}
		adminUBBCompiled.page, adminUBBCompiled.err = ParseAdminUBBTemplate(raw)
	})
	return adminUBBCompiled.page, adminUBBCompiled.err
}
