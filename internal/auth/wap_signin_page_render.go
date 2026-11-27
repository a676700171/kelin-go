package auth

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninRenderPending = errors.New("original signin renderer dependency is pending")

type WAPSigninRenderInput struct {
	SiteID, SID, Action, Mod legacy.Text
	Page, Total, Size        int64
	Models                   []*WAPSigninModel
	Rows, Pager              legacy.Text
}

type WAPSigninRenderState struct {
	Rows, Pager legacy.Text
	PageCount   int64
}

type WAPSigninRenderSteps struct {
	ManagerLevel  func() (legacy.Text, error)
	ListCount     func([]*WAPSigninModel) (int32, error)
	ListItem      func([]*WAPSigninModel, int32) (*WAPSigninModel, error)
	Duser         func(context.Context, int64) (*WAPSigninUserModel, error)
	TotalSignins2 func(context.Context, int64) (*WAPSigninTotalModel, error)
	ImgUBB        func(legacy.Text) (legacy.Text, error)
	Int64Text     func(int64) (legacy.Text, error)
	ObjectConcat  func([]any) (legacy.Text, error)
	StringConcat  func([]legacy.Text) (legacy.Text, error)
	// Must preserve Convert.ToDouble/divide/Ceiling/conv.i8. No Go cast fallback.
	PageCount func(total, size int64) (int64, error)
	Version   func() (legacy.Text, error)
}

type signinRenderFailure struct{ err error }

func signinRenderValue[T any](value T, err error) T {
	if err != nil {
		panic(signinRenderFailure{err})
	}
	return value
}

func signinRenderRequire(present bool) {
	if !present {
		panic(signinRenderFailure{ErrWAPSigninRenderPending})
	}
}

// Returned partial state is diagnostic only. A dependency error stops the
// whole producer; it is not a per-row catch or a CLR response contract.
func RenderWAPSigninNewPage(ctx context.Context, input WAPSigninRenderInput, steps WAPSigninRenderSteps) (*WAPSigninRenderState, error) {
	return renderWAPSigninPage(ctx, input, steps, false)
}

func RenderWAPSigninFengYunPage(ctx context.Context, input WAPSigninRenderInput, steps WAPSigninRenderSteps) (*WAPSigninRenderState, error) {
	return renderWAPSigninPage(ctx, input, steps, true)
}

type signinPageRenderer struct {
	ctx   context.Context
	in    WAPSigninRenderInput
	steps WAPSigninRenderSteps
	out   *WAPSigninRenderState
}

func renderWAPSigninPage(ctx context.Context, input WAPSigninRenderInput, steps WAPSigninRenderSteps, feng bool) (state *WAPSigninRenderState, err error) {
	state = &WAPSigninRenderState{Rows: input.Rows, Pager: input.Pager}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinRenderFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	r := signinPageRenderer{ctx: ctx, in: input, steps: steps, out: state}
	signinRenderRequire(steps.ManagerLevel != nil)
	level := signinRenderValue(steps.ManagerLevel())
	manager := signinRenderEqual(level, "00")
	if !manager {
		manager = signinRenderEqual(signinRenderValue(steps.ManagerLevel()), "01")
	}
	for i := int32(0); input.Models != nil; i++ {
		signinRenderRequire(steps.ListCount != nil)
		if i >= signinRenderValue(steps.ListCount(input.Models)) {
			break
		}
		if feng {
			r.fengRow(i)
		} else {
			r.newRow(i, manager)
		}
	}
	signinRenderRequire(steps.PageCount != nil)
	state.PageCount = signinRenderValue(steps.PageCount(input.Total, input.Size))
	if input.Models == nil {
		state.Rows = legacy.TextFromString("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br />")
	}
	r.pager()
	return state, nil
}

func signinRenderEqual(value legacy.Text, literal string) bool {
	want := legacy.TextFromString(literal)
	if len(value) != len(want) {
		return false
	}
	for i := range want {
		if value[i] != want[i] {
			return false
		}
	}
	return true
}

func (r *signinPageRenderer) item(i int32) *WAPSigninModel {
	signinRenderRequire(r.steps.ListItem != nil)
	model := signinRenderValue(r.steps.ListItem(r.in.Models, i))
	if model == nil {
		panic(signinRenderFailure{legacy.ErrCLRNullString})
	}
	return model
}

func (r *signinPageRenderer) user(id int64) *WAPSigninUserModel {
	signinRenderRequire(r.steps.Duser != nil)
	model := signinRenderValue(r.steps.Duser(r.ctx, id))
	if model == nil {
		panic(signinRenderFailure{legacy.ErrCLRNullString})
	}
	return model
}

func (r *signinPageRenderer) total(id int64) *WAPSigninTotalModel {
	signinRenderRequire(r.steps.TotalSignins2 != nil)
	model := signinRenderValue(r.steps.TotalSignins2(r.ctx, id))
	if model == nil {
		panic(signinRenderFailure{legacy.ErrCLRNullString})
	}
	return model
}

func (r *signinPageRenderer) img(text legacy.Text) legacy.Text {
	signinRenderRequire(r.steps.ImgUBB != nil)
	return signinRenderValue(r.steps.ImgUBB(text))
}

func (r *signinPageRenderer) number(n int64) legacy.Text {
	signinRenderRequire(r.steps.Int64Text != nil)
	return signinRenderValue(r.steps.Int64Text(n))
}

func (r *signinPageRenderer) objects(parts []any) legacy.Text {
	signinRenderRequire(r.steps.ObjectConcat != nil)
	return signinRenderValue(r.steps.ObjectConcat(parts))
}

func (r *signinPageRenderer) strings(parts []legacy.Text) legacy.Text {
	signinRenderRequire(r.steps.StringConcat != nil)
	return signinRenderValue(r.steps.StringConcat(parts))
}

