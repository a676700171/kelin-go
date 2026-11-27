package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func nativeAccountBinding(users repository.Users, commands *sql.DB) (httpapp.NativeMemberVisitBinding, error) {
	ctx, cancel := context.WithTimeout(context.Background(), users.Timeout)
	defer cancel()
	const query = "SELECT @@server_uuid,DATABASE(),CURRENT_USER()"
	var read, command httpapp.NativeMemberVisitBinding
	if err := users.DB.QueryRowContext(ctx, query).Scan(&read.ServerUUID, &read.Schema, &read.Actor); err != nil {
		return command, err
	}
	if err := commands.QueryRowContext(ctx, query).Scan(&command.ServerUUID, &command.Schema, &command.Actor); err != nil {
		return command, err
	}
	if read != command || command.ServerUUID == "" || command.Schema == "" || command.Actor == "" {
		return command, errors.New("native account read and command pools must share the same verified binding")
	}
	return command, nil
}

func configuredNativeAccountHandler(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithMessages(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, nil, bulkLockSchemas...)
}

// siteRoot is opened and closed by the process lifetime owner in main. It is
// not the immutable public asset root and nil only leaves readhtm unavailable.
func configuredNativeAccountHandlerWithMessages(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, siteRoot *os.Root, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithStorage(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, nil, siteRoot, bulkLockSchemas...)
}

func configuredNativeAccountHandlerWithStorage(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, storage *NativeAccountStoragePaths, siteRoot *os.Root, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithStorageAndGroupBuyRenderers(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, storage, siteRoot, nil, nil, bulkLockSchemas...)
}

// The composition owner supplies the real original-page renderer. A nil renderer
// retains the existing site without publishing any purchase capability.
func configuredNativeAccountHandlerWithStorageAndGroupBuyRenderers(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, storage *NativeAccountStoragePaths, siteRoot *os.Root, groupBuyRender func(context.Context, httpapp.NativeGroupBuyPageView) ([]byte, error), groupInfoRender func(context.Context, httpapp.NativeGroupInfoPageView) ([]byte, error), bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithStorageAndGroupBuyAndWaBao(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, storage, siteRoot, groupBuyRender, groupInfoRender, nil, bulkLockSchemas...)
}

// Preserve existing callers; main supplies the actual waBao presentation factory.
func configuredNativeAccountHandlerWithStorageAndGroupBuyAndWaBao(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, storage *NativeAccountStoragePaths, siteRoot *os.Root, groupBuyRender func(context.Context, httpapp.NativeGroupBuyPageView) ([]byte, error), groupInfoRender func(context.Context, httpapp.NativeGroupInfoPageView) ([]byte, error), waBaoFactory nativeAccountWaBaoPresentationFactory, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithStorageGroupBuyWaBaoAndForumWeb(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, storage, siteRoot, groupBuyRender, groupInfoRender, waBaoFactory, nil, bulkLockSchemas...)
}

// Existing callers do not acquire a new WEB capability. The production main
// call selects this successor only with its real content and typed timeout
// display owners; a provided but incomplete pair fails before any pool I/O.
func configuredNativeAccountHandlerWithStorageGroupBuyWaBaoAndForumWeb(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, storage *NativeAccountStoragePaths, siteRoot *os.Root, groupBuyRender func(context.Context, httpapp.NativeGroupBuyPageView) ([]byte, error), groupInfoRender func(context.Context, httpapp.NativeGroupInfoPageView) ([]byte, error), waBaoFactory nativeAccountWaBaoPresentationFactory, forumWeb *nativeAccountAdminForumWebPresenters, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	return configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks(users, commands, settings, culture, authority, sessions, now, manifest, resourceRoot, storage, siteRoot, groupBuyRender, groupInfoRender, waBaoFactory, forumWeb, nil, bulkLockSchemas...)
}

func configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks(users repository.Users, commands *sql.DB, settings *legacy.AppSettings, culture *clrculture.Engine, authority *licensing.Authority, sessions *httpapp.ASPNETSessionStore, now func() time.Time, manifest, resourceRoot string, storage *NativeAccountStoragePaths, siteRoot *os.Root, groupBuyRender func(context.Context, httpapp.NativeGroupBuyPageView) ([]byte, error), groupInfoRender func(context.Context, httpapp.NativeGroupInfoPageView) ([]byte, error), waBaoFactory nativeAccountWaBaoPresentationFactory, forumWeb *nativeAccountAdminForumWebPresenters, linkOptions *httpapp.NativeWAPLinkOptions, bulkLockSchemas ...repository.NativeAdminUserBulkLockSchema) (http.Handler, error) {
	if forumWeb != nil {
		if err := forumWeb.validate(); err != nil {
			return nil, err
		}
	}
	if (groupBuyRender == nil) != (groupInfoRender == nil) {
		return nil, errors.New("native group purchase requires both real purchase and return renderers")
	}
	if storage != nil && siteRoot == nil {
		return nil, errors.New("configured native storage requires its real opened site root")
	}
	if users.DB == nil || commands == nil || users.Timeout <= 0 || settings == nil || culture == nil || authority == nil || sessions == nil || now == nil {
		return nil, errors.New("native account constructor requires real configured dependencies")
	}
	if len(bulkLockSchemas) > 1 {
		return nil, errors.New("native user bulk lock requires one explicitly admitted schema witness")
	}
	binding, err := nativeAccountBinding(users, commands)
	if err != nil {
		return nil, err
	}
	matching := auth.NewWAPCultureSteps(culture)
	repoBinding := repository.NativeMemberOnlineVisitBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor}
	count, err := httpapp.NewNativeMemberCountService(repository.NativeMemberCountRepository{DB: commands, Timeout: users.Timeout, Binding: repoBinding}, binding, settings, matching, now)
	if err != nil {
		return nil, err
	}
	visits, err := httpapp.NewNativeMemberVisitExecutor(binding, count, httpapp.NativeMemberOnlineAdapter{Storage: repository.NativeMemberOnlineVisitRepository{DB: commands, Timeout: users.Timeout, Binding: repoBinding}}, now)
	if err != nil {
		return nil, err
	}
	application := &auth.WAPApplicationState{}
	commonBinding := repository.NativeMemberCommonEffectsBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor}
	prelude := &httpapp.NativeMemberPreludeExecutor{Binding: httpapp.NativeMemberCommonBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor},
		Store: httpapp.NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: commands, Timeout: users.Timeout, Binding: commonBinding}}, IndexOf: matching.IndexOf}
	adminPool := repository.NativeAdminDirectPool{
		ReadDB: users.DB, CommandDB: commands, Timeout: users.Timeout, Binding: commonBinding,
	}
	domainOwner, err := nativeAccountAdminDomain(adminPool, application)
	if err != nil {
		return nil, err
	}
	messageRoutes := &nativeAccountMemberMessageRegistrar{}
	var albumRoutes *nativeAccountMemberAlbumRegistrar
	var rankRules *nativeAccountHomepageRankRulesRegistrar
	var memberRules *nativeAccountMemberRulesRegistrar
	var signinRoutes *nativeAccountHomepageSigninRegistrar
	var indexRoutes *nativeAccountHomepageIndexRegistrar
	var ordinaryPostRoutes *nativeAccountOrdinaryPostRegistrar
	var selbankRoutes *nativeAccountSelBankWAPRegistrar
	memberTargets := nativeAccountSelBankWAPMyFileTargets{Owner: &selbankRoutes, Upstream: nativeAccountMemberRulesMyFileTargets{Rules: &memberRules, Upstream: nativeAccountHomepageRankRulesTargets{Owner: &rankRules, Upstream: nativeAccountMemberAlbumTargets{Album: &albumRoutes, Profile: messageRoutes, Upstream: nativeAccountMemberMessageTargets{Messages: messageRoutes, Upstream: nativeAccountMemberRelationsTargets{Upstream: nativeAccountMyFileTargets{ForumEnabled: true, ProfileEnabled: true}}}}}}}
	pages := httpapp.NativeMemberPages{
		Requests: httpapp.NativeMemberRequestResolver{Sites: users,
			Identities:  auth.NativeMemberIdentityService{Store: repository.NativeMemberIdentityRepository{ReadDB: users.DB, Timeout: users.Timeout}},
			Deployments: httpapp.NativeMemberDeploymentSource{Authority: authority, Settings: settings}, Now: now},
		Profiles: users, Classes: users, Domains: domainOwner, Templates: users, Settings: settings, Matching: matching, Styles: users, Nonce: nativeAccountPageNonce,
		Prelude: prelude, Application: application,
		Chrome: httpapp.NativeMemberChromeSource{Models: users, Classes: users, Settings: settings, Matching: matching,
			WML: httpapp.NativeHomepageWMLSource{DB: users.DB, Timeout: users.Timeout}},
		Sidebar:                    &httpapp.NativeMemberSidebarSource{Targets: memberTargets, HTTPStart: "/", Matching: matching},
		PublicAccountRoutesEnabled: true,
	}
	loginVisits, err := httpapp.NewNativeMemberLoginVisitsAdapter(visits, application)
	if err != nil {
		return nil, err
	}
	var replyService *httpapp.NativeForumReplyService
	forumService := httpapp.NativeForumPublicService{Pages: pages, Sessions: sessions, Visits: visits,
		Storage: repository.NativeForumPublicRepository{DB: users.DB, CommandDB: commands, Timeout: users.Timeout, Binding: commonBinding}, Authority: authority, DetailEnabled: true, PostTargets: nativeAccountOrdinaryPostTargets{Routes: &ordinaryPostRoutes},
		ReplyRoutesReady: func() bool { return replyService != nil && replyService.RoutesInstalled }}
	detail := &httpapp.NativeForumDetailService{Public: forumService,
		Storage: repository.NativeForumDetailRepository{DB: users.DB, CommandDB: commands, Timeout: users.Timeout, Binding: commonBinding},
		Content: httpapp.NativeForumDetailContentProducer{}, ReplyOrderConfirmed: true,
		Actions: repository.NativeForumDetailActionRepository{DB: users.DB, Timeout: users.Timeout, Binding: commonBinding}}
	forumFront, err := frontend.NewForumDetailFrontend(forumService, forumService, detail)
	if err != nil {
		return nil, err
	}
	attempts, err := repository.NewNativeMemberLoginFlagsRepository(commands, users.Timeout)
	if err != nil {
		return nil, err
	}
	accounts := repository.NativeMemberLoginAccountsRepository{ReadDB: users.DB, CommandDB: commands, Timeout: users.Timeout}
	publicAccounts, err := nativeAccountPublicAccounts(users, adminPool, pages, visits, accounts, sessions, settings, matching, now, nil)
	if err != nil {
		return nil, err
	}
	login := httpapp.NativeMemberLoginService{Pages: pages, Accounts: accounts, SIDStore: accounts,
		PublicAccountRoutesEnabled: true,
		Attempts:                   httpapp.NativeMemberLoginAttemptsAdapter{Storage: attempts}, UAs: repository.MobileUAs{DB: users.DB, Timeout: users.Timeout},
		Visits: loginVisits, PublicAccounts: httpapp.NativeMemberLoginPublicAccountsAdapter{Storage: repository.NativeMemberPublicAccountRepository{ReadDB: users.DB, Timeout: users.Timeout}},
		Sessions: sessions, Settings: settings, Now: now, Nonce: nativeAccountPageNonce}
	code, err := settings.GetAppString(legacy.TextFromString("KL_CHECKCODE"))
	if err != nil {
		return nil, err
	}
	disabled, err := settings.GetAppString(legacy.TextFromString("KL_WAPAdmin_NeedPassWord"))
	if err != nil {
		return nil, err
	}
	myfile := httpapp.NativeMyFileService{Pages: pages, Sessions: sessions,
		Counts: repository.NativeMyFileCountsRepository{DB: users.DB, Timeout: users.Timeout},
		Views:  httpapp.NativeMyFilePresentation{ClassAdminsText: users, Targets: memberTargets, HTTPStart: "/", Now: now},
		Gate:   auth.NativeMemberPasswordGate{CheckCode: code, PasswordPromptDisabled: disabled, Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil }},
		Bank:   auth.NativeMemberBankInterestService{Store: repository.NativeMemberBankInterestRepository{DB: commands, Timeout: users.Timeout}, Now: func() (time.Time, error) { return now().In(legacy.Shanghai()), nil }},
		Expiry: auth.NativeMemberIdentityExpiryService{Store: repository.NativeMemberIdentityExpiryRepository{DB: commands, Timeout: users.Timeout}, Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(now().In(legacy.Shanghai()), 2)
		}},
	}
	replyService, replyRoutes, err := nativeAccountForumReplies(forumService, adminPool, myfile.Gate, now)
	if err != nil {
		return nil, err
	}
	detail.ReplyBinder = replyService
	groupInfoRoutes, err := nativeAccountGroupInfoRoutes(pages, sessions, adminPool, groupInfoRender)
	if err != nil {
		return nil, err
	}
	groupBuyRoutes, err := nativeAccountGroupBuyRoutes(pages, sessions, visits, adminPool, replyService, now, groupBuyRender)
	if err != nil {
		return nil, err
	}
	if groupBuyRoutes != nil {
		expiry, err := auth.NewNativeGroupExpiryDisplay(repository.NativeGroupExpiryRepository{Pool: adminPool}, now)
		if err != nil {
			return nil, err
		}
		groupBuyRoutes.routes.Service.Expiry = expiry
		groupInfoRoutes.routes.Service.Expiry = expiry
		groupBuyRoutes.returnPage = groupInfoRoutes
		groupInfoRoutes.purchasePage = groupBuyRoutes
	}
	waBaoRoutes, err := nativeAccountWaBaoRoutes(pages, sessions, adminPool, myfile.Gate, visits, now, waBaoFactory)
	if err != nil {
		return nil, err
	}
	gamesRoutes, err := nativeAccountGamesDirectoryRoutes(pages, sessions, adminPool, waBaoRoutes)
	if err != nil {
		return nil, err
	}
	messageOptional, err := messageRoutes.configure(context.Background(), pages, sessions, visits, adminPool, myfile.Gate, siteRoot, now)
	if err != nil {
		return nil, err
	}
	nativeAccountMessageOptionalLog(messageOptional)
	logout := httpapp.NativeLogoutService{Pages: pages, Sessions: sessions,
		Persistence: auth.NativeMemberLogoutService{Store: repository.NativeMemberLogoutRepository{DB: commands, Timeout: users.Timeout}}}
	memberRules, err = nativeAccountMemberRulesRoutes(pages, sessions, users, now)
	if err != nil {
		return nil, err
	}
	if gamesRoutes != nil {
		gamesRoutes.service.Presentation, err = httpapp.NewNativeGamesPagePresentation(users, pages, memberRules.formatting)
		if err != nil {
			return nil, err
		}
		gamesRoutes.memberRules = memberRules
		gamesRoutes.waBao.dependencies.WholeBody = gamesRoutes.service.Presentation
	}
	rankRules, err = nativeAccountHomepageRankRulesWithMemberRulesRoutes(pages, sessions, adminPool, &memberRules)
	if err != nil {
		return nil, err
	}
	alipayRoutes, err := nativeAccountAlipayWAPRoutes(pages, sessions, adminPool, now)
	if err != nil {
		return nil, err
	}
	licenseRoutes, err := nativeAccountLicenseGeneratorRoutes(storage, siteRoot, sessions, now, nil)
	if err != nil {
		return nil, err
	}
	home := httpapp.NativeHomepageService{Pages: pages, Children: users, Style: users, WML: httpapp.NativeHomepageWMLSource{DB: users.DB, Timeout: users.Timeout}, Visits: visits, Sessions: sessions, HTTPStart: "/", ForumEnabled: true, ModuleTargets: nativeAccountSelBankWAPHomepageTargets{Owner: &selbankRoutes, Upstream: nativeAccountAlipayWAPHomepageTargets{Routes: alipayRoutes, Upstream: nativeAccountMemberRulesHomepageTargets{Rules: &memberRules, Upstream: nativeAccountCombinedPurchaseHomepageTargets{Upstream: nativeAccountCombinedHomepageTargets{RankRules: rankRules, Signin: &signinRoutes, Index: &indexRoutes}, Purchase: groupBuyRoutes}}}},
		ForumSummary: &httpapp.NativeHomepageForumProvider{Storage: forumService.Storage, Matching: matching}}
	var linksForHomepage *httpapp.NativeWAPLinkFrontend
	if linkOptions != nil {
		home.LinkIndexRegistered = func() bool { return linksForHomepage.IndexRegistered() }
	}
	if licenseRoutes != nil {
		home.ModuleTargets = nativeAccountLicenseHomepageTargets{License: licenseRoutes, Upstream: home.ModuleTargets}
	}
	if gamesRoutes != nil {
		home.ModuleTargets = nativeAccountCombinedGamesHomepageTargets{Upstream: home.ModuleTargets, Games: gamesRoutes}
		gamesRoutes.service.ModuleTargets = home.ModuleTargets
		gamesRoutes.waBao.dependencies.ModuleTargets = home.ModuleTargets
	}
	clanRoutes, err := nativeAccountClanRoutes(pages, sessions, adminPool, users, visits, myfile.Gate, now, gamesRoutes)
	if err != nil {
		return nil, err
	}
	if clanRoutes != nil {
		home.ModuleTargets = nativeAccountClanHomepageTargets{Owner: clanRoutes, Upstream: home.ModuleTargets}
		clanRoutes.service.ModuleTargets = home.ModuleTargets
		gamesRoutes.service.ModuleTargets = home.ModuleTargets
		gamesRoutes.waBao.dependencies.ModuleTargets = home.ModuleTargets
	}
	chatRoutes, err := nativeAccountGamesChatRoutes(pages, sessions, adminPool, users, visits, now, gamesRoutes)
	if err != nil {
		return nil, err
	}
	front, err := frontend.NewSiteFrontend(home, login, myfile, logout, forumFront)
	if err != nil {
		return nil, err
	}
	guestLanguage, err := httpapp.NewNativeGuestLanguageService(pages, sessions, users)
	if err != nil {
		return nil, err
	}
	if err := front.InstallGuestLanguage(guestLanguage); err != nil {
		return nil, err
	}
	guestSkin, err := httpapp.NewNativeGuestSkinService(pages, sessions, users, users)
	if err != nil {
		return nil, err
	}
	if err := front.InstallGuestSkin(guestSkin); err != nil {
		return nil, err
	}
	indexRoutes, err = newNativeAccountHomepageIndexRegistrar(front, pages.Classes)
	if err != nil {
		return nil, err
	}
	adminAccounts := repository.NativeAdminDirectAccountsRepository{Pool: adminPool}
	adminUserAdd, err := nativeAccountAdminUserAddRoutes(pages, adminAccounts.Pool, sessions, settings, matching, myfile.Gate, publicAccounts)
	if err != nil {
		return nil, err
	}
	adminReads, err := httpapp.NewNativeAdminReads(httpapp.NativeAdminReadsDependencies{
		Sessions: sessions, Accounts: adminAccounts, Settings: settings, Matching: matching, Now: now,
		Users:   repository.NativeAdminDirectUsersRepository{Pool: adminAccounts.Pool},
		Forum:   repository.NativeAdminDirectForumRepository{Pool: adminAccounts.Pool},
		UserAdd: adminUserAdd,
	})
	if err != nil {
		return nil, err
	}
	if len(bulkLockSchemas) == 0 {
		schema, err := repository.CaptureNativeAdminUserBulkLockSchema(context.Background(), adminAccounts.Pool)
		if err != nil {
			return nil, err
		}
		bulkLockSchemas = []repository.NativeAdminUserBulkLockSchema{schema}
	}
	if len(bulkLockSchemas) == 1 {
		bulkLocks, err := httpapp.NewNativeAdminUserBulkLockService(adminReads, adminAccounts.Pool, bulkLockSchemas[0])
		if err != nil {
			return nil, err
		}
		if err := adminReads.InstallNativeAdminUserBulkLocks(bulkLocks); err != nil {
			return nil, err
		}
	}
	if err := nativeAccountInstallAdminUserDeletes(adminReads, adminAccounts.Pool); err != nil {
		return nil, err
	}
	registrationPolicy, err := nativeAccountAdminPolicyAndExpiry(adminReads, adminAccounts.Pool, bulkLockSchemas[0])
	if err != nil {
		return nil, err
	}
	adminOwnerRename, err := nativeAccountAdminOwnerRenameFactory(pages, sessions, adminAccounts.Pool, now)
	if err != nil {
		return nil, err
	}
	identityWitness, identityNavigation, err := nativeAccountIdentityNavigation(settings)
	if err != nil {
		return nil, err
	}
	identityDefinitions, err := nativeAccountIdentityDefinitionsModule(pages, sessions, adminAccounts.Pool, myfile.Gate, storage, siteRoot, now, identityNavigation)
	if err != nil {
		return nil, err
	}
	var adminUserModify *httpapp.NativeAdminUserModifyService
	if identityDefinitions != nil {
		adminUserModify, err = nativeAccountAdminUserModifyRoutes(adminReads, adminAccounts.Pool, bulkLockSchemas[0], nativeAccountAdminUserModifyAuxiliary{Rename: adminOwnerRename, Identity: identityDefinitions})
		if err != nil {
			return nil, err
		}
		if err := adminReads.InstallNativeAdminUserModify(adminUserModify); err != nil {
			return nil, err
		}
	}
	globalForum, err := httpapp.NewNativeAdminGlobalForumPageService(adminReads,
		repository.NativeAdminGlobalForumRepository{Pool: adminAccounts.Pool},
		httpapp.NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{}))
	if err != nil {
		return nil, err
	}
	if err := adminReads.InstallNativeAdminGlobalForumPage(globalForum); err != nil {
		return nil, err
	}
	if err := installNativeAdminScopedForumPage(
		globalForum, adminReads, adminAccounts.Pool,
		repository.NativeAdminForumReviewSchema{UserDDL: bulkLockSchemas[0].UserDDL},
	); err != nil {
		return nil, err
	}
	bind, err := globalForum.ReviewBinderFactory()
	if err != nil {
		return nil, err
	}
	review, err := httpapp.NewNativeAdminForumReviewService(adminReads, adminAccounts.Pool,
		repository.NativeAdminForumReviewSchema{UserDDL: bulkLockSchemas[0].UserDDL}, bind)
	if err != nil {
		return nil, err
	}
	if err := adminReads.InstallNativeAdminForumReview(review); err != nil {
		return nil, err
	}
	if err := installNativeAdminGlobalForumDelete(globalForum, adminReads, adminAccounts.Pool, bulkLockSchemas[0].UserDDL, siteRoot, settings, matching); err != nil {
		return nil, err
	}
	forumWebPreview, err := nativeAccountAdminForumWebPreview(adminReads, adminAccounts.Pool, httpapp.NewNativeAdminForumWebPreviewDisplayPresenter())
	if err != nil {
		return nil, err
	}
	adminReplies, err := nativeAccountAdminForumRepliesRoutes(adminReads, adminAccounts.Pool, bulkLockSchemas[0],
		httpapp.NewNativeAdminForumRepliesDisplayPresenter(httpapp.NativeAdminForumRepliesDisplayRoutes{Preview: "/bbs/viewUser.html", Modify: "/bbs/admin_modifyUser.html"}))
	if err != nil {
		return nil, err
	}
	if err := installNativeAdminForumRepliesDelete(adminReplies, adminAccounts.Pool, bulkLockSchemas[0].UserDDL, siteRoot, settings, matching, true); err != nil {
		return nil, err
	}
	replyEdit, err := nativeAccountAdminForumReplyEdit(adminReads, adminAccounts.Pool, bulkLockSchemas[0].UserDDL, httpapp.NewNativeAdminForumReplyEditDisplayPresenter())
	if err != nil {
		return nil, err
	}
	var forumWebRoutes *httpapp.NativeAdminForumWebContentFeatureRoutes
	if forumWeb != nil {
		deleteDependencies, deleteErr := nativeAccountAdminForumWebDeleteDependenciesFromOwner(context.Background(), adminAccounts.Pool, bulkLockSchemas[0].UserDDL, siteRoot, settings, matching)
		if deleteErr != nil {
			return nil, deleteErr
		}
		webPresenters := *forumWeb
		webPresenters.Delete = deleteDependencies
		forumWebRoutes, err = nativeAccountAdminForumWebRoutes(adminReads, adminAccounts.Pool,
			repository.NativeAdminForumReviewSchema{UserDDL: bulkLockSchemas[0].UserDDL}, settings, webPresenters)
		if err != nil {
			return nil, err
		}
	}
	admin, err := httpapp.NewNativeAdminSite(httpapp.NativeAdminSiteDependencies{
		Sessions: sessions, Accounts: adminAccounts, Menus: adminAccounts,
		Reads:               adminReads,
		IdentityDefinitions: identityDefinitions,
		Defaults:            repository.NativeAdminDefaultsRepository{DB: commands, Timeout: users.Timeout, Binding: commonBinding},
		SiteInfo:            repository.NativeAdminSiteInfoRepository{Pool: adminAccounts.Pool, Now: now},
		RegistrationPolicy:  registrationPolicy,
		Domain:              domainOwner, DomainApplication: application, DomainLicenses: authority,
		Settings: settings, Matching: matching, Now: now,
	})
	if err != nil {
		return nil, err
	}
	var layoutPresentation *httpapp.NativeGamesPagePresentation
	if gamesRoutes != nil {
		layoutPresentation = gamesRoutes.service.Presentation
	} else {
		layoutPresentation, err = httpapp.NewNativeGamesPagePresentation(users, pages, memberRules.formatting)
		if err != nil {
			return nil, err
		}
	}
	layoutProvider, err := nativeAccountAdminLayoutClassProvider(pages, sessions, adminPool, myfile.Gate, layoutPresentation, home.ModuleTargets)
	if err != nil {
		return nil, err
	}
	layoutClassRoutes, err := admin.InstallNativeAdminLayoutClassPages(layoutProvider)
	if err != nil {
		return nil, err
	}
	classDeleteRoutes, err := nativeAccountAdminClassDeleteRoutes(admin, layoutProvider)
	if err != nil {
		return nil, err
	}
	viewSchema, err := repository.CaptureNativeMemberProfileViewSchema(context.Background(), adminAccounts.Pool)
	if err != nil {
		return nil, err
	}
	// These targets come from real registrars built in this one composition.
	// UserInfo itself is registered before messages, which checks the actual
	// GET/POST pair on the same final engine before admitting ProfileURL.
	profileTargets := map[string]bool{
		frontend.BookListPath: true, frontend.BookViewPath: true,
		frontend.MemberMessageListPath: true, frontend.MemberMessageComposePath: true,
		"/bbs/friendlist.html": true, "/bbs/myfav.html": true,
	}
	if storage != nil {
		for _, path := range []string{frontend.MemberAlbumOverviewPath, frontend.MemberAlbumListPath, frontend.MemberAlbumDetailPath} {
			profileTargets[path] = true
		}
	}
	guestbookRenderer, guestbookAssets, err := nativeAccountMemberGuestbookFrontendRoutes()
	if err != nil {
		return nil, err
	}
	profileRoutes, err := nativeAccountProfileRoutesWithGuestbook(pages, sessions, myfile.Gate, adminAccounts.Pool, bulkLockSchemas[0], viewSchema, visits, profileTargets, guestbookRenderer, now)
	if err != nil {
		return nil, err
	}
	profileRoutes = append(profileRoutes, guestbookAssets)
	socialFront, categoryFront, err := nativeAccountMemberRelations(pages, adminAccounts.Pool, sessions, now, true)
	if err != nil {
		return nil, err
	}
	signinFront, err := nativeAccountSignin(pages, adminAccounts.Pool, sessions, now)
	if err != nil {
		return nil, err
	}
	signinRoutes, err = newNativeAccountHomepageSigninRegistrar(signinFront)
	if err != nil {
		return nil, err
	}
	if storage != nil {
		ordinaryPostRoutes, err = nativeAccountOrdinaryPostRoutes(pages, adminAccounts.Pool, sessions, visits, settings, storage, bulkLockSchemas[0].UserDDL, now)
		if err != nil {
			return nil, err
		}
	}
	// Settings and the shared editor assets must exist before either popup or
	// editor advertises its real route capability.
	registrars := []httpapp.NativeRouteRegistrar{indexRoutes, admin, adminUserAdd, adminOwnerRename, adminReplies}
	registrars = append(registrars, layoutClassRoutes, classDeleteRoutes, forumWebPreview, replyEdit)
	if forumWebRoutes != nil {
		registrars = append(registrars, forumWebRoutes)
	}
	if identityDefinitions != nil {
		registrars = append(registrars, identityWitness, identityDefinitions, adminUserModify)
	}
	registrars = append(registrars, publicAccounts...)
	registrars = append(registrars, profileRoutes...)
	registrars = append(registrars, socialFront, categoryFront, messageRoutes, replyRoutes, signinRoutes, nativeAccountSharedFrontendRegistrar{frontend.BookRepliesFaceAssetsFrontend{}})
	registrars = append(registrars, rankRules)
	if groupBuyRoutes != nil {
		registrars = append(registrars, groupInfoRoutes, groupBuyRoutes)
	}
	registrars = append(registrars, memberRules, alipayRoutes)
	if licenseRoutes != nil {
		registrars = append(registrars, licenseRoutes)
	}
	if ordinaryPostRoutes != nil {
		registrars = append(registrars, ordinaryPostRoutes)
	}
	if storage != nil {
		albumRoutes, err = nativeAccountMemberAlbumRoutes(pages, sessions, visits, adminAccounts.Pool, myfile.Gate, storage, now)
		if err != nil {
			return nil, err
		}
		registrars = append(registrars, albumRoutes)
	}
	selbankRoutes, err = nativeAccountSelBankWAPRoutes(pages, sessions, alipayRoutes)
	if err != nil {
		return nil, err
	}
	registrars = append(registrars, selbankRoutes)
	if waBaoRoutes != nil {
		registrars = append(registrars, waBaoRoutes)
	}
	if gamesRoutes != nil {
		registrars = append(registrars, gamesRoutes)
	}
	if chatRoutes != nil {
		registrars = append(registrars, chatRoutes)
	}
	if clanRoutes != nil {
		registrars = append(registrars, clanRoutes)
	}
	if linkOptions != nil {
		linkStatics, err := httpapp.NewWAPPageStatics(settings)
		if err != nil {
			return nil, err
		}
		linkBLL := repository.NewWAPBLLRuntimeWithCommands(users, commands, now)
		linkFlow := httpapp.LegacyFlow{
			Users: users, MobileUAs: repository.MobileUAs{DB: users.DB, Timeout: users.Timeout},
			WAPSettings: settings, WAPStatics: linkStatics, WAPBLL: linkBLL,
			WAPCache: httpapp.NewWAPCacheRuntime(settings, linkBLL, now, culture),
			Culture:  culture, Sessions: sessions, Now: now,
			WAPApplication: &auth.WAPApplicationState{},
			SelfLicenses:   authority, LicenseOperations: &sync.Mutex{},
		}
		var applicationRoot string
		if siteRoot != nil {
			applicationRoot = siteRoot.Name()
		}
		options := *linkOptions
		if storage != nil {
			addOptions, err := nativeAccountLinkAddStorage(storage, siteRoot)
			if err != nil {
				return nil, err
			}
			options.AddLatest = &addOptions
		}
		linkFrontend, err := httpapp.NewNativeWAPLinkFrontend(linkFlow, options, count, binding, applicationRoot)
		if err != nil {
			return nil, err
		}
		linksForHomepage = linkFrontend
		registrars = append(registrars, linkFrontend)
	}
	handler, err := configuredNativeSiteHandler(registrars, nil, manifest, resourceRoot)
	if err != nil {
		return nil, err
	}
	if gamesRoutes != nil {
		if err := gamesRoutes.bindPublicHandler(handler); err != nil {
			return nil, err
		}
	}
	return nativeAccountUploadAssets(handler, siteRoot), nil
}

