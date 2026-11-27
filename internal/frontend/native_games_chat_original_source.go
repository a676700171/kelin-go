package frontend

import (
	"errors"
	"html/template"
	"io"
	"unicode/utf8"
)

// Raw strings are transient inputs to one original conversion, never response
// HTML. The backend owns their provenance and the request-bound attempt guard.
type GamesChatOriginalRowSource struct {
	GameName, Nickname, Content string
}

type GamesChatOriginalBodySource struct {
	Error, GameName string
	Rows            []GamesChatOriginalRowSource
	// Native original typed builders only; do not translate these with ToWML
	// or UBB before inserting them into the one complete source body.
	Pagination, GetVS *HomepageContent
}

func NativeGamesChatConversationSource(w io.Writer, v GamesChatView, source GamesChatOriginalBodySource) error {
	if w == nil {
		return errors.New("games/chat original source writer is missing")
	}
	v.PageContext = ClonePageContext(v.PageContext)
	if err := validateGamesChatView(v, true); err != nil {
		return err
	}
	if len(source.Rows) != len(v.Conversation.Rows) || source.GameName != v.Conversation.GameName || v.SourceVersion != "1" && source.GetVS != nil {
		return errors.New("games/chat whole source differs from original row/name/slot metadata")
	}
	if !utf8.ValidString(source.Error) || !utf8.ValidString(source.GameName) {
		return errors.New("invalid games/chat raw original source")
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return err
	}
	d := gamesChatRenderData{GamesChatView: v, Layout: layout, ErrorHTML: template.HTML(source.Error)}
	gamesChatConversationLabels(&d)
	d.ParentGameNameHTML = template.HTML(source.GameName)
	d.PaginationHTML, err = gamesChatRich(source.Pagination, v.PageContext)
	if err != nil {
		return err
	}
	d.GetVSHTML, err = gamesChatRich(source.GetVS, v.PageContext)
	if err != nil {
		return err
	}
	for i, row := range v.Conversation.Rows {
		raw := source.Rows[i]
		if raw.GameName != row.GameName || !utf8.ValidString(raw.GameName) || !utf8.ValidString(raw.Nickname) || !utf8.ValidString(raw.Content) {
			return errors.New("games/chat raw original row differs from its metadata")
		}
		class := "line1"
		if i%2 != 0 {
			class = "line2"
		}
		d.Rows = append(d.Rows, gamesChatRenderedRow{GamesChatRow: row, Class: class,
			GameNameHTML: template.HTML(raw.GameName), NicknameHTML: template.HTML(raw.Nickname), ContentHTML: template.HTML(raw.Content)})
	}
	// Render the existing named body, not the page chrome. In Source1 the
	// WML paragraph/go/postfield semantics are projected to valid native HTML:
	// flow container + form, optional input id con{r}tent mapped to POST content,
	// and an unnamed submit button. No WML widget executes in a browser.
	// Execute only a request-local clone; the shared layout must remain clonable.
	bodyTemplate, err := gamesChatTemplate.Clone()
	if err != nil {
		return err
	}
	var body layoutBuffer
	if err := bodyTemplate.ExecuteTemplate(&body, "gc-conversation", d); err != nil {
		return err
	}
	_, err = io.WriteString(w, body.String())
	return err
}
