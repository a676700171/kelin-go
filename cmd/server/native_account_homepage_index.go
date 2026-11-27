package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// This owns the existing complete site frontend registration, not a VIP page.
// Its target capability becomes available only on that frontend's actual engine.
type nativeAccountHomepageIndexRegistrar struct {
	front   *frontend.SiteFrontend
	classes httpapp.NativeMemberClassReader
	engine  *gin.Engine
}

func newNativeAccountHomepageIndexRegistrar(front *frontend.SiteFrontend, classes httpapp.NativeMemberClassReader) (*nativeAccountHomepageIndexRegistrar, error) {
	if front == nil || classes == nil {
		return nil, errors.New("native homepage index requires its existing site frontend and class source")
	}
	return &nativeAccountHomepageIndexRegistrar{front: front, classes: classes}, nil
}

func nativeAccountHomepageIndexPair(engine *gin.Engine) bool {
	if engine == nil {
		return false
	}
	get, post := 0, 0
	for _, route := range engine.Routes() {
		if route.Path != frontend.HomepagePath {
			continue
		}
		switch route.Method {
		case http.MethodGet:
			get++
		case http.MethodPost:
			post++
		default:
			return false
		}
	}
	return get == 1 && post == 1
}

func (r *nativeAccountHomepageIndexRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || r.classes == nil || engine == nil || r.engine != nil {
		return errors.New("native homepage index owner is invalid or already registered")
	}
	if err := r.front.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	if !nativeAccountHomepageIndexPair(engine) {
		return errors.New("existing native homepage GET/POST pair was not registered")
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountHomepageIndexRegistrar) ResolveNativeHomepageModuleTarget(ctx context.Context, raw string, page frontend.PageContext) (string, error) {
	if ctx == nil || r == nil || r.front == nil || r.classes == nil || !nativeAccountHomepageIndexPair(r.engine) {
		return "", httpapp.ErrNativeHomepagePending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Decode only the actual public stored SEO target. No query/fragment, host,
	// alternate numeric spelling or member identity is added to this public href.
	if raw != "/wapindex-1000-910.html" || page.SiteID != "1000" {
		return "", httpapp.ErrNativeHomepagePending
	}
	classID, err := strconv.ParseInt(page.ClassID, 10, 64)
	if err != nil || classID < 0 || strconv.FormatInt(classID, 10) != page.ClassID {
		return "", httpapp.ErrNativeHomepagePending
	}
	class, err := r.classes.GetClassInfo(ctx, 1000, 910)
	if err != nil {
		return "", err
	}
	if class == nil || class.UserID != 1000 || class.ClassID != 910 || class.TypeID != 25 || class.TypePath != "null/index.aspx" {
		return "", httpapp.ErrNativeHomepagePending
	}
	// The existing GET repeats common admission, access gates, WML expansion,
	// children/display and Visit; metadata lookup does not execute that page.
	target := frontend.HomepagePath + "?" + url.Values{"siteid": {"1000"}, "classid": {"910"}}.Encode()
	if _, err := frontend.NativePageURL(target); err != nil {
		return "", err
	}
	return target, nil
}
