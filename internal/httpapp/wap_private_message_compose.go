package httpapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// Two-mode owned acceptance df458f00653e42598e979f2ad0735928 and the
// inbox-scope delta 9d2f0215fbd947fa8c37e67014a2198d; native errors stay pending.
const privateMessageComposeNormalFlowVerified = true

func (f WAPHomepageRuntime) ServeWAPMessageListAdd(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMessageListAddPending
	}
	s, err := auth.NewWAPMessageListAddState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadMessageListAddHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPMessageListDel(c *gin.Context) error {
	if f.WAPSettings == nil {
		return auth.ErrWAPMessageListDelPending
	}
	s, err := auth.NewWAPMessageListDelState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	return f.loadMessageListDelHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

type wapMessageListAddHTTPHooks struct {
	Load   func(*auth.WAPMessageListAddState, auth.WAPHomepageSteps, auth.WAPMessageListAddPageSteps) error
	Render func(*auth.WAPMessageListAddState, render.WAPMessageListAddRenderSteps) (bool, error)
}

type wapMessageListDelHTTPHooks struct {
	Load   func(*auth.WAPMessageListDelState, auth.WAPHomepageSteps, auth.WAPMessageListDelPageSteps) error
	Render func(*auth.WAPMessageListDelState, render.WAPMessageListDelRenderSteps) (bool, error)
}

func (f LegacyFlow) loadMessageListAddHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPMessageListAddState, hooks *wapMessageListAddHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPMessageListAdd
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindMessageListAddPage(ctx, s, h, base, auth.WAPMessageListAddPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPMessageListAdd
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) loadMessageListDelHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPMessageListDelState, hooks *wapMessageListDelHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPMessageListDel
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindMessageListDelPage(ctx, s, h, base, auth.WAPMessageListDelPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPMessageListDel
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) privateMessageToHtm(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState) func(legacy.Text) (legacy.Text, error) {
	culture := auth.NewWAPCultureSteps(f.Culture)
	manager := auth.WAPInputManagerFromState(s, auth.WAPInputManagerSteps{
		IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, Lower: legacy.CLRLowerZhCN,
		RequestURL: func() (legacy.Text, error) {
			if h == nil {
				return nil, auth.ErrWAPRequestValuePending
			}
			return h.ServerVariable(legacy.TextFromString("URL"))
		},
	})
	filter := auth.WAPInputFilterFromState(s, auth.WAPInputFilterSteps{
		Manager: func(allow, admin legacy.Text) (bool, error) { return auth.CheckWAPInputManager(allow, admin, manager) },
		Config: func(name legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPRequestValuePending
			}
			return f.WAPSettings.GetAppString(name)
		},
	})
	return func(value legacy.Text) (legacy.Text, error) { return auth.FilterWAPRequest(value, filter) }
}

