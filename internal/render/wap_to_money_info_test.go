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
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type toMoneyInfoRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	SiteNull          bool        `json:"site_null"`
	SiteName          legacy.Text `json:"site_name"`
	Rules             []legacy.Text
	RuleReads         int `json:"rule_reads"`
	Web, Output       legacy.Text
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
	Events            []bookLockRenderEvent
	Ended             bool
}

func TestWAPToMoneyInfoRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_money_info_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "F4AF89555F36A689EFF216DBCB16ABAEFCBD1E23C5ABACBEF9D5AC26300A043F" {
		t.Fatal("closed money-rule archive changed", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	closeErr := r.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "77D0F613F02CE71980069C8D32EFF989453D8BF76C843E4E92423AA35E7A8587" {
		t.Fatal("closed money-rule receipt changed", err, closeErr)
	}
	var data struct {
		Manifest struct {
			Version, Cases     int
			Page, Encoding     string
			Framework, Culture string
			Template           string `json:"template_sha256"`
			Audit              struct {
				Original   bool `json:"original_fragments_unchanged"`
				Contiguous bool `json:"whole_contiguous_inline"`
				Unknown    int  `json:"unknown_calls"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
			}
		}
		Cases []toMoneyInfoRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "to-money-info" || m.Encoding != "UTF-8 BOM" || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" || m.Cases != 82 || len(data.Cases) != 82 || m.Template != "C8C8A71CE701CA1605D9EAB366DEC72D2DF8EA91678536F639369960257AF15B" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("money-rule original inline scope differs")
	}
	seen := map[string]bool{}
	for _, c := range data.Cases {
		if seen[c.Name] {
			t.Fatal("duplicate native money-rule case", c.Name)
		}
		seen[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			f, common, chrome := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{
				Input: c.Input, Web: c.Web, WMLNull: c.WMLNull, FailureStage: c.FailureStage, FailureOccurrence: c.FailureOccurrence,
			})
			s := &auth.WAPToMoneyInfoState{WAPLoadBodyState: common.WAPLoadBodyState, INFO: c.Input["INFO"], ERROR: c.Input["ERROR"], BackURL: c.Input["backurl"]}
			s.Site = &struct{}{}
			if c.SiteNull {
				s.Site = nil
			}
			counts, reads := map[string]int{}, 0
			record := func(stage string, values ...legacy.Text) error {
				f.events = append(f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
				counts[stage]++
				if stage == c.FailureStage && counts[stage] == c.FailureOccurrence {
					return &WAPPersonalRenderError{"System.InvalidOperationException"}
				}
				return nil
			}
			x := legacy.TextFromString
			p := WAPToMoneyInfoRenderSteps{WAPMobileAdminRenderSteps: chrome.WAPMobileAdminRenderSteps, URLEncode: chrome.URLEncode,
				SiteText: func(model any, field string) (legacy.Text, error) {
					if model != s.Site {
						t.Fatal("site receiver changed")
					}
					if model == nil {
						return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
					}
					value := c.SiteName
					if field == "moneyregular" {
						if reads >= len(c.Rules) {
							t.Fatal("extra moneyregular read")
						}
						value = c.Rules[reads]
						reads++
					} else if field != "sitemoneyname" {
						t.Fatal("extra site getter", field)
					}
					return value, record("site-text", x(field), value)
				},
				Regular: func(value legacy.Text, key int32) (int64, error) {
					if key < 0 || key >= 5 {
						t.Fatal("extra rule index", key)
					}
					return []int64{-1 << 63, -1, 0, 1<<63 - 1, 17}[key], record("regular", value, x(strconv.Itoa(int(key))))
				},
			}
			ended, err := RenderWAPToMoneyInfo(s, p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal("unexpected non-standalone error", err)
				}
				kind = typed.Kind
			}
			if kind != c.Exception || ended != c.Ended || reads != c.RuleReads || !slices.Equal(f.output, c.Output) || !reflect.DeepEqual(f.events, c.Events) {
				t.Fatalf("money-rule full template mismatch: ended=%v/%v error=%q/%q reads=%d/%d output=%q/%q events=%v/%v", ended, c.Ended, kind, c.Exception, reads, c.RuleReads, f.output.String(), c.Output.String(), f.events, c.Events)
			}
		})
	}
}
