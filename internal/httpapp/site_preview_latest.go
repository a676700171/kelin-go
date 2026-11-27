package httpapp

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrSitePreviewLatestTemplate = errors.New("latest-only SitePreview static template differs")

func countSitePreviewLatestText(value legacy.Text, needle string) int {
	find, count := legacy.TextFromString(needle), 0
	for i := 0; i+len(find) <= len(value); i++ {
		if slices.Equal(value[i:i+len(find)], find) {
			count++
		}
	}
	return count
}

func (p *SitePreviewTemplate) latestTemplate(defaults int) (*SitePreviewTemplate, error) {
	if p == nil || p.loopStart < 0 || p.loopEnd <= p.loopStart || p.loopEnd >= len(p.parts) ||
		p.parts[p.loopStart].kind != "loop" || p.parts[p.loopEnd].kind != "end" {
		return nil, ErrSitePreviewLatestTemplate
	}
	placeholder := "<option value=\"\" disabled>\u65b0\u7248\u6392\u7248 / CSS\u6837\u5f0f</option>"
	if defaults == 0 {
		placeholder = "<option value=\"\" disabled selected>\u672a\u8bbe\u7f6e\u9ed8\u8ba4\u65b0\u7248\u6837\u5f0f</option>"
	} else if defaults > 1 {
		placeholder = "<option value=\"\" disabled selected>\u5b58\u5728\u591a\u4e2a\u9ed8\u8ba4\u65b0\u7248\u6837\u5f0f</option>"
	}
	const selector = "<select name=\"css\" onChange='changelocation(document.sitepv.css.options[document.sitepv.css.selectedIndex].value)'>"
	changes := []struct{ before, after string }{
		{"<option value =\"0\">\u8bf7\u9009\u62e9CSS\u6837\u5f0f</option>", placeholder},
		{"<option value =\"0\">\u4e0d\u4f7f\u7528(WAP1.0)</option>", ""},
		{selector, "<span>\u65b0\u7248\u6392\u7248 / CSS\u6837\u5f0f</span> " + selector},
		{"if(document.sitepv.css.value==\"0\"){", "if(document.sitepv.css.value==\"\" || document.sitepv.css.value==\"0\"){"},
		{"function changelocation(css) {", "function changelocation(css) {\r\n        if (css == \"\" || css == \"0\") { return; }"},
	}
	copy := *p
	copy.parts = append([]sitePreviewPart{}, p.parts...)
	for _, change := range changes {
		count := 0
		for _, part := range copy.parts {
			if part.kind == "" {
				count += countSitePreviewLatestText(part.text, change.before)
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("%w: fragment %q occurs %d times", ErrSitePreviewLatestTemplate, change.before, count)
		}
		for i, part := range copy.parts {
			if part.kind == "" && countSitePreviewLatestText(part.text, change.before) != 0 {
				copy.parts[i].text = part.text.Replace(change.before, change.after)
			}
		}
	}
	return &copy, nil
}

// This opt-in display policy retains real CSS rows and the original form write
// chain. Ambiguous defaults are shown explicitly, never repaired in storage.
func (p *SitePreviewTemplate) RenderLatest(list []*auth.WAP2StyleModel, steps SitePreviewRenderSteps) error {
	defaults := 0
	for _, model := range list {
		if model != nil && model.StyleType == 1 {
			defaults++
		}
	}
	page, err := p.latestTemplate(defaults)
	if err != nil {
		return err
	}
	var rows []*auth.WAP2StyleModel
	if list != nil {
		rows = make([]*auth.WAP2StyleModel, len(list))
	}
	for i, model := range list {
		if model != nil {
			copy := *model
			if defaults != 1 && copy.StyleType == 1 {
				copy.StyleType = 0
			}
			rows[i] = &copy
		}
	}
	return page.Render(rows, steps)
}
