package render

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type referenceActivityRenderFixture struct {
	state   *auth.WAPReferenceActivityState
	steps   WAPReferenceActivityRenderSteps
	output  legacy.Text
	writes  []legacy.Text
	events  []string
	title   legacy.Text
	body    legacy.Text
	dates   int
	vsCalls int
}

func newReferenceActivityRenderFixture(t *testing.T) *referenceActivityRenderFixture {
	t.Helper()
	x := legacy.TextFromString
	s := auth.NewWAPReferenceActivityState(x("source-instance"))
	s.SiteID, s.ClassID, s.ToUserID = x("1000"), x("9"), x("42")
	s.HTTPStart, s.SID, s.Ver, s.Lang = x("https://fixture/"), x("session"), x("4"), x("0")
	s.Action, s.ERROR, s.LinkURL = x("my"), x("ERROR"), x("<PAGE/>")
	s.Class = &auth.WAPClassModel{Position: x("left")}
	s.WML = &auth.WAPWMLContext{}
	f := &referenceActivityRenderFixture{state: s}
	f.steps = WAPReferenceActivityRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			Top: func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.events = append(f.events, "Top")
				f.title = slices.Clone(title)
				if wml != s.WML {
					t.Fatal("Top WML owner changed")
				}
				return x("<TOP/>"), nil
			},
			Down: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.events = append(f.events, "Down")
				if wml != s.WML {
					t.Fatal("Down WML owner changed")
				}
				return x("<DOWN/>"), nil
			},
			Convert: func(body legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.events = append(f.events, "Convert")
				f.body = slices.Clone(body)
				if wml != s.WML {
					t.Fatal("Convert WML owner changed")
				}
				return body, nil
			},
			Write: func(value legacy.Text) error {
				f.events = append(f.events, "Write")
				f.writes = append(f.writes, slices.Clone(value))
				f.output = append(f.output, value...)
				return nil
			},
			GetLang: func(legacy.Text) (legacy.Text, error) { t.Fatal("source has no GetLang"); return nil, nil },
			WEB:     func(legacy.Text) (legacy.Text, error) { t.Fatal("source has no WEB"); return nil, nil },
			Clear:   func() error { t.Fatal("source has no Clear"); return nil },
			End:     func() error { t.Fatal("source has no End"); return nil },
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			f.events = append(f.events, "GetVS")
			f.vsCalls++
			if wml != s.WML {
				t.Fatal("GetVS WML owner changed")
			}
			return x("<VS/>"), nil
		},
		DateText: func(date legacy.CLRDateTimeValue, lang legacy.Text, mode int32) (legacy.Text, error) {
			f.events = append(f.events, "Date")
			f.dates++
			if date.Ticks != int64(f.dates) || !slices.Equal(lang, s.Lang) || mode != 1 {
				t.Fatal("date args changed", date, lang, mode)
			}
			return x(fmt.Sprintf("D%d", f.dates)), nil
		},
	}
	return f
}

func referenceActivityRenderRows() []*auth.WAPReferenceActivityItem {
	x := legacy.TextFromString
	return []*auth.WAPReferenceActivityItem{
		{OperUserID: 17, OperNickname: x("nick<b>&"), LogInfo: x("raw<em>[sid]</em>&"), OperTime: legacy.CLRDateTimeValue{Ticks: 1}},
		{OperUserID: 18, OperNickname: x("other"), LogInfo: x("second[sid][sid]"), OperTime: legacy.CLRDateTimeValue{Ticks: 2}},
	}
}

func runReferenceActivityRender(t *testing.T, f *referenceActivityRenderFixture) {
	t.Helper()
	ended, err := RenderWAPReferenceActivity(f.state, f.steps)
	if ended || err != nil {
		t.Fatal("unexpected terminal/error", ended, err)
	}
}