// Keep every latest MyFile action visible until its real native route and
// authorization are connected. An unresolved action is never a clickable 404.
type nativeAccountMyFileTargets struct{ ForumEnabled, ProfileEnabled bool }

func (s nativeAccountMyFileTargets) ResolveNativeMyFileTarget(ctx context.Context, request httpapp.NativeMyFileTargetRequest) (httpapp.NativeMyFileResolvedTarget, error) {
	if ctx == nil || request.SiteID <= 0 || request.UserID <= 0 || request.Key == "" {
		return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
	}
	if err := ctx.Err(); err != nil {
		return httpapp.NativeMyFileResolvedTarget{}, err
	}
	if s.ProfileEnabled && request.Key == "profile" {
		return nativeAccountProfileTarget(request)
	}
	if s.ForumEnabled && request.Key == "posts" {
		if request.Parameters.Get("action") != "search" || request.Parameters.Get("type") != "pub" || request.Parameters.Get("key") != request.UserIDText {
			return httpapp.NativeMyFileResolvedTarget{}, httpapp.ErrNativeMyFileDependencies
		}
		params := url.Values{}
		for key, values := range request.Parameters {
			params[key] = append([]string(nil), values...)
		}
		return httpapp.NativeMyFileResolvedTarget{URL: frontend.BookListPath + "?" + params.Encode()}, nil
	}
	return httpapp.NativeMyFileResolvedTarget{PendingReason: "\u6b64\u529f\u80fd\u7684\u539f\u751f HTML \u9875\u9762\u5c1a\u672a\u63a5\u5165"}, nil
}
