package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPLinkAddUploadFile struct {
	Name  legacy.Text
	Bytes int64
	Value any
}
type WAPLinkAddUploadReceipt struct {
	Stage string
	// For quota/log *-return stages, Attempted records only a normal owner
	// return. It is not row count, persistence, or readback evidence. Confirmed
	// is reserved for independently observed file/image write/readback results.
	Attempted, Confirmed bool
}
type WAPLinkAddUploadResult struct {
	Image, Files legacy.Text
	Info         string
	Receipts     []WAPLinkAddUploadReceipt
	Suppressed   []error
}
type WAPLinkAddUploadSteps struct {
	DatePath         func() (legacy.Text, error)
	MapPath          func(legacy.Text) (legacy.Text, error)
	Exists           func(legacy.Text) (bool, error)
	CreateDirectory  func(legacy.Text) error
	Files            func() ([]WAPLinkAddUploadFile, error)
	Extension        func(legacy.Text) (legacy.Text, error)
	RandomText       func() (legacy.Text, error)
	ClockHHmmss      func() (legacy.Text, error)
	FilePathFilter   func(legacy.Text) (legacy.Text, error)
	Lower            func(legacy.Text) (legacy.Text, error)
	IndexOf          WAPCultureIndexOf
	IsNotChinese     func(legacy.Text) (bool, error)
	DeniedExtensions func() (legacy.Text, error)
	SiteNumber       func(string) (int64, error)
	UpdateSpace      func(legacy.Text, int64) (WAPLinkAddUploadReceipt, error)
	UploadLog        func(site, user legacy.Text, class, title, ext legacy.Text, size int64, relativePath legacy.Text, isCheck legacy.Text) (WAPLinkAddUploadReceipt, error)
	IsCheck          func() (legacy.Text, error)
	SaveAs           func(WAPLinkAddUploadFile, legacy.Text) (WAPLinkAddUploadReceipt, error)
	Thumbnail        func(legacy.Text, int32, int32, string) (WAPLinkAddUploadReceipt, error)
	IsPending        func(error) bool
}