// Literal slots are bound to the separately saved F slot-literals-v1 envelope.
// Numeric/date slots remain boxed values until ObjectConcat is invoked.
func signinRenderSlots(group string, size int) []any {
	parts := make([]any, size)
	put := func(i int, text string) { parts[i] = legacy.TextFromString(text) }
	switch group {
	case "NewOrdinary", "NewManager":
		put(1, "<a href=\"/bbs/userinfo.aspx?siteid=")
		put(3, "&amp;touserid=")
		put(5, "&amp;sid=")
		put(7, "\">")
		put(9, "</a>(")
		if group == "NewOrdinary" {
			put(11, "\u5929):")
			put(13, "(")
			put(15, ")<br />")
		} else {
			put(11, "\u5929):[<a href=\"Signin.aspx?Action=")
			put(13, "&amp;Mod=")
			put(15, "&amp;Mod2=del&amp;id=")
			put(17, "&amp;siteid=")
			put(19, "&amp;sid=")
			put(21, "\">\u5220</a>]")
			put(23, "(")
			put(25, ")<br />")
		}
	case "Feng":
		put(1, "Top")
		put(3, ".<a href=\"/bbs/userinfo.aspx?siteid=")
		put(5, "&amp;touserid=")
		put(7, "&amp;sid=")
		put(9, "\">")
		put(11, "</a>(\u8fde\u7eed")
		put(13, "\u5929)<br />")
	case "PagerHeader":
		put(0, "\u5171 ")
		put(2, " \u6761,\u7b2c ")
		put(4, "/")
		put(6, "\u9875<br />")
	case "PagerNext", "PagerPrev":
		put(1, "<a href=\"Signin.aspx?Action=")
		put(3, "&amp;Mod=")
		put(5, "&amp;page=")
		put(7, "&amp;siteid=")
		put(9, "&amp;sid=")
		if group == "PagerNext" {
			put(11, "\">\u4e0b\u9875</a>")
		} else {
			put(11, "\">\u4e0a\u9875</a>")
		}
	case "WMLJump", "HTMLJump":
		put(3, "&amp;Mod=")
		put(5, "&amp;siteid=")
		put(7, "&amp;sid=")
		if group == "WMLJump" {
			put(1, "<br /><input type=\"text\" name=\"page\"  size=\"3\" /><anchor><go href=\"Signin.aspx?Action=")
			put(9, "\" method=\"post\" accept-charset=\"utf-8\"><postfield name=\"page\" value=\"$(page)\" /></go>\u8df3\u8f6c</anchor>")
		} else {
			put(1, "<br/><form name=\"f\" action=\"Signin.aspx?Action=")
			put(9, "\" method=\"post\"><input type=\"text\" name=\"page\"  size=\"3\" /><input type=\"submit\" name=\"submit\" value=\"\u8df3\u8f6c\" /></form>")
		}
	}
	return parts
}

func (r *signinPageRenderer) newRow(i int32, manager bool) {
	group, size := "NewOrdinary", 16
	if manager {
		group, size = "NewManager", 26
	}
	p := signinRenderSlots(group, size)
	p[0], p[2] = r.out.Rows, r.in.SiteID
	p[4] = r.item(i).UserID
	p[6] = r.in.SID
	p[8] = r.user(r.item(i).UserID).Nickname
	p[10] = r.total(r.item(i).UserID).IDNum
	if manager {
		p[12], p[14] = r.in.Action, r.in.Mod
		p[16] = r.number(r.item(i).ID)
		p[18], p[20] = r.in.SiteID, r.in.SID
		p[22] = r.img(r.item(i).Content)
		p[24] = r.item(i).Date
	} else {
		p[12] = r.img(r.item(i).Content)
		p[14] = r.item(i).Date
	}
	r.out.Rows = r.objects(p)
}

func (r *signinPageRenderer) fengRow(i int32) {
	p := signinRenderSlots("Feng", 14)
	p[0] = r.out.Rows
	rank := int64(i + 1)
	if r.in.Page != 1 {
		rank += (r.in.Page - 1) * r.in.Size
	}
	p[2], p[4] = rank, r.in.SiteID
	p[6] = r.item(i).UserID
	p[8] = r.in.SID
	p[10] = r.user(r.item(i).UserID).Nickname
	p[12] = r.item(i).IDNum
	r.out.Rows = r.objects(p)
}

func (r *signinPageRenderer) pager() {
	p := signinRenderSlots("PagerHeader", 7)
	p[1], p[3], p[5] = r.in.Total, r.in.Page, r.out.PageCount
	r.out.Pager = r.objects(p)
	link := func(group string, page int64) {
		p := signinRenderSlots(group, 12)
		p[0], p[2], p[4], p[6], p[8], p[10] = r.out.Pager, r.in.Action, r.in.Mod, page, r.in.SiteID, r.in.SID
		r.out.Pager = r.objects(p)
	}
	if r.in.Page != r.out.PageCount {
		link("PagerNext", r.in.Page+1)
	}
	if r.in.Page > 1 {
		link("PagerPrev", r.in.Page-1)
	}
	if r.out.PageCount > 1 {
		signinRenderRequire(r.steps.Version != nil)
		group := "HTMLJump"
		if signinRenderEqual(signinRenderValue(r.steps.Version()), "1") {
			group = "WMLJump"
		}
		p := signinRenderSlots(group, 10)
		p[0], p[2], p[4], p[6], p[8] = r.out.Pager, r.in.Action, r.in.Mod, r.in.SiteID, r.in.SID
		text := make([]legacy.Text, len(p))
		for i := range p {
			text[i] = p[i].(legacy.Text)
		}
		r.out.Pager = r.strings(text)
	}
}
