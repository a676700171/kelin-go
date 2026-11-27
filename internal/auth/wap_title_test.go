package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type wapTitleOracleCall struct {
	Name           string
	Source, Result legacy.Text
	Args           []legacy.Text
	Number         int
	Date           string
}
type wapTitleOracleCase struct {
	Source, Ver, SID, Result legacy.Text
	Profile                  int
	Failure                  string
	Dataset                  *WAPTitleDataset
	Exception                *string
	Calls                    []wapTitleOracleCall
}

var errWAPTitleBoundaryProbe = errors.New("original GetTitle observed callback failure")

func wapTitleException(err error) *string {
	if err == nil {
		return nil
	}
	name := "unclassified:" + err.Error()
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrLegacySubstring), errors.Is(err, ErrWAPCountStart):
		name = "System.ArgumentOutOfRangeException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, ErrWAPTitleIndex):
		name = "System.IndexOutOfRangeException"
	case errors.Is(err, ErrWAPTitleColumn):
		name = "System.ArgumentException"
	case errors.Is(err, errWAPTitleBoundaryProbe):
		name = "System.InvalidOperationException"
	}
	return &name
}

func TestOriginalWAPTitle(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_title.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "1990ECE619906503D0630084E62341B0190CCB577CC989A5C6775CBEF262FD35" {
		t.Fatal("original full GetTitle evidence changed")
	}
	var fixture struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []wapTitleOracleCase
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 3689 || fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("full GetTitle evidence incomplete", err)
	}
	for caseIndex, c := range fixture.Cases {
		position := 0
		consume := func(name string, source legacy.Text, args []legacy.Text) wapTitleOracleCall {
			t.Helper()
			if position >= len(c.Calls) {
				t.Fatalf("case %d %v: unobserved call %s", caseIndex, c.Source, name)
			}
			want := c.Calls[position]
			position++
			if want.Name != name || !reflect.DeepEqual(want.Source, source) || !reflect.DeepEqual(want.Args, args) {
				t.Fatalf("case %d %q call %d differs: %s/%s source %v/%v args %v/%v", caseIndex, c.Source.String(), position, name, want.Name, source, want.Source, args, want.Args)
			}
			return want
		}
		fail := func(name string) error {
			if c.Failure == name {
				return errWAPTitleBoundaryProbe
			}
			return nil
		}
		text := wapTitleLiteral
		w := &WAPWMLContext{}
		if c.Profile == 10 {
			w = nil
		}
		p := WAPTitleSteps{}
		p.IndexOf = func(source, search legacy.Text) (int, error) {
			call := consume("index", source, []legacy.Text{search})
			return call.Number, fail("index")
		}
		p.IndexOfFrom = func(source, search legacy.Text, start int) (int, error) {
			call := consume("from", source, []legacy.Text{search})
			if start != call.Number {
				t.Fatalf("case %d original IndexOf start differs", caseIndex)
			}
			n, err := strconv.Atoi(call.Date)
			if err != nil {
				t.Fatal(err)
			}
			return n, fail("from")
		}
		p.ObserveNumber = func(source legacy.Text, valid bool) error {
			call := consume("numeric", source, nil)
			if valid != (call.Number == 1) {
				t.Fatalf("case %d REAL numeric differs for %v", caseIndex, source)
			}
			return fail("numeric")
		}
		p.Query = func(sql legacy.Text) (*WAPTitleDataset, error) {
			consume("query", sql, nil)
			return c.Dataset, fail("query")
		}
		p.ObserveCell = func(row int, name string, value legacy.Text) error {
			call := consume("cell", nil, []legacy.Text{text(name)})
			if row != call.Number || !reflect.DeepEqual(value, call.Result) {
				t.Fatalf("case %d REAL dataset cell differs", caseIndex)
			}
			return fail("cell")
		}
		p.Special = func(name string, args []legacy.Text) (legacy.Text, error) {
			call := consume(name, nil, args)
			return call.Result, fail(name)
		}
		p.OnlineCount = func(selector, site legacy.Text) (legacy.Text, error) {
			call := consume("online", nil, []legacy.Text{selector, site})
			return call.Result, fail("online")
		}
		p.MobileOS = func(source legacy.Text) (legacy.Text, error) {
			call := consume("mobile", source, nil)
			return call.Result, fail("mobile")
		}
		p.Lower = func(source legacy.Text) (legacy.Text, error) {
			value, err := legacy.CLRLowerZhCN(source)
			if err != nil {
				return nil, err
			}
			call := consume("lower", source, nil)
			if !reflect.DeepEqual(value, call.Result) {
				t.Fatalf("case %d REAL captured CLR lowercase differs", caseIndex)
			}
			return value, fail("lower")
		}
		p.StartsWith = func(source, search legacy.Text) (bool, error) {
			call := consume("starts", source, []legacy.Text{search})
			return call.Number == 1, fail("starts")
		}
		p.ShowImage = func(value, size, module legacy.Text) (legacy.Text, error) {
			result, err := ShowWAPTitleImage(value, size, module, p.IndexOf, p.Lower)
			if err != nil {
				return nil, err
			}
			call := consume("image", value, []legacy.Text{size, module})
			if !reflect.DeepEqual(result, call.Result) {
				t.Fatalf("case %d REAL GetShowImg differs: %v/%v", caseIndex, result, call.Result)
			}
			return result, fail("image")
		}
		p.ParseDate = func(source legacy.Text) (time.Time, error) {
			if source.String() == "invalid" || len(source) == 0 {
				return time.Time{}, legacy.ErrCLRFormat
			}
			call := consume("parse", source, nil)
			date, err := time.ParseInLocation("2006-01-02T15:04:05.0000000", call.Date, legacy.Shanghai())
			if err != nil {
				t.Fatal("invalid observed DateTime", err)
			}
			return date, fail("parse")
		}
		p.FormatDate = func(format string, date time.Time) (legacy.Text, error) {
			call := consume("format", nil, []legacy.Text{text(format)})
			if date.Format("2006-01-02T15:04:05.0000000") != call.Date {
				t.Fatalf("case %d original date identity differs", caseIndex)
			}
			result, err := FormatWAPTitleDate(format, date)
			if err != nil {
				return nil, err
			}
			if !reflect.DeepEqual(result, call.Result) {
				t.Fatalf("case %d REAL title date format differs", caseIndex)
			}
			return result, fail("format")
		}
		p.Site = func(ctx *WAPWMLContext) (any, error) {
			if ctx != w {
				t.Fatal("original shared WML identity changed")
			}
			call := consume("site", nil, nil)
			if err := fail("site"); err != nil {
				return nil, err
			}
			if call.Number == 0 {
				return nil, nil
			}
			return "canonical-model", nil
		}
		p.UploadPath = func(model any) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			call := consume("path", nil, nil)
			return call.Result, fail("path")
		}
		p.Stars = func(re, score int64, yes, no, kind legacy.Text) (legacy.Text, error) {
			call := consume("stars", nil, []legacy.Text{text(strconv.FormatInt(re, 10)), text(strconv.FormatInt(score, 10)), yes, no, kind})
			return call.Result, fail("stars")
		}
		result, err := GetWAPTitle(WAPTitleInput{Definition: c.Source, Ver: c.Ver, Lang: text("0"), UserID: text("123"), SiteID: text("1000"), ClassID: text("7"), HTTPStart: text("http://site.test/"), SID: c.SID, WML: w}, p)
		if position != len(c.Calls) || !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(wapTitleException(err), c.Exception) {
			t.Fatalf("case %d %q profile%d failure%s: original full GetTitle differs, calls %d/%d result %v/%v exception %v/%v", caseIndex, c.Source.String(), c.Profile, c.Failure, position, len(c.Calls), result, c.Result, wapTitleException(err), c.Exception)
		}
	}
}

