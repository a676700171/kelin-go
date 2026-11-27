package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func referenceIncludeTestIndex(source, value legacy.Text) (int, error) {
	for n := 0; n+len(value) <= len(source); n++ {
		if slices.Equal(source[n:n+len(value)], value) {
			return n, nil
		}
	}
	return -1, nil
}

func TestWAPReferenceIncludePlainEnumerationAndReplacement(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name, source, a, b, want string
		files                    []string
	}{
		{"two", "x[include]a[/include][include]b[/include]y", "A", "B", "xABy", []string{"a", "b"}},
		{"frozen enumeration", "x[include]a[/include][include]b[/include]y", "[include]c[/include]", "B", "xB[include]b[/include]y", []string{"a", "b"}},
		{"dollar groups", "P[include]a[/include]Q", "$1/$2/$3/$&/$$/$0/${2}/$4", "", "P[include]/a/[/include]/[include]a[/include]/$/[include]a[/include]/a/$4Q", []string{"a"}},
		{"dollar context", "P[include]a[/include]Q", "$`:$':$_:$+", "", "PP:Q:P[include]a[/include]Q:[/include]Q", []string{"a"}},
		{"empty filename", "[include][/include]", "EMPTY", "", "EMPTY", []string{""}},
		{"case sensitive", "[INCLUDE]a[/include]", "A", "", "[INCLUDE]a[/include]", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var files []string
			p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex, Lookup: func(file, ver, site legacy.Text, typ int64) (legacy.Text, error) {
				if !slices.Equal(ver, x("v")) || !slices.Equal(site, x("s")) || typ != 7 {
					t.Fatal(ver, site, typ)
				}
				files = append(files, file.String())
				if file.String() == "b" {
					return x(c.b), nil
				}
				return x(c.a), nil
			}}
			got, err := GetWAPReferenceInclude(x(c.source), x("v"), x("s"), 7, &WAPWMLContext{}, p)
			if err != nil || !slices.Equal(got, x(c.want)) || !slices.Equal(files, c.files) {
				t.Fatal(got.String(), err, files)
			}
		})
	}
}

func TestWAPReferenceIncludeSectionsKeepArgumentsAndRandomCalls(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		tag, include, want string
		codes              int
	}{
		{"box_x__z", "[box]{tid}|{t0}|{t1}|{t2}|{t3}[/box]", "12345678|box|x||z", 1},
		{"box", "[box]no-id[/box]", "no-id", 1},
		{"box", "[other]no-match[/other]", "", 0},
		{"_box_x", "[_box_x]{t0}/{tid}[/_box_x]", "{t0}/12345678", 1},
		{"a.b", "[axb]body[/axb]", "body", 1},
		{"(foo)", "[foo]body[/foo]", "foo", 1},
		{"(?=a)a", "[a]body[/a]", "body", 1},
		{"(?<9>a)", "[a]body[/a]", "body", 1},
	} {
		t.Run(c.tag, func(t *testing.T) {
			codes, lookups := 0, 0
			p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex,
				Lookup: func(file, ver, site legacy.Text, typ int64) (legacy.Text, error) {
					lookups++
					if !slices.Equal(file, x("file")) {
						t.Fatal(file)
					}
					return x(c.include), nil
				}, GenerateCode: func(count int) (legacy.Text, error) {
					codes++
					if count != 8 {
						t.Fatal(count)
					}
					return x("12345678"), nil
				}}
			got, err := GetWAPReferenceInclude(x("[include="+c.tag+"]file[/include]"), nil, nil, 0, &WAPWMLContext{}, p)
			if err != nil || !slices.Equal(got, x(c.want)) || codes != c.codes || lookups != 1 {
				t.Fatal(got.String(), err, codes, lookups)
			}
		})
	}
}

func TestWAPReferenceIncludeCatchesKeepSourceRegexAndPartialOutput(t *testing.T) {
	x := legacy.TextFromString
	fault := errors.New("source lookup failure")
	p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex,
		Lookup: func(file, _, _ legacy.Text, _ int64) (legacy.Text, error) {
			switch file.String() {
			case "a":
				return x("done"), nil
			case "b":
				return nil, fault
			case "seed":
				return x("[include]new[/include]"), nil
			default:
				return x("[box]ok[/box]"), nil
			}
		}, GenerateCode: func(int) (legacy.Text, error) { return x("12345678"), nil }}
	for _, c := range []struct{ source, want string }{
		{"[include]a[/include][include]b[/include][include=box]c[/include]", "done{include\u683c\u5f0f\u9519\u8bef}ok"},
		{"[include=(]bad[/include]", "[include=(]bad[/include]"},
		{"[include]seed[/include][include=(]bad[/include]", "{include=\u683c\u5f0f\u9519\u8bef}[include=(]bad[/include]"},
	} {
		got, err := GetWAPReferenceInclude(x(c.source), nil, nil, 0, &WAPWMLContext{}, p)
		if err != nil || !slices.Equal(got, x(c.want)) {
			t.Fatal(got.String(), err, c.want)
		}
	}
	p.Lookup = func(legacy.Text, legacy.Text, legacy.Text, int64) (legacy.Text, error) { return nil, nil }
	got, err := GetWAPReferenceInclude(x("[include]null[/include]"), nil, nil, 0, &WAPWMLContext{}, p)
	if err != nil || !slices.Equal(got, x("{include\u683c\u5f0f\u9519\u8bef}")) {
		t.Fatal(got, err)
	}
}

