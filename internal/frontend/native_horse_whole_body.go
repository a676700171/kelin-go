package frontend

import (
	"context"
	"errors"
	"html/template"
	"io"
	"strings"
)

func horseWhole(kind HorsePageKind) bool {
	return kind == HorseIndex || kind == HorseHistory || kind == HorseBets || kind == HorseInfo
}
func horseCloneString(p *string) *string {
	if p == nil {
		return nil
	}
	s := *p
	return &s
}
func cloneHorseWholeSource(source *HorseWholeSource) *HorseWholeSource {
	if source == nil {
		return nil
	}
	v := *source
	if v.Index != nil {
		x := *v.Index
		x.AdTop = horseCloneString(x.AdTop)
		x.AdDown = horseCloneString(x.AdDown)
		x.Chats = horseWholeCloneSlice(x.Chats)
		for i := range x.Chats {
			x.Chats[i].Nickname = horseCloneString(x.Chats[i].Nickname)
			x.Chats[i].Content = horseCloneString(x.Chats[i].Content)
		}
		v.Index = &x
	}
	if v.History != nil {
		x := *v.History
		x.Error = horseCloneString(x.Error)
		x.Pagination = horseCloneString(x.Pagination)
		v.History = &x
	}
	if v.Bets != nil {
		x := *v.Bets
		x.Error = horseCloneString(x.Error)
		x.Pagination = horseCloneString(x.Pagination)
		x.Nicknames = horseWholeCloneSlice(x.Nicknames)
		for i := range x.Nicknames {
			x.Nicknames[i] = horseCloneString(x.Nicknames[i])
		}
		v.Bets = &x
	}
	return &v
}

// Safe rich fields retain the native value/DOM ownership ledger, but are not
// conversion inputs. Exact source-slot shape binds the separate raw captures.
func horseWholeBindings(v HorsePageView) (map[*HomepageContent]string, error) {
	p := v.WholeSource
	if p == nil || !p.SourceConfirmed || !horseWhole(v.Kind) {
		return nil, errors.New("horse actual whole source capture missing")
	}
	count := 0
	for _, b := range []bool{p.Index != nil, p.History != nil, p.Bets != nil, p.Info} {
		if b {
			count++
		}
	}
	if count != 1 {
		return nil, errors.New("horse whole raw payload mixed")
	}
	bound := make(map[*HomepageContent]string)
	var failure error
	bind := func(content *HomepageContent, raw *string) {
		if (content == nil) != (raw == nil) {
			if failure == nil {
				failure = errors.New("horse raw/native slot null shape differs")
			}
			return
		}
		if raw == nil {
			return
		}
		if !horseText(*raw) {
			if failure == nil {
				failure = errors.New("horse raw slot exceeds source limits")
			}
			return
		}
		if previous, ok := bound[content]; ok && previous != *raw {
			if failure == nil {
				failure = errors.New("horse aliased native slots bind different raw values")
			}
			return
		}
		bound[content] = *raw
	}
	switch v.Kind {
	case HorseIndex:
		if p.Index == nil || v.Index == nil {
			return nil, errors.New("horse raw index missing")
		}
		bind(v.Index.AdTop, p.Index.AdTop)
		bind(v.Index.AdDown, p.Index.AdDown)
		if (v.Index.ChatRows == nil) != (p.Index.Chats == nil) || len(v.Index.ChatRows) != len(p.Index.Chats) {
			return nil, errors.New("horse raw chat list shape/order differs")
		}
		for i, row := range v.Index.ChatRows {
			bind(row.Nickname, p.Index.Chats[i].Nickname)
			bind(row.Content, p.Index.Chats[i].Content)
		}
	case HorseHistory:
		if p.History == nil || v.History == nil {
			return nil, errors.New("horse raw history missing")
		}
		bind(v.Error, p.History.Error)
		bind(v.History.Pagination, p.History.Pagination)
	case HorseBets:
		if p.Bets == nil || v.Bets == nil {
			return nil, errors.New("horse raw records missing")
		}
		bind(v.Error, p.Bets.Error)
		bind(v.Bets.Pagination, p.Bets.Pagination)
		if (v.Bets.Rows == nil) != (p.Bets.Nicknames == nil) || len(v.Bets.Rows) != len(p.Bets.Nicknames) {
			return nil, errors.New("horse raw record names shape/order differs")
		}
		for i, row := range v.Bets.Rows {
			if row.UserID == v.UserID {
				if p.Bets.Nicknames[i] != nil {
					return nil, errors.New("horse hidden self nickname has raw slot")
				}
			} else {
				bind(row.Nickname, p.Bets.Nicknames[i])
			}
		}
	case HorseInfo:
		if !p.Info || v.Info == nil {
			return nil, errors.New("horse complete raw rules source missing")
		}
	}
	return bound, failure
}

