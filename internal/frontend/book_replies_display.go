package frontend

import (
	"errors"
	"html/template"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const bookRepliesProfilePath = "/bbs/userinfo.html"

// Latest original HTML uses setInterval(...,4000); WML's timer=3 is distinct.
const BookRepliesSuccessRefreshSeconds = 4

type bookRepliesSuccessDisplay struct{ Lead, Gap, Audit, Detail string }

func bookRepliesOriginalSuccessText(message, lang string) bookRepliesSuccessDisplay {
	lead, audit := "\u56de\u590d\u6210\u529f\uff01", "\u5ba1\u6838\u540e\u663e\u793a\uff01"
	if lang == "1" {
		lead, audit = "\u56de\u8986\u6210\u529f\uff01", "\u5be9\u6838\u5f8c\u986f\u793a\uff01"
	}
	if !strings.HasPrefix(message, lead) {
		return bookRepliesSuccessDisplay{Detail: message}
	}
	rest := strings.TrimPrefix(message, lead)
	trimmed := strings.TrimLeft(rest, " ")
	display := bookRepliesSuccessDisplay{Lead: lead, Gap: rest[:len(rest)-len(trimmed)], Detail: trimmed}
	if strings.HasPrefix(trimmed, audit) {
		display.Audit, display.Detail = audit, strings.TrimPrefix(trimmed, audit)
	}
	return display
}

func validateBookRepliesSuccess(view BookRepliesView) error {
	if view.Success == nil || view.Outcome != BookViewReady || view.PasswordPrompt != nil || view.Message != "" {
		return errors.New("book replies terminal success is missing or ambiguous")
	}
	if err := bookViewRequired(view.PostID, view.PostTitle, view.ClassID, view.ClassName, view.OriginalQueryURL, view.Success.Message); err != nil {
		return err
	}
	if !bookRepliesNumber(view.PostID, false) || !bookRepliesNumber(view.ClassID, true) || len(view.Success.Message) > 32768 || strings.IndexByte(view.Success.Message, 0) >= 0 {
		return errors.New("book replies terminal success has invalid facts or original HTML delay")
	}
	if view.ListPresentation != BookRepliesListHidden && view.ListPresentation != BookRepliesListShown {
		return errors.New("book replies success requires the actual original list visibility")
	}
	if view.ListPresentation == BookRepliesListHidden && (view.ReplyForm != nil || view.ReplyPendingReason != "") {
		return errors.New("book replies hidden success carries a live or pending form")
	}
	if view.Success.Kind == BookRepliesActionReward {
		if view.ListPresentation != BookRepliesListHidden || view.Success.RefreshSeconds != 0 || view.Success.ContinueURL != "" {
			return errors.New("book replies Action2 tip cannot carry a list, timer or continuation")
		}
		return validateBookRepliesTerminalContext(view)
	}
	if view.Success.Kind != BookRepliesSubmitted || view.Success.RefreshSeconds != BookRepliesSuccessRefreshSeconds {
		return errors.New("book replies ordinary HTML success requires its explicit kind and four second delay")
	}
	if view.ListPresentation == BookRepliesListShown && view.ReplyForm != nil && !view.ReplyForm.ShowAjax {
		return errors.New("book replies success form visibility disagrees with original slot47")
	}
	u, err := url.Parse(view.Success.ContinueURL)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.Path != BookViewPath && u.Path != BookRepliesPath {
		return errors.New("book replies success continuation is not an original native target")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 5 || query.Get("classid") != view.ClassID ||
		!(bookRepliesReturnMatchesView(view.Success.ContinueURL, view) || bookRepliesReadMatchesView(view.Success.ContinueURL, view)) {
		return errors.New("book replies success continuation changes its admitted identity or original query")
	}
	for _, key := range []string{"siteid", "classid", "id", "lpage", "return"} {
		if len(query[key]) != 1 {
			return errors.New("book replies success continuation has an extra or duplicate query")
		}
	}
	return validateBookRepliesReturns(view, view.DownNavigation != nil)
}

// Hidden means the ASPX HTML display condition excluded list/form markup, not
// that the controller skipped VisiteCount/showclass. Only Action2 ends early.
func bookRepliesTerminalView(view BookRepliesView) BookRepliesView {
	return BookRepliesView{
		PageContext: view.PageContext, Outcome: view.Outcome, PostID: view.PostID,
		PostTitle: view.PostTitle, ClassName: view.ClassName, OriginalQueryURL: view.OriginalQueryURL,
		Success: view.Success, Message: view.Message, ListPresentation: view.ListPresentation,
		PasswordPrompt: view.PasswordPrompt, ReturnLinks: view.ReturnLinks, TopAd: view.TopAd, BottomAd: view.BottomAd,
		FooterNote: view.FooterNote, DownNavigation: view.DownNavigation, CustomLayout: view.CustomLayout,
	}
}

func validateBookRepliesTerminalContext(view BookRepliesView) error {
	if err := bookViewRequired(view.PostID, view.PostTitle, view.ClassID, view.ClassName, view.OriginalQueryURL); err != nil {
		return err
	}
	if !bookRepliesNumber(view.PostID, false) || !bookRepliesNumber(view.ClassID, true) {
		return errors.New("book replies terminal identity is invalid")
	}
	if _, _, ok := bookRepliesOriginalQuery(view.OriginalQueryURL, view.SiteID); !ok {
		return errors.New("book replies terminal has no real original query")
	}
	return validateBookRepliesReturns(view, view.DownNavigation != nil)
}

func validateBookRepliesPresentation(view BookRepliesView) error {
	if view.ListPresentation != "" && view.ListPresentation != BookRepliesListShown && view.ListPresentation != BookRepliesListHidden {
		return errors.New("book replies list visibility is unknown")
	}
	if view.Outcome != BookViewReady && (view.ListPresentation != "" || view.Success != nil || view.PasswordPrompt != nil) {
		return errors.New("book replies nonready result carries ready-only presentation")
	}
	if view.ListPresentation == BookRepliesListHidden && view.Success == nil && view.PasswordPrompt == nil {
		if view.ReplyForm != nil || view.ReplyPendingReason != "" || bookViewRequired(view.Message) != nil {
			return errors.New("book replies hidden INFO failure is missing or carries a form")
		}
		return validateBookRepliesTerminalContext(view)
	}
	if view.ListPresentation == BookRepliesListShown && view.Message != "" && view.ReplyForm != nil && !view.ReplyForm.ShowAjax {
		return errors.New("book replies INFO failure form visibility disagrees with original slot47")
	}
	return nil
}

func validateBookRepliesPasswordPrompt(view BookRepliesView) error {
	prompt := view.PasswordPrompt
	if prompt == nil || view.Outcome != BookViewReady || view.ListPresentation != BookRepliesListHidden ||
		view.Success != nil || view.ReplyForm != nil || view.ReplyPendingReason != "" || view.Message != "" ||
		view.Navigation == nil || view.Navigation.State != NativeAccountMember {
		return errors.New("book replies password gate is missing or mixed with another result")
	}
	if prompt.State != BookRepliesPasswordRequired && prompt.State != BookRepliesPasswordRejected {
		return errors.New("book replies password gate state is unknown")
	}
	if err := bookViewRequired(prompt.Message, prompt.ClientIP); err != nil {
		return err
	}
	if len(prompt.Message) > 32768 {
		return errors.New("book replies password message is oversized")
	}
	if strings.IndexByte(prompt.ClientIP, 0) >= 0 {
		return errors.New("book replies password client IP contains NUL")
	}
	if err := validateMemberPasswordPrompt(&prompt.MemberPasswordPrompt, view.PageContext, BookRepliesPath); err != nil {
		return err
	}
	hidden := make(map[string]string, len(prompt.HiddenFields))
	for _, field := range prompt.HiddenFields {
		hidden[field.Name] = field.Value
	}
	// Reuse the complete local context boundary without reflecting saved content,
	// face/notify controls or secrets from the original suspended submission.
	context := &BookRepliesForm{
		ActionURL: prompt.FormActionURL, Title: "Password", SubmitLabel: "Confirm", ContentLabel: "Content",
		FaceLabel: "Face", SendMessageLabel: "Notify", Hidden: hidden,
	}
	if hidden["reply"] != "" && hidden["reply"] != "0" {
		context.ReplyLabel, context.SendMessage2Label = "Directed reply", "Notify recipient"
	}
	if err := validateBookRepliesForm(context, view); err != nil {
		return err
	}
	return validateBookRepliesTerminalContext(view)
}

// URL admission does not install a native profile route or admit an actor.
// A quoted user's ID is a read target; an author link also binds to author.ID.
func bookRepliesProfileURL(value, siteID, authorID string) bool {
	if _, err := NativePageURL(value); err != nil || bookViewURLHasSID(value) {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.Path != bookRepliesProfilePath || u.RawPath != "" || u.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 2 || len(query["siteid"]) != 1 || len(query["touserid"]) != 1 ||
		!bookRepliesNumber(siteID, false) || query.Get("siteid") != siteID {
		return false
	}
	id := query.Get("touserid")
	parsed, err := strconv.ParseInt(id, 10, 64)
	return err == nil && parsed > 0 && strconv.FormatInt(parsed, 10) == id && (authorID == "" || id == authorID)
}

func validateBookRepliesAuthorLink(link BookListLink, author BookViewAuthor, view BookRepliesView) error {
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if bookRepliesProfileURL(link.URL, view.SiteID, author.ID) {
		return nil
	}
	return validateBookRepliesLink(link, view, false)
}

// Shared inert HTML validation remains authoritative, including the separately
// approved exact avatar320 tuple. These are additional reply-local boundaries.
func renderBookRepliesContextContent(content *BookViewContent, view BookRepliesView) (template.HTML, error) {
	safe, err := renderBookRepliesContent(content)
	if err != nil {
		return "", err
	}
	if err := validateBookRepliesContextMarkup(safe, view); err != nil {
		return "", err
	}
	return safe, nil
}

func validateBookRepliesContextMarkup(safe template.HTML, view BookRepliesView) error {
	nodes, err := html.ParseFragment(strings.NewReader(string(safe)), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return ErrBookViewContent
	}
	var inspect func(*html.Node) error
	inspect = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			classes := strings.Fields(nodeAttr(n, "class"))
			for _, class := range classes {
				switch class {
				case "huifu":
					if err := validateBookRepliesQuote(n, view); err != nil {
						return err
					}
				case "right":
					if n.Data != "span" || len(n.Attr) != 1 || nodeAttr(n, "class") != "right" ||
						n.Parent == nil || n.Parent.Data != "div" || nodeAttr(n.Parent, "class") != "huifu" ||
						n.Parent.LastChild != n || n.FirstChild == nil || n.FirstChild.Type != html.TextNode || n.FirstChild.NextSibling != nil ||
						!strings.HasPrefix(n.FirstChild.Data, "#") || !bookRepliesNumber(strings.TrimPrefix(n.FirstChild.Data, "#"), false) {
						return errors.New("book replies quote floor is not the original inert span")
					}
				}
			}
			if n.Data == "a" {
				href := nodeAttr(n, "href")
				if target, err := url.Parse(href); err == nil && target.Path == bookRepliesProfilePath {
					if len(n.Attr) != 1 || n.Attr[0].Key != "href" || !bookRepliesProfileURL(href, view.SiteID, "") ||
						strings.TrimSpace(bookRepliesNodeText(n)) == "" {
						return errors.New("book replies content profile is not the original inert same-site anchor")
					}
					for child := n.FirstChild; child != nil; child = child.NextSibling {
						if child.Type != html.TextNode {
							return errors.New("book replies content profile nickname is not inert text")
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := inspect(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, n := range nodes {
		if err := inspect(n); err != nil {
			return err
		}
	}
	return nil
}

func validateBookRepliesQuote(n *html.Node, view BookRepliesView) error {
	if n.Data != "div" || len(n.Attr) != 1 || nodeAttr(n, "class") != "huifu" || n.FirstChild == nil ||
		n.FirstChild.Type != html.TextNode || n.FirstChild.Data != "@" {
		return errors.New("book replies quote is not the original inert div")
	}
	profile := n.FirstChild.NextSibling
	if profile == nil || profile.Type != html.ElementNode || profile.Data != "a" || len(profile.Attr) != 1 ||
		!bookRepliesProfileURL(nodeAttr(profile, "href"), view.SiteID, "") || strings.TrimSpace(bookRepliesNodeText(profile)) == "" {
		return errors.New("book replies quote has no original same-site profile anchor")
	}
	text := profile.NextSibling
	if text == nil || text.Type != html.TextNode || !strings.HasPrefix(text.Data, "\uff1a") ||
		n.LastChild == nil || n.LastChild.Type != html.ElementNode || n.LastChild.Data != "span" || nodeAttr(n.LastChild, "class") != "right" {
		return errors.New("book replies quote changes original text or floor order")
	}
	return nil
}
