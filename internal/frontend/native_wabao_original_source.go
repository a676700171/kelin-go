package frontend

import (
	"errors"
	"html/template"
	"io"
)

// Original raw slots are transient conversion inputs, never response HTML.
// One whole-body ToWML and native value/DOM projection must follow this call.
type WaBaoOriginalChatSource struct{ Nickname, Content string }
type WaBaoOriginalBodySource struct {
	Error, FinalError, AdTop, AdDown string
	Chat                             []WaBaoOriginalChatSource
}

func NativeWaBaoConversionSource(w io.Writer, v WaBaoView, source WaBaoOriginalBodySource) error {
	if v.ConvertedBody != nil || v.Page != WaBaoIndex && v.Page != WaBaoHistory || v.AdTop != nil || v.AdDown != nil {
		return errors.New("waBao whole body needs its unconverted original source state")
	}
	if err := ValidateWaBaoView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return err
	}
	d := waBaoTemplateData{WaBaoView: v, Layout: layout, ErrorHTML: template.HTML(source.Error), FinalErrorHTML: template.HTML(source.FinalError), AdTopHTML: template.HTML(source.AdTop), AdDownHTML: template.HTML(source.AdDown)}
	if source.Error == "" {
		d.ErrorHTML, err = waBaoRich(v.Error, v.PageContext)
		if err != nil {
			return err
		}
	}
	if source.FinalError == "" {
		d.FinalErrorHTML, err = waBaoRich(v.FinalError, v.PageContext)
		if err != nil {
			return err
		}
	}
	// Pagination is already a typed native builder, NOT an earlier ToWML
	// fragment. Render its values into this one original conversion input.
	d.PaginationHTML, err = waBaoRich(v.Pagination, v.PageContext)
	if err != nil {
		return err
	}
	page := "wb-history"
	if v.Page == WaBaoHistory {
		if source.FinalError != "" || source.AdTop != "" || source.AdDown != "" || len(source.Chat) != 0 {
			return errors.New("history source acquired slots absent from original page")
		}
	} else {
		page = "wb-index"
		if source.Error != source.FinalError || len(source.Chat) != len(v.Index.ChatRows) || v.Index.Content != nil {
			return errors.New("index original error/chat/content source differs")
		}
		for i, p := range v.Index.Plays {
			mode, _ := waBaoModeFor(p.ID)
			d.Plays = append(d.Plays, waBaoPlayDisplay{p, mode.IndexLabel, i >= 5})
		}
		for i, row := range v.Index.ChatRows {
			d.ChatRows = append(d.ChatRows, waBaoChatDisplay{row, template.HTML(source.Chat[i].Nickname), template.HTML(source.Chat[i].Content), waBaoRowClass(i)})
		}
	}
	// Execute only a request-local clone; the shared layout must remain clonable.
	bodyTemplate, err := waBaoTemplate.Clone()
	if err != nil {
		return err
	}
	return bodyTemplate.ExecuteTemplate(w, page, d)
}
