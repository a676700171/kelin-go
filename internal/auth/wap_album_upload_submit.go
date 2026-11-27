package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

type wapAlbumUploadRuntime struct {
	s *WAPAlbumUploadState
	p WAPAlbumUploadPageSteps
}

func (r wapAlbumUploadRuntime) text(model any, key string) legacy.Text {
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	albumUploadNeed(r.p.ModelText != nil, "model."+key)
	return wapBookActionMust(r.p.ModelText(model, key))
}

func (r wapAlbumUploadRuntime) number(model any, key string) int64 {
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	albumUploadNeed(r.p.ModelNumber != nil, "model."+key)
	return wapBookActionMust(r.p.ModelNumber(model, key))
}

func (r wapAlbumUploadRuntime) path() legacy.Text {
	albumUploadNeed(r.p.DatePath != nil, "GetDatePathString")
	return concatWAPGateText(legacy.TextFromString("upload/"), r.s.SiteID, legacy.TextFromString("/"), wapBookActionMust(r.p.DatePath()))
}

func (r wapAlbumUploadRuntime) mapPath(path legacy.Text) legacy.Text {
	albumUploadNeed(r.p.MapPath != nil, "Server.MapPath")
	return wapBookActionMust(r.p.MapPath(path))
}

func (r wapAlbumUploadRuntime) lower(value legacy.Text) legacy.Text {
	albumUploadNeed(r.p.Lower != nil, "String.ToLower")
	return wapBookActionMust(r.p.Lower(value))
}

func (r wapAlbumUploadRuntime) index(source, value legacy.Text) int {
	albumUploadNeed(r.p.IndexOf != nil, "String.IndexOf")
	return wapBookActionMust(r.p.IndexOf(source, value))
}

func (r wapAlbumUploadRuntime) siteDefault(slot int64) legacy.Text {
	albumUploadNeed(r.p.SiteDefault != nil, "GetSiteDefault")
	return wapBookActionMust(r.p.SiteDefault(r.s.Site, slot))
}

func (r wapAlbumUploadRuntime) numeric(value legacy.Text) bool {
	albumUploadNeed(r.p.IsNumeric != nil, "IsNumeric")
	return wapBookActionMust(r.p.IsNumeric(value))
}

func (r wapAlbumUploadRuntime) thumbnail(src, dst legacy.Text, width, height int32, mode string) {
	albumUploadNeed(r.p.Thumbnail != nil, "MakeThumbnail")
	wapBookActionMustError(r.p.Thumbnail(src, dst, width, height, legacy.TextFromString(mode)))
}

func (r wapAlbumUploadRuntime) log(ext legacy.Text, size int64, path legacy.Text) {
	x := legacy.TextFromString
	title := x("\u76f8\u518c\u4e0a\u4f20")
	if r.p.ReferenceTemplate {
		title = x("????")
	}
	entry := WAPAlbumUploadLog{SiteID: r.s.SiteID, UserID: r.s.UserID, ClassID: x("1"),
		Title: title, Extension: ext, Size: x(strconv.FormatInt(size, 10)), Path: concatWAPGateText(x("album/"), path),
	}
	entry.IsCheck = x(strconv.FormatInt(r.number(r.s.Site, "isCheck"), 10))
	albumUploadNeed(r.p.Log != nil, "SaveUploadFileToLog")
	wapBookActionMustError(r.p.Log(entry))
}

