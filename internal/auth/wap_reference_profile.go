package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceProfilePending = errors.New("reference WapTool profile dependency is pending")

type WAPReferenceMedalSteps struct {
	IsNumeric  func(legacy.Text) (bool, error)
	ParseInt   func(legacy.Text) (int32, error)
	IndexOf    WAPCultureIndexOf
	StartsWith WAPCultureStartsWith
}

type WAPReferenceHeadImageSteps struct {
	IndexOf                     WAPCultureIndexOf
	StartsWith                  WAPCultureStartsWith
	OrdinalIgnoreCaseStartsWith func(legacy.Text, legacy.Text) (bool, error)
}

type wapReferenceProfileFailure struct{ err error }

func referenceProfileMust[T any](value T, err error) T {
	if err != nil {
		panic(wapReferenceProfileFailure{err})
	}
	return value
}

func referenceProfileRecover(err *error) {
	if caught := recover(); caught != nil {
		if failure, ok := caught.(wapReferenceProfileFailure); ok {
			*err = failure.err
		} else {
			panic(caught)
		}
	}
}

func referenceProfileNeed(ok bool, name string) {
	if !ok {
		panic(wapReferenceProfileFailure{fmt.Errorf("%w: %s", ErrWAPReferenceProfilePending, name)})
	}
}

// WapTool.cs:5940-5964 is the four-argument overload, without PNG or expiry.
func RenderWAPReferenceNickname(idname, nickname, lang, ver legacy.Text, p WAPLayoutNicknameSteps) (result legacy.Text, err error) {
	defer referenceProfileRecover(&err)
	t := legacy.TextFromString
	joined := concatWAPGateText(idname, t("#"))
	first := slices.Index(joined, uint16('#'))
	image, color := joined[:first], joined[first+1:]
	if next := slices.Index(color, uint16('#')); next >= 0 {
		color = color[:next]
	}
	if next := slices.Index(color, uint16('_')); next >= 0 {
		color = color[:next]
	}
	hasImage := false
	for _, extension := range []string{".gif", ".jpg"} {
		referenceProfileNeed(p.Lower != nil, "ToLower")
		lower := referenceProfileMust(p.Lower(image))
		if lower == nil {
			return nil, legacy.ErrCLRNullString
		}
		referenceProfileNeed(p.IndexOf != nil, "IndexOf")
		if referenceProfileMust(p.IndexOf(lower, t(extension))) > 0 {
			hasImage = true
			break
		}
	}
	out := legacy.Text{}
	if hasImage {
		referenceProfileNeed(p.GetLang != nil, "GetLang")
		label := referenceProfileMust(p.GetLang(t("\u56fe|\u5716|PIC"), lang))
		out = concatWAPGateText(t(`<img src="`), image, t(`" alt="`), label, t(`"/> `))
	}
	if !slices.Equal(ver, t("1")) && len(color) != 0 {
		out = concatWAPGateText(out, t(`<font color="#`), color, t(`">`), nickname, t(`</font>`))
	} else {
		out = concatWAPGateText(out, nickname)
	}
	return out, nil
}

// WapTool.cs:5318-5345 parses the limit after each image has been appended.
func RenderWAPReferenceMedal(userID, moneyName, num legacy.Text, w *WAPWMLContext, p WAPReferenceMedalSteps) (result legacy.Text, err error) {
	defer referenceProfileRecover(&err)
	t := legacy.TextFromString
	referenceProfileNeed(p.IsNumeric != nil, "IsNumeric")
	if !referenceProfileMust(p.IsNumeric(num)) || slices.Equal(num, t("0")) {
		num = t("5")
	}
	out := legacy.Text{}
	if len(moneyName) == 0 {
		return out, nil
	}
	start, count := 0, int32(0)
	for end := 0; end <= len(moneyName); end++ {
		if end != len(moneyName) && moneyName[end] != '|' {
			continue
		}
		image := moneyName[start:end]
		start = end + 1
		if len(image) == 0 {
			continue
		}
		referenceProfileNeed(p.IndexOf != nil, "IndexOf")
		path := image
		if referenceProfileMust(p.IndexOf(image, t("XinZhang"))) >= 0 {
			if w == nil {
				return nil, legacy.ErrCLRNullString
			}
			path = concatWAPGateText(w.HTTPStart, image)
		} else {
			referenceProfileNeed(p.StartsWith != nil, "StartsWith")
			if !referenceProfileMust(p.StartsWith(image, t("/"))) && !referenceProfileMust(p.StartsWith(image, t("http"))) {
				if w == nil {
					return nil, legacy.ErrCLRNullString
				}
				path = concatWAPGateText(w.HTTPStart, t("bbs/medal/"), image)
			}
		}
		out = concatWAPGateText(out, t(`<img src="`), path, t(`" alt="."/>`))
		count++
		referenceProfileNeed(p.ParseInt != nil, "Int32.Parse")
		if count > referenceProfileMust(p.ParseInt(num)) {
			if w == nil {
				return nil, legacy.ErrCLRNullString
			}
			out = concatWAPGateText(out, t(`<a href="`), w.HTTPStart, t(`bbs/viewXunZhangALL.aspx?siteid=`), w.SiteID,
				t(`&amp;touserid=`), userID, t("\">\u66f4\u591a...</a>"))
			break
		}
	}
	return out, nil
}

