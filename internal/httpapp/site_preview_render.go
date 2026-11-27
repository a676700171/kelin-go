package httpapp

import (
	"fmt"
	"strings"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type sitePreviewPart struct {
	text legacy.Text
	kind string
}

type SitePreviewTemplate struct {
	parts              []sitePreviewPart
	loopStart, loopEnd int
}

func ParseSitePreviewTemplate(cp936 []byte) (*SitePreviewTemplate, error) {
	decoded, err := legacy.DecodeBytes(cp936, "cp936")
	if err != nil {
		return nil, err
	}
	const directives = `<%@ Page Language="C#" AutoEventWireup="true" CodeBehind="SitePreview.aspx.cs" Inherits="KeLin.WebSite.admin.SitePreview" %><%@ Import namespace="KeLin.ClassManager.Tool" %>`
	body := decoded.String()
	if !strings.HasPrefix(body, directives) {
		return nil, ErrAdminPreviewTemplate
	}
	body = body[len(directives):]
	page := &SitePreviewTemplate{loopStart: -1, loopEnd: -1}
	counts := map[string]int{}
	for {
		start := strings.Index(body, "<%")
		if start < 0 {
			page.parts = append(page.parts, sitePreviewPart{text: legacy.TextFromString(body)})
			break
		}
		page.parts = append(page.parts, sitePreviewPart{text: legacy.TextFromString(body[:start])})
		body = body[start+2:]
		end := strings.Index(body, "%>")
		if end < 0 {
			return nil, ErrAdminPreviewTemplate
		}
		token := strings.Join(strings.Fields(body[:end]), "")
		part := sitePreviewPart{}
		switch token {
		case `Session["reflashJump"]="eidt";`:
			part.kind = "session"
		case `=base.SiteId`:
			part.kind = "site"
		case `=base.SID`:
			part.kind = "sid"
		case `=this.GetMyDomain()`:
			part.kind = "domain"
		case `if("1".Equals(WapTool.KL_OpenCache))Response.Write("` + "\u5f00\u542f\u4e2d" + `");elseResponse.Write("` + "\u5173\u95ed\u4e2d" + `");`:
			part.kind = "cache"
		case `for(inti=0;(volist!=null&&i<volist.Count);i++){`:
			part.kind = "loop"
			page.loopStart = len(page.parts)
		case `=volist[i].ID`:
			part.kind = "id"
		case `if(volist[i].style_type==1){Response.Write("selected");}`:
			part.kind = "selected"
		case `if((volist[i].style_name.ToString()).Length>6){Response.Write(volist[i].style_name.ToString().Substring(0,6));}else{Response.Write(volist[i].style_name.ToString());}`:
			part.kind = "name"
		case `if(volist[i].style_type==1){Response.Write("` + "\u221a" + `");}`:
			part.kind = "check"
		case `}`:
			part.kind = "end"
			page.loopEnd = len(page.parts)
		default:
			return nil, fmt.Errorf("%w: SitePreview server block", ErrAdminPreviewTemplate)
		}
		counts[part.kind]++
		page.parts = append(page.parts, part)
		body = body[end+2:]
	}
	for kind, want := range map[string]int{"session": 1, "site": 1, "sid": 1, "domain": 2, "cache": 1, "loop": 1, "id": 1, "selected": 1, "name": 1, "check": 1, "end": 1} {
		if counts[kind] != want {
			return nil, ErrAdminPreviewTemplate
		}
	}
	if page.loopStart < 0 || page.loopEnd <= page.loopStart {
		return nil, ErrAdminPreviewTemplate
	}
	return page, nil
}

type SitePreviewRenderSteps struct {
	SetReflashJump                      func(legacy.Text) error
	SiteID, SID, MyDomain, CacheEnabled func() (legacy.Text, error)
	Int64Text                           func(int64) (legacy.Text, error)
	Write                               func(legacy.Text) error
}

func (p *SitePreviewTemplate) Render(list []*auth.WAP2StyleModel, steps SitePreviewRenderSteps) error {
	if p == nil || steps.Write == nil {
		return ErrAdminPreviewTemplate
	}
	value := func(read func() (legacy.Text, error)) error {
		if read == nil {
			return ErrAdminPreviewTemplate
		}
		text, err := read()
		if err != nil {
			return err
		}
		return steps.Write(text)
	}
	renderOption := func(model *auth.WAP2StyleModel) error {
		for _, part := range p.parts[p.loopStart+1 : p.loopEnd] {
			if part.kind == "" {
				if err := steps.Write(part.text); err != nil {
					return err
				}
				continue
			}
			if model == nil {
				return legacy.ErrCLRNullString
			}
			var text legacy.Text
			switch part.kind {
			case "id":
				format := steps.Int64Text
				if format == nil {
					format = legacy.FormatCLRMembershipInt64ZhCN
				}
				var err error
				text, err = format(model.ID)
				if err != nil {
					return err
				}
			case "selected":
				if model.StyleType == 1 {
					text = legacy.TextFromString("selected")
				}
			case "name":
				if model.StyleName == nil {
					return legacy.ErrCLRNullString
				}
				text = model.StyleName
				if len(text) > 6 {
					text = text[:6]
				}
			case "check":
				if model.StyleType == 1 {
					text = legacy.TextFromString("\u221a")
				}
			default:
				return ErrAdminPreviewTemplate
			}
			if err := steps.Write(text); err != nil {
				return err
			}
		}
		return nil
	}
	for i := 0; i < len(p.parts); i++ {
		part := p.parts[i]
		var err error
		switch part.kind {
		case "session":
			if steps.SetReflashJump == nil {
				return ErrAdminPreviewTemplate
			}
			err = steps.SetReflashJump(legacy.TextFromString("eidt"))
		case "site":
			err = value(steps.SiteID)
		case "sid":
			err = value(steps.SID)
		case "domain":
			err = value(steps.MyDomain)
		case "cache":
			if steps.CacheEnabled == nil {
				return ErrAdminPreviewTemplate
			}
			var enabled legacy.Text
			enabled, err = steps.CacheEnabled()
			if err == nil {
				text := "\u5173\u95ed\u4e2d"
				if enabled.String() == "1" {
					text = "\u5f00\u542f\u4e2d"
				}
				err = steps.Write(legacy.TextFromString(text))
			}
		case "loop":
			for _, model := range list {
				if err = renderOption(model); err != nil {
					break
				}
			}
			i = p.loopEnd
		case "":
			err = steps.Write(part.text)
		default:
			return ErrAdminPreviewTemplate
		}
		if err != nil {
			return err
		}
	}
	return nil
}

var sitePreviewCompiled struct {
	once sync.Once
	page *SitePreviewTemplate
	err  error
}

func originalSitePreviewTemplate() (*SitePreviewTemplate, error) {
	sitePreviewCompiled.once.Do(func() {
		raw, err := originalAdminPreviewBytes("SitePreview")
		if err != nil {
			sitePreviewCompiled.err = err
			return
		}
		sitePreviewCompiled.page, sitePreviewCompiled.err = ParseSitePreviewTemplate(raw)
	})
	return sitePreviewCompiled.page, sitePreviewCompiled.err
}