// Both profiles commit file accounting/logs before title and lock validation.
// F also saves the overquota/oversize file; S returns before those writes.
func SubmitWAPAlbumUpload(s *WAPAlbumUploadState, p WAPAlbumUploadPageSteps) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if failure, ok := v.(wapBookActionFailure); ok {
				err = failure.err
			} else {
				panic(v)
			}
		}
		if err == nil || errors.Is(err, ErrWAPAlbumUploadPending) || errors.Is(err, legacy.ErrWAPGDIPending) || wapBookListUnfinished(err, p.IsPending) {
			return
		}
		if s == nil {
			return
		}
		if p.ReferenceTemplate {
			s.ERROR, err = legacy.TextFromString("Operation failed."), nil
			return
		}
		if p.ExceptionText == nil {
			err = ErrWAPAlbumUploadPending
			return
		}
		s.ERROR, err = p.ExceptionText(err)
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	r := wapAlbumUploadRuntime{s, p}
	s.Title = albumUploadRequest(p, "book_title")
	s.Content = albumUploadRequest(p, "book_content")
	s.ToClassID = albumUploadRequest(p, "toclassid")
	if textEqual(s.ToClassID, "") {
		s.ToClassID = x("0")
	}
	s.Width = albumUploadRequest(p, "swidth")
	s.Height = albumUploadRequest(p, "sheight")
	s.IsHidden = albumUploadRequest(p, "ishidden")
	dir := r.mapPath(r.path())
	albumUploadNeed(p.DirectoryExists != nil, "Directory.Exists")
	if !wapBookActionMust(p.DirectoryExists(dir)) {
		albumUploadNeed(p.CreateDirectory != nil, "Directory.CreateDirectory")
		wapBookActionMustError(p.CreateDirectory(dir))
	}
	albumUploadNeed(p.Files != nil && p.FileCount != nil, "Request.Files/Count")
	files := wapBookActionMust(p.Files())
	var count int32
	if p.ReferenceTemplate {
		requested := s.Num
		count = wapBookActionMust(p.FileCount(files))
		if requested < 1 {
			requested = 1
		}
		if requested > 10 {
			requested = 10
		}
		if count < 0 {
			count = 0
		}
		if count > requested {
			count = requested
		}
	}
	var total int64
	ext, urls := x(""), x("")
	for i := int32(0); ; i++ {
		// F observes Count at every loop condition; S fixes it once above.
		if !p.ReferenceTemplate {
			count = wapBookActionMust(p.FileCount(files))
		}
		if i >= count {
			break
		}
		albumUploadNeed(p.FileAt != nil, "Request.Files[index]")
		file := wapBookActionMust(p.FileAt(files, i))
		albumUploadNeed(p.FileName != nil && p.FileExtension != nil, "HttpPostedFile/FileInfo")
		// Only S catches the FileInfo construction failure and breaks its loop.
		nextExtension, empty, extensionErr := func() (value legacy.Text, empty bool, err error) {
			defer wapBookActionRecover(&err)
			if p.ReferenceTemplate && textEqual(wapBookActionMust(p.FileName(file)), "") {
				return nil, true, nil
			}
			name := wapBookActionMust(p.FileName(file))
			value, err = p.FileExtension(r.lower(name))
			return
		}()
		if extensionErr != nil {
			if p.ReferenceTemplate && !errors.Is(extensionErr, ErrWAPAlbumUploadPending) && !wapBookListUnfinished(extensionErr, p.IsPending) {
				break
			}
			return extensionErr
		}
		if empty {
			break
		}
		ext = nextExtension
		var size int64
		if p.ReferenceTemplate {
			albumUploadNeed(p.ContentLength != nil, "HttpPostedFile.ContentLength")
			if wapBookActionMust(p.ContentLength(file)) > 0 {
				size = (wapBookActionMust(p.ContentLength(file)) + 1023) / 1024
			}
			if size <= 0 {
				s.INFO = x("NULL")
				return nil
			}
		} else {
			albumUploadNeed(p.StreamLength != nil, "HttpPostedFile.InputStream.Length")
			size = wapBookActionMust(p.StreamLength(file)) / 1024
		}
		total += size
		spaceIncrement := size
		if p.ReferenceTemplate {
			spaceIncrement = total
		}
		space := r.number(s.Site, "myspace") + spaceIncrement
		albumUploadNeed(p.NewRandom != nil, "new Random")
		random := wapBookActionMust(p.NewRandom())
		if wapNullModelReference(random) {
			return legacy.ErrCLRNullString
		}
		s.R = x(strconv.FormatInt(int64(wapBookActionMust(random.NextRange(5000, 99999))), 10))
		albumUploadNeed(p.ClockText != nil, "DateTime.Now HHmmss")
		generated := cat(s.UserID, x("_"), wapBookActionMust(p.ClockText()), x(strconv.FormatInt(int64(i), 10)), ext)
		generated = generated.Replace(";", "_").Replace("'", "_")
		if p.ReferenceTemplate {
			generated = generated.Replace(" ", "")
		}
		relative := cat(r.path(), generated)
		noPeriod := ext.Replace(".", "")
		allowed := false
		if p.ReferenceTemplate {
			albumUploadNeed(p.DangerousExtension != nil && p.ExtensionListed != nil, "extension helpers")
			if !wapBookActionMust(p.DangerousExtension(ext)) {
				allowed = wapBookActionMust(p.ExtensionListed(r.text(s.Site, "UpFileType"), ext))
			}
		} else {
			allowed = r.index(r.lower(r.text(s.Site, "UpFileType")), r.lower(noPeriod)) >= 0
		}
		if !allowed {
			s.INFO = x("EXTERR")
			break
		}
		albumUploadNeed(p.IsNotChinese != nil, "isNotChinese")
		if !wapBookActionMust(p.IsNotChinese(noPeriod)) {
			s.INFO = x("EXTERR")
			break
		}
		denied := false
		if p.ReferenceTemplate {
			denied = wapBookActionMust(p.ExtensionListed(s.NotDownAndUpload, ext))
		} else {
			denied = r.index(s.NotDownAndUpload, r.lower(noPeriod)) >= 0
		}
		if denied {
			s.INFO = x("EXTERR")
			break
		}
		if space > r.number(s.Site, "sitespace")*1024 {
			s.INFO = x("NOTSPACE")
		} else if size > r.number(s.Site, "MaxFileSize") {
			s.INFO = x("MAXFILE")
		}
		if p.ReferenceTemplate && !textEqual(s.INFO, "") {
			return nil
		}
		albumUploadNeed(p.UpdateSpace != nil, "independent site space UPDATE")
		wapBookActionMustError(p.UpdateSpace(s.SiteID, space))
		r.log(ext, size, relative)
		albumUploadNeed(p.SaveAs != nil, "HttpPostedFile.SaveAs")
		target := cat(dir, generated)
		if p.ReferenceTemplate {
			albumUploadNeed(p.SafeUploadPath != nil, "GetSafeUploadPath")
			target = wapBookActionMust(p.SafeUploadPath(dir, generated))
		}
		wapBookActionMustError(p.SaveAs(file, target))
		urls = cat(urls, relative, x("|"))
		r.images(dir, generated, ext, i, size)
	}
	if !textEqual(s.INFO, "") {
		return nil
	}
	if s.Title == nil {
		return legacy.ErrCLRNullString
	}
	if len(s.Title.Trim()) < 3 {
		s.INFO = x("NULL")
		return nil
	}
	if r.index(s.Title, x("$(")) >= 0 {
		s.INFO = x("ERR_FORMAT")
		return nil
	}
	albumUploadNeed(p.IsLockUser != nil, "isLockuser")
	if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = x("LOCK")
		return nil
	}
	item := &WAPAlbumBook{}
	albumUploadNeed(p.NewAlbum != nil, "album BLL constructor")
	owner := wapBookActionMust(p.NewAlbum(s.InstanceName))
	item.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	item.ClassID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToClassID))
	item.Title = s.Title
	item.Author = r.text(s.User, "nickname")
	item.Ext, item.Size, item.Image, item.File = ext.Replace(".", ""), x(strconv.FormatInt(total, 10)), s.Image, urls
	if p.ReferenceTemplate {
		s.FileImages = urls
	}
	item.Content = s.Content
	albumUploadNeed(p.Now != nil, "album DateTime.Now")
	item.Date = wapBookActionMust(p.Now())
	item.IsCheck = r.number(s.Site, "isCheck")
	item.IsHidden = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.IsHidden))
	item.SmallType = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SmallTypeID))
	item.MakerID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	albumUploadNeed(p.Insert != nil, "album Add/identity")
	_ = wapBookActionMust(p.Insert(owner, item))
	s.INFO = x("OK")
	if p.ReferenceTemplate {
		albumUploadNeed(p.ActionUserDo != nil, "Action_user_doit(8)")
		return p.ActionUserDo(8)
	}
	return nil
}