// WapTool.cs:9800-9865 keeps culture searches distinct from explicit ordinal
// scheme checks. These seams must be bound, not approximated by Go Unicode.
func RenderWAPReferenceHeadImage(httpStart, head legacy.Text, p WAPReferenceHeadImageSteps) (result legacy.Text, err error) {
	defer referenceProfileRecover(&err)
	t := legacy.TextFromString
	index := func(source legacy.Text, value string) int {
		referenceProfileNeed(p.IndexOf != nil, "IndexOf")
		return referenceProfileMust(p.IndexOf(source, t(value)))
	}
	starts := func(source legacy.Text, value string) bool {
		referenceProfileNeed(p.StartsWith != nil, "StartsWith")
		return referenceProfileMust(p.StartsWith(source, t(value)))
	}
	ordinal := func(source legacy.Text, value string) bool {
		referenceProfileNeed(p.OrdinalIgnoreCaseStartsWith != nil, "StartsWith OrdinalIgnoreCase")
		return referenceProfileMust(p.OrdinalIgnoreCaseStartsWith(source, t(value)))
	}
	trim := func(value legacy.Text) legacy.Text {
		if value == nil {
			return legacy.Text{}
		}
		return value.Trim()
	}
	trimSlash := func(value legacy.Text) legacy.Text {
		for len(value) != 0 && value[0] == '/' {
			value = value[1:]
		}
		return value
	}
	safeStart := trim(httpStart)
	if len(safeStart) == 0 {
		safeStart = t("/")
	} else {
		for _, forbidden := range []string{`"`, "'", "<", ">"} {
			if index(safeStart, forbidden) >= 0 {
				safeStart = t("/")
				break
			}
		}
	}
	safeHead := trim(head)
	if len(safeHead) != 0 {
		for _, forbidden := range []string{`"`, "'", "<", ">", `\`} {
			if index(safeHead, forbidden) >= 0 {
				safeHead = legacy.Text{}
				break
			}
		}
		if len(safeHead) != 0 {
			if ordinal(safeHead, "javascript:") || ordinal(safeHead, "data:") || starts(safeHead, "//") {
				safeHead = legacy.Text{}
			} else if ordinal(safeHead, "http://") || ordinal(safeHead, "https://") {
				if !ordinal(safeHead, "http://qzapp.qlogo.cn/") {
					safeHead = legacy.Text{}
				}
			} else if index(safeHead, "..") >= 0 || !referenceHeadASCIIPath(safeHead) {
				safeHead = legacy.Text{}
			} else {
				safeHead = trimSlash(safeHead)
			}
		}
	}
	if len(safeHead) == 0 {
		return concatWAPGateText(safeStart, t("bbs/head/64.gif")), nil
	}
	if ordinal(safeHead, "http://qzapp.qlogo.cn/") {
		return safeHead, nil
	}
	if index(safeHead, "/") >= 0 {
		return concatWAPGateText(safeStart, trimSlash(safeHead)), nil
	}
	return concatWAPGateText(safeStart, t("bbs/head/"), safeHead), nil
}

// The source regex accepts ASCII path code units only; Trim removed terminal
// whitespace before its {1,160}$ check, so no trailing-newline exception remains.
func referenceHeadASCIIPath(value legacy.Text) bool {
	if len(value) < 1 || len(value) > 160 {
		return false
	}
	for _, unit := range value {
		if !(unit >= 'a' && unit <= 'z' || unit >= 'A' && unit <= 'Z' || unit >= '0' && unit <= '9' ||
			unit == '_' || unit == '.' || unit == '/' || unit == '-') {
			return false
		}
	}
	return true
}
