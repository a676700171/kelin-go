package httpapp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// WapLogout has its own static provider, independent of mutable WapTool
// statics. Preserve type-initialization failure and the saved connection.
type wapLogoutStaticOwner struct {
	once   sync.Once
	values auth.WAPLogoutStaticValues
	err    error
}

func (o *wapLogoutStaticOwner) get(f LegacyFlow) (*auth.WAPLogoutStaticValues, error) {
	if o == nil {
		return nil, auth.ErrWAPLogoutPending
	}
	o.once.Do(func() {
		if f.WAPSettings == nil {
			o.err = auth.ErrWAPLogoutPending
			return
		}
		o.err = auth.InitWAPLogoutStatics(&o.values, f.WAPSettings.GetAppString, func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
				return nil, auth.ErrWAPLogoutPending
			}
			return f.WAPBLL.Resolve(instance)
		})
	})
	return &o.values, o.err
}

func (f WAPHomepageRuntime) ServeWAPMyFile(c *gin.Context) error {
	s, err := auth.NewWAPMyFileState()
	if err != nil {
		return err
	}
	return f.loadMyFileHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPLogout(c *gin.Context) error {
	statics, err := f.WAPLogout.get(f.LegacyFlow)
	if err != nil {
		return err
	}
	s, err := auth.NewWAPLogoutState()
	if err != nil {
		return err
	}
	return f.loadLogoutHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, statics, nil)
}

type wapMyFileHTTPHooks struct {
	Load   func(*auth.WAPMyFileState, auth.WAPHomepageSteps, auth.WAPMyFilePageSteps) error
	Render func(*auth.WAPMyFileState, render.WAPMyFileRenderSteps) (bool, error)
}

type wapLogoutHTTPHooks struct {
	Load   func(*auth.WAPLogoutState, auth.WAPHomepageSteps, auth.WAPLogoutPageSteps) error
	Render func(*auth.WAPLogoutState, render.WAPLogoutRenderSteps) (bool, error)
}

func (f LegacyFlow) loadMyFileHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPMyFileState, hooks *wapMyFileHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPMyFile
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindMyFilePage(ctx, s, h, base, auth.WAPMyFilePageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPMyFile
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMyFileRender(ctx, s, h, base, render.WAPMyFileRenderSteps{}))
		return err
	})
}

func (f LegacyFlow) loadLogoutHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPLogoutState, statics *auth.WAPLogoutStaticValues, hooks *wapLogoutHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPLogout
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindLogoutPage(ctx, s, h, base, auth.WAPLogoutPageSteps{Static: statics}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPLogout
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{})
		_, err := write(s, chrome)
		return err
	})
}

func personalLogin(frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP) func(legacy.Text, legacy.Text) error {
	return func(user, back legacy.Text) error {
		return auth.RequireWAPLogin(frame, user, back, auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: func(value legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(legacy.URLEncode(value)), nil
		}})
	}
}

