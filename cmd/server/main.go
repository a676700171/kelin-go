package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
	"kelin-go/internal/restoredassets"

	"github.com/gin-gonic/gin"
)

func main() {
	path := flag.String("config", filepath.Join("config", "local.yaml"), "YAML configuration path")
	check := flag.Bool("check-config", false, "validate configuration without connecting")
	nativeStartupCheck := flag.Bool("check-native-startup", false, "validate actual native account construction without opening listeners")
	manifest := flag.String("public-assets-manifest", "", "audited public style asset manifest")
	resourceRoot := flag.String("public-assets-root", "", "required public style resource root")
	nativeLogout := flag.Bool("native-logout-only", false, "run only the real native logout module; no legacy runtime or fallback")
	nativeAccount := flag.Bool("native-account", false, "run the real native homepage and account modules; no legacy runtime or fallback")
	nativeDataRoot := flag.String("native-data-root", "", "explicit native site, album, backup, spool and work data root")
	flag.Parse()
	if err := runWithModesStoragePreflight(*path, *check, *manifest, *resourceRoot, *nativeLogout, *nativeAccount, *nativeDataRoot, *nativeStartupCheck); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(path string, check bool, manifest, resourceRoot string) error {
	return runWithMode(path, check, manifest, resourceRoot, false)
}

func runWithMode(path string, check bool, manifest, resourceRoot string, nativeLogout bool) error {
	return runWithModes(path, check, manifest, resourceRoot, nativeLogout, false)
}

func runWithModes(path string, check bool, manifest, resourceRoot string, nativeLogout, nativeAccount bool) error {
	return runWithModesAndStorage(path, check, manifest, resourceRoot, nativeLogout, nativeAccount, "")
}

func runWithModesAndStorage(path string, check bool, manifest, resourceRoot string, nativeLogout, nativeAccount bool, nativeDataRoot string) error {
	return runWithModesStoragePreflight(path, check, manifest, resourceRoot, nativeLogout, nativeAccount, nativeDataRoot, false)
}

func runWithModesStoragePreflight(path string, check bool, manifest, resourceRoot string, nativeLogout, nativeAccount bool, nativeDataRoot string, nativeStartupCheck bool) error {
	if nativeStartupCheck && (!nativeAccount || nativeLogout || check) {
		return errors.New("native startup check requires native account mode without config-only or logout-only mode")
	}
	if nativeLogout && nativeAccount {
		return errors.New("native logout-only and native account modes are mutually exclusive")
	}
	if nativeDataRoot != "" && !nativeAccount {
		return errors.New("native storage requires native account mode")
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	var uploadOptions *httpapp.WAPHomepageHTTPOptions
	if !nativeLogout && !nativeAccount {
		uploadOptions, err = albumUploadOptions(cfg.AlbumUpload)
		if err != nil {
			return err
		}
		if err := validateAlbumUploadResourceScope(cfg.AlbumUpload, resourceRoot); err != nil {
			return err
		}
	} else if cfg.Legacy.CultureResource == "" {
		return errors.New("native modules require the configured Go culture resource")
	}
	var storage *NativeAccountStoragePaths
	if nativeDataRoot != "" {
		paths, err := nativeAccountStoragePaths(nativeDataRoot, resourceRoot)
		if err != nil {
			return err
		}
		storage = &paths
	}
	if check {
		if _, err := publicStyleHandler(http.NotFoundHandler(), manifest, resourceRoot); err != nil {
			return err
		}
		slog.Info("configuration valid; no database connectivity check performed")
		return nil
	}
	var siteFiles *os.Root
	if storage != nil {
		siteFiles, err = OpenNativeAccountSiteRoot(storage.SiteRoot, resourceRoot)
		if err != nil {
			return err
		}
		defer siteFiles.Close()
	}
	var culture *clrculture.Engine
	if cfg.Legacy.CultureResource != "" {
		resource := cfg.Legacy.CultureResource
		if !filepath.IsAbs(resource) {
			resource = filepath.Join(filepath.Dir(path), resource)
		}
		culture, err = clrculture.LoadFile(resource)
		if err != nil {
			return err
		}
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		return err
	}
	defer db.Close()
	sessions, err := httpapp.NewDefaultASPNETSessionStore()
	if err != nil {
		return err
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout, NativeTitleTieOrder: cfg.Server.AllowLocalTitleTieOrder, TitleOrderPolicy: repository.TitleSourceKeyOrder}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		return err
	}
	if nativeLogout || nativeAccount {
		if culture == nil {
			return errors.New("native modules require the configured Go culture resource")
		}
		selfFile := cfg.SelfLicense.StateFile
		if selfFile != "" && !filepath.IsAbs(selfFile) {
			selfFile = filepath.Join(filepath.Dir(path), selfFile)
		}
		authority, err := licensing.OpenAuthority(selfFile, cfg.SelfLicense.TrustedPublicKey, cfg.SelfLicense.CanIssue)
		if err != nil {
			return err
		}
		// This is a direct Go MySQL pool, not a BLL/Page or SQL-parser runtime.
		commandDB, err := database.OpenLegacyCommandPool(cfg.MySQL)
		if err != nil {
			return err
		}
		defer commandDB.Close()
		gin.SetMode(gin.ReleaseMode)
		var handler http.Handler
		description := "native logout only listening; other page modules are not registered"
		if nativeAccount {
			adminPath, pathErr := nativeAccountAdminForumWebAdminPath(settings)
			if pathErr != nil {
				return pathErr
			}
			timeoutDisplay, displayErr := httpapp.NewNativeAdminForumWebFeatureTimeoutDisplayPresenter(adminPath)
			if displayErr != nil {
				return displayErr
			}
			forumWeb := &nativeAccountAdminForumWebPresenters{
				Content: httpapp.NewNativeAdminForumWebContentDisplayPresenter(httpapp.NativeAdminForumWebContentDisplayRoutes{
					GlobalReplies: httpapp.NativeAdminGlobalForumRepliesPath,
					ScopedReplies: httpapp.NativeAdminScopedForumRepliesPath,
					Preview:       "/bbs/viewUser.html",
					WAP:           "/bbs/view.html",
				}),
				Timeout: timeoutDisplay,
			}
			linkOptions := &httpapp.NativeWAPLinkOptions{
				LatestLayoutOnly: true, LayoutVersion: cfg.Server.LayoutVersion,
				ReferencePostTemplate: cfg.Server.ReferencePostTemplate, UnifiedPageStyle: cfg.Server.UnifiedPageStyle,
				CheckIPTime: cfg.Legacy.CheckIPTime, AdminCheckCode: cfg.Legacy.AdminCheckCode,
				OfficialDomain: cfg.Branding.OfficialDomain,
			}
			handler, err = configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks(users, commandDB, settings, culture, authority, sessions, time.Now, manifest, resourceRoot, storage, siteFiles, nativeAccountRenderGroupBuy, nativeAccountRenderGroupInfo, nativeAccountWaBaoMemberPresentation, forumWeb, linkOptions)
			description = "native homepage and account modules listening; no legacy page fallback"
		} else {
			handler, err = configuredNativeLogoutHandler(users, commandDB, settings, culture, authority, sessions, time.Now, manifest, resourceRoot)
		}
		if err != nil {
			return err
		}
		if nativeStartupCheck {
			slog.Info("native startup valid; no listener opened")
			return nil
		}
		return serveConfiguredSite(cfg, handler, func(ctx context.Context) error {
			return database.Ping(ctx, db, cfg.MySQL.QueryTimeout)
		}, description)
	}
	var wapStatics *httpapp.WAPPageStatics
	loginLimit, err := configuredLoginLimit(settings)
	if err != nil {
		return err
	}
	var wapBLL *repository.WAPBLLRuntime
	if settings != nil {
		wapStatics, err = httpapp.NewWAPPageStatics(settings)
		if err != nil {
			return err
		}
		commandDB, err := database.OpenLegacyCommandPool(cfg.MySQL)
		if err != nil {
			return err
		}
		defer commandDB.Close()
		wapBLL = repository.NewWAPBLLRuntimeWithCommands(users, commandDB, time.Now)
	}
	selfFile := cfg.SelfLicense.StateFile
	if selfFile != "" && !filepath.IsAbs(selfFile) {
		selfFile = filepath.Join(filepath.Dir(path), selfFile)
	}
	selfLicenses, err := licensing.OpenAuthority(selfFile, cfg.SelfLicense.TrustedPublicKey, cfg.SelfLicense.CanIssue)
	if err != nil {
		return err
	}
	mailer := legacy.SMTPMailer{Address: cfg.Legacy.SMTPAddress, UID: cfg.Legacy.SMTPUID,
		Password: cfg.Legacy.SMTPPassword, From: cfg.Legacy.SMTPEmail}
	flow := httpapp.LegacyFlow{Users: users, MobileUAs: repository.MobileUAs{DB: db, Timeout: cfg.MySQL.QueryTimeout},
		WAPSettings: settings, WAPStatics: wapStatics, WAPBLL: wapBLL,
		AllowUnverifiedLocalBookAdd: cfg.Server.AllowUnverifiedLocalBookAdd,
		LatestLayoutOnly:            true,
		LayoutVersion:               cfg.Server.LayoutVersion,
		ReferencePostTemplate:       cfg.Server.ReferencePostTemplate,
		UnifiedPageStyle:            cfg.Server.UnifiedPageStyle,
		Culture:                     culture,
		Sessions:                    sessions, Now: time.Now, TickCount: legacy.EnvironmentTickCount, LoginLimit: loginLimit, CheckIPTime: cfg.Legacy.CheckIPTime, SendEmail: mailer.SendEmail,
		SelfLicenses: selfLicenses, LicenseOperations: &sync.Mutex{}, AdminCheckCode: cfg.Legacy.AdminCheckCode, OfficialDomain: cfg.Branding.OfficialDomain}
	if cfg.Server.AllowUnverifiedLocalBookAdd {
		slog.Info("local normal publication development override enabled; compatibility acceptance remains incomplete", "listen", cfg.Server.Listen)
	}
	if settings != nil {
		flow.WAPCache = httpapp.NewWAPCacheRuntime(settings, wapBLL, time.Now, culture)
	}
	flow, err = configureAlbumUploadFlow(flow, cfg.AlbumUpload)
	if err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	handler, err := configuredSiteHandler(flow, uploadOptions, manifest, resourceRoot)
	if err != nil {
		return err
	}
	return serveConfiguredSite(cfg, handler, func(ctx context.Context) error {
		return database.Ping(ctx, db, cfg.MySQL.QueryTimeout)
	}, "legacy login and registration listening")
}

func serveConfiguredSite(cfg config.Config, handler http.Handler, ping func(context.Context) error, description string) error {
	app := newServer(cfg.Server, handler)
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	servers := []*http.Server{app}
	listeners := []net.Listener{listener}
	if cfg.Server.DiagnosticsListen != "" {
		l, err := net.Listen("tcp", cfg.Server.DiagnosticsListen)
		if err != nil {
			return err
		}
		defer l.Close()
		diag := newServer(cfg.Server, httpapp.Diagnostics(ping, true))
		servers, listeners = append(servers, diag), append(listeners, l)
	}
	errorsCh := make(chan error, len(servers))
	for i, s := range servers {
		go func(s *http.Server, l net.Listener) { errorsCh <- s.Serve(l) }(s, listeners[i])
	}
	slog.Info(description, "listen", cfg.Server.Listen, "pid", os.Getpid())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
	case err = <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	for _, s := range servers {
		if shutdownErr := s.Shutdown(shutdownCtx); shutdownErr != nil {
			_ = s.Close()
		}
	}
	return err
}

func publicStyleHandler(next http.Handler, manifest, resourceRoot string) (http.Handler, error) {
	if manifest == "" && resourceRoot == "" {
		return next, nil
	}
	if manifest == "" || resourceRoot == "" {
		return nil, errors.New("public asset manifest and root must be supplied together")
	}
	return restoredassets.NewHandler(manifest, resourceRoot, next)
}

func newServer(c config.Server, h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: c.ReadHeaderTimeout,
		ReadTimeout: c.ReadTimeout, WriteTimeout: c.WriteTimeout, IdleTimeout: c.IdleTimeout}
}
