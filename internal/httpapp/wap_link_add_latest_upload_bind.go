package httpapp

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func linkLatestWorkingDirectory(name string) error {
	if filepath.IsAbs(name) && filepath.Clean(name) == name && name[0] == '/' {
		return nil
	}
	if len(name) < 3 || len(name) >= 258 || !albumUploadDriveLetter(uint16(name[0])) || name[1] != ':' || name[2] != '\\' {
		return auth.ErrWAPLinkPending
	}
	for i, c := range name {
		if c < 32 || c > 126 || strings.ContainsRune("/<>\"|?*~", c) || c == ':' && i != 1 {
			return auth.ErrWAPLinkPending
		}
	}
	for _, part := range strings.Split(name[3:], "\\") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return auth.ErrWAPLinkPending
		}
		stem, _, _ := strings.Cut(strings.ToUpper(part), ".")
		for _, reserved := range []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"} {
			if strings.TrimRight(stem, " ") == reserved {
				return auth.ErrWAPLinkPending
			}
		}
	}
	return nil
}

// Only the extension is consumed; client path text is never opened. Use the
// same portable filename kernel as the native album upload implementation.
func linkLatestFileInfoExtension(o WAPAlbumUploadFilePathOptions, value legacy.Text) (legacy.Text, error) {
	if err := linkLatestWorkingDirectory(o.WorkingDirectory); err != nil {
		return nil, err
	}
	return nativeAlbumUploadFileExtension(value)
}

func linkLatestIdentity(value legacy.Text, positive bool) (int64, error) {
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if n < 0 || positive && n == 0 || value.String() != strconv.FormatInt(n, 10) {
		return 0, auth.ErrWAPLinkPending
	}
	return n, nil
}

