package frontend

import (
	"context"
	"net/http"
)

type ClanTerminalKind string

const (
	ClanTerminalTip      ClanTerminalKind = "SHOW_TIP_INFO"
	ClanTerminalPassword ClanTerminalKind = "SHOW_NEED_PASSWORD"
)

type ClanPasswordOutcome string

const (
	ClanPasswordRequired ClanPasswordOutcome = "PASSWORD_REQUIRED"
	ClanPasswordRejected ClanPasswordOutcome = "PASSWORD_REJECTED"
)

// QueryFields precede the separately appended SID; their exact case/order and
// query-owned go/SID are preserved. Submitted credentials never enter this DTO.
type ClanPasswordForm struct {
	Outcome         ClanPasswordOutcome
	ActionURL       string
	QueryFields     []NativeHiddenField
	SID             string
	ClientIP        string
	ShowDisableHint bool
}

type ClanTerminalMode string

const (
	ClanTipDirect       ClanTerminalMode = "TIP_DIRECT_RESPONSE"
	ClanTipWebList      ClanTerminalMode = "TIP_WEB_LIST_RAW_RESPONSE"
	ClanPasswordDirect  ClanTerminalMode = "PASSWORD_DIRECT_RESPONSE"
	ClanPasswordWebView ClanTerminalMode = "PASSWORD_WEB_VIEW_WHOLE_TO_WML"
)

type ClanTerminalSource struct {
	Mode             ClanTerminalMode
	SourceConfirmed  bool
	RawInput         string
	ExpectedDocument *ClanTerminalDocument
}

type ClanTerminalView struct {
	PageContext
	Page                          ClanPageKind
	Kind                          ClanTerminalKind
	SourceVersion                 string
	Title                         string
	Content                       *HomepageContent
	Back, Home                    ClanLink
	Password                      *ClanPasswordForm
	Source                        *ClanTerminalSource
	TerminalConfirmed             bool
	OriginalPresentationConfirmed bool
}

type ClanLoginRedirect struct {
	URL             string
	SourceConfirmed bool
}

// ExpectedDocument is fixed from source before Claim; the returned document is
// independently cloned. Neither expectation nor Timer may be learned from DOM.
type ClanTerminalDocument struct {
	Template       string
	Values         map[string]string
	Lists          map[string][]HomepageItem
	RefreshContent string
	Original       *ClanOriginalTerminalDocument
}

// The same service owns a one-use lease bound to request pointer/context,
// method/URL/kind/version/mode/complete PageContext/RawInput/source expectation.
// This is a prepared claim, not another request, gate, Page_Load or ToWML run.
type ClanTerminalService interface {
	ClaimClanTerminalDocument(context.Context, *http.Request, ClanTerminalView) (*ClanTerminalDocument, error)
}

func CloneClanTerminalDocument(d *ClanTerminalDocument) *ClanTerminalDocument {
	if d == nil {
		return nil
	}
	c := cloneClanTerminalContent(&HomepageContent{Template: d.Template, Values: d.Values, Lists: d.Lists})
	return &ClanTerminalDocument{Template: c.Template, Values: c.Values, Lists: c.Lists, RefreshContent: d.RefreshContent, Original: CloneClanOriginalTerminalDocument(d.Original)}
}

func cloneClanTerminalContent(source *HomepageContent) *HomepageContent {
	if source == nil {
		return nil
	}
	c := *source
	if source.Values != nil {
		c.Values = make(map[string]string, len(source.Values))
		for k, v := range source.Values {
			c.Values[k] = v
		}
	}
	if source.Lists != nil {
		c.Lists = make(map[string][]HomepageItem, len(source.Lists))
		for k, items := range source.Lists {
			if items == nil {
				c.Lists[k] = nil
				continue
			}
			copyItems := make([]HomepageItem, len(items))
			copy(copyItems, items)
			c.Lists[k] = copyItems
		}
	}
	return &c
}

func CloneClanTerminalView(source ClanTerminalView) ClanTerminalView {
	v := source
	v.PageContext = ClonePageContext(source.PageContext)
	v.Content = cloneClanTerminalContent(source.Content)
	if source.Password != nil {
		p := *source.Password
		if source.Password.QueryFields != nil {
			p.QueryFields = make([]NativeHiddenField, len(source.Password.QueryFields))
			copy(p.QueryFields, source.Password.QueryFields)
		}
		v.Password = &p
	}
	if source.Source != nil {
		s := *source.Source
		s.ExpectedDocument = CloneClanTerminalDocument(source.Source.ExpectedDocument)
		v.Source = &s
	}
	return v
}