func TestWAPReferenceActivityRenderOriginalBodies(t *testing.T) {
	x := legacy.TextFromString
	for _, version := range []string{"1", "4"} {
		for _, action := range []string{"my", "friends"} {
			t.Run(version+"/"+action, func(t *testing.T) {
				f := newReferenceActivityRenderFixture(t)
				f.state.Ver, f.state.Action, f.state.List = x(version), x(action), referenceActivityRenderRows()
				f.state.Index, f.state.KK = 100, 3
				runReferenceActivityRender(t, f)
				friendLink := `<a href="https://fixture/bbs/book_list_log.aspx?action=friends&amp;siteid=1000&amp;classid=0&amp;touserid=42">` + "\u597d\u53cb\u52a8\u6001</a>"
				myLink := `<a href="https://fixture/bbs/book_list_log.aspx?action=my&amp;siteid=1000&amp;classid=0&amp;touserid=42">TA` + "\u52a8\u6001</a>"
				tabs := friendLink + ".TA\u52a8\u6001"
				prefix1, prefix2 := "*", "*"
				if action == "friends" {
					tabs = "\u597d\u53cb\u52a8\u6001." + myLink
					prefix1 = `<a href="https://fixture/bbs/userinfo.aspx?siteid=1000&amp;touserid=17">nick<b>&</a>` + "\u4e8e"
					prefix2 = `<a href="https://fixture/bbs/userinfo.aspx?siteid=1000&amp;touserid=18">other</a>` + "\u4e8e"
				}
				rows1 := prefix1 + "D1\u524draw<em>session</em>&"
				rows2 := prefix2 + "D2\u524dsecondsessionsession"
				back := `<a href="https://fixture/bbs/userinfo.aspx?siteid=1000&amp;touserid=42">` + "\u8fd4\u56de\u4e0a\u7ea7</a> "
				home := `<a href="https://fixture/wapindex.aspx?siteid=1000&amp;classid=0">` + "\u8fd4\u56de\u9996\u9875</a>"
				want := `<div class="subtitle">` + tabs + `</div><div class="line1">` + rows1 + `</div><div class="line2">` + rows2 + `</div><PAGE/><div class="btBox"><div class="bt2">` + back + home + `</div></div>`
				if version == "1" {
					want = `<p align="left">` + tabs + "<br/>" + rows1 + "<br/>" + rows2 + "<br/><PAGE/>" + back + home + "<VS/></p>"
				}
				if f.body.String() != want || f.output.String() != "<TOP/>ERROR"+want+"<DOWN/>\r\n" {
					t.Fatalf("body/output differ\nbody: %q\nwant: %q\nout: %q", f.body.String(), want, f.output.String())
				}
				if f.title.String() != "TA\u6700\u8fd1\u52a8\u6001" || f.state.Index != 106 || f.state.KK != 3 || f.dates != 2 || f.vsCalls != map[bool]int{true: 1, false: 0}[version == "1"] {
					t.Fatal("source state/getters changed", f.title.String(), f.state.Index, f.state.KK, f.dates, f.vsCalls)
				}
				if len(f.writes) != 5 || f.writes[1].String() != "ERROR" || f.writes[4].String() != "\r\n" {
					t.Fatal("Response write boundaries changed", f.writes)
				}
			})
		}
	}
}

func TestWAPReferenceActivityRenderNullVersusEmpty(t *testing.T) {
	for _, version := range []string{"1", "4"} {
		for _, nullList := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/null=%t", version, nullList), func(t *testing.T) {
				f := newReferenceActivityRenderFixture(t)
				f.state.Ver = legacy.TextFromString(version)
				if !nullList {
					f.state.List = []*auth.WAPReferenceActivityItem{}
				}
				runReferenceActivityRender(t, f)
				if strings.Contains(f.body.String(), "\u6682\u65e0\u52a8\u6001\uff01") != nullList || f.dates != 0 || f.state.Index != 0 {
					t.Fatal("null-list branch changed", f.body.String())
				}
			})
		}
	}
}

