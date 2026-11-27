package httpapp

import (
	"context"
	stdhtml "html"
	"io"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeMessageCanonicalChatHTML(source string) (string, error) {
	// Validate every source element/attribute before browser-equivalent repair,
	// so HTML5 cannot discard an unsafe document/control and hide the failure.
	z := html.NewTokenizer(strings.NewReader(source))
	consumed := 0
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		consumed += len(z.Raw())
		token := z.Token()
		switch kind {
		case html.TextToken:
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			if !nativeForumContentElements[token.Data] {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "aggregate HTML element boundary", Token: token.Data}
			}
			if kind == html.EndTagToken {
				continue
			}
			node := &html.Node{Type: html.ElementNode, Data: token.Data, DataAtom: atom.Lookup([]byte(token.Data)), Attr: token.Attr}
			var probe strings.Builder
			if e := html.Render(&probe, node); e != nil {
				return "", e
			}
			body := frontend.BookViewContent{HTML: probe.String()}
			if _, e := frontend.RenderBookViewContent(&body); e != nil {
				return "", e
			}
		default:
			return "", &NativeMemberMessageContentCapabilityError{Stage: "aggregate HTML lexical boundary", Token: "non-content token"}
		}
	}
	if z.Err() != io.EOF || consumed != len(source) {
		return "", auth.ErrNativeMemberMessage
	}
	contextNode := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	parts, e := html.ParseFragment(strings.NewReader(source), contextNode)
	if e != nil {
		return "", e
	}
	var result strings.Builder
	for _, node := range parts {
		if e := html.Render(&result, node); e != nil {
			return "", e
		}
	}
	body := frontend.BookViewContent{HTML: result.String()}
	validated, e := frontend.RenderBookViewContent(&body)
	return string(validated), e
}

func (s NativeMemberMessageService) chatAggregate(ctx context.Context, p nativeMessagePage, rows []repository.NativeMemberMessageRecord, system int64) (string, error) {
	if ctx == nil || p.page.user == nil || s.ProfileURL == nil {
		return "", auth.ErrNativeMemberMessage
	}
	var source legacy.Text
	appendText := func(text string) { source = append(source, legacy.TextFromString(text)...) }
	for _, row := range rows {
		message := row.Message
		if message == nil || message.SiteID != p.scope.SiteID || message.IsNew >= 2 || message.IsSystem != system {
			return "", auth.ErrNativeMemberMessage
		}
		outgoing := nativeMessageChatOutgoing(message, p.scope.UserID)
		head := row.HeadImage
		alt := "\u5bf9\u65b9\u5934\u50cf"
		if outgoing {
			head = legacy.TextFromString(p.page.user.HeadImg)
			alt = "\u6211\u7684\u5934\u50cf"
		}
		avatar, e := s.avatar(head, alt)
		if e != nil {
			return "", e
		}
		actor := strconv.FormatInt(message.UserID, 10)
		if outgoing {
			actor = strconv.FormatInt(p.scope.UserID, 10)
		}
		profile, e := s.ProfileURL(p.page.context.SiteID, actor, nativeMessageURL(p, frontend.MemberMessageDetailPath, url.Values{"id": {p.idText}}))
		if e != nil {
			return "", e
		}
		if e := frontend.MemberMessageURL(profile, p.page.context); e != nil {
			return "", e
		}
		date, e := legacy.FormatCLRVisitGeneralDateZhCN(message.AddTime)
		if e != nil {
			return "", e
		}
		appendText(`<div class="message-chat">`)
		if outgoing {
			appendText(`<span class="usertx userrm"><a href="` + stdhtml.EscapeString(profile) + `"><img src="` + stdhtml.EscapeString(avatar.URL) + `" alt="` + stdhtml.EscapeString(alt) + `"/></a></span><div class="r">`)
			source = append(source, message.Content...)
			appendText(`<span class="date">` + stdhtml.EscapeString(date.String()) + `</span></div></div>`)
		} else {
			class := "l"
			if p.idText == strconv.FormatInt(message.ID, 10) {
				class = "l2"
			}
			appendText(`<p><span class="usertx userlm"><a href="` + stdhtml.EscapeString(profile) + `"><img src="` + stdhtml.EscapeString(avatar.URL) + `" alt="` + stdhtml.EscapeString(alt) + `"/></a></span><div class="` + class + `">`)
			source = append(source, message.Content...)
			appendText(`<span class="date dl">` + stdhtml.EscapeString(date.String()) + `</span></div></p></div>`)
		}
	}
	if len(source) == 0 {
		return "", nil
	}
	in, e := s.messageContentInput(p, source)
	if e != nil {
		return "", e
	}
	converted, e := nativeMessageContentTransform(ctx, in)
	if e != nil {
		return "", e
	}
	return nativeMessageCanonicalChatHTML(converted)
}
