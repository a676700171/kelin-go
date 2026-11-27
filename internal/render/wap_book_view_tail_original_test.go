package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type viewTailRenderOriginalInput struct {
	Builder, Web, Ad, Down, Error, VS, Footer, SiteID, ClassID, LPage, SID, SType legacy.Text
	HTTPStart                                                                     legacy.Text `json:"http_start"`
	Fail                                                                          string
	AdNull                                                                        bool `json:"ad_null"`
	BuilderNull                                                                   bool `json:"builder_null"`
	ConvertNull                                                                   bool `json:"convert_null"`
	WebIndex                                                                      int  `json:"web_index"`
}

type viewTailRenderOriginalEvent struct {
	Stage   string
	Value   legacy.Text
	WMLNull bool `json:"wml_null"`
}

type viewTailRenderOriginalCase struct {
	Name        string
	WML         bool
	Input       viewTailRenderOriginalInput
	Exception   *string
	Body        legacy.Text `json:"body_utf16"`
	Output      legacy.Text `json:"output_utf16"`
	Events      []viewTailRenderOriginalEvent
	Ended       bool
	SameBuilder bool `json:"same_builder"`
	SameAd      bool `json:"same_ad"`
}

func loadViewTailRenderOriginal(t *testing.T) []viewTailRenderOriginalCase {
	t.Helper()
	compressed, err := os.ReadFile("testdata/csharp_wap_bbs_view_tail_render_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C607C7C020D155AE957770AEF028F188B13741FEEC736006336CBF8196CF84F5" {
		t.Fatal("original tail evidence changed")
	}
	var fixture struct {
		Version  int
		Template string `json:"template_sha256"`
		Count    int    `json:"case_count"`
		Shape    struct {
			Verbatim   bool        `json:"verbatim_source"`
			WMLStart   int         `json:"wml_start"`
			WMLEnd     int         `json:"wml_end"`
			HTMLStart  int         `json:"html_start"`
			HTMLEnd    int         `json:"html_end"`
			Common     int         `json:"common_line"`
			Literal    legacy.Text `json:"literal_utf16"`
			Boundaries []json.RawMessage
		}
		Cases []viewTailRenderOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Count != 47 || len(fixture.Cases) != 47 || fixture.Template != "C19AEB01176B5D65864411CC3B6B651AA98CFC704C36E646DF4382364BD39893" || !fixture.Shape.Verbatim || fixture.Shape.WMLStart != 271 || fixture.Shape.WMLEnd != 292 || fixture.Shape.HTMLStart != 586 || fixture.Shape.HTMLEnd != 621 || fixture.Shape.Common != 625 || !reflect.DeepEqual(fixture.Shape.Literal, legacy.Text{13, 10}) || len(fixture.Shape.Boundaries) != 7 {
		t.Fatal("tail ASPX/callback/literal boundary changed")
	}
	return fixture.Cases
}

type viewTailRenderProbeError struct{ Kind string }

func (e *viewTailRenderProbeError) Error() string   { return e.Kind }
func (e *viewTailRenderProbeError) CLRType() string { return e.Kind }

func TestWAPBookViewTailOriginalASPXAndLazyLifecycle(t *testing.T) {
	for _, c := range loadViewTailRenderOriginal(t) {
		t.Run(c.Name, func(t *testing.T) {
			in := c.Input
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.WML = nil
			s.SiteID, s.ClassID, s.LPage, s.SID, s.HTTPStart, s.STypeLink, s.DownLink, s.ERROR = in.SiteID, in.ClassID, in.LPage, in.SID, in.HTTPStart, in.SType, in.Down, in.Error
			if !in.BuilderNull {
				body := append(legacy.Text{}, in.Builder...)
				s.HTML = &body
			}
			if !in.AdNull {
				s.Ad = &auth.WAPAdShowModel{ThreeShowDown: in.Ad}
			}
			output := legacy.TextFromString("response-prefix:")
			events := []viewTailRenderOriginalEvent{}
			record := func(stage string, value legacy.Text, wml *auth.WAPWMLContext) error {
				events = append(events, viewTailRenderOriginalEvent{Stage: stage, Value: value, WMLNull: wml == nil})
				if in.Fail == stage {
					return &viewTailRenderProbeError{"System.InvalidOperationException"}
				}
				return nil
			}
			writes := 0
			p := WAPBookViewTailRenderSteps{Web: in.Web}
			indexCalls := 0
			p.IndexOf = func(source, needle legacy.Text) (int, error) {
				indexCalls++
				if !reflect.DeepEqual(source, in.Builder) || needle.String() != "<div class=\"subtitle\">" {
					t.Fatal("lazy IndexOf original argument changed")
				}
				return in.WebIndex, nil
			}
			p.GetVS = func(wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := record("vs", nil, wml); err != nil {
					return nil, err
				}
				return in.VS, nil
			}
			p.Convert = func(source legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := record("convert", source, wml); err != nil {
					return nil, err
				}
				if in.ConvertNull {
					return nil, nil
				}
				return append(append(legacy.TextFromString("C["), source...), uint16(']')), nil
			}
			p.Down = func(wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := record("down", nil, wml); err != nil {
					return nil, err
				}
				return in.Footer, nil
			}
			p.Write = func(value legacy.Text) error {
				writes++
				if err := record("write"+strconv.Itoa(writes), value, nil); err != nil {
					return err
				}
				output = append(output, value...)
				return nil
			}
			p.Clear = func() error {
				if err := record("clear", nil, nil); err != nil {
					return err
				}
				output = legacy.Text{}
				return nil
			}
			p.End = func() error {
				if err := record("end", nil, nil); err != nil {
					return err
				}
				return &viewTailRenderProbeError{"OriginalTailProbe+EndBoundary"}
			}
			builder, advert := s.HTML, s.Ad
			ended, err := AppendWAPBookViewTail(s, c.WML, p)
			var gotType, wantType string
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal("non-CLR tail render error", err)
				}
				gotType = clr.CLRType()
			}
			if c.Exception != nil {
				wantType = *c.Exception
			}
			var body legacy.Text
			if s.HTML != nil {
				body = *s.HTML
			}
			endReached := len(c.Events) > 0 && c.Events[len(c.Events)-1].Stage == "end"
			webSearch := !c.WML && (in.Web == nil || len(in.Web) > 0) && !in.BuilderNull
			if gotType != wantType || !reflect.DeepEqual(body, c.Body) || !reflect.DeepEqual(output, c.Output) || !reflect.DeepEqual(events, c.Events) || ended != endReached || (indexCalls == 1) != webSearch || (s.HTML == builder) != c.SameBuilder || (s.Ad == advert) != c.SameAd {
				t.Fatalf("original tail differs: type=%s want=%s body=%v output=%v events=%v ended=%v index=%d", gotType, wantType, reflect.DeepEqual(body, c.Body), reflect.DeepEqual(output, c.Output), reflect.DeepEqual(events, c.Events), ended, indexCalls)
			}
		})
	}
}

func TestWAPBookViewTailOriginalSubtitleCulture(t *testing.T) {
	cases := loadViewTailRenderOriginal(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("explicit private original NLS resource required; no ordinal fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.WML || c.Input.BuilderNull || c.Input.Web != nil && len(c.Input.Web) == 0 {
			continue
		}
		index, err := engine.IndexOf(c.Input.Builder, legacy.TextFromString("<div class=\"subtitle\">"))
		if err != nil || index != c.Input.WebIndex {
			t.Fatal("original subtitle CurrentCulture IndexOf differs", c.Name, index, c.Input.WebIndex, err)
		}
	}
}