func TestWAPReferenceActivityRenderClassAndVersion(t *testing.T) {
	for _, version := range []legacy.Text{nil, legacy.TextFromString("2"), legacy.TextFromString("1")} {
		f := newReferenceActivityRenderFixture(t)
		f.state.Ver, f.state.Class = version, nil
		_, err := RenderWAPReferenceActivity(f.state, f.steps)
		if version.String() == "1" {
			var native *WAPReferenceActivityRenderError
			if !errors.As(err, &native) || native.Kind != "System.NullReferenceException" || f.output.String() != "<TOP/>" {
				t.Fatal(err, f.output.String())
			}
		} else if err != nil || f.vsCalls != 0 {
			t.Fatal("HTML must not read Class/GetVS", err, f.vsCalls)
		}
	}
	f := newReferenceActivityRenderFixture(t)
	f.state.Ver = legacy.TextFromString("1")
	calls := 0
	f.steps.ClassText = func(class *auth.WAPClassModel, name string) (legacy.Text, error) {
		calls++
		if class != f.state.Class || name != "position" {
			t.Fatal(class, name)
		}
		return legacy.TextFromString(`raw"&`), nil
	}
	runReferenceActivityRender(t, f)
	if calls != 1 || !strings.HasPrefix(f.body.String(), `<p align="raw"&">`) {
		t.Fatal(calls, f.body.String())
	}
}

func TestWAPReferenceActivityRenderUTF16SID(t *testing.T) {
	f := newReferenceActivityRenderFixture(t)
	slot := legacy.TextFromString("[sid]")
	raw := append(legacy.Text{0xd801, '<'}, slot...)
	raw = append(raw, 0xdc00)
	raw = append(raw, slot...)
	f.state.SID = legacy.Text{0xd800, '&'}
	f.state.List = []*auth.WAPReferenceActivityItem{{OperTime: legacy.CLRDateTimeValue{Ticks: 1}, LogInfo: raw}}
	runReferenceActivityRender(t, f)
	want := legacy.Text{0xd801, '<', 0xd800, '&', 0xdc00, 0xd800, '&'}
	contains := false
	for i := 0; i+len(want) <= len(f.body); i++ {
		if slices.Equal(f.body[i:i+len(want)], want) {
			contains = true
			break
		}
	}
	if !contains || !slices.Equal(f.state.List[0].LogInfo, raw) {
		t.Fatal("UTF16 replacement changed raw units/source", f.body)
	}
	f = newReferenceActivityRenderFixture(t)
	f.state.SID, f.state.List = nil, referenceActivityRenderRows()[:1]
	runReferenceActivityRender(t, f)
	if !strings.Contains(f.body.String(), "raw<em></em>&") {
		t.Fatal("null replacement must be empty", f.body.String())
	}
}

func TestWAPReferenceActivityRenderNullRowsAndLogs(t *testing.T) {
	for _, action := range []string{"my", "friends"} {
		f := newReferenceActivityRenderFixture(t)
		f.state.Action, f.state.List = legacy.TextFromString(action), []*auth.WAPReferenceActivityItem{nil}
		f.state.Index, f.state.KK = math.MaxInt64, 1
		_, err := RenderWAPReferenceActivity(f.state, f.steps)
		var native *WAPReferenceActivityRenderError
		if !errors.As(err, &native) || native.Kind != "System.NullReferenceException" || f.state.Index != math.MinInt64 || f.dates != 0 || f.output.String() != "<TOP/>" {
			t.Fatal(err, f.state.Index, f.output.String())
		}
		ending := `<div class="line1">`
		if action == "my" {
			ending += "*"
		}
		if !strings.HasSuffix(f.state.StrHTML.String(), ending) {
			t.Fatal("row failure must preserve prior append", f.state.StrHTML.String())
		}
	}
	f := newReferenceActivityRenderFixture(t)
	f.state.List = referenceActivityRenderRows()[:1]
	f.state.List[0].LogInfo = nil
	_, err := RenderWAPReferenceActivity(f.state, f.steps)
	var native *WAPReferenceActivityRenderError
	if !errors.As(err, &native) || f.dates != 1 || !strings.HasSuffix(f.state.StrHTML.String(), `<div class="line1">*`) || f.output.String() != "<TOP/>" {
		t.Fatal("date must evaluate before null Replace", err, f.dates, f.state.StrHTML.String())
	}
}