func TestWAPTitlePendingAndPanicNotDisguised(t *testing.T) {
	text := wapTitleLiteral
	index := func(source, search legacy.Text) (int, error) {
		for i := 0; i+len(search) <= len(source); i++ {
			if reflect.DeepEqual(source[i:i+len(search)], search) {
				return i, nil
			}
		}
		return -1, nil
	}
	base := WAPTitleSteps{IndexOf: index, IndexOfFrom: IndexWAPTitleEqualsASCII}
	if _, err := GetWAPTitle(WAPTitleInput{Definition: text("bbs=7_3_1_0_0")}, base); !errors.Is(err, ErrWAPTitlePending) {
		t.Fatal("missing DAL became successful empty content", err)
	}
	base.Query = func(legacy.Text) (*WAPTitleDataset, error) {
		return &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"userid": text("1000"), "book_classid": text("7"), "id": text("10"), "book_title": text("Title")}}}}, nil
	}
	if _, err := GetWAPTitle(WAPTitleInput{Definition: text("bbs=7_3_1_0_0")}, base); !errors.Is(err, ErrWAPTitlePending) {
		t.Fatal("missing image became successful blank content", err)
	}
	base.ShowImage = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { panic("programming failure") }
	func() {
		defer func() {
			if recover() != "programming failure" {
				t.Fatal("programming panic was caught as original content failure")
			}
		}()
		_, _ = GetWAPTitle(WAPTitleInput{Definition: text("bbs=7_3_1_0_0")}, base)
	}()
	for _, format := range []string{"{0:yyy-MM-dd}", "{0:yyyy-MM-dd}", "{0:MM-dd}"} {
		value, err := FormatWAPTitleDate(format, time.Date(1, 2, 3, 0, 0, 0, 0, legacy.Shanghai()))
		want := map[string]string{"{0:yyy-MM-dd}": "001-02-03", "{0:yyyy-MM-dd}": "0001-02-03", "{0:MM-dd}": "02-03"}[format]
		if err != nil || value.String() != want {
			t.Fatal("literal title year format differs", value, err)
		}
	}
}