func (f LegacyFlow) linkAddLatestPageSteps(ctx context.Context, h *WAPHomepageHTTP, s *auth.WAPLinkAddLatestState, base auth.WAPHomepageSteps, session *ASPNETSession, o WAPLinkAddLatestHTTPOptions) auth.WAPLinkAddLatestSteps {
	p := auth.WAPLinkAddLatestSteps{WAPLinkAddSteps: f.linkAddPageSteps(ctx, h, s.WAPLinkAddState, base, session), ArrayPart: auth.WAPLinkListArrayPart, Trim: auth.TrimWAPLinkListText}
	// The old callbacks must not become fallback effects in the latest page.
	p.Visit, p.Insert = nil, nil
	p.HTTPS = func() (legacy.Text, error) {
		r, err := h.incoming()
		if err != nil {
			return nil, err
		}
		if r.TLS != nil {
			return legacy.TextFromString("on"), nil
		}
		return legacy.TextFromString("off"), nil
	}
	p.InsertLatest = func(owner any, m *auth.WAPLinkModel) (int32, error) {
		b, ok := owner.(*repository.WAPLinkBLL)
		if !ok || b == nil {
			return 0, legacy.ErrCLRNullString
		}
		return b.AddLatest18(ctx, m)
	}
	previous := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPLinkPending) || errors.Is(err, ErrWAPHomepageHTTPPending) || errors.Is(err, auth.ErrWAPAlbumUploadPending) || errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, auth.ErrWAPReferenceUserInfoPending) || errors.Is(err, repository.ErrWAPLinkUploadAccountingScope) || errors.Is(err, repository.ErrWAPUserPersonalWritePending) || errors.Is(err, legacy.ErrLegacyTickCountPending) || errors.Is(err, legacy.ErrWAPGDIPending) || previous != nil && previous(err)
	}
	number := func(key string) (int64, error) {
		if base.Body.User.UserNumber == nil {
			return 0, auth.ErrWAPLinkPending
		}
		return base.Body.User.UserNumber(s.Site, key)
	}
	filesOwner := func() (NativeWAPLinkFiles, error) {
		if h == nil || h.uploadClosed {
			return NativeWAPLinkFiles{}, auth.ErrWAPLinkPending
		}
		site, err := linkLatestIdentity(s.SiteID, true)
		if err != nil {
			return NativeWAPLinkFiles{}, err
		}
		return NativeWAPLinkFiles{Root: o.LinkRoot, BackupRoot: o.BackupRoot, SiteID: site}, nil
	}
	ensureTool := func() error {
		if f.WAPCache == nil {
			return auth.ErrWAPLinkPending
		}
		return f.WAPCache.Ensure()
	}
	p.ArrayPart = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
		if err := ensureTool(); err != nil {
			return nil, err
		}
		return auth.WAPLinkListArrayPart(v, delimiter, index)
	}
	clock := func() (legacy.CLRDateTimeValue, error) {
		if base.Body.Clock == nil {
			return legacy.CLRDateTimeValue{}, auth.ErrWAPLinkPending
		}
		now, err := base.Body.Clock()
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		return legacy.CLRBusinessDateTime(now, 2)
	}
	accounting := func(check int64) (*repository.WAPLinkUploadAccounting, error) {
		site, err := linkLatestIdentity(s.SiteID, true)
		if err != nil {
			return nil, err
		}
		user, err := linkLatestIdentity(s.UserID, false)
		if err != nil {
			return nil, err
		}
		column, err := linkLatestIdentity(s.ClassID, false)
		if err != nil {
			return nil, err
		}
		main, ok := s.BLL.(*repository.WAPUserBLL)
		if !ok || main == nil {
			return nil, auth.ErrWAPLinkPending
		}
		return repository.NewWAPLinkUploadAccounting(repository.WAPLinkUploadAccountingScope{SiteID: site, UserID: user, ColumnID: column, IsCheck: check}, main, func() (*repository.WAPBLLConnection, error) {
			if err := ensureTool(); err != nil {
				return nil, err
			}
			handle, err := f.WAPCache.ConnectionHandle()
			if err != nil {
				return nil, err
			}
			c, ok := handle.(*repository.WAPBLLConnection)
			if !ok || c == nil {
				return nil, auth.ErrWAPLinkPending
			}
			return c, nil
		})
	}
	u := &auth.WAPLinkAddUploadSteps{Lower: legacy.CLRLowerZhCN, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, SiteNumber: number, IsPending: p.IsPending}
	u.DatePath = func() (legacy.Text, error) {
		if err := ensureTool(); err != nil {
			return nil, err
		}
		return legacy.WAPAlbumUploadDatePath(clock)
	}
	u.ClockHHmmss = func() (legacy.Text, error) {
		now, err := clock()
		if err != nil {
			return nil, err
		}
		return legacy.WAPAlbumUploadClockText(now)
	}
	u.RandomText = func() (legacy.Text, error) {
		random, err := f.newWAPRandom()
		if err != nil {
			return nil, err
		}
		n, err := random.NextRange(5000, 99999)
		if err != nil {
			return nil, err
		}
		return legacy.TextFromString(strconv.Itoa(n)), nil
	}
	u.MapPath = func(v legacy.Text) (legacy.Text, error) {
		owner, err := filesOwner()
		if err != nil {
			return nil, err
		}
		if _, _, err := owner.name(v, true); err != nil {
			return nil, err
		}
		return slices.Clone(v), nil
	}
	u.Exists = func(v legacy.Text) (bool, error) {
		owner, err := filesOwner()
		if err != nil {
			return false, err
		}
		return owner.DirectoryExists(ctx, v)
	}
	u.CreateDirectory = func(v legacy.Text) error {
		owner, err := filesOwner()
		if err != nil {
			return err
		}
		return owner.EnsureDirectory(ctx, v)
	}
	u.Files = func() ([]auth.WAPLinkAddUploadFile, error) {
		files, err := h.albumUploadFiles()
		if err != nil {
			return nil, err
		}
		out := make([]auth.WAPLinkAddUploadFile, 0, len(files))
		for _, file := range files {
			if file == nil {
				return nil, legacy.ErrCLRNullString
			}
			out = append(out, auth.WAPLinkAddUploadFile{Name: slices.Clone(file.FileName), Bytes: file.length(), Value: file})
		}
		return out, nil
	}
	u.Extension = func(v legacy.Text) (legacy.Text, error) { return linkLatestFileInfoExtension(o.FilePaths, v) }
	u.FilePathFilter = func(v legacy.Text) (legacy.Text, error) {
		if err := ensureTool(); err != nil {
			return nil, err
		}
		if v == nil {
			return legacy.Text{}, nil
		}
		return v.Replace(";", "_").Replace("'", "_").Replace(" ", ""), nil
	}
	u.IsNotChinese = func(v legacy.Text) (bool, error) {
		if err := ensureTool(); err != nil {
			return false, err
		}
		return legacy.CLRIsNotChineseZhCN(v)
	}
	u.DeniedExtensions = func() (legacy.Text, error) {
		if f.WAPSettings == nil {
			return nil, auth.ErrWAPLinkPending
		}
		return f.WAPSettings.GetAppString(legacy.TextFromString("KL_NotDownAndUpload"))
	}
	u.IsCheck = func() (legacy.Text, error) {
		n, err := number("isCheck")
		if err != nil {
			return nil, err
		}
		return legacy.FormatCLRMembershipInt64ZhCN(n)
	}
	u.UpdateSpace = func(site legacy.Text, space int64) (auth.WAPLinkAddUploadReceipt, error) {
		out := auth.WAPLinkAddUploadReceipt{Stage: "link-quota-return"}
		if !slices.Equal(site, s.SiteID) {
			return out, auth.ErrWAPLinkPending
		}
		owner, err := accounting(0)
		if err != nil {
			return out, err
		}
		err = owner.SetMySpace(ctx, space)
		out.Attempted = err == nil
		return out, err
	}
	u.UploadLog = func(site, user, class, title, ext legacy.Text, size int64, relative, isCheck legacy.Text) (auth.WAPLinkAddUploadReceipt, error) {
		out := auth.WAPLinkAddUploadReceipt{Stage: "link-log-return"}
		if !slices.Equal(site, s.SiteID) || !slices.Equal(user, s.UserID) || class.String() != "1" || title.String() != "友链上传" || !strings.HasPrefix(relative.String(), "link/") {
			return out, auth.ErrWAPLinkPending
		}
		check, err := legacy.ParseCLRInt64ZhCN(isCheck)
		if err != nil {
			return out, err
		}
		owner, err := accounting(check)
		if err != nil {
			return out, err
		}
		err = owner.SaveUploadLog(ctx, repository.WAPLinkUploadLogInput{Extension: ext, SizeKB: size, RelativePath: strings.TrimPrefix(relative.String(), "link/")})
		out.Attempted = err == nil
		return out, err
	}
	u.SaveAs = func(file auth.WAPLinkAddUploadFile, target legacy.Text) (auth.WAPLinkAddUploadReceipt, error) {
		raw, ok := file.Value.(*wapAlbumUploadHTTPFile)
		if !ok || raw == nil || !slices.Equal(file.Name, raw.FileName) || file.Bytes != raw.length() {
			return auth.WAPLinkAddUploadReceipt{}, auth.ErrWAPLinkPending
		}
		reader, err := raw.reader()
		if err != nil {
			return auth.WAPLinkAddUploadReceipt{}, err
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			return auth.WAPLinkAddUploadReceipt{}, err
		}
		if int64(len(data)) != file.Bytes {
			return auth.WAPLinkAddUploadReceipt{}, io.ErrUnexpectedEOF
		}
		owner, err := filesOwner()
		if err != nil {
			return auth.WAPLinkAddUploadReceipt{}, err
		}
		receipt, err := owner.SaveAs(ctx, target, data)
		return receipt.WAPLinkAddUploadReceipt, err
	}
	u.Thumbnail = func(target legacy.Text, w, h int32, mode string) (auth.WAPLinkAddUploadReceipt, error) {
		owner, err := filesOwner()
		if err != nil {
			return auth.WAPLinkAddUploadReceipt{}, err
		}
		receipt, err := owner.Thumbnail(ctx, target, w, h, mode)
		return receipt.WAPLinkAddUploadReceipt, err
	}
	p.Uploads = u
	return p
}
