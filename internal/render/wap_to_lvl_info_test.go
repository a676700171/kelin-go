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

type toLvlInfoRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	SiteNull          bool `json:"site_null"`
	Rules             []legacy.Text
	RegularResults    []string    `json:"regular_results"`
	LvlMoney          string      `json:"lvl_money"`
	SiteVersion       legacy.Text `json:"site_version"`
	SiteName          legacy.Text `json:"site_name"`
	LvlNumer          legacy.Text `json:"lvl_numer"`
	CountResults      []int32     `json:"count_results"`
	RuleReads         int         `json:"rule_reads"`
	CountReads        int         `json:"count_reads"`
	DefaultReads      int         `json:"default_reads"`
	Web, Output       legacy.Text
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
	Events            []bookLockRenderEvent
	Ended             bool
}

func TestWAPToLvlInfoRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_lvl_info_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "0398B6D58E7462E94825117A12E52A2DC786715D1D570323F0721F65CEB8D0B7" {
		t.Fatal("closed level-rule archive changed", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	closeErr := r.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1E79DB59E7A2C194ED07EA1E845AAC410CC38B597C66DB57BFA7AE1D3075957B" {
		t.Fatal("closed level-rule receipt changed", err, closeErr)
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
				CaseNames    []string    `json:"case_names"`
				SiteDefault  struct {
					OriginalClass           string `json:"original_class_sha256"`
					Method                  string
					Instructions            int
					ILHash                  string `json:"il_sha256"`
					Handlers                string
					UnknownCalls            int  `json:"unknown_calls"`
					FieldAccesses           int  `json:"field_accesses"`
					ModuleInitializerAbsent bool `json:"module_initializer_absent"`
					CctorInstructions       int  `json:"cctor_instructions"`
					CctorExecuted           bool `json:"cctor_executed"`
					OnlyCctorReplaced       bool `json:"only_cctor_replaced"`
					Index                   int  `json:"actual_helper_parameter_index"`
				} `json:"original_site_default"`
			}
		}
		Cases []toLvlInfoRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "to-lvl-info" || m.Encoding != "UTF-8 BOM" || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" || m.Cases != 206 || len(data.Cases) != 206 || m.Template != "8620664B52512F26B5EAB10D42B7958B928FB956C4C78C0E878A05A958181FFB" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 2 || !slices.Equal(m.Audit.HandlerTypes, []string{"System.Exception", "System.Exception"}) || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) || len(m.Audit.CaseNames) != 206 {
		t.Fatal("level-rule original inline scope differs")
	}
	d := m.Audit.SiteDefault
	if d.OriginalClass != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || d.Method != "System.String KeLin.ClassManager.Tool.WapTool::GetSiteDefault(System.String,System.Int32)" || d.Instructions != 34 || d.ILHash != "F86108F31BACE8CEC451D53B3C20692FD0C23D135AE035B5AC68ADEA2862FFFF" || d.Handlers != "Catch:16:41:41:51:System.Exception" || d.UnknownCalls != 0 || d.FieldAccesses != 0 || !d.ModuleInitializerAbsent || d.CctorInstructions != 56 || d.CctorExecuted || !d.OnlyCctorReplaced || d.Index != 27 {
		t.Fatal("isolated original GetSiteDefault27 provenance differs")
	}
	seen := map[string]bool{}
	for i, c := range data.Cases {
		if seen[c.Name] || c.Name != m.Audit.CaseNames[i] {
			t.Fatal("duplicate or reordered native level-rule case", c.Name)
		}
		seen[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			money, err := strconv.ParseInt(c.LvlMoney, 10, 64)
			if err != nil {
				t.Fatal("native LvlMoney is not Int64", err)
			}
			regular := make([]int64, len(c.RegularResults))
			for i, value := range c.RegularResults {
				regular[i], err = strconv.ParseInt(value, 10, 64)
				if err != nil {
					t.Fatal("native regular result is not Int64", err)
				}
			}
			f, common, chrome := toGroupInfoRenderFixture(t, toGroupInfoRenderCase{
				Input: c.Input, Web: c.Web, WMLNull: c.WMLNull, FailureStage: c.FailureStage, FailureOccurrence: c.FailureOccurrence,
			})
			s := &auth.WAPToLvlInfoState{WAPLoadBodyState: common.WAPLoadBodyState, INFO: c.Input["INFO"], ERROR: c.Input["ERROR"], BackURL: c.Input["backurl"], LvlMoney: money}
			s.Site = &struct{}{}
			if c.SiteNull {
				s.Site = nil
			}
			counts, ruleReads, countReads, defaultReads := map[string]int{}, 0, 0, 0
			record := func(stage string, values ...legacy.Text) error {
				f.events = append(f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
				counts[stage]++
				if stage == c.FailureStage && counts[stage] == c.FailureOccurrence {
					return &WAPPersonalRenderError{"System.InvalidOperationException"}
				}
				return nil
			}
			x := legacy.TextFromString
			p := WAPToLvlInfoRenderSteps{WAPMobileAdminRenderSteps: chrome.WAPMobileAdminRenderSteps, URLEncode: chrome.URLEncode,
				SiteText: func(model any, field string) (legacy.Text, error) {
					if model != s.Site {
						t.Fatal("level-rule site receiver changed")
					}
					if model == nil {
						return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
					}
					var value legacy.Text
					switch field {
					case "lvlRegular":
						if ruleReads >= len(c.Rules) {
							t.Fatal("extra lvlRegular read")
						}
						value = c.Rules[ruleReads]
						ruleReads++
					case "Version":
						value = c.SiteVersion
					case "sitemoneyname":
						value = c.SiteName
					case "lvlNumer":
						value = c.LvlNumer
					default:
						t.Fatal("extra level-rule site getter", field)
					}
					return value, record("site-text", x(field), value)
				},
				Regular: func(value legacy.Text, index int32) (int64, error) {
					if index < 0 || int(index) >= len(regular) {
						t.Fatal("extra level-rule index", index)
					}
					return regular[index], record("regular", value, x(strconv.Itoa(int(index))))
				},
				SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
					defaultReads++
					if index != 27 {
						t.Fatal("level-rule default index changed", index)
					}
					if err := record("default", value, x(strconv.Itoa(int(index)))); err != nil {
						return nil, err
					}
					result := legacy.WAPSiteDefault(value, index)
					return result, record("default-result", result)
				},
				CheckStrCount: func(value, separator legacy.Text) (int32, error) {
					if countReads >= len(c.CountResults) {
						t.Fatal("extra level-rule CheckStrCount invocation")
					}
					result := c.CountResults[countReads]
					countReads++
					return result, record("count", value, separator)
				},
			}
			// Convert, Format and Int64 text use the production compatibility leaves.
			ended, err := RenderWAPToLvlInfo(s, p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal("unexpected non-standalone error", err)
				}
				kind = typed.Kind
			}
			if kind != c.Exception || ended != c.Ended || ruleReads != c.RuleReads || countReads != c.CountReads || defaultReads != c.DefaultReads || !slices.Equal(f.output, c.Output) || !reflect.DeepEqual(f.events, c.Events) {
				t.Fatalf("level-rule full template mismatch: ended=%v/%v error=%q/%q ruleReads=%d/%d countReads=%d/%d defaultReads=%d/%d output=%q/%q events=%v/%v", ended, c.Ended, kind, c.Exception, ruleReads, c.RuleReads, countReads, c.CountReads, defaultReads, c.DefaultReads, f.output.String(), c.Output.String(), f.events, c.Events)
			}
		})
	}
}