func (f LegacyFlow) bindMyFilePage(ctx context.Context, s *auth.WAPMyFileState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPMyFilePageSteps) auth.WAPMyFilePageSteps {
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPMyFilePending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
		}
	}
	if p.Config == nil && f.WAPSettings != nil {
		p.Config = f.WAPSettings.GetAppString
	}
	if p.Connection == nil {
		p.Connection = func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
				return nil, auth.ErrWAPMyFilePending
			}
			return f.WAPBLL.Resolve(instance)
		}
	}
	if p.ExecuteDataset == nil {
		p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (*auth.WAPCounterDataset, error) {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok {
				return nil, auth.ErrWAPMyFilePending
			}
			return connection.QueryWAPMyFile(ctx, command, sql)
		}
	}
	dataset := auth.WAPCounterDatasetSteps(auth.WAPCounterFormattingZhCN())
	if p.Dataset.Tables == nil {
		p.Dataset.Tables = dataset.Tables
	}
	if p.Dataset.Table == nil {
		p.Dataset.Table = dataset.Table
	}
	if p.Dataset.Rows == nil {
		p.Dataset.Rows = dataset.Rows
	}
	if p.Dataset.Count == nil {
		p.Dataset.Count = dataset.Count
	}
	if p.Dataset.Row == nil {
		p.Dataset.Row = dataset.Row
	}
	if p.Dataset.ToString == nil {
		p.Dataset.ToString = dataset.ToString
	}
	if p.AddMoneyToMyBank == nil {
		p.AddMoneyToMyBank = func() error {
			var admittedOwner *repository.WAPUserBLL
			return auth.AddWAPMoneyToMyBank(s.WAPLoadBodyState, auth.WAPMyBankSteps{
				UserNumber: base.Body.User.UserNumber, SiteText: base.Body.User.UserText,
				LevelRegular: func(value legacy.Text, key int32) (int64, error) {
					return legacy.CLRVisitLevelRegularZhCN(value, key), nil
				},
				Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
				Now: func() (legacy.CLRDateTimeValue, error) {
					if base.Body.Clock == nil {
						return legacy.CLRDateTimeValue{}, auth.ErrWAPMyBankPending
					}
					now, err := base.Body.Clock()
					if err != nil {
						return legacy.CLRDateTimeValue{}, err
					}
					return legacy.CLRBusinessDateTime(now, 2)
				},
				DateText: legacy.FormatCLRVisitGeneralDateZhCN,
				UpdateSQL: func(actual any, source legacy.Text) error {
					bll, ok := actual.(*repository.WAPUserBLL)
					if !ok {
						return fmt.Errorf("%w: actual monthly frame.BLL receiver", auth.ErrWAPMyBankPending)
					}
					if admittedOwner == nil {
						if err := bll.CheckWAPMyBankCandidateProfile(ctx); err != nil {
							return err
						}
						admittedOwner = bll
					} else if admittedOwner != bll {
						return fmt.Errorf("%w: monthly frame.BLL changed after admission", auth.ErrWAPMyBankPending)
					}
					_, err := bll.UpdateWAPMyBankSQLCandidate(ctx, source)
					return err
				},
			})
		}
	}
	if p.ExceptionText == nil {
		p.ExceptionText = func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured MyFile exception: %w", auth.ErrWAPMyFilePending, err)
		}
	}
	if p.ErrorToString == nil {
		p.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPMyFilePending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageErrorToString(value, f.WAPSettings.GetAppString)
		}
	}
	if p.Visit == nil {
		p.Visit = base.Page.Visit
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPMyFilePending) || errors.Is(err, auth.ErrWAPMyBankPending) || errors.Is(err, auth.ErrWAPIndexPending) ||
			errors.Is(err, auth.ErrWAPRequestValuePending) || wapHomepageVisitPending(err) || wapHomepageMessagePending(err) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindLogoutPage(ctx context.Context, s *auth.WAPLogoutState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPLogoutPageSteps) auth.WAPLogoutPageSteps {
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
	}
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.ExecuteNonQuery == nil {
		p.ExecuteNonQuery = func(owner any, command int32, source legacy.Text) error {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok {
				return auth.ErrWAPLogoutPending
			}
			return connection.ExecuteWAPLogoutNonQueryCandidate(ctx, command, source)
		}
	}
	if p.HTTPHost == nil {
		p.HTTPHost = func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) }
	}
	if p.SetCookieValue == nil {
		p.SetCookieValue = func(name, value legacy.Text) error {
			cookie, err := h.responseCookie(name)
			if err != nil {
				return err
			}
			if cookie == nil || cookie.SetValue == nil {
				return auth.ErrWAPLogoutPending
			}
			return cookie.SetValue(value)
		}
	}
	if p.SetSessionText == nil {
		p.SetSessionText = func(name, value legacy.Text) error {
			if base.Input.SID.Session == nil {
				return auth.ErrWAPLogoutPending
			}
			session, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			if session == nil || session.Set == nil {
				return auth.ErrWAPLogoutPending
			}
			return session.Set(name, value)
		}
	}
	if p.Redirect == nil {
		p.Redirect = h.Redirect
	}
	return p
}

func personalModelValue(owner any, name string) (any, error) {
	m, ok := owner.(*auth.WAPUserModel)
	if !ok {
		return nil, auth.ErrWAPMyFilePending
	}
	return m.Get(name)
}

func personalModelDate(owner any, name string) (legacy.CLRDateTimeValue, error) {
	value, err := personalModelValue(owner, name)
	if err != nil {
		return legacy.CLRDateTimeValue{}, err
	}
	d, ok := value.(time.Time)
	if !ok {
		return legacy.CLRDateTimeValue{}, auth.ErrWAPMyFilePending
	}
	return legacy.CLRBusinessDateTime(d, 0)
}

