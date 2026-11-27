package frontend

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	MyFilePath           = "/myfile.html"
	MyFileStylesheetPath = "/Template/unified/kelin-myfile.css"
)

//go:embed assets/myfile.css
var myFileAssets embed.FS

type MyFileOutcome string

const (
	MyFileReady            MyFileOutcome = "READY"
	MyFileDenied           MyFileOutcome = "DENIED"
	MyFilePasswordRequired MyFileOutcome = "PASSWORD_REQUIRED"
	MyFilePasswordRejected MyFileOutcome = "PASSWORD_REJECTED"
)

// These are backend-formatted values, not balances or permissions calculated
// by the renderer. Empty counters must not silently become zero.
type MyFileMember struct {
	UserID, Username, Nickname, Sex, AvatarURL, Remark string
	Identity, IdentityExpiry, Permission               string
	MoneyName, Money, RMB, Experience, Level, Title    string
	MessageCount, PostCount, ReplyCount                string
	IdentityImage, LevelImage, TitleImage              *MyFileDisplayImage
	LevelContent, TitleContent                         *MyFileDisplayContent
}

type MyFileLink struct {
	Key, Label, URL, PendingReason string
}

type MyFileMedal struct {
	Name, ImageURL string
}

type MyFileDisplayImage struct{ URL, Alt string }

// Ordered display data only; the producer performs any rank/UBB conversion.
type MyFileDisplayContent struct{ Parts []MyFileDisplayPart }

type MyFileDisplayPart struct {
	Text  string
	Image *MyFileDisplayImage
}

type MyFileView struct {
	PageContext
	Outcome                                   MyFileOutcome
	Message                                   string
	Member                                    MyFileMember
	Medals                                    []MyFileMedal
	QuickLinks, MoneyLinks, RMBLinks          []MyFileLink
	ActivityLinks, OtherLinks, AdminLinks     []MyFileLink
	IdentityLink, MedalManageLink, LogoutLink MyFileLink
	CustomLayout                              *NativePageLayout
	PasswordPrompt                            *MemberPasswordPrompt
	MedalMoreLink                             *MyFileLink
}

type MyFileResult struct {
	Status      int
	View        MyFileView
	SetCookies  []string
	RedirectURL string
}

// Implementations must admit the same authenticated member Session, including
// the latest Version54 password gate, before returning private data.
type MyFilePageService interface {
	LoadMyFilePage(context.Context, *http.Request) (MyFileResult, error)
}

type MyFileFrontend struct{ service MyFilePageService }

func NewMyFileFrontend(service MyFilePageService) (*MyFileFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native myfile page service is required")
	}
	return &MyFileFrontend{service: service}, nil
}

func (f *MyFileFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native myfile page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *MyFileFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, MyFilePath, f.myfile}, {http.MethodPost, MyFilePath, f.myfile}, {http.MethodGet, MyFileStylesheetPath, myFileStylesheet}}
}