func TestWAPReferenceIncludeNullPendingAndProgrammingPanic(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		source legacy.Text
		w      *WAPWMLContext
		want   error
	}{
		{x(""), nil, legacy.ErrCLRNullString}, {nil, &WAPWMLContext{}, legacy.ErrCLRNullString},
		{x("text"), &WAPWMLContext{}, ErrWAPReferenceIncludePending},
		{x(""), &WAPWMLContext{Class: (*WAPClassModel)(nil)}, nil},
	} {
		_, err := GetWAPReferenceInclude(c.source, nil, nil, 0, c.w, WAPReferenceIncludeSteps{})
		if !errors.Is(err, c.want) {
			t.Fatal(err, c.want)
		}
	}
	for _, fault := range []error{ErrWAPReferenceIncludePending, ErrWAPReferencePageModePending} {
		p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex, Lookup: func(legacy.Text, legacy.Text, legacy.Text, int64) (legacy.Text, error) { return nil, fault }}
		got, err := GetWAPReferenceInclude(x("[include]file[/include]"), nil, nil, 0, &WAPWMLContext{}, p)
		if got != nil || !errors.Is(err, fault) {
			t.Fatal(got, err)
		}
	}
	defer func() {
		if caught := recover(); caught != "programming panic" {
			t.Fatal(caught)
		}
	}()
	GetWAPReferenceInclude(x("[include]file[/include]"), nil, nil, 0, &WAPWMLContext{}, WAPReferenceIncludeSteps{
		IndexOf: referenceIncludeTestIndex, Lookup: func(legacy.Text, legacy.Text, legacy.Text, int64) (legacy.Text, error) { panic("programming panic") },
	})
}

func TestWAPReferenceIncludeClassAndSiteGetterOrder(t *testing.T) {
	x := legacy.TextFromString
	class, site := &WAPClassModel{}, &SiteInfo{}
	var calls []string
	fields := map[string]legacy.Text{"classname": x("name"), "introduce": x(""), "sitedowntip": x("down"), "siterowremark": nil, "siteimg": x("img"), "adminusername": x("admin")}
	dates := 0
	p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex,
		WMLModel: func(w *WAPWMLContext, name string) (any, error) {
			calls = append(calls, name)
			if name == "classVo" {
				return class, nil
			}
			return site, nil
		}, ClassText: func(model any, name string) (legacy.Text, error) {
			if model != class {
				t.Fatal(model)
			}
			calls = append(calls, name)
			return fields[name], nil
		}, ClassDate: func(any, string) (time.Time, error) {
			dates++
			calls = append(calls, "creatdate")
			return time.Date(2026, 1, dates, 2, 3, 4, 999999999, time.FixedZone("civil", -7*3600)), nil
		}, ClassNumber: func(any, string) (int64, error) {
			calls = append(calls, "hits")
			return -12, nil
		}, SiteText: func(any, string) (legacy.Text, error) {
			calls = append(calls, "Version")
			return x("0|1|2|3|4|5|6|7|8|9|top|tail"), nil
		}}
	got, err := GetWAPReferenceInclude(x("[classname]/[classtop]/[classdown]/[classinsert]/[classimageurl]/[classtime]/[classtime1]/[classtime2]/[classtime3]/[classclick]/[classadmin]/[alltop]/[alldown]"), nil, nil, 0, &WAPWMLContext{}, p)
	want := "name/<!--ct-->/down<!--cd-->/[classinsert]/img/2026-01-02 02:03:04/01-03/2026-01-04/01-05 02:03/-12/admin/top/tail"
	if err != nil || !slices.Equal(got, x(want)) || dates != 5 {
		t.Fatal(got.String(), err, dates)
	}
	wantFields := []string{"classname", "introduce", "introduce", "sitedowntip", "sitedowntip", "siterowremark", "siteimg", "siteimg", "creatdate", "creatdate", "creatdate", "creatdate", "creatdate", "hits", "adminusername", "adminusername", "Version", "Version", "Version", "Version"}
	var actualFields []string
	for _, call := range calls {
		if call != "classVo" && call != "siteVo" {
			actualFields = append(actualFields, call)
		}
	}
	if !slices.Equal(actualFields, wantFields) || calls[0] != "classVo" {
		t.Fatal(calls)
	}
}