func (r wapAlbumUploadRuntime) images(dir, generated, ext legacy.Text, index int32, size int64) {
	x, cat := legacy.TextFromString, concatWAPGateText
	s, p := r.s, r.p
	path := cat(dir, generated)
	if r.index(x(".gif|.jpg|.jpeg|.png|.bmp"), r.lower(ext)) >= 0 {
		widthSet, heightSet := !textEqual(s.Width, ""), !textEqual(s.Height, "")
		switch {
		case widthSet && heightSet:
			w := wapBookActionMust(wapBookViewParseInt32(s.Width))
			h := wapBookActionMust(wapBookViewParseInt32(s.Height))
			r.thumbnail(path, path, w, h, "HW")
		case widthSet:
			r.thumbnail(path, path, wapBookActionMust(wapBookViewParseInt32(s.Width)), 0, "W")
		case heightSet:
			r.thumbnail(path, path, 0, wapBookActionMust(wapBookViewParseInt32(s.Height)), "H")
		}
		enabled := r.siteDefault(4)
		if textEqual(enabled, "1") && r.index(x(".jpg|.jpeg|.png|.bmp"), r.lower(ext)) >= 0 {
			font := r.siteDefault(13)
			if !r.numeric(font) {
				font = x("0")
			}
			fontsize := wapBookActionMust(legacy.ParseCLRInt64ZhCN(font))
			logo, color := r.siteDefault(12), r.siteDefault(16)
			if logo == nil {
				panic(wapBookActionFailure{legacy.ErrCLRNullString})
			}
			albumUploadNeed(p.StartsWith != nil, "String.StartsWith")
			if wapBookActionMust(p.StartsWith(logo, x("/"))) {
				logo = r.mapPath(logo)
			}
			albumUploadNeed(p.Host != nil && p.Watermark != nil, "HTTP_HOST/AddWater")
			host := wapBookActionMust(p.Host())
			wapBookActionMustError(p.Watermark(path, path, host, logo, fontsize, color))
		}
	}
	if index != 0 {
		return
	}
	width, height := r.siteDefault(8), r.siteDefault(9)
	if !r.numeric(width) {
		width = x("0")
		if p.ReferenceTemplate {
			width = x("130")
		}
	}
	if !r.numeric(height) {
		height = x("0")
	}
	if wapBookActionMust(wapBookViewParseInt32(width)) > 500 {
		width = x("500")
	}
	if wapBookActionMust(wapBookViewParseInt32(width)) < 50 {
		width = x("50")
	}
	if wapBookActionMust(wapBookViewParseInt32(height)) > 500 {
		height = x("500")
	}
	if !p.ReferenceTemplate && wapBookActionMust(wapBookViewParseInt32(height)) < 50 {
		height = x("50")
	}
	mode := "HW"
	if p.ReferenceTemplate && textEqual(height, "0") {
		mode = "W"
	}
	r.thumbnail(path, cat(dir, x("S"), generated), wapBookActionMust(wapBookViewParseInt32(width)), wapBookActionMust(wapBookViewParseInt32(height)), mode)
	s.Image = cat(r.path(), x("S"), generated)
	r.log(ext, size, s.Image)
}