func myFileStylesheet(c *gin.Context) {
	data, err := myFileAssets.ReadFile("assets/myfile.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func newMyFileLayout(view MyFileView) (pageLayout, error) {
	page := view.PageContext
	page.Stylesheets = append(append([]string(nil), page.Stylesheets...), MyFileStylesheetPath+"?v=20261116-myfile-reference-v6-original-width")
	title := myFileLabelsFor(view.Lang).PageTitle
	if myFilePasswordOutcome(view.Outcome) {
		title = memberPasswordLabelsFor(view.Lang).Title
	}
	return newPageLayout(page, title)
}

func (f *MyFileFrontend) myfile(c *gin.Context) {
	result, err := f.service.LoadMyFilePage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if result.View.Outcome != "" {
			unavailable(c, errors.New("myfile redirect must not carry a private page"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Outcome == MyFileReady && result.Status != http.StatusOK {
		unavailable(c, errors.New("inconsistent myfile ready status"))
		return
	}
	if result.View.Outcome == MyFileDenied && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden {
		unavailable(c, errors.New("inconsistent myfile denial status"))
		return
	}
	if myFilePasswordOutcome(result.View.Outcome) && result.Status != http.StatusOK {
		unavailable(c, errors.New("inconsistent myfile password prompt status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderMyFile(w, result.View)
	})
}

var myFileTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/myfile.html"))

type myFileLabels struct {
	PageTitle, ID, Username, Identity, Permission, Experience string
	Level, Title, Medals, Other, Admin, Pending               string
}

func myFileLabelsFor(lang string) myFileLabels {
	switch lang {
	case "0":
		return myFileLabels{"\u6211\u7684\u5730\u76d8", "ID", "\u7528\u6237\u540d", "\u8eab\u4efd", "\u6743\u9650", "\u7ecf\u9a8c", "\u7b49\u7ea7", "\u5934\u8854", "\u52cb\u7ae0", "\u5176\u4ed6\u529f\u80fd", "\u7ba1\u7406\u5165\u53e3", "\u5f85\u63a5\u7ebf"}
	case "1":
		return myFileLabels{"\u6211\u7684\u5730\u76e4", "ID", "\u7528\u6236\u540d", "\u8eab\u4efd", "\u6b0a\u9650", "\u7d93\u9a57", "\u7b49\u7d1a", "\u982d\u929c", "\u52f3\u7ae0", "\u5176\u4ed6\u529f\u80fd", "\u7ba1\u7406\u5165\u53e3", "\u5f85\u63a5\u7dda"}
	default:
		return myFileLabels{"My zone", "ID", "Username", "Identity", "Permission", "Experience", "Level", "Title", "Medals", "Other features", "Administration", "Pending"}
	}
}

type myFileTemplateData struct {
	MyFileView
	Layout           pageLayout
	Labels           myFileLabels
	Ready            bool
	PasswordRequired bool
	PasswordLabels   memberPasswordLabels
	PasswordMessage  string
	SexImageURL      string
	ShowMailCount    bool
	BackLabel        string
}

func myFileSexImageURL(sex string) string {
	switch strings.ToLower(sex) {
	case "\u7537", "male":
		return "/Template/default/useinfo/Mr.png"
	case "\u5973", "female":
		return "/Template/default/useinfo/Miss.png"
	default:
		return ""
	}
}

func myFileBackLabel(lang string) string {
	if lang == "0" || lang == "1" {
		return "\u8fd4\u56de"
	}
	return "Back"
}

// ValidateMyFileView is shared with the backend preflight. It prevents missing
// fields and omitted legacy navigation from becoming apparently complete pages.
func ValidateMyFileView(view MyFileView) error {
	return RenderMyFile(io.Discard, view)
}

func validateMyFileFields(view MyFileView) error {
	if _, err := newMyFileLayout(view); err != nil {
		return err
	}
	if myFilePasswordOutcome(view.Outcome) {
		return validateMemberPasswordPrompt(view.PasswordPrompt, view.PageContext, MyFilePath)
	}
	if view.PasswordPrompt != nil {
		return errors.New("myfile non-password outcome must not carry a password form")
	}
	if view.Outcome == MyFileDenied {
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("myfile denial message is missing")
		}
		return nil
	}
	if view.Outcome != MyFileReady {
		return errors.New("unknown myfile outcome")
	}
	m := view.Member
	for _, value := range []string{m.UserID, m.Username, m.Nickname, m.Sex, m.Permission, m.MoneyName, m.Money, m.RMB, m.Experience, m.MessageCount, m.PostCount, m.ReplyCount} {
		if strings.TrimSpace(value) == "" {
			return errors.New("myfile authenticated display field is missing")
		}
	}
	for _, display := range []struct {
		text    string
		image   *MyFileDisplayImage
		content *MyFileDisplayContent
	}{{m.Identity, m.IdentityImage, nil}, {m.Level, m.LevelImage, m.LevelContent}, {m.Title, m.TitleImage, m.TitleContent}} {
		if err := validateMyFileDisplayContent(display.text, display.image, display.content); err != nil {
			return err
		}
	}
	if view.MedalMoreLink != nil {
		if view.MedalMoreLink.Key != "medal-more" {
			return errors.New("myfile medal more key is invalid")
		}
		if err := validateMyFileLink(*view.MedalMoreLink); err != nil {
			return err
		}
	}
	if m.AvatarURL != "" && !myFileImageURL(m.AvatarURL) {
		return errors.New("invalid myfile avatar asset")
	}
	for _, medal := range view.Medals {
		if medal.Name == "" || !myFileImageURL(medal.ImageURL) {
			return errors.New("invalid myfile medal")
		}
	}
	groups := []struct {
		links []MyFileLink
		keys  []string
	}{
		{view.QuickLinks, []string{"mail", "friends", "favorites", "space"}},
		{view.MoneyLinks, []string{"money-detail", "money-buy", "money-transfer", "money-bank"}},
		{view.RMBLinks, []string{"rmb-detail", "rmb-recharge"}},
		{view.ActivityLinks, []string{"posts", "replies", "album", "friends-feed", "clan", "guestbook", "profile"}},
		{view.OtherLinks, []string{"pursuing", "pursuers", "dates", "blacklist", "referral", "money-rules", "level-rules", "identity-buy", "medal-rules", "online-time", "page-preferences"}},
		{[]MyFileLink{view.IdentityLink}, []string{"identity"}},
		{[]MyFileLink{view.MedalManageLink}, []string{"medal-manage"}},
		{[]MyFileLink{view.LogoutLink}, []string{"logout"}},
	}
	for _, group := range groups {
		if len(group.links) != len(group.keys) {
			return errors.New("myfile navigation group is incomplete")
		}
		for i, link := range group.links {
			if link.Key != group.keys[i] {
				return fmt.Errorf("myfile navigation order/key mismatch: %s", group.keys[i])
			}
			if err := validateMyFileLink(link); err != nil {
				return err
			}
		}
	}
	seen := make(map[string]bool)
	for _, link := range view.AdminLinks {
		if seen[link.Key] {
			return errors.New("duplicate myfile administration entry")
		}
		seen[link.Key] = true
		if err := validateMyFileLink(link); err != nil {
			return err
		}
	}
	return nil
}

func validateMyFileLink(link MyFileLink) error {
	if link.Key == "" || strings.TrimSpace(link.Label) == "" {
		return errors.New("myfile navigation identity is missing")
	}
	if link.URL == "" {
		if strings.TrimSpace(link.PendingReason) == "" {
			return errors.New("myfile navigation requires a native target or explicit pending reason")
		}
		return nil
	}
	if link.PendingReason != "" {
		return errors.New("pending myfile navigation must not be active")
	}
	_, err := NativePageURL(link.URL)
	return err
}

func myFileImageURL(value string) bool {
	if strings.ContainsAny(value, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "" {
		return u.Host == "" && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//")
	}
	return (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func RenderMyFile(w io.Writer, view MyFileView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if myFilePasswordOutcome(view.Outcome) && view.Header != nil {
		// Keep the existing password form context, but never expose sidebar identity.
		view.Header.Member = nil
	}
	if view.Outcome == MyFileDenied {
		page, err := nativeDeniedPageContext(view.PageContext)
		if err != nil {
			return err
		}
		view.PageContext = page
	}
	if view.Outcome == MyFileReady && view.Navigation != nil && view.Navigation.State != NativeAccountMember {
		return errors.New("ready myfile navigation requires confirmed member state")
	}
	view.PasswordPrompt = cloneMemberPasswordPrompt(view.PasswordPrompt)
	view.Member.LevelContent = CloneMyFileDisplayContent(view.Member.LevelContent)
	view.Member.TitleContent = CloneMyFileDisplayContent(view.Member.TitleContent)
	if err := validateMyFileFields(view); err != nil {
		return err
	}
	labels := myFileLabelsFor(view.Lang)
	layout, err := newMyFileLayout(view)
	if err != nil {
		return err
	}
	custom := view.CustomLayout
	view.CustomLayout = nil
	if view.Outcome == MyFileDenied {
		// A configurable shell must not expose fields the denied body omits.
		view = MyFileView{PageContext: view.PageContext, Outcome: view.Outcome, Message: view.Message}
	}
	passwordLabels := memberPasswordLabelsFor(view.Lang)
	passwordMessage := passwordLabels.Required
	passwordRequired := myFilePasswordOutcome(view.Outcome)
	if passwordRequired {
		// No private member data or provider error detail reaches a prompt shell.
		view = MyFileView{PageContext: view.PageContext, Outcome: view.Outcome, PasswordPrompt: view.PasswordPrompt}
		if view.Outcome == MyFilePasswordRejected {
			passwordMessage = passwordLabels.Rejected
		}
	}
	return renderNativeLayout(w, myFileTemplate, "myfile.html", custom, nativeLayoutData{
		Layout: layout, Page: myFileTemplateData{
			MyFileView: view, Layout: layout, Labels: labels, Ready: view.Outcome == MyFileReady,
			PasswordRequired: passwordRequired, PasswordLabels: passwordLabels, PasswordMessage: passwordMessage,
			SexImageURL: myFileSexImageURL(view.Member.Sex), ShowMailCount: view.Member.MessageCount != "0", BackLabel: myFileBackLabel(view.Lang),
		},
	})
}