func TestWAPReferenceIncludePreparationErrorsAreOutsideCatches(t *testing.T) {
	x := legacy.TextFromString
	calls := 0
	p := WAPReferenceIncludeSteps{IndexOf: referenceIncludeTestIndex,
		ClassText: func(any, string) (legacy.Text, error) { calls++; return nil, errors.New("classname getter") }}
	_, err := GetWAPReferenceInclude(nil, nil, nil, 0, &WAPWMLContext{Class: &WAPClassModel{}}, p)
	if err == nil || err.Error() != "classname getter" || calls != 1 {
		t.Fatal(err, calls)
	}
	p.SiteText = func(any, string) (legacy.Text, error) { return x("short"), nil }
	_, err = GetWAPReferenceInclude(x("[alltop][include]file[/include]"), nil, nil, 0, &WAPWMLContext{Site: &SiteInfo{}}, p)
	if !errors.Is(err, ErrWAPReferenceIncludeIndex) {
		t.Fatal(err)
	}
	_, err = GetWAPReferenceInclude(x("[include]file[/include]"), nil, nil, 0, &WAPWMLContext{Site: &SiteInfo{}}, p)
	if !errors.Is(err, ErrWAPReferenceIncludePending) {
		t.Fatal(err)
	}
}

func TestWAPReferenceIncludeDynamicUTF16AndCLRProperties(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		tag, source, want legacy.Text
		matched           bool
	}{
		{legacy.Text{'\\', 0xd800}, legacy.Text{'[', 0xd800, ']', 'O', 'K', '[', '/', 0xd800, ']'}, x("OK"), true},
		{x(`\p{IsBasicLatin}`), x("[a]OK[/a]"), x("OK"), true},
		{x(`\P{IsBasicLatin}`), x("[\u03b1]OK[/\u03b1]"), x("OK"), true},
		{x(`\p{IsHighSurrogates}`), legacy.Text{'[', 0xd800, ']', 'O', 'K', '[', '/', 0xd800, ']'}, x("OK"), true},
		{x(`\p{IsSpecials}`), legacy.Text{'[', 0xffff, ']', 'O', 'K', '[', '/', 0xffff, ']'}, x("OK"), true},
		{x(`(?<9>a)`), x("[a]body[/a]"), x("body"), true},
	} {
		got, matched, err := referenceIncludeSection(c.tag, c.source)
		if err != nil || matched != c.matched || !slices.Equal(got, c.want) {
			t.Fatal(c.tag, got, matched, err)
		}
	}
	for _, tag := range []string{`\x{61}`, `\pL`, `\p{Greek}`, `(?u)a`, `(?-u:a)`} {
		_, _, err := referenceIncludeSection(x(tag), x("[a]OK[/a]"))
		if !errors.Is(err, ErrWAPReferenceIncludeRegex) {
			t.Fatal(tag, err)
		}
	}
	for _, tag := range []string{`[\u0000-\p{IsBasicLatin}]`, `[\p{IsBasicLatin}-\uFFFF]`, `[\\-\p{IsGreek}]`, `[\\\\-\p{IsGreek}]`} {
		if _, _, err := referenceIncludeSection(x(tag), x("[a]OK[/a]")); !errors.Is(err, ErrWAPReferenceIncludeRegex) {
			t.Fatal("category was accepted as a range endpoint", tag, err)
		}
	}
	for _, tag := range []string{`[-\p{IsBasicLatin}]`, `[\p{IsBasicLatin}-]`, `[\p{IsBasicLatin}-[b]]`} {
		if got, matched, err := referenceIncludeSection(x(tag), x("[a]OK[/a]")); err != nil || !matched || !slices.Equal(got, x("OK")) {
			t.Fatal("valid class/subtraction was rejected", tag, got, matched, err)
		}
	}
	for _, tag := range []string{`[\-\p{IsGreek}]`, `[\\\-\p{IsGreek}]`} {
		if got, matched, err := referenceIncludeSection(x(tag), x("[\u03b1]OK[/\u03b1]")); err != nil || !matched || !slices.Equal(got, x("OK")) {
			t.Fatal("escaped hyphen was treated as a range", tag, got, matched, err)
		}
	}
	for _, pattern := range []string{`(?#\pL)`, `(?x)#\pL` + "\n" + `a`, `\\pL`, `(?x:#\x{61}` + "\n" + `a)`, `(?<u>a)`} {
		if _, err := referenceIncludeCLRPattern(x(pattern)); err != nil {
			t.Fatal(pattern, err)
		}
	}
	if len(wapReferenceIncludeBlocks) != 112 || len(wapReferenceIncludeCategories) != 40 || !slices.Equal(wapReferenceIncludeCategories["Cs"], []uint16{0xd800, 0xe000}) || strings.Contains(referenceIncludeRegexPattern(legacy.Text{'\\', 0xd800}), `\\u`) {
		t.Fatal("raw UTF-16/property witness contract changed")
	}
}