func TestWAPReferenceActivityRenderCallbackFailures(t *testing.T) {
	sentinel := errors.New("activity callback failed")
	for _, stage := range []string{"Top", "ClassText", "Date", "GetVS", "ErrorWrite", "Convert", "Down"} {
		t.Run(stage, func(t *testing.T) {
			f := newReferenceActivityRenderFixture(t)
			f.state.Ver, f.state.List = legacy.TextFromString("1"), referenceActivityRenderRows()[:1]
			switch stage {
			case "Top":
				f.steps.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			case "ClassText":
				f.steps.ClassText = func(*auth.WAPClassModel, string) (legacy.Text, error) { return nil, sentinel }
			case "Date":
				f.steps.DateText = func(legacy.CLRDateTimeValue, legacy.Text, int32) (legacy.Text, error) { return nil, sentinel }
			case "GetVS":
				f.steps.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			case "ErrorWrite":
				original := f.steps.Write
				f.steps.Write = func(v legacy.Text) error {
					if v.String() == "ERROR" {
						return sentinel
					}
					return original(v)
				}
			case "Convert":
				f.steps.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			case "Down":
				f.steps.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			}
			ended, err := RenderWAPReferenceActivity(f.state, f.steps)
			if ended || !errors.Is(err, sentinel) {
				t.Fatal(ended, err)
			}
			if strings.Contains(f.output.String(), "<DOWN/>") || strings.HasSuffix(f.output.String(), "\r\n") {
				t.Fatal("failure must stop remaining writes", f.output.String())
			}
			if stage == "Top" && (len(f.output) != 0 || len(f.state.StrHTML) != 0) {
				t.Fatal("Top failure must precede builder")
			}
			if stage == "ClassText" && (f.output.String() != "<TOP/>" || len(f.state.StrHTML) != 0) {
				t.Fatal("class failure must follow Top only")
			}
			if stage == "Date" && (f.state.Index != 1 || !strings.HasSuffix(f.state.StrHTML.String(), "<br/>*")) {
				t.Fatal("date failure state", f.state.StrHTML.String())
			}
			if stage == "GetVS" || stage == "ErrorWrite" {
				if strings.HasSuffix(f.state.StrHTML.String(), "</p>") {
					t.Fatal("ERROR write must precede closing p")
				}
			}
			if stage == "Convert" && (f.output.String() != "<TOP/>ERROR" || !strings.HasSuffix(f.state.StrHTML.String(), "</p>")) {
				t.Fatal("convert failure lost ERROR/body state", f.output.String())
			}
			if stage == "Down" && len(f.writes) != 3 {
				t.Fatal("Down failure must follow converted body", f.writes)
			}
		})
	}
}

func TestWAPReferenceActivityRenderResponseOrdering(t *testing.T) {
	f := newReferenceActivityRenderFixture(t)
	f.state.Ver = legacy.TextFromString("1")
	originalWrite := f.steps.Write
	receivers := 0
	f.steps.Response = func() (func(legacy.Text) error, error) {
		receivers++
		f.events = append(f.events, fmt.Sprintf("Response%d", receivers))
		if receivers == 1 {
			f.state.Whos = legacy.TextFromString("LIVE")
			f.state.WML = &auth.WAPWMLContext{}
		}
		if receivers == 2 {
			f.state.ERROR = legacy.TextFromString("LIVE-ERROR")
			if strings.HasSuffix(f.state.StrHTML.String(), "</p>") {
				t.Fatal("p closed before ERROR receiver")
			}
		}
		if receivers == 3 && !strings.HasSuffix(f.state.StrHTML.String(), "</p>") {
			t.Fatal("Convert receiver acquired before closing p")
		}
		return originalWrite, nil
	}
	runReferenceActivityRender(t, f)
	if f.title.String() != "LIVE\u6700\u8fd1\u52a8\u6001" || f.writes[1].String() != "LIVE-ERROR" {
		t.Fatal("receiver must precede argument evaluation", f.title.String(), f.writes)
	}
	want := []string{"Response1", "Top", "Write", "GetVS", "Response2", "Write", "Response3", "Convert", "Write", "Response4", "Down", "Write", "Response5", "Write"}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal("Response/helper order", f.events, want)
	}
	f = newReferenceActivityRenderFixture(t)
	f.steps.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	_, err := RenderWAPReferenceActivity(f.state, f.steps)
	var native *WAPReferenceActivityRenderError
	if !errors.As(err, &native) || f.title.String() != "TA\u6700\u8fd1\u52a8\u6001" || len(f.output) != 0 {
		t.Fatal("null receiver must still evaluate Top", err, f.title.String())
	}
}

