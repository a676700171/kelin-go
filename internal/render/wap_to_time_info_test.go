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
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type toTimeInfoRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	SiteNull          bool        `json:"site_null"`
	LvlTimeImg        legacy.Text `json:"lvl_time_img"`
	CountResults      []int32     `json:"count_results"`
	RuleReads         int         `json:"rule_reads"`
	CountReads        int         `json:"count_reads"`
	Web, Output       legacy.Text
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
	Events            []bookLockRenderEvent
	Ended             bool
}

func TestWAPToTimeInfoRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_time_info_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "5FA5F92D272F7B2FAECCF61D032C23A6AFC0F8BBF06F7601E27BEE08188CEA67" {
		t.Fatal("closed time-rule archive changed", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	closeErr := r.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D8AB0B5536CCB38BA8695DFE6FE32807EA8810633EB4C04DF439411542B4E312" {
		t.Fatal("closed time-rule receipt changed", err, closeErr)
	}
	var data struct {
		Manifest struct {
			Version, Cases     int
			Page, Encoding     string
			Framework, Culture string
			Template           string `json:"template_sha256"`
			Audit              struct {
				Original     bool `json:"original_fragments_unchanged"`
				Contiguous   bool `json:"whole_contiguous_inline"`
				Unknown      int  `json:"unknown_calls"`
				Handlers     int
				HandlerTypes []string    `json:"handler_types"`
				Before       legacy.Text `json:"before_utf16"`
				After        legacy.Text `json:"after_utf16"`
			}
		}
		Cases []toTimeInfoRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "to-time-info" || m.Encoding != "UTF-8 BOM" || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" || m.Cases != 240 || len(data.Cases) != 240 || m.Template != "CC0DEF45A3C175AA49629B0A88B9FA606FA77648B6560C7F7E7AAA953F53E256" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 2 || !slices.Equal(m.Audit.HandlerTypes, []string{"System.Exception", "System.Exception"}) || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("time-rule original inline scope differs")
	}
	seen := map[string]bool{}
	for _, c := range data.Cases {
		if seen[c.Name] {
			t.Fatal("duplicate native time-rule case", c.Name)
		}
		seen[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			f, common, chrome := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{
				Input: c.Input, Web: c.Web, WMLNull: c.WMLNull, FailureStage: c.FailureStage, FailureOccurrence: c.FailureOccurrence,
			})
			s := &auth.WAPToTimeInfoState{WAPLoadBodyState: common.WAPLoadBodyState, INFO: c.Input["INFO"], ERROR: c.Input["ERROR"], BackURL: c.Input["backurl"]}
			s.Site = &struct{}{}
			if c.SiteNull {
				s.Site = nil
			}
			counts, reads, countReads := map[string]int{}, 0, 0
			record := func(stage string, values ...legacy.Text) error {
				f.events = append(f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
				counts[stage]++
				if stage == c.FailureStage && counts[stage] == c.FailureOccurrence {
					return &WAPPersonalRenderError{"System.InvalidOperationException"}
				}
				return nil
			}
			x := legacy.TextFromString
			p := WAPToTimeInfoRenderSteps{WAPMobileAdminRenderSteps: chrome.WAPMobileAdminRenderSteps, URLEncode: chrome.URLEncode,
				SiteText: func(model any, field string) (legacy.Text, error) {
					if model != s.Site || field != "lvlTimeImg" {
						t.Fatal("time-rule site receiver/getter changed", field)
					}
					if model == nil {
						return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
					}
					reads++
					return c.LvlTimeImg, record("site-text", x(field), c.LvlTimeImg)
				},
				CheckStrCount: func(value, separator legacy.Text) (int32, error) {
					if countReads >= len(c.CountResults) {
						t.Fatal("extra CheckStrCount invocation")
					}
					result := c.CountResults[countReads]
					countReads++
					return result, record("count", value, separator)
				},
			}
			// Convert and Format remain the production Framework-compatibility leaves.
			ended, err := RenderWAPToTimeInfo(s, p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal("unexpected non-standalone error", err)
				}
				kind = typed.Kind
			}
			if kind != c.Exception || ended != c.Ended || reads != c.RuleReads || countReads != c.CountReads || !slices.Equal(f.output, c.Output) || !reflect.DeepEqual(f.events, c.Events) {
				t.Fatalf("time-rule full template mismatch: ended=%v/%v error=%q/%q reads=%d/%d countReads=%d/%d output=%q/%q events=%v/%v", ended, c.Ended, kind, c.Exception, reads, c.RuleReads, countReads, c.CountReads, f.output.String(), c.Output.String(), f.events, c.Events)
			}
		})
	}
}

func TestWAPToTimeInfoRenderPendingIsNotConfigurationError(t *testing.T) {
	x := legacy.TextFromString
	for _, name := range []string{"missing-count", "culture", "site-adapter", "convert", "format"} {
		t.Run(name, func(t *testing.T) {
			f, common, chrome := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{Input: map[string]legacy.Text{"ver": x("1"), "http_start": x("/"), "siteid": x("1000")}})
			s := &auth.WAPToTimeInfoState{WAPLoadBodyState: common.WAPLoadBodyState}
			s.Site = &struct{}{}
			p := WAPToTimeInfoRenderSteps{
				WAPMobileAdminRenderSteps: chrome.WAPMobileAdminRenderSteps, URLEncode: chrome.URLEncode,
				SiteText:      func(any, string) (legacy.Text, error) { return x("0_a"), nil },
				CheckStrCount: func(legacy.Text, legacy.Text) (int32, error) { return 0, nil },
			}
			want := auth.ErrWAPToTimeInfoPending
			switch name {
			case "missing-count":
				p.CheckStrCount = nil
			case "culture":
				want = auth.ErrWAPStrCountPending
				p.CheckStrCount = func(legacy.Text, legacy.Text) (int32, error) { return 0, want }
			case "site-adapter":
				want = auth.ErrWAPLoadBodyPending
				p.SiteText = nil
			case "convert":
				want = auth.ErrWAPProfileOnlinePending
				p.ToInt32 = func(legacy.Text) (int32, error) { return 0, want }
			case "format":
				want = legacy.ErrCLRRuleFormatPending
				s.HTTPStart = x("/{0:0.00E+00}/")
			}
			ended, err := RenderWAPToTimeInfo(s, p)
			if ended || !errors.Is(err, want) {
				t.Fatalf("missing adapter became configuration result: %v %v", ended, err)
			}
			for _, event := range f.events {
				if event.Stage == "vs" || event.Stage == "url-encode" || event.Stage == "down" {
					t.Fatalf("pending branch continued: %v", f.events)
				}
			}
		})
	}
}
