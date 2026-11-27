package httpapp

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"html"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// A source try/catch does not make an unimplemented native capability into a
// completed page. Only actual SQL/transport/parse errors are renderable here;
// every leaf of a joined error must qualify, not just its first SQL leaf.
func nativeMessageSourceCaught(cause error) bool {
	if cause == nil {
		return false
	}
	if errors.Is(cause, auth.ErrNativeMemberMessage) || errors.Is(cause, ErrNativeMemberMessageContentCapability) || errors.Is(cause, ErrNativeMemberVisitUnavailable) || errors.Is(cause, ErrNativeMemberVisitUnconfirmed) {
		return false
	}
	switch cause.(type) {
	case *mysql.MySQLError, *net.OpError, *strconv.NumError, *repository.WAPBBSListSQLError, *auth.WAPPaginationArithmeticError, *auth.WAPPaginationIndexError:
		return true
	}
	if cause == sql.ErrNoRows || cause == driver.ErrBadConn || cause == io.EOF || cause == io.ErrUnexpectedEOF || cause == legacy.ErrCLRFormat || cause == legacy.ErrCLROverflow {
		return true
	}
	if joined, ok := cause.(interface{ Unwrap() []error }); ok {
		leaves := joined.Unwrap()
		if len(leaves) == 0 {
			return false
		}
		for _, leaf := range leaves {
			if !nativeMessageSourceCaught(leaf) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := cause.(interface{ Unwrap() error }); ok {
		return nativeMessageSourceCaught(wrapped.Unwrap())
	}
	return false
}

func nativeMessageSourceErrorHTML(cause error, showAll string, raw bool) (string, error) {
	if !nativeMessageSourceCaught(cause) {
		return "", cause
	}
	text := cause.Error()
	// The original list writes ex.ToString directly. Keep its newline behavior,
	// but make exception-supplied markup inert at the native HTML boundary.
	if raw {
		return html.EscapeString(text), nil
	}
	// ErrorToString truncates BEFORE ampersand encoding/CRLF conversion. A CR
	// before the first LF survives the source first-line split.
	first := showAll == "0"
	if first {
		text = strings.Split(text+"\n", "\n")[0]
	}
	parts := strings.Split(text, "\r\n")
	for i := range parts {
		parts[i] = html.EscapeString(parts[i])
	}
	out := strings.Join(parts, "<br/>")
	if first {
		out += "<br/>"
	}
	return out, nil
}

func nativeMessageDiagnosticResult(p *nativeMessagePage, view frontend.MemberMessageView, diagnostic *frontend.MemberMessageDiagnostic, cause error) (frontend.MemberMessageResult, error) {
	if p == nil || p.progress == nil || diagnostic == nil || !nativeMessageSourceCaught(cause) {
		return frontend.MemberMessageResult{}, cause
	}
	view.Outcome = frontend.MemberMessageOutcome("SOURCE_ERROR")
	view.Diagnostic = diagnostic
	// A retained source INFO=OK is NOT an independently confirmed write.
	view.Receipt = nil
	view.Terminal = nil
	result, e := nativeMessageRendered(*p, view)
	if e != nil {
		return frontend.MemberMessageResult{}, errors.Join(cause, e)
	}
	p.progress.DiagnosticRendered = true
	return result, cause
}

func (s NativeMemberMessageService) sendDiagnostic(p *nativeMessagePage, view frontend.MemberMessageView, sent auth.NativeMemberMessageSendResult, wait, limit string, cause error) (frontend.MemberMessageResult, error) {
	if !nativeMessageSourceCaught(cause) {
		return frontend.MemberMessageResult{}, cause
	}
	showAll, e := s.Pages.setting("KL_ShowAllError")
	if e != nil {
		return frontend.MemberMessageResult{}, errors.Join(cause, e)
	}
	errorHTML, e := nativeMessageSourceErrorHTML(cause, showAll.String(), false)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	view.Message = auth.NativeMemberMessageResultText(sent.Code, wait, limit)
	if view.Compose != nil && view.Compose.Form != nil {
		view.Compose.Form.Title = sent.Title.String()
	}
	if sent.Code == "OK" {
		view.Compose = nil
	}
	diagnostic := &frontend.MemberMessageDiagnostic{Operation: "send", Info: sent.Code, HTML: errorHTML, Placement: "before-info", RetryForbidden: p.progress.RetryForbidden}
	if sent.Code == "OK" {
		link := nativeMessageSendContinueLink(*p)
		diagnostic.Continue = &link
	}
	result, e := nativeMessageDiagnosticResult(p, view, diagnostic, cause)
	if !p.progress.DiagnosticRendered || sent.Code != "OK" || p.toIDText == "" {
		return result, e
	}
	// Source add.aspx applies timer3 whenever toid and retained INFO=OK exist,
	// even when catch has also populated ERROR; never add a success receipt.
	timed, timerErr := nativeMessageSendTimer(*p, result)
	if timerErr != nil {
		p.progress.DiagnosticRendered = false
		return frontend.MemberMessageResult{}, errors.Join(e, timerErr)
	}
	return timed, e
}