func (f LegacyFlow) personalClassAdmin(ctx context.Context) func(legacy.Text, legacy.Text) (bool, error) {
	return func(site, user legacy.Text) (bool, error) {
		return auth.IsWAPClassAdmin(site, user, auth.WAPClassAdminSteps{
			IsNumeric: func(value legacy.Text) (bool, error) {
				if f.WAPCache == nil {
					return false, auth.ErrWAPMyFilePending
				}
				if err := f.WAPCache.Ensure(); err != nil {
					return false, err
				}
				return legacy.CLRIsNumericZhCN(value)
			},
			Connection: func() (any, error) {
				if f.WAPCache == nil {
					return nil, auth.ErrWAPMyFilePending
				}
				return f.WAPCache.ConnectionHandle()
			},
			ExecuteDataset: func(owner any, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
				connection, ok := owner.(*repository.WAPBLLConnection)
				if !ok {
					return nil, auth.ErrWAPMyFilePending
				}
				return connection.QueryWAPClassAdmin(ctx, command, source)
			},
			Dataset: auth.WAPCounterDatasetSteps(auth.WAPCounterFormattingZhCN()),
		})
	}
}

func (f LegacyFlow) bindMyFileRender(ctx context.Context, s *auth.WAPMyFileState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPMyFileRenderSteps) render.WAPMyFileRenderSteps {
	p.Touch = false
	p.LatestLayoutOnly = f.LatestLayoutOnly
	if p.HeadImage == nil {
		p.HeadImage = func(http, head legacy.Text) (legacy.Text, error) {
			w := &auth.WAPWMLContext{HTTPStart: http, User: &auth.WAPUserModel{HeadImg: head}}
			return auth.WAPLayoutUIValue(legacy.TextFromString("18"), w, auth.NewWAPCultureSteps(f.Culture))
		}
	}
	chrome := f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, p.WAPBookLockRenderSteps)
	if p.WEB == nil {
		chrome.WEB = func(column legacy.Text) (legacy.Text, error) {
			if base.Page.WebTemplate == nil {
				return nil, auth.ErrWAPWebTemplatePending
			}
			web := *base.Page.WebTemplate
			culture := auth.NewWAPCultureSteps(f.Culture)
			if web.Template.IndexOf == nil {
				web.Template.IndexOf = culture.IndexOf
			}
			if web.Template.StartsWith == nil {
				web.Template.StartsWith = culture.StartsWith
			}
			return auth.ShowWAPLiveWEBList(s.WAPLoadBodyState, column, web)
		}
	}
	p.WAPBookLockRenderSteps = chrome
	if p.IndexOf == nil {
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	}
	if p.UserText == nil {
		p.UserText = base.Body.User.UserText
	}
	if p.UserNumber == nil {
		p.UserNumber = base.Body.User.UserNumber
	}
	if p.UserDate == nil {
		p.UserDate = personalModelDate
	}
	if p.UserDecimal == nil {
		p.UserDecimal = func(owner any, name string) (legacy.Decimal, error) {
			value, err := personalModelValue(owner, name)
			if err != nil {
				return legacy.Decimal{}, err
			}
			d, ok := value.(legacy.Decimal)
			if !ok {
				return legacy.Decimal{}, auth.ErrWAPMyFilePending
			}
			return d, nil
		}
	}
	if p.Int64Text == nil {
		p.Int64Text = legacy.FormatCLRMembershipInt64ZhCN
	}
	if p.DecimalText == nil {
		p.DecimalText = func(value legacy.Decimal, format legacy.Text) (legacy.Text, error) {
			if format.String() != "f2" {
				return nil, auth.ErrWAPMyFilePending
			}
			return legacy.FormatCLRDecimalFixed2ZhCN(value)
		}
	}
	if p.URLEncode == nil {
		p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString(legacy.URLEncode(value)), nil
		}
	}
	if p.IsClassAdmin == nil {
		p.IsClassAdmin = f.personalClassAdmin(ctx)
	}
	if p.IDName == nil {
		p.IDName = func(site, user, manager, lang legacy.Text) (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPMyFilePending
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.GetWAPIDName(site, user, manager, lang, f.personalClassAdmin(ctx))
		}
	}
	if p.IDEndTime == nil {
		p.IDEndTime = func(site, user int64, value legacy.CLRDateTimeValue, lang legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPIDEndTimeText(site, user, value, lang, f.wapMembershipSteps(base.Body.Clock))
		}
	}
	return p
}
