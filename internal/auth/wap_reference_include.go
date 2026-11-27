package auth

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/dlclark/regexp2"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceIncludePending = errors.New("reference PageWap include dependency is pending")
var ErrWAPReferenceIncludeIndex = errors.New("reference PageWap include array index out of range")

const wapReferenceIncludePattern = `(\[include\])([\s\S]*?)(\[\/include\])`
const wapReferenceIncludeSectionPattern = `(\[include=([\s\S]*?)\])([\s\S]*?)(\[\/include\])`

// Keep these separate from the original UBB catalog and its ordinal contract.
var wapReferenceIncludeRegex = &WAPUBBRegex{regex: regexp.MustCompile(wapReferenceIncludePattern)}
var wapReferenceIncludeSectionRegex = &WAPUBBRegex{regex: regexp.MustCompile(wapReferenceIncludeSectionPattern)}

type WAPReferenceIncludeSteps struct {
	IndexOf      WAPCultureIndexOf
	WMLModel     func(*WAPWMLContext, string) (any, error)
	ClassText    func(any, string) (legacy.Text, error)
	ClassNumber  func(any, string) (int64, error)
	ClassDate    func(any, string) (time.Time, error)
	SiteText     func(any, string) (legacy.Text, error)
	FormatDate   func(string, time.Time) (legacy.Text, error)
	Int64Text    func(int64) (legacy.Text, error)
	Lookup       func(legacy.Text, legacy.Text, legacy.Text, int64) (legacy.Text, error)
	GenerateCode func(int) (legacy.Text, error)
	IsPending    func(error) bool
}

type referenceIncludeFailure struct{ err error }

func referenceIncludeMust[T any](value T, err error) T {
	if err != nil {
		panic(referenceIncludeFailure{err})
	}
	return value
}

func referenceIncludeNeed(ok bool, name string) {
	if !ok {
		panic(referenceIncludeFailure{fmt.Errorf("%w: %s", ErrWAPReferenceIncludePending, name)})
	}
}

func referenceIncludeRecover(result *legacy.Text, err *error) {
	if caught := recover(); caught != nil {
		if failure, ok := caught.(referenceIncludeFailure); ok {
			*result, *err = nil, failure.err
		} else {
			panic(caught)
		}
	}
}

type referenceIncludeRun struct {
	source, ver, site legacy.Text
	typeID            int64
	w                 *WAPWMLContext
	p                 WAPReferenceIncludeSteps
}

