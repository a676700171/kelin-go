package httpapp

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"

	"kelin-go/internal/frontend"
)

// This consumer requires the ACKed additive frontend terminal payload.
var _ frontend.ClanTerminalService = (*NativeClanService)(nil)

type nativeClanTerminalClaimKey struct{}
type nativeClanTerminalClaimFrame struct {
	service     *NativeClanService
	request     *http.Request
	context     context.Context
	url         url.URL
	fingerprint [32]byte
	terminal    frontend.ClanTerminalView
	document    *frontend.ClanTerminalDocument
	claimed     atomic.Bool
}

func nativeClanCloneTerminalDocument(document *frontend.ClanTerminalDocument) *frontend.ClanTerminalDocument {
	return frontend.CloneClanTerminalDocument(document)
}

func nativeClanCloneTerminalView(view frontend.ClanTerminalView) frontend.ClanTerminalView {
	return frontend.CloneClanTerminalView(view)
}

func nativeClanTerminalCredentialName(name string) bool {
	switch strings.ToLower(name) {
	case "n", "needpassword", "password", "passwd", "logpass", "changepw", "checkcode", "kl_checkcode":
		return true
	default:
		return false
	}
}

func nativeClanTerminalSecretFreeURL(target string, depth int) bool {
	if depth > 3 {
		return false
	}
	// Original GetUrlQueryString and business backurl values may be relative
	// to http_start. Validate the same local path without rewriting its value.
	if !strings.HasPrefix(target, "/") {
		parsed, err := url.Parse(target)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Path == "" {
			return false
		}
		target = "/" + target
	}
	checked, err := frontend.NativePageURL(target)
	if err != nil {
		return false
	}
	parsed, err := url.Parse(checked)
	if err != nil {
		return false
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return false
	}
	for name, values := range query {
		if nativeClanTerminalCredentialName(name) {
			return false
		}
		if strings.EqualFold(name, "backurl") || strings.EqualFold(name, "return") {
			for _, value := range values {
				if !nativeClanTerminalSecretFreeURL(value, depth+1) {
					return false
				}
			}
		}
	}
	return true
}

func nativeClanTerminalClaimShape(view frontend.ClanTerminalView) bool {
	if !view.TerminalConfirmed || !view.OriginalPresentationConfirmed || view.Source == nil || !view.Source.SourceConfirmed || view.Source.ExpectedDocument == nil || view.Source.ExpectedDocument.Template == "" {
		return false
	}
	if nativeClanPath(view.Page) == "" || view.SourceVersion != "1" && view.SourceVersion != "2" && view.SourceVersion != "3" && view.SourceVersion != "4" {
		return false
	}
	switch view.Kind {
	case frontend.ClanTerminalTip:
		return view.Password == nil && view.Content != nil && (view.Source.Mode == frontend.ClanTipDirect || view.Source.Mode == frontend.ClanTipWebList)
	case frontend.ClanTerminalPassword:
		if !nativeClanNeedsPassword(view.Page) || view.Password == nil || view.Password.SID != view.SID || view.Password.Outcome != frontend.ClanPasswordRequired && view.Password.Outcome != frontend.ClanPasswordRejected || view.Source.Mode != frontend.ClanPasswordDirect && view.Source.Mode != frontend.ClanPasswordWebView {
			return false
		}
		if view.SourceVersion == "1" && (len(view.Password.QueryFields) != 0 || view.Source.Mode == frontend.ClanPasswordWebView) {
			return false
		}
		for _, field := range view.Password.QueryFields {
			if nativeClanTerminalCredentialName(field.Name) {
				return false
			}
			if (strings.EqualFold(field.Name, "backurl") || strings.EqualFold(field.Name, "return")) && !nativeClanTerminalSecretFreeURL(field.Value, 0) {
				return false
			}
		}
		return nativeClanTerminalSecretFreeURL(view.Password.ActionURL, 0)
	default:
		return false
	}
}

// Source.ExpectedDocument must already have come from the source prepare
// builder. This binder never creates it from the actual document or from DOM.
// The frontend's complete-document validator, not this private shape check,
// owns shell/protected head/main/footer/control and original Timer validation.
func (s *NativeClanService) bindClanTerminalDocument(r *http.Request, terminal frontend.ClanTerminalView, document *frontend.ClanTerminalDocument) error {
	if s == nil || r == nil || r.URL == nil || r.Context().Err() != nil || document == nil || !nativeClanTerminalClaimShape(terminal) || document == terminal.Source.ExpectedDocument || !reflect.DeepEqual(document, terminal.Source.ExpectedDocument) {
		return repositoryClanPresentationError()
	}
	if terminal.Source.ExpectedDocument.Values != nil && document.Values != nil && reflect.ValueOf(document.Values).UnsafePointer() == reflect.ValueOf(terminal.Source.ExpectedDocument.Values).UnsafePointer() {
		return repositoryClanPresentationError()
	}
	if terminal.Source.ExpectedDocument.Lists != nil && document.Lists != nil && reflect.ValueOf(document.Lists).UnsafePointer() == reflect.ValueOf(terminal.Source.ExpectedDocument.Lists).UnsafePointer() {
		return repositoryClanPresentationError()
	}
	if r.Context().Value(nativeClanTerminalClaimKey{}) != nil {
		return repositoryClanPresentationError()
	}
	frame := &nativeClanTerminalClaimFrame{service: s, request: r, url: *r.URL, fingerprint: sha256.Sum256([]byte(r.Method + "\x00" + r.URL.String())), terminal: nativeClanCloneTerminalView(terminal), document: nativeClanCloneTerminalDocument(document)}
	*r = *r.WithContext(context.WithValue(r.Context(), nativeClanTerminalClaimKey{}, frame))
	frame.context = r.Context()
	return nil
}

func (s *NativeClanService) ClaimClanTerminalDocument(ctx context.Context, r *http.Request, terminal frontend.ClanTerminalView) (*frontend.ClanTerminalDocument, error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil {
		return nil, repositoryClanPresentationError()
	}
	frame, ok := r.Context().Value(nativeClanTerminalClaimKey{}).(*nativeClanTerminalClaimFrame)
	if !ok || frame.service != s || frame.request != r || frame.context != r.Context() || ctx != frame.context || !reflect.DeepEqual(frame.url, *r.URL) || frame.fingerprint != sha256.Sum256([]byte(r.Method+"\x00"+r.URL.String())) || !reflect.DeepEqual(frame.terminal, terminal) || !frame.claimed.CompareAndSwap(false, true) {
		return nil, repositoryClanPresentationError()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nativeClanCloneTerminalDocument(frame.document), nil
}
