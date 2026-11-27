package httpapp

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

var ErrCompatibilityPending = errors.New("legacy HTTP behavior has not been fully ported")
var ErrAnonymous = errors.New("legacy session is anonymous")

type Principal struct {
	UserID       int64
	SiteID       int64
	ManagerLevel string
}

type Authenticator interface {
	Authenticate(context.Context, *http.Request) (*Principal, error)
}

// RequireLogin delegates legacy session/permission policy instead of inventing roles.
// Permission rules beyond authentication must be separately ported for each module.
func RequireLogin(a Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		if a == nil {
			unavailable(c)
			return
		}
		p, err := a.Authenticate(c.Request.Context(), c.Request)
		if err != nil || p == nil || p.UserID == 0 {
			// The original rejection renderer is pending; never manufacture a login
			// redirect, 401 JSON envelope or replacement cookie in the meantime.
			unavailable(c)
			return
		}
		c.Set("legacy.principal", *p)
		c.Next()
	}
}

type PendingAuthenticator struct{}

func (PendingAuthenticator) Authenticate(context.Context, *http.Request) (*Principal, error) {
	return nil, ErrCompatibilityPending
}
