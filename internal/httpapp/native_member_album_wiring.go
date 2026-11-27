package httpapp

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// The original Action(8) consumes the initial GetWAPUserInfo object. The read
// marker is set only by the native48 joined scanner, never by this adapter.
func NativeMemberAlbumInitialActionSnapshot(user *auth.UserInfo) (NativeAlbumActionSnapshot, error) {
	if user == nil || !user.LatestProfileFieldsRead {
		return NativeAlbumActionSnapshot{}, auth.ErrNativeMemberAlbum
	}
	return NativeAlbumActionSnapshot{Time: user.ActionTime, State: user.ActionState}, nil
}

// Constructor checks are not evidence that routes, schema or pixel parity
// passed integration. The owner must qualify those before mounting 14 pages.
func NewNativeMemberAlbumService(service NativeMemberAlbumService) (NativeMemberAlbumService, error) {
	missing := nativeMemberLoginMissing
	if service.Sessions == nil || service.Visits == nil || service.Now == nil || service.TickCount == nil || missing(service.Store) || missing(service.Pages.Profiles) || missing(service.Pages.Classes) || missing(service.Pages.Domains) || missing(service.Pages.Templates) || service.Pages.Settings == nil || service.Pages.Application == nil || service.Pages.Prelude == nil || service.Pages.Matching.IndexOf == nil || service.Gate.Now == nil || service.Gate.CheckCode == nil || service.Gate.PasswordPromptDisabled == nil || service.ProfileURL == nil || service.UpgradeURL == nil {
		return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
	}
	validator, ok := service.Store.(interface{ ValidateNativeAlbumConfiguration() error })
	if !ok {
		return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
	}
	if e := validator.ValidateNativeAlbumConfiguration(); e != nil {
		return NativeMemberAlbumService{}, e
	}
	files := service.Files
	// Filesystem dependencies are reached only by their real image/upload/
	// deletion branches. Missing optional roots must not disable metadata pages.
	for _, root := range []string{files.Root, files.SiteRoot, files.BackupRoot, files.FontPath} {
		if root != "" && !filepath.IsAbs(root) {
			return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
		}
	}
	if service.FilePathOptions != nil && !filepath.IsAbs(service.FilePathOptions.WorkingDirectory) {
		return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
	}
	if service.SpoolOptions != nil {
		spool := *service.SpoolOptions
		if !filepath.IsAbs(spool.Directory) {
			return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
		}
		spool = nativeAlbumOriginalSpoolOptions(spool)
		service.SpoolOptions = &spool
	}
	if service.Downloads == nil {
		service.Downloads = NewNativeAlbumDownloads()
	} else if service.Downloads.files == nil {
		return NativeMemberAlbumService{}, auth.ErrNativeMemberAlbum
	}
	if service.Content == nil {
		service.Content = service.ordinaryContent
	}
	return service, nil
}

// Latest Web.config maxRequestLength is 2097151 KiB. Do not impose a separate
// album form/part budget below that actual original request-size boundary.
const nativeAlbumOriginalRequestBytes int64 = 2097151 * 1024

func nativeAlbumOriginalSpoolOptions(options WAPAlbumUploadSpoolOptions) WAPAlbumUploadSpoolOptions {
	options.MaxRequestBytes = nativeAlbumOriginalRequestBytes
	options.MaxFormBytes = nativeAlbumOriginalRequestBytes
	options.MaxParts = 2147483647
	return options
}

func NewNativeMemberAlbumFrontend(service NativeMemberAlbumService) (*frontend.MemberAlbumFrontend, error) {
	service, e := NewNativeMemberAlbumService(service)
	if e != nil {
		return nil, e
	}
	return frontend.NewMemberAlbumFrontend(service)
}

// This binds the latest proved no-module ToWML path, not an invented full
// content interpreter. Recognized data/interactive macros remain typed errors.
func (s NativeMemberAlbumService) ordinaryContent(ctx context.Context, in NativeMemberAlbumContent) (string, error) {
	if in.Site == nil {
		return "", auth.ErrNativeMemberAlbum
	}
	settings := make([]legacy.Text, 3)
	for i, key := range []string{"KL_URL_FILTER", "KL_IMG_FILTER", "KL_Filter_All"} {
		value, e := s.Pages.setting(key)
		if e != nil {
			return "", e
		}
		settings[i] = value
	}
	parent := "0"
	if in.Class != nil {
		parent = strconv.FormatInt(in.Class.ParentID, 10)
	}
	language := ""
	parts := strings.Split(in.Site.Version, "|")
	if len(parts) > 1 {
		language = parts[1]
	}
	return NativeMemberMessageOrdinaryContent(ctx, NativeMemberMessageContentInput{Content: in.Content, SiteID: in.Context.SiteID, ClassID: in.Context.ClassID, ParentID: parent, SID: in.Context.SID, Ver: in.Ver, Lang: in.Context.Lang, DefaultLang: language, Path: in.Path, UserID: in.UserID, SiteVIP: in.Site.SiteVIP, URLFilter: settings[0], ImageFilter: settings[1], AllFilter: settings[2], Now: s.Now})
}
