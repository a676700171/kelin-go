package httpapp

import (
	"github.com/gin-gonic/gin"

	"kelin-go/internal/legacy"
)

func (f *LegacySiteRuntime) ServeAdminUBB(c *gin.Context) error {
	p, unlock, err := f.newBasePageHTTP(c)
	if err != nil {
		return err
	}
	defer unlock()
	if err := f.loadBasePageHTTP(p); err != nil {
		return completeBasePageHTTP(p, err)
	}
	// Original ubb.Page_Load is empty; request branches are in ASPX Render.
	page, err := originalAdminUBBTemplate()
	if err != nil {
		return err
	}
	err = page.Render(AdminUBBRenderSteps{
		GetRequestValue: f.basePageRequestValue(p.http),
		HTTPStart:       func() (legacy.Text, error) { return p.state.HTTPStart, nil },
		Write:           p.http.Write,
	})
	return completeBasePageHTTP(p, err)
}