func (f LegacyFlow) bindMessageListAddPage(ctx context.Context, s *auth.WAPMessageListAddState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMessageListAddPageSteps) auth.WAPMessageListAddPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.QueryGet == nil {
		p.QueryGet = collection.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collection.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collection.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collection.URLtoWAP
	}
	if p.ToHtm == nil {
		p.ToHtm = f.privateMessageToHtm(h, s.WAPLoadBodyState)
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.ClassText == nil {
		p.ClassText = func(m *auth.WAPClassModel, name string) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			if name != "adminusername" {
				return nil, auth.ErrWAPMessageListAddPending
			}
			return m.Admin, nil
		}
	}
	if p.GetArrayString == nil {
		p.GetArrayString = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPMessageListAddPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.NeedPasswordToAdmin == nil {
		p.NeedPasswordToAdmin = f.personalPassword(ctx, s.WAPLoadBodyState, h, base)
	}
	if p.IsUserManager == nil {
		p.IsUserManager = func(user, level, admin legacy.Text) (bool, error) {
			return auth.IsWAPUserManager(user, level, admin, auth.NewWAPCultureSteps(f.Culture).IndexOf)
		}
	}
	if p.IsClassAdmin == nil {
		p.IsClassAdmin = f.personalClassAdmin(ctx)
	}
	helper := f.privateMessageHelperSteps(ctx)
	if p.GetAllAdmin == nil {
		p.GetAllAdmin = func(site legacy.Text) (legacy.Text, error) { return privateMessageGetAllAdmin(site, helper) }
	}
	if p.GetMyAllFriend == nil {
		p.GetMyAllFriend = func(site, user legacy.Text) (legacy.Text, error) {
			return privateMessageGetMyAllFriend(site, user, helper)
		}
	}
	if p.IsNumeric == nil {
		p.IsNumeric = func(value legacy.Text) (bool, error) {
			if err := privateMessageHelperInit(helper); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	if p.NewMessageBLL == nil {
		p.NewMessageBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewPrivateMessageBLL(ctx, instance) }
	}
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPMessageRecord, error) {
			b, err := privateMessageBLL(owner)
			if err != nil {
				return nil, err
			}
			return b.GetModel(id)
		}
	}
	if p.IsCheckIPTime == nil {
		p.IsCheckIPTime = func(interval int64) (bool, error) {
			if f.WAPBLL == nil {
				return false, auth.ErrWAPMessageListAddPending
			}
			return auth.IsWAPCheckIPTime(interval, auth.WAPCheckIPTimeSteps{
				MainBLL: func() (any, error) { return s.BLL, nil },
				Text: func(name string) (legacy.Text, error) {
					switch name {
					case "siteid":
						return s.SiteID, nil
					case "userid":
						return s.UserID, nil
					case "IP":
						return s.IP, nil
					}
					return nil, auth.ErrWAPMessageListAddPending
				},
				UserActionTime: f.WAPBLL.BindUserVisit(ctx, auth.WAPLiveVisitSteps{}).Elapsed,
			})
		}
	}
	if p.CheckSendMSGCount == nil {
		p.CheckSendMSGCount = func(site, user legacy.Text) (int64, error) {
			return privateMessageCheckSendMSGCount(site, user, helper)
		}
	}
	if p.IsLockUser == nil {
		p.IsLockUser = func(site, user, class legacy.Text) (int64, error) {
			if f.WAPCache == nil {
				return 0, auth.ErrWAPMessageListAddPending
			}
			return auth.IsWAPLockUser(site, user, class, f.WAPCache.ReplyGuardSteps(ctx))
		}
	}
	if p.IsExistUser == nil {
		p.IsExistUser = func(site, to legacy.Text) (bool, error) { return privateMessageExistUser(site, to, helper) }
	}
	if p.IsExistNotFriends == nil {
		p.IsExistNotFriends = func(site, user, to legacy.Text) (bool, error) {
			return privateMessageExistNotFriends(site, user, to, helper)
		}
	}
	if p.Now == nil {
		p.Now = func() (legacy.CLRDateTimeValue, error) {
			if base.Body.Clock == nil {
				return legacy.CLRDateTimeValue{}, auth.ErrWAPMessageListAddPending
			}
			now, err := base.Body.Clock()
			if err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(now, 0)
		}
	}
	if p.Add == nil {
		p.Add = func(owner any, model *auth.WAPMessageRecord) (int64, error) {
			if !privateMessageComposeNormalFlowVerified {
				return 0, repository.ErrWAPPrivateMessageStoragePending
			}
			b, err := privateMessageBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.Add(model)
		}
	}
	if p.AddALL == nil {
		p.AddALL = func(owner any, model *auth.WAPMessageRecord) (int64, error) {
			if !privateMessageComposeNormalFlowVerified {
				return 0, repository.ErrWAPPrivateMessageStoragePending
			}
			b, err := privateMessageBLL(owner)
			if err != nil {
				return 0, err
			}
			return b.AddALL(model)
		}
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured MessageList_add Exception.ToString: %w", auth.ErrWAPMessageListAddPending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPMessageListAddPending
			}
			return auth.ErrorToWAPString(value, f.WAPSettings.GetAppString)
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) || errors.Is(err, auth.ErrWAPReplyGuardPending) || errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, auth.ErrWAPMessageListAddPending) || errors.Is(err, auth.ErrWAPRequestValuePending) || errors.Is(err, ErrWAPHomepageResponseEnded) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindMessageListDelPage(ctx context.Context, s *auth.WAPMessageListDelState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMessageListDelPageSteps) auth.WAPMessageListDelPageSteps {
	collection := f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{})
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.QueryGet == nil {
		p.QueryGet = collection.QueryGet
	}
	if p.FormGet == nil {
		p.FormGet = collection.FormGet
	}
	if p.URLDecode == nil {
		p.URLDecode = collection.URLDecode
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = collection.URLtoWAP
	}
	if p.IsNumeric == nil {
		p.IsNumeric = func(value legacy.Text) (bool, error) {
			if f.WAPCache == nil {
				return false, auth.ErrWAPMessageListDelPending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		}
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.UpdateSQL == nil {
		p.UpdateSQL = func(owner any, source legacy.Text) error {
			if !privateMessageComposeNormalFlowVerified {
				return repository.ErrWAPPrivateMessageStoragePending
			}
			b, err := personalUserBLL(owner)
			if err != nil {
				return err
			}
			return b.DeleteSQLPrivateMessage(ctx, source)
		}
	}
	return p
}
