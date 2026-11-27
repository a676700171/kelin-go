package httpapp

import (
	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (p *basePageHTTP) readSessionProperty(key string) (legacy.Text, error) {
	first, exists := p.session.GetText(key)
	if !exists || first == nil {
		return legacy.Text{}, nil
	}
	value, exists := p.session.GetText(key)
	if !exists || value == nil {
		return nil, legacy.ErrCLRNullString
	}
	return value, nil
}

func (f *LegacySiteRuntime) ServeSitePreview(c *gin.Context) error {
	state := &auth.SitePreviewState[*repository.SitePreviewStyleConnection]{}
	var page *basePageHTTP
	var unlock func()
	err := auth.InitSitePreview(state, auth.SitePreviewInitSteps[*repository.SitePreviewStyleConnection]{
		Config:      f.WAPSettings.GetAppString,
		NewStyleBLL: f.styleBLL.New,
		BaseConstructor: func() error {
			var err error
			page, unlock, err = f.newBasePageHTTP(c)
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
	err = auth.LoadSitePreview(state, auth.SitePreviewLoadSteps[*repository.SitePreviewStyleConnection]{
		CheckManager: func(level legacy.Text) error {
			return auth.CheckBasePageManagerLvl(level, basePageManagerSteps(page.http, page.session, func() (legacy.Text, error) { return page.state.HTTPStart, nil }))
		},
		SiteID: page.readSiteID,
		GetStyleList: func(owner *repository.SitePreviewStyleConnection, model *auth.WAP2StyleModel) ([]*auth.WAP2StyleModel, error) {
			return owner.GetStyleList(c.Request.Context(), model)
		},
	})
	if err != nil {
		return completeBasePageHTTP(page, err)
	}
	template, err := originalSitePreviewTemplate()
	if err != nil {
		return err
	}
	renderPage := template.Render
	if f.LatestLayoutOnly {
		renderPage = template.RenderLatest
	}
	err = renderPage(state.StyleList, SitePreviewRenderSteps{
		SetReflashJump: func(value legacy.Text) error {
			if !page.session.SetText("reflashJump", value) {
				return auth.ErrSitePreviewPending
			}
			return nil
		},
		SiteID: page.readSiteID,
		SID:    func() (legacy.Text, error) { return page.readSessionProperty("Cache:SID") },
		MyDomain: func() (legacy.Text, error) {
			return auth.SitePreviewMyDomain(auth.SitePreviewDomainSteps{
				Version:  func() (legacy.Text, error) { return page.state.Version, nil },
				Domain:   func() (legacy.Text, error) { return page.readSessionProperty("Cache:Domain") },
				UserName: func() (legacy.Text, error) { return page.readSessionProperty("Cache:UserName") },
			})
		},
		CacheEnabled: func() (legacy.Text, error) { return f.WAPCache.Text("enabled") },
		Write:        page.http.Write,
	})
	return completeBasePageHTTP(page, err)
}
