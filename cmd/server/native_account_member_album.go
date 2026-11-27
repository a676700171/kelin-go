package main

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAccountMemberAlbumRegistrar struct {
	service httpapp.NativeMemberAlbumService
	engine  *gin.Engine
}

func nativeAccountMemberAlbumRoutes(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, visits *httpapp.NativeMemberVisitExecutor, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate, storage *NativeAccountStoragePaths, now func() time.Time) (*nativeAccountMemberAlbumRegistrar, error) {
	if storage == nil || now == nil {
		return nil, errors.New("native album requires its configured writable storage and clock")
	}
	store, capture, err := repository.CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if err != nil {
		return nil, err
	}
	if capture.ViewError != nil {
		slog.Warn("native album view definition capture unavailable", "error", capture.ViewError)
	}
	service, err := httpapp.NewNativeMemberAlbumService(httpapp.NativeMemberAlbumService{
		Pages: pages, Sessions: sessions, Visits: visits, Store: store, Gate: gate,
		Files:           httpapp.NativeAlbumFiles{SiteRoot: storage.SiteRoot, Root: storage.AlbumRoot, BackupRoot: storage.BackupRoot, FontPath: filepath.Join(storage.WorkingDirectory, "watermark-font.ttc")},
		FilePathOptions: &httpapp.WAPAlbumUploadFilePathOptions{WorkingDirectory: storage.WorkingDirectory},
		SpoolOptions:    &httpapp.WAPAlbumUploadSpoolOptions{Directory: storage.SpoolRoot},
		Now:             nativeAccountMessageClock(now),
		TickCount:       legacy.EnvironmentTickCount,
		ProfileURL:      nativeAccountAlbumProfileURL,
		UpgradeURL:      nativeAccountAlbumUpgradeURL,
	})
	if err != nil {
		return nil, err
	}
	return &nativeAccountMemberAlbumRegistrar{service: service}, nil
}

func (r *nativeAccountMemberAlbumRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || engine == nil || r.engine != nil || !nativeAccountMessageRoutePair(engine, frontend.MemberUserInfoPath) {
		return errors.New("native album requires the actual UserInfo route owner on the final engine")
	}
	if err := installNativeMemberAlbumRoutes(engine, r.service); err != nil {
		return err
	}
	r.engine = engine
	return nil
}

func nativeAccountAlbumProfileURL(site, user, back string) (string, error) {
	if !frontend.MemberMessageNumber(site, false) || !frontend.MemberMessageNumber(user, false) {
		return "", auth.ErrNativeMemberAlbum
	}
	if _, err := frontend.NativePageURL(back); err != nil {
		return "", err
	}
	return frontend.NativePageURL(frontend.MemberUserInfoPath + "?" + url.Values{"siteid": {site}, "touserid": {user}, "backurl": {back}}.Encode())
}

func nativeAccountAlbumUpgradeURL(page frontend.PageContext, path string) (string, error) {
	if path != frontend.MemberAlbumUploadPath {
		return "", auth.ErrNativeMemberAlbum
	}
	return frontend.NativePageURL(path + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "sid": {page.SID}, "ver": {"2"}}.Encode())
}

type nativeAccountMemberAlbumTargets struct {
	Album    **nativeAccountMemberAlbumRegistrar
	Profile  *nativeAccountMemberMessageRegistrar
	Upstream httpapp.NativeMyFileTargetSource
}

func (s nativeAccountMemberAlbumTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if request.Key == "space" || request.Key == "guestbook" {
		path := frontend.MemberUserInfoPath
		if request.Key == "guestbook" {
			path = httpapp.NativeMemberGuestbookPath
		}
		if s.Profile == nil || !nativeAccountMessageRoutePair(s.Profile.engine, path) {
			return httpapp.NativeMyFileResolvedTarget{PendingReason: "native member space route is not installed"}, nil
		}
		query := url.Values{}
		for key, values := range request.Parameters {
			query[key] = append([]string(nil), values...)
		}
		target, err := frontend.NativePageURL(path + "?" + query.Encode())
		if err != nil {
			return httpapp.NativeMyFileResolvedTarget{}, err
		}
		return httpapp.NativeMyFileResolvedTarget{URL: target}, nil
	}
	if request.Key != "album" {
		if s.Upstream == nil {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		return s.Upstream.ResolveNativeMyFileTarget(ctx, request)
	}
	if s.Album == nil || *s.Album == nil || !nativeAccountMessageRoutePair((*s.Album).engine, frontend.MemberAlbumOverviewPath) {
		return httpapp.NativeMyFileResolvedTarget{PendingReason: "native album routes are not installed"}, nil
	}
	query := url.Values{}
	for key, values := range request.Parameters {
		query[key] = append([]string(nil), values...)
	}
	target, err := frontend.NativePageURL(frontend.MemberAlbumOverviewPath + "?" + query.Encode())
	if err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	return httpapp.NativeMyFileResolvedTarget{URL: target}, nil
}
