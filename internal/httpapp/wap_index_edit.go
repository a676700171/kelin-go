package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f *LegacySiteRuntime) wapIndexEditReadSteps(ctx context.Context, page *basePageHTTP) auth.WapIndexEditSteps {
	css := f.WAPBLL.BindCSS(ctx, f.WAPCache, auth.WAPHomepageSteps{}).Body.LookupCSS
	return auth.WapIndexEditSteps{
		CheckManager: func(level legacy.Text) error {
			return auth.CheckBasePageManagerLvl(level, basePageManagerSteps(page.http, page.session, func() (legacy.Text, error) { return page.state.HTTPStart, nil }))
		},
		GetRequestValue: f.basePageRequestValue(page.http),
		Numeric:         legacy.CLRIsNumericZhCN,
		SiteID:          page.readSiteID,
		Username:        func() (legacy.Text, error) { return page.readSessionProperty("Cache:UserName") },
		Nickname:        func() (legacy.Text, error) { return page.readSessionProperty("Cache:NickName") },
		UserID:          func() (legacy.Text, error) { return page.readSessionProperty("Cache:UserID") },
		ClearTemp:       func(site legacy.Text) error { return f.WAPCache.ClearText(auth.SIDCacheTemp, site) },
		ClearClass:      func(site legacy.Text) error { return f.WAPCache.ClearText(auth.SIDCacheClass, site) },
		SiteCSS: func(site, id legacy.Text) (*auth.WAPTextBuffer, error) {
			value, err := css(site, id)
			if err != nil || value == nil {
				return nil, err
			}
			return &auth.WAPTextBuffer{Text: value.Text}, nil
		},
		SiteInfo: func(site legacy.Text) (*auth.WAPUserModel, error) {
			return f.WAPBLL.WapIndexEditSiteInfo(ctx, f.WAPCache.InstanceName, site)
		},
		ClassInfo: func(site, id legacy.Text) (*auth.WAPClassModel, error) {
			return f.WAPBLL.WAPNavigationClassInfo(ctx, f.WAPCache.InstanceName, site, id)
		},
		ChildList: func(site, id int64) (*auth.WAPClassList, error) {
			return f.WAPBLL.WapIndexEditChildList(ctx, f.WAPCache.InstanceName, site, id)
		},
		ServerURL: func() (legacy.Text, error) { return page.http.ServerVariable(legacy.TextFromString("URL")) },
		QueryIsNull: func() (bool, error) {
			_, err := page.http.incoming()
			return false, err
		},
		QueryText: func() (legacy.Text, error) {
			request, err := page.http.incoming()
			if err != nil {
				return nil, err
			}
			encoding, err := page.http.ContentEncoding()
			if err != nil {
				return nil, err
			}
			return legacy.ParseQueryStringText(request.URL.RawQuery, encoding)
		},
		ToWML: f.wapRendering(ctx).Convert,
		UpdatePosition: func(site, id int64, value legacy.Text) error {
			return f.WAPBLL.UpdateWapIndexEditPosition(ctx, f.WAPCache.InstanceName, site, id, value)
		},
		SetDefault: func(id, site int64) error {
			return f.WAPBLL.SetWapIndexEditDefaultStyle(ctx, f.WAPSettings.GetAppString, id, site)
		},
		Execute: func(connection legacy.Text, commandType int64, source legacy.Text) (int64, error) {
			return page.owner.ExecuteWapIndexEditOrder(ctx, connection, commandType, source)
		},
	}
}

func (f *LegacySiteRuntime) ServeWapIndexEdit(c *gin.Context) error {
	state := &auth.WapIndexEditState{}
	var page *basePageHTTP
	var unlock func()
	err := auth.InitWapIndexEdit(state, auth.WapIndexEditInitSteps{
		NewUser:    func() (*auth.WAPUserModel, error) { return auth.NewWAPUserModel(), nil },
		NewClass:   func() (*auth.WAPClassModel, error) { return auth.NewWAPClassModel(), nil },
		NewList:    func() (*auth.WAPClassList, error) { return &auth.WAPClassList{}, nil },
		NewBuilder: func() (*auth.WAPTextBuffer, error) { return &auth.WAPTextBuffer{Text: legacy.Text{}}, nil },
		BaseConstructor: func(s *auth.WapIndexEditState) error {
			var err error
			page, unlock, err = f.newBasePageHTTP(c)
			if err == nil {
				s.Base = page.state
			}
			return err
		},
	})
	if err != nil {
		return err
	}
	defer unlock()
	if err := f.loadBasePageHTTP(page); err != nil {
		return completeBasePageHTTP(page, err)
	}
	state.Base = page.state
	if err := auth.LoadWapIndexEdit(state, f.wapIndexEditReadSteps(c.Request.Context(), page)); err != nil {
		return completeBasePageHTTP(page, err)
	}
	template, err := originalWapIndexEditTemplate()
	if err != nil {
		return err
	}
	err = template.Render(state, WapIndexEditRenderSteps{
		SiteID:    page.readSiteID,
		SID:       func() (legacy.Text, error) { return page.readSessionProperty("Cache:SID") },
		HTTPStart: func() (legacy.Text, error) { return page.state.HTTPStart, nil },
		Write:     page.http.Write,
	})
	return completeBasePageHTTP(page, err)
}