// This explicit owner contract preserves the original independently committed
// quota/log/file order. It is not a filesystem implementation or fake receipt.
func RunWAPLinkAddLatestUploads(s *WAPLinkAddLatestState, p WAPLinkAddUploadSteps) (out WAPLinkAddUploadResult, err error) {
	defer wapBookActionRecover(&err)
	x := legacy.TextFromString
	out.Image, out.Files = x(""), x("")
	wapLinkNeed(s != nil && s.WAPLinkAddState != nil && p.DatePath != nil && p.MapPath != nil && p.Exists != nil && p.CreateDirectory != nil && p.Files != nil, "latest Add upload directory/files owner")
	directory := wapBookActionMust(p.MapPath(concatWAPGateText(x("upload/"), s.SiteID, x("/"), wapBookActionMust(p.DatePath()))))
	if !wapBookActionMust(p.Exists(directory)) {
		wapBookActionMustError(p.CreateDirectory(directory))
	}
	err = func() (err error) {
		defer func() {
			if value := recover(); value != nil {
				if failure, ok := value.(wapBookActionFailure); ok {
					err = failure.err
				} else {
					panic(value)
				}
			}
			if err != nil && !errors.Is(err, ErrWAPLinkPending) && (p.IsPending == nil || !p.IsPending(err)) {
				out.Suppressed = append(out.Suppressed, err)
				err = nil
			}
		}()
		files := wapBookActionMust(p.Files())
		for i, file := range files {
			if textEqual(file.Name, "") {
				break
			}
			wapLinkNeed(p.Lower != nil && p.Extension != nil, "latest Add FileInfo extension")
			lower := wapBookActionMust(p.Lower(file.Name))
			ext, e := p.Extension(lower)
			if e != nil {
				if errors.Is(e, ErrWAPLinkPending) || (p.IsPending != nil && p.IsPending(e)) {
					return e
				}
				out.Suppressed = append(out.Suppressed, e)
				break
			}
			wapLinkNeed(file.Bytes >= 0 && p.SiteNumber != nil, "latest Add upload length/site")
			size := file.Bytes / 1024
			space := wapBookActionMust(p.SiteNumber("myspace")) + size
			wapLinkNeed(p.RandomText != nil && p.ClockHHmmss != nil && p.FilePathFilter != nil, "latest Add filename")
			s.R = wapBookActionMust(p.RandomText())
			name := wapBookActionMust(p.FilePathFilter(concatWAPGateText(s.UserID, x("_"), wapBookActionMust(p.ClockHHmmss()), x(strconv.Itoa(i)), ext)))
			path := concatWAPGateText(x("upload/"), s.SiteID, x("/"), wapBookActionMust(p.DatePath()), name)
			wapLinkNeed(p.IndexOf != nil && p.IsNotChinese != nil && p.DeniedExtensions != nil, "latest Add extension policy")
			noDot := ext.Replace(".", "")
			lowerExt := wapBookActionMust(p.Lower(noDot))
			if wapBookActionMust(p.IndexOf(wapBookActionMust(p.Lower(x("|jpg|gif|png|"))), lowerExt)) < 0 {
				out.Info = "EXTERR"
				break
			}
			if !wapBookActionMust(p.IsNotChinese(noDot)) {
				out.Info = "EXTERR"
				break
			}
			if wapBookActionMust(p.IndexOf(wapBookActionMust(p.DeniedExtensions()), lowerExt)) >= 0 {
				out.Info = "EXTERR"
				break
			}
			if space > wapBookActionMust(p.SiteNumber("sitespace"))*1024 {
				out.Info = "NOTSPACE"
			} else if size > wapBookActionMust(p.SiteNumber("MaxFileSize")) {
				out.Info = "MAXFILE"
			}
			wapLinkNeed(p.UpdateSpace != nil && p.UploadLog != nil && p.IsCheck != nil && p.SaveAs != nil, "latest Add quota/log/SaveAs owner")
			record := func(r WAPLinkAddUploadReceipt, e error, readBack bool) {
				out.Receipts = append(out.Receipts, r)
				wapBookActionMustError(e)
				wapLinkNeed(r.Attempted && (!readBack || r.Confirmed), "latest Add missing owner return/file readback")
			}
			r, e := p.UpdateSpace(s.SiteID, space)
			record(r, e, false)
			isCheck := wapBookActionMust(p.IsCheck())
			r, e = p.UploadLog(s.SiteID, s.UserID, x("1"), x("友链上传"), ext, size, concatWAPGateText(x("link/"), path), isCheck)
			record(r, e, false)
			target := concatWAPGateText(directory, name)
			r, e = p.SaveAs(file, target)
			record(r, e, true)
			if i == 0 {
				out.Image = path
			} else {
				out.Files = concatWAPGateText(out.Files, path, x("|"))
			}
			if wapBookActionMust(p.IndexOf(x(".gif|.jpg|.jpeg|.png|.bmp"), wapBookActionMust(p.Lower(ext)))) >= 0 {
				var w, h int32
				mode := ""
				if !textEqual(s.Width, "") && !textEqual(s.Height, "") {
					w = wapBookActionMust(ParseWAPLinkListInt32(s.Width))
					h = wapBookActionMust(ParseWAPLinkListInt32(s.Height))
					mode = "HW"
				} else if !textEqual(s.Width, "") {
					w = wapBookActionMust(ParseWAPLinkListInt32(s.Width))
					mode = "W"
				} else if !textEqual(s.Height, "") {
					h = wapBookActionMust(ParseWAPLinkListInt32(s.Height))
					mode = "H"
				}
				if mode != "" {
					wapLinkNeed(p.Thumbnail != nil, "latest Add thumbnail owner")
					r, e = p.Thumbnail(target, w, h, mode)
					record(r, e, true)
				}
			}
		}
		return nil
	}()
	return out, err
}
