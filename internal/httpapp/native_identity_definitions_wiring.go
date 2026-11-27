package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeIdentityDefinitionsModuleOptions struct {
	Definitions NativeIdentityDefinitionsService
	GroupView   NativeGroupViewPermissionService
	Files       NativeIdentityIconFiles
}

type NativeIdentityDefinitionsModule struct {
	options     NativeIdentityDefinitionsModuleOptions
	definitions *frontend.IdentityDefinitionsFrontend
	groupView   *frontend.GroupViewPermissionFrontend
	mu          sync.RWMutex
	engine      *gin.Engine
}

func NewNativeIdentityIconUploadSteps(store auth.NativeIdentityIconUploadStore, files NativeIdentityIconFiles, now func() time.Time, indexOf auth.WAPCultureIndexOf) (auth.NativeIdentityIconUploadSteps, error) {
	if nativeMemberLoginMissing(store) || now == nil || indexOf == nil {
		return auth.NativeIdentityIconUploadSteps{}, auth.ErrNativeIdentityIconUpload
	}
	if err := validateNativeIdentityIconFiles(files); err != nil {
		return auth.NativeIdentityIconUploadSteps{}, err
	}
	clock := func() (legacy.CLRDateTimeValue, error) {
		return legacy.CLRBusinessDateTime(now().In(legacy.Shanghai()), 2)
	}
	return auth.NativeIdentityIconUploadSteps{Store: store, Clock: clock, DatePath: func() (legacy.Text, error) {
		return legacy.WAPAlbumUploadDatePath(clock)
	}, Extension: nativeAlbumUploadFileExtension, IndexOf: indexOf, EnsureDirectory: files.EnsureDirectory, SaveStream: files.SaveStream}, nil
}

func NewNativeIdentityDefinitionsModule(o NativeIdentityDefinitionsModuleOptions) (*NativeIdentityDefinitionsModule, error) {
	if err := validateNativeIdentityIconFiles(o.Files); err != nil {
		return nil, err
	}
	if o.Definitions.Sessions == nil || o.GroupView.Sessions != o.Definitions.Sessions || o.Definitions.Navigation.Installed == nil ||
		o.Definitions.Navigation.AdminReturnPath == "" || o.Definitions.Navigation.LegacyAdminPath == "" || o.Definitions.SpoolOptions == nil ||
		nativeMemberLoginMissing(o.Definitions.Store) || o.Definitions.ShowImg == nil || o.Definitions.Upload.Store == nil ||
		o.Definitions.Upload.Clock == nil || o.Definitions.Upload.DatePath == nil || o.Definitions.Upload.Extension == nil || o.Definitions.Upload.IndexOf == nil ||
		o.Definitions.Upload.EnsureDirectory == nil || o.Definitions.Upload.SaveStream == nil || o.GroupView.Store == nil || o.GroupView.ShowImg == nil ||
		o.GroupView.ClassName == nil || o.GroupView.TextTail == nil || !filepath.IsAbs(o.Definitions.SpoolOptions.Directory) ||
		o.Definitions.Pages.Settings == nil || o.Definitions.Pages.Application == nil || o.Definitions.Pages.Prelude == nil ||
		o.GroupView.Pages.Settings != o.Definitions.Pages.Settings || o.GroupView.Pages.Application != o.Definitions.Pages.Application || o.GroupView.Pages.Prelude != o.Definitions.Pages.Prelude ||
		nativeMemberLoginMissing(o.Definitions.Pages.Profiles) || nativeMemberLoginMissing(o.Definitions.Pages.Classes) ||
		o.Definitions.Gate.Now == nil || o.Definitions.Gate.CheckCode == nil || o.Definitions.Gate.PasswordPromptDisabled == nil {
		return nil, ErrNativeIdentityDefinitions
	}
	module := &NativeIdentityDefinitionsModule{options: o}
	installed := o.Definitions.Navigation.Installed
	actual := func(ctx context.Context, path string) (bool, error) {
		module.mu.RLock()
		engine := module.engine
		module.mu.RUnlock()
		if engine != nil {
			for _, route := range engine.Routes() {
				if route.Method == "GET" && route.Path == path {
					return true, nil
				}
			}
		}
		return installed(ctx, path)
	}
	o.Definitions.Navigation.Installed = actual
	o.GroupView.Navigation = o.Definitions.Navigation
	module.options = o
	var err error
	module.definitions, err = frontend.NewIdentityDefinitionsFrontend(o.Definitions)
	if err != nil {
		return nil, err
	}
	module.groupView, err = frontend.NewGroupViewPermissionFrontend(o.GroupView)
	if err != nil {
		return nil, err
	}
	return module, nil
}

// A failed registrar is never exposed as a working user-editor capability.
func (m *NativeIdentityDefinitionsModule) RegisterNativeRoutes(engine *gin.Engine) (err error) {
	if m == nil || engine == nil {
		return ErrNativeIdentityDefinitions
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.engine != nil {
		return ErrNativeIdentityDefinitions
	}
	if engine.BasePath() != "/" {
		return ErrNativeIdentityDefinitions
	}
	// Build the combined batch on an isolated route tree first. Neither an
	// asset overlap nor a later GroupView/icon collision mutates the real tree.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("native identity route preflight failed: %v", cause)
		}
	}()
	scratch := gin.New()
	existing := map[string]bool{}
	for _, route := range engine.Routes() {
		existing[route.Method+" "+route.Path] = true
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	if err := m.definitions.RegisterNativeRoutes(scratch); err != nil {
		return err
	}
	if err := m.groupView.RegisterNativeRoutes(scratch); err != nil {
		return err
	}
	scratch.GET(NativeIdentityIconAssetPath, m.options.Files.ServeIcon)
	var batch []gin.RouteInfo
	for _, route := range scratch.Routes() {
		if !existing[route.Method+" "+route.Path] {
			batch = append(batch, route)
		}
	}
	if len(batch) != 11 && len(batch) != 15 {
		return errors.New("native identity combined batch has an unexpected route count")
	}
	for _, route := range batch {
		engine.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	m.engine = engine
	return nil
}

func (m *NativeIdentityDefinitionsModule) NativeAdminUserModifyIdentityManagementURL(siteID int64) (string, bool) {
	if m == nil || siteID <= 0 {
		return "", false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.engine == nil {
		return "", false
	}
	return frontend.IdentityDefinitionsPath + "?" + url.Values{"siteid": {strconv.FormatInt(siteID, 10)}, "classid": {"0"}, "systype": {"card"}}.Encode(), true
}
