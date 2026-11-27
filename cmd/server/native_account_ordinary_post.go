package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountOrdinaryPostRegistrar struct {
	front  *frontend.BookViewAddFrontend
	engine *gin.Engine
}

func nativeAccountOrdinaryPostRoutes(pages httpapp.NativeMemberPages, pool repository.NativeAdminDirectPool, sessions *httpapp.ASPNETSessionStore, visits *httpapp.NativeMemberVisitExecutor, settings *legacy.AppSettings, storage *NativeAccountStoragePaths, userDDL string, now func() time.Time) (*nativeAccountOrdinaryPostRegistrar, error) {
	if storage == nil || settings == nil || now == nil {
		return nil, auth.ErrNativeBookViewAddPending
	}
	siteRoot, err := nativeAccountPhysicalDirectory(storage.SiteRoot)
	if err != nil {
		return nil, err
	}
	schema, err := repository.CaptureNativeBookViewAddSchema(context.Background(), pool, userDDL)
	if err != nil {
		return nil, err
	}
	store := repository.NativeBookViewAddRepository{Pool: pool, Schema: schema}
	cache := &auth.WAPCacheRuntime{
		Config: settings.GetAppString,
		Connection: func(instance legacy.Text) (auth.WAPToolConnection, error) {
			actual, err := settings.GetAppString(legacy.TextFromString("InstanceName"))
			if err != nil || !slices.Equal(actual, instance) {
				return nil, errors.Join(auth.ErrNativeBookViewAddPending, err)
			}
			return repository.NativeBookViewAddCacheConnection{Store: store}, nil
		},
		Clock:   func() (time.Time, error) { return now(), nil },
		IndexOf: pages.Matching.IndexOf,
	}
	taskStore, err := repository.NewNativeMemberUserInfoRepository(pool)
	if err != nil {
		return nil, err
	}
	tasks := httpapp.NativeBookViewAddTaskService{Store: taskStore, Now: now}
	service, err := httpapp.NewNativeBookViewAddService(pages, store, sessions, cache, visits,
		httpapp.NativeBookViewAddDirectory{Root: filepath.Join(siteRoot, "bbs", "upload"), BaseRoot: siteRoot}, nil, tasks)
	if err != nil {
		return nil, err
	}
	front, err := frontend.NewBookViewAddFrontend(service)
	if err != nil {
		return nil, err
	}
	return newNativeAccountOrdinaryPostRegistrar(front)
}

func newNativeAccountOrdinaryPostRegistrar(front *frontend.BookViewAddFrontend) (*nativeAccountOrdinaryPostRegistrar, error) {
	if front == nil {
		return nil, auth.ErrNativeBookViewAddPending
	}
	return &nativeAccountOrdinaryPostRegistrar{front: front}, nil
}

func nativeAccountOrdinaryPostRoutesExact(engine *gin.Engine) bool {
	if engine == nil {
		return false
	}
	want := map[string]map[string]int{
		frontend.BookViewAddPath:           {http.MethodGet: 0, http.MethodPost: 0},
		frontend.BookViewUBBPath:           {http.MethodGet: 0},
		frontend.BookViewAddStylesheetPath: {http.MethodGet: 0},
		frontend.BookViewAddScriptPath:     {http.MethodGet: 0},
	}
	for _, route := range engine.Routes() {
		methods, own := want[route.Path]
		if !own {
			continue
		}
		if _, known := methods[route.Method]; !known {
			return false
		}
		methods[route.Method]++
	}
	for _, methods := range want {
		for _, count := range methods {
			if count != 1 {
				return false
			}
		}
	}
	return true
}

func (r *nativeAccountOrdinaryPostRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || r.front == nil || engine == nil || r.engine != nil {
		return auth.ErrNativeBookViewAddPending
	}
	// Obtain actual frontend-owned asset identities/routes without invoking pages.
	standalone := gin.New()
	if err := r.front.RegisterNativeRoutes(standalone); err != nil {
		return err
	}
	if !nativeAccountOrdinaryPostRoutesExact(standalone) {
		return errors.New("native ordinary post frontend lacks required editor, guide or asset routes")
	}
	common := map[string]gin.HandlerFunc{}
	owned := map[string]bool{}
	for _, route := range standalone.Routes() {
		switch route.Path {
		case frontend.StylesheetPath, frontend.HeaderInteractionScriptPath, frontend.LoginLogoPath, frontend.LoginBackgroundPath:
			common[route.Path] = route.HandlerFunc
		default:
			owned[route.Path] = true
		}
	}
	seen := map[string]bool{}
	for _, route := range engine.Routes() {
		if owned[route.Path] {
			return errors.New("native ordinary post route already has an owner")
		}
		if owner, shared := common[route.Path]; shared {
			if route.Method != http.MethodGet || route.HandlerFunc == nil || reflect.ValueOf(route.HandlerFunc).Pointer() != reflect.ValueOf(owner).Pointer() || seen[route.Path] {
				return errors.New("native ordinary post shared asset owner differs")
			}
			seen[route.Path] = true
		}
	}
	if len(seen) != 0 && len(seen) != len(common) {
		return errors.New("native ordinary post shared assets are incomplete")
	}
	if err := func() (err error) {
		defer func() {
			if cause := recover(); cause != nil {
				err = fmt.Errorf("native ordinary post route preflight failed: %v", cause)
			}
		}()
		scratch := gin.New()
		for _, route := range engine.Routes() {
			scratch.Handle(route.Method, route.Path, route.HandlerFunc)
		}
		group := scratch.Group(engine.BasePath())
		for _, route := range standalone.Routes() {
			if _, shared := common[route.Path]; shared && len(seen) != 0 {
				continue
			}
			group.Handle(route.Method, route.Path, route.HandlerFunc)
		}
		return nil
	}(); err != nil {
		return err
	}
	if err := r.front.RegisterNativeRoutes(engine); err != nil {
		return err
	}
	if !nativeAccountOrdinaryPostRoutesExact(engine) {
		return errors.New("native ordinary post routes were not installed exactly")
	}
	r.engine = engine
	return nil
}

func (r *nativeAccountOrdinaryPostRegistrar) active() bool {
	return r != nil && r.engine != nil && nativeAccountOrdinaryPostRoutesExact(r.engine)
}

type nativeAccountOrdinaryPostTargets struct {
	Routes **nativeAccountOrdinaryPostRegistrar
}

func (s nativeAccountOrdinaryPostTargets) ResolveNativeForumPostTarget(ctx context.Context, page frontend.PageContext, pageNumber string) (string, error) {
	if ctx == nil || s.Routes == nil || *s.Routes == nil || !(*s.Routes).active() {
		return "", httpapp.ErrNativeForumPublicPending
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	for _, value := range []string{page.SiteID, page.ClassID, pageNumber} {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != value {
			return "", httpapp.ErrNativeForumPublicPending
		}
	}
	query := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "page": {pageNumber}}
	target := frontend.BookViewAddPath + "?" + query.Encode()
	if _, err := frontend.NativePageURL(target); err != nil {
		return "", err
	}
	return target, nil
}