func TestWAPReferenceActivityRenderLiveListAfterDate(t *testing.T) {
	f := newReferenceActivityRenderFixture(t)
	f.state.List = referenceActivityRenderRows()[:1]
	f.steps.DateText = func(legacy.CLRDateTimeValue, legacy.Text, int32) (legacy.Text, error) {
		f.state.List = nil
		return legacy.TextFromString("date"), nil
	}
	_, err := RenderWAPReferenceActivity(f.state, f.steps)
	var native *WAPReferenceActivityRenderError
	if !errors.As(err, &native) || native.Kind != "System.NullReferenceException" || f.output.String() != "<TOP/>" {
		t.Fatal("LogInfo must reread current List after DateText", err, f.output.String())
	}
}

func TestWAPReferenceActivityRenderResponseAndWriteFailures(t *testing.T) {
	sentinel := errors.New("response failed")
	for _, test := range []struct {
		name                     string
		receiver, write, written int
	}{
		{"receiver-top", 1, 0, 0}, {"receiver-convert", 3, 0, 2},
		{"write-top", 0, 1, 0}, {"write-convert", 0, 3, 2}, {"write-down", 0, 4, 3}, {"write-literal", 0, 5, 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newReferenceActivityRenderFixture(t)
			responses, writes := 0, 0
			original := f.steps.Write
			writer := func(value legacy.Text) error {
				writes++
				if writes == test.write {
					return sentinel
				}
				return original(value)
			}
			f.steps.Response = func() (func(legacy.Text) error, error) {
				responses++
				if responses == test.receiver {
					return nil, sentinel
				}
				return writer, nil
			}
			ended, err := RenderWAPReferenceActivity(f.state, f.steps)
			if ended || !errors.Is(err, sentinel) || len(f.writes) != test.written || strings.HasSuffix(f.output.String(), "\r\n") {
				t.Fatal(ended, err, len(f.writes), f.output.String())
			}
			if test.receiver == 1 && (len(f.title) != 0 || len(f.state.StrHTML) != 0) {
				t.Fatal("receiver failure must precede Top argument")
			}
			if test.receiver == 3 && len(f.body) != 0 {
				t.Fatal("receiver failure must precede Convert argument")
			}
		})
	}
}

func TestWAPReferenceActivityRenderMissingBindings(t *testing.T) {
	for _, stage := range []string{"Top", "Write", "Convert", "Down", "DateText", "GetVS"} {
		t.Run(stage, func(t *testing.T) {
			f := newReferenceActivityRenderFixture(t)
			switch stage {
			case "Top":
				f.steps.Top = nil
			case "Write":
				f.steps.Write = nil
			case "Convert":
				f.steps.Convert = nil
			case "Down":
				f.steps.Down = nil
			case "DateText":
				f.steps.DateText = nil
				f.state.List = referenceActivityRenderRows()[:1]
			case "GetVS":
				f.steps.GetVS = nil
				f.state.Ver = legacy.TextFromString("1")
			}
			ended, err := RenderWAPReferenceActivity(f.state, f.steps)
			if ended || !errors.Is(err, auth.ErrWAPReferenceActivityPending) {
				t.Fatal(stage, ended, err)
			}
		})
	}
	_, err := RenderWAPReferenceActivity(nil, WAPReferenceActivityRenderSteps{})
	var native *WAPReferenceActivityRenderError
	if !errors.As(err, &native) || native.Kind != "System.NullReferenceException" {
		t.Fatal(err)
	}
}

func TestWAPReferenceActivityRenderSourceLiterals(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "new-activity-20261109", "book_list_log.aspx"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "9BA834B43FA50490EE230E4130FF6F1F40AA3243C10267C7E75769756CC7702A" {
		t.Fatal("saved ASPX bytes changed")
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	blocks := regexp.MustCompile(`(?s)<%.*?%>`).FindAllIndex(raw, -1)
	literals, start := []string{}, 0
	for _, block := range blocks {
		literals = append(literals, string(raw[start:block[0]]))
		start = block[1]
	}
	literals = append(literals, string(raw[start:]))
	if !reflect.DeepEqual(literals, wapReferenceActivityLiterals[:]) {
		t.Fatal("ASPX literal boundaries differ", literals, wapReferenceActivityLiterals)
	}
}