func (r *referenceIncludeRun) model(name string) any {
	if r.w == nil {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	if r.p.WMLModel != nil {
		return referenceIncludeMust(r.p.WMLModel(r.w, name))
	}
	if name == "classVo" {
		return r.w.Class
	}
	return r.w.Site
}

func (r *referenceIncludeRun) class(name string) any {
	model := r.model("classVo")
	if wapNullModelReference(model) {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	return model
}

func (r *referenceIncludeRun) classText(name string) legacy.Text {
	model := r.class(name)
	referenceIncludeNeed(r.p.ClassText != nil, "class."+name)
	return referenceIncludeMust(r.p.ClassText(model, name))
}

func (r *referenceIncludeRun) classDate() time.Time {
	model := r.class("creatdate")
	referenceIncludeNeed(r.p.ClassDate != nil, "class.creatdate")
	return referenceIncludeMust(r.p.ClassDate(model, "creatdate"))
}

func (r *referenceIncludeRun) siteText(name string) legacy.Text {
	model := r.model("siteVo")
	if wapNullModelReference(model) {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	referenceIncludeNeed(r.p.SiteText != nil, "site."+name)
	return referenceIncludeMust(r.p.SiteText(model, name))
}

func (r *referenceIncludeRun) index(source legacy.Text, needle string) int {
	if source == nil {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	referenceIncludeNeed(r.p.IndexOf != nil, "String.IndexOf")
	return referenceIncludeMust(r.p.IndexOf(source, legacy.TextFromString(needle)))
}

func (r *referenceIncludeRun) replace(needle string, value legacy.Text) {
	if r.source == nil {
		panic(referenceIncludeFailure{legacy.ErrCLRNullString})
	}
	r.source = replaceWAPMessageText(r.source, needle, value)
}

func (r *referenceIncludeRun) set(regex *WAPUBBRegex, value legacy.Text, count int32) {
	r.source = referenceIncludeMust(regex.Replace(r.source, value, count))
}

func (r *referenceIncludeRun) lookup(file legacy.Text) legacy.Text {
	referenceIncludeNeed(r.p.Lookup != nil, "GetTopDownCenterInclude")
	return referenceIncludeMust(r.p.Lookup(file, r.ver, r.site, r.typeID))
}

func (r *referenceIncludeRun) catch(body, fallback func()) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(referenceIncludeFailure)
			if !ok || errors.Is(failure.err, ErrWAPReferenceIncludePending) || errors.Is(failure.err, ErrWAPReferencePageModePending) || r.p.IsPending != nil && r.p.IsPending(failure.err) {
				panic(caught)
			}
			fallback()
		}
	}()
	body()
}

// FormatWAPReferenceIncludeDateZhCN preserves civil fields, not an instant
// converted to the host zone. Only the four source Gregorian formats apply.
func FormatWAPReferenceIncludeDateZhCN(format string, value time.Time) (legacy.Text, error) {
	if value.Year() < 1 || value.Year() > 9999 {
		return nil, legacy.ErrLegacyDateRange
	}
	var layout string
	switch format {
	case "yyyy-MM-dd HH:mm:ss":
		layout = "2006-01-02 15:04:05"
	case "MM-dd":
		layout = "01-02"
	case "yyyy-MM-dd":
		layout = "2006-01-02"
	case "MM-dd HH:mm":
		layout = "01-02 15:04"
	default:
		return nil, fmt.Errorf("%w: DateTime format %s", ErrWAPReferenceIncludePending, format)
	}
	return legacy.TextFromString(value.Format(layout)), nil
}

func (r *referenceIncludeRun) prepare() {
	x := legacy.TextFromString
	if !wapNullModelReference(r.model("classVo")) {
		r.replace("[classname]", r.classText("classname"))
		for _, field := range []struct{ name, tag, suffix string }{
			{"introduce", "[classtop]", "<!--ct-->"},
			{"sitedowntip", "[classdown]", "<!--cd-->"},
			{"siterowremark", "[classinsert]", ""},
			{"siteimg", "[classimageurl]", ""},
		} {
			if r.classText(field.name) != nil {
				value := r.classText(field.name)
				if field.suffix != "" {
					value = concatWAPGateText(value, x(field.suffix))
				}
				r.replace(field.tag, value)
			}
		}
		r.classDate() // Source reads the otherwise unused creatdate local first.
		format := r.p.FormatDate
		if format == nil {
			format = FormatWAPReferenceIncludeDateZhCN
		}
		for _, field := range []struct{ tag, format string }{
			{"[classtime]", "yyyy-MM-dd HH:mm:ss"}, {"[classtime1]", "MM-dd"},
			{"[classtime2]", "yyyy-MM-dd"}, {"[classtime3]", "MM-dd HH:mm"},
		} {
			r.replace(field.tag, referenceIncludeMust(format(field.format, r.classDate())))
		}
		model := r.class("hits")
		referenceIncludeNeed(r.p.ClassNumber != nil, "class.hits")
		number := referenceIncludeMust(r.p.ClassNumber(model, "hits"))
		toText := r.p.Int64Text
		if toText == nil {
			toText = legacy.FormatCLRMembershipInt64ZhCN
		}
		r.replace("[classclick]", referenceIncludeMust(toText(number)))
		if r.classText("adminusername") != nil {
			r.replace("[classadmin]", r.classText("adminusername"))
		}
	}
	if !wapNullModelReference(r.model("siteVo")) {
		for _, field := range []struct {
			tag   string
			index int
		}{{"[alltop]", 10}, {"[alldown]", 11}} {
			if r.siteText("Version") != nil && r.index(r.source, field.tag) > -1 {
				version := r.siteText("Version")
				if version == nil {
					panic(referenceIncludeFailure{legacy.ErrCLRNullString})
				}
				parts := splitUnits(version, '|')
				if field.index >= len(parts) {
					panic(referenceIncludeFailure{ErrWAPReferenceIncludeIndex})
				}
				r.replace(field.tag, parts[field.index])
			}
		}
	}
}

// Each UTF-16 unit is one regex character. Escaping only surrogate literals
// avoids Go's invalid-rune conversion without escaping source regex syntax.
func referenceIncludeRegexPattern(pattern legacy.Text) string {
	var out strings.Builder
	slashes := 0
	for _, unit := range pattern {
		if unit >= 0xd800 && unit <= 0xdfff {
			if slashes%2 == 0 {
				out.WriteByte('\\')
			}
			fmt.Fprintf(&out, `u%04X`, unit)
		} else {
			out.WriteRune(rune(unit))
		}
		if unit == '\\' {
			slashes++
		} else {
			slashes = 0
		}
	}
	return out.String()
}

func referenceIncludeSection(tag, source legacy.Text) (legacy.Text, bool, error) {
	x := legacy.TextFromString
	pattern := concatWAPGateText(x(`(\[`), tag, x(`\])([\s\S]*?)(\[\/`), tag, x(`\])`))
	compiledPattern, err := referenceIncludeCLRPattern(pattern)
	if err != nil {
		return nil, false, err
	}
	regex, err := regexp2.Compile(compiledPattern, regexp2.None)
	if err != nil {
		return nil, false, err
	}
	if source == nil {
		return nil, false, ErrWAPUBBRegexNull
	}
	units := make([]rune, len(source))
	for n, unit := range source {
		units[n] = rune(unit)
	}
	match, err := regex.FindRunesMatch(units)
	if err != nil || match == nil {
		return legacy.Text{}, false, err
	}
	group := match.GroupByNumber(2)
	if group == nil {
		return legacy.Text{}, true, nil
	}
	return concatWAPGateText(source[group.Index : group.Index+group.Length]), true, nil
}

// GetWAPReferenceInclude is source PageWap.GetIncludeStr. It deliberately does
// not recurse, HTML-escape replacements, or repair the second catch's regex.
func GetWAPReferenceInclude(source, ver, site legacy.Text, typeID int64, w *WAPWMLContext, p WAPReferenceIncludeSteps) (result legacy.Text, err error) {
	defer referenceIncludeRecover(&result, &err)
	r := referenceIncludeRun{source: source, ver: ver, site: site, typeID: typeID, w: w, p: p}
	r.prepare()
	if !textEqual(r.source, "") && r.index(r.source, "[/include]") > -1 {
		r.catch(func() {
			// Matches enumerate the initial string; Replace targets the current one.
			matches := referenceIncludeMust(wapReferenceIncludeRegex.Matches(r.source))
			for _, match := range matches {
				if !match.Success {
					break
				}
				r.set(wapReferenceIncludeRegex, r.lookup(match.Groups[2].Value), 1)
			}
		}, func() {
			r.set(wapReferenceIncludeRegex, legacy.TextFromString("{include\u683c\u5f0f\u9519\u8bef}"), -1)
		})
		r.catch(func() {
			matches := referenceIncludeMust(wapReferenceIncludeSectionRegex.Matches(r.source))
			for _, match := range matches {
				if !match.Success {
					break
				}
				tag := match.Groups[2].Value
				included := r.lookup(match.Groups[3].Value)
				var arguments []legacy.Text
				if r.index(tag, "_") > 0 {
					arguments = splitUnits(tag, '_')
					tag = arguments[0]
				}
				value := legacy.Text{}
				body, matched, sectionErr := referenceIncludeSection(tag, included)
				referenceIncludeMust(true, sectionErr)
				if matched {
					referenceIncludeNeed(p.GenerateCode != nil, "WapTool.GenerateCheckCodeNum")
					code := referenceIncludeMust(p.GenerateCode(8))
					value = replaceWAPMessageText(body, "{tid}", code)
					for n, argument := range arguments {
						value = replaceWAPMessageText(value, fmt.Sprintf("{t%d}", n), argument)
					}
				}
				r.set(wapReferenceIncludeSectionRegex, value, 1)
			}
		}, func() {
			// SOURCE uses regex, NOT regex2, even when include= caused the error.
			r.set(wapReferenceIncludeRegex, legacy.TextFromString("{include=\u683c\u5f0f\u9519\u8bef}"), -1)
		})
	}
	return r.source, nil
}