func TestOriginalWAPTitleImage(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_title_image.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "A3F0EEBA20E599348E71BB11BE99477150E63B96945D8C5E88FA6919E5EE6D27" {
		t.Fatal("original direct GetShowImg evidence changed")
	}
	var fixture struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []struct {
			Source, Size, Module, Result legacy.Text
			Exception                    *string
			Calls                        []wapTitleOracleCall
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 704 || fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("direct native GetShowImg evidence incomplete", err)
	}
	for n, c := range fixture.Cases {
		position := 0
		consume := func(name string, source legacy.Text, args []legacy.Text) wapTitleOracleCall {
			t.Helper()
			if position >= len(c.Calls) {
				t.Fatalf("direct image %d: unexpected %s", n, name)
			}
			call := c.Calls[position]
			position++
			if call.Name != name || !reflect.DeepEqual(source, call.Source) || !reflect.DeepEqual(args, call.Args) {
				t.Fatalf("direct image %d: culture input/order differs", n)
			}
			return call
		}
		index := func(source, search legacy.Text) (int, error) {
			call := consume("index", source, []legacy.Text{search})
			return call.Number, nil
		}
		lower := func(source legacy.Text) (legacy.Text, error) {
			call := consume("lower", source, nil)
			value, err := legacy.CLRLowerZhCN(source)
			if err == nil && !reflect.DeepEqual(value, call.Result) {
				t.Fatalf("direct image %d: actual lowercase differs", n)
			}
			return value, err
		}
		result, err := ShowWAPTitleImage(c.Source, c.Size, c.Module, index, lower)
		if position != len(c.Calls) || !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(wapTitleException(err), c.Exception) {
			t.Fatalf("direct GetShowImg %d: result %v/%v error %v/%v calls %d/%d", n, result, c.Result, wapTitleException(err), c.Exception, position, len(c.Calls))
		}
	}
}