// One cloned original-body template prepares the sole raw ToWML input. It is
// not a response, a compatibility executor or proof that conversion succeeded.
func HorseWholeBodySource(source HorsePageView) (string, error) {
	if err := ValidateHorsePageView(source); err != nil {
		return "", err
	}
	v := CloneHorsePageView(source)
	bound, err := horseWholeBindings(v)
	if err != nil {
		return "", err
	}
	ready, err := newPageLayout(v.PageContext, horseTitle(v))
	if err != nil {
		return "", err
	}
	t, err := horseTemplate.Clone()
	if err != nil {
		return "", err
	}
	t.Funcs(template.FuncMap{"hrich": func(content *HomepageContent, page PageContext) (template.HTML, error) {
		if raw, ok := bound[content]; ok {
			return template.HTML(raw), nil
		}
		return horseRich(content, page)
	}})
	var raw layoutBuffer
	d := horseDisplay{HorsePageView: v, Layout: ready, Compact: v.SourceVersion == "1", Title: horseTitle(v)}
	if err := t.ExecuteTemplate(&raw, "horse-original-body", d); err != nil {
		return "", err
	}
	return raw.String(), nil
}

func RenderHorsePageWithWhole(w io.Writer, ctx context.Context, source HorsePageView, service HorsePageService) error {
	if w == nil || ctx == nil {
		return errors.New("horse writer/context required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateHorsePageView(source); err != nil {
		return err
	}
	v := CloneHorsePageView(source)
	ready, err := newPageLayout(v.PageContext, horseTitle(v))
	if err != nil {
		return err
	}
	d := horseDisplay{HorsePageView: v, Layout: ready, Compact: v.SourceVersion == "1", Title: horseTitle(v), Whole: horseWhole(v.Kind)}
	if d.Whole {
		if nativeServiceMissing(service) {
			return errors.New("horse real whole converter required")
		}
		raw, err := HorseWholeBodySource(v)
		if err != nil {
			return err
		}
		converted, err := service.ConvertHorseWholeBody(ctx, v.Kind, horseClonePageContext(v.PageContext), raw)
		if err != nil {
			return err
		}
		if converted == nil {
			return errors.New("horse whole converter omitted body")
		}
		d.WholeBody, err = horseRich(horseCloneContent(converted), v.PageContext)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(d.WholeBody)) == "" {
			return errors.New("horse whole converter empty body")
		}
	}
	var out layoutBuffer
	if err := renderNativeLayout(&out, horseTemplate, "native_horse.html", v.CustomLayout, nativeLayoutData{Layout: ready, Page: d}); err != nil {
		return err
	}
	if err := horseMainMarkers(out.Bytes(), 1); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}

func horseWholeCloneSlice[T any](source []T) []T {
	if source == nil {
		return nil
	}
	owned := make([]T, len(source))
	copy(owned, source)
	return owned
}

func horseTopAdPresent(v HorsePageView) bool {
	return v.WholeSource != nil && v.WholeSource.Index != nil &&
		v.WholeSource.Index.AdTop != nil && *v.WholeSource.Index.AdTop != ""
}
