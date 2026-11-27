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
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const shareSiteRenderArchiveSHA = "049D9F2A08DB83CC586585D6785A5983BF50CB08FDA811CC60CC5C261CC1EEDC"
const shareSiteRenderReceiptSHA = "3C5B8927D0D1681EE9B6DF3798C4A2F3A78B0EF77EC6755D59A36FD040EA082A"

type shareSiteRenderCase struct {
	Name           string
	FaultBase      string `json:"fault_base"`
	Inputs         map[string]legacy.Text
	DomainNull     bool `json:"domain_null"`
	SiteNull       bool `json:"site_null"`
	WMLNull        bool `json:"wml_null"`
	HelpersNull    bool `json:"helpers_null"`
	Manager        bool
	RegularResults []string `json:"regular_results"`
	FaultAt        int      `json:"fault_at"`
	NullResponseAt int      `json:"null_response_at"`
	RegularReads   int      `json:"regular_reads"`
	ResponseReads  int      `json:"response_reads"`
	Output         legacy.Text
	Events         []bookLockRenderEvent
	Ended          bool
	Failure        *string
}

type shareSiteRenderReceipt struct {
	Manifest struct {
		Version, Cases int
		Action         string
		Encoding       string
		Framework      string
		Culture        string
		Baseline       int      `json:"baseline_cases"`
		NullResponses  int      `json:"null_response_cases"`
		Injected       int      `json:"injected_cases"`
		CaseNames      []string `json:"case_names"`
		OriginalDLL    bool     `json:"original_dll_executed"`
		PageLoad       bool     `json:"page_load_executed"`
		Database       bool     `json:"database_executed"`
		HTTP           bool     `json:"http_executed"`
		Audit          struct {
			Template     string `json:"template_sha256"`
			Verbatim     bool   `json:"verbatim_inline"`
			Contiguous   bool   `json:"whole_contiguous_inline"`
			Instructions int
			Handlers     int
			Unknown      int         `json:"unknown_calls"`
			Before       legacy.Text `json:"before_utf16"`
			After        legacy.Text `json:"after_utf16"`
		}
	}
	Cases []shareSiteRenderCase
}

func readShareSiteRenderReceipt(t *testing.T) shareSiteRenderReceipt {
	t.Helper()
	archive, err := os.ReadFile("testdata/csharp_wap_share_site_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != shareSiteRenderArchiveSHA {
		t.Fatal("ShareSite archive absent, changed or not yet pinned", err)
	}
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	closeErr := z.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != shareSiteRenderReceiptSHA {
		t.Fatal("ShareSite original receipt bytes changed", err, closeErr)
	}
	var receipt shareSiteRenderReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	m, a := receipt.Manifest, receipt.Manifest.Audit
	if m.Version != 1 || m.Action != "share-site" || m.Encoding != "UTF-8 BOM" || m.Framework != "4.0.30319.42000" || m.Culture != "zh-CN" ||
		m.Cases != 229 || len(receipt.Cases) != 229 || m.Baseline != 88 || m.NullResponses != 40 || m.Injected != 101 || len(m.CaseNames) != 229 ||
		m.OriginalDLL || m.PageLoad || m.Database || m.HTTP ||
		a.Template != "71985AD9F2A2C2D73D5EDC157C0C5C2F36A3A77D45549B75DE1F81EEC62ABCDB" ||
		!a.Verbatim || !a.Contiguous || a.Instructions <= 0 || a.Unknown != 0 || a.Handlers != 0 ||
		a.Before == nil || len(a.Before) != 0 || !reflect.DeepEqual(a.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("ShareSite complete inline scope differs")
	}
	seen, baseline, nulls, faults := map[string]bool{}, 0, 0, 0
	for i, c := range receipt.Cases {
		if c.Name != m.CaseNames[i] || seen[c.Name] || c.Ended {
			t.Fatal("ShareSite case identity/order/end differs", c.Name)
		}
		seen[c.Name] = true
		switch {
		case c.FaultAt > 0:
			faults++
			if c.Failure == nil || *c.Failure != "ShareProbe+FaultBoundary" || len(c.Events) != c.FaultAt || c.NullResponseAt != 0 {
				t.Fatal("ShareSite synthetic prefix differs", c.Name)
			}
		case c.NullResponseAt > 0:
			nulls++
			if c.Failure == nil || *c.Failure != "System.NullReferenceException" || c.ResponseReads != c.NullResponseAt {
				t.Fatal("ShareSite native null response differs", c.Name)
			}
		default:
			baseline++
		}
	}
	if baseline != 88 || nulls != 40 || faults != 101 {
		t.Fatal("ShareSite case categories differ", baseline, nulls, faults)
	}
	return receipt
}

type shareSiteRenderFixture struct {
	s             *auth.WAPShareSiteState
	p             WAPShareSiteRenderSteps
	output        legacy.Text
	events        []bookLockRenderEvent
	regularReads  int
	responseReads int
	fault         error
}

func newShareSiteRenderFixture(t *testing.T, c shareSiteRenderCase) *shareSiteRenderFixture {
	t.Helper()
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	s := &auth.WAPShareSiteState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Ver, s.HTTPStart, s.SiteID, s.UserID, s.SID = c.Inputs["ver"], c.Inputs["http_start"], c.Inputs["siteid"], c.Inputs["userid"], c.Inputs["sid"]
	s.WhoTelMe = c.Inputs["whoTelMe"]
	s.INFO, s.ERROR, s.BackURL = x("unused-info"), x("unused-error"), x("unused-back")
	s.Domain = &struct{}{}
	if c.DomainNull {
		s.Domain = nil
	}
	s.Site = &struct{}{}
	if c.SiteNull {
		s.Site = nil
	}
	s.WML = &auth.WAPWMLContext{}
	if c.WMLNull {
		s.WML = nil
	}
	f := &shareSiteRenderFixture{s: s, output: x("response-prefix:"), events: []bookLockRenderEvent{}, fault: errors.New("synthetic ShareSite boundary")}
	regular := make([]int64, len(c.RegularResults))
	for i, value := range c.RegularResults {
		var err error
		regular[i], err = strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal("native regular result is not Int64", err)
		}
	}
	event := func(stage string, values ...legacy.Text) error {
		args := make([]legacy.Text, len(values))
		for i, value := range values {
			args[i] = slices.Clone(value)
		}
		f.events = append(f.events, bookLockRenderEvent{Stage: stage, Values: args})
		if c.FaultAt == len(f.events) {
			return f.fault
		}
		return nil
	}
	wml := func(value *auth.WAPWMLContext) legacy.Text {
		if value == nil {
			return nil
		}
		return x("wml")
	}
	result := func(value legacy.Text) legacy.Text {
		if c.HelpersNull {
			return nil
		}
		return value
	}
	f.p = WAPShareSiteRenderSteps{
		WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{
			WAPBookLockRenderSteps: WAPBookLockRenderSteps{
				GetLang: func(value legacy.Text) (legacy.Text, error) {
					return result(cat(x("L["), value, x("]"))), event("lang", value)
				},
				Top: func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
					return result(cat(x("TOP["), value, x("]"))), event("top", value, wml(context))
				},
				Down: func(context *auth.WAPWMLContext) (legacy.Text, error) {
					return result(x("DOWN")), event("down", wml(context))
				},
				Response: func() (func(legacy.Text) error, error) {
					f.responseReads++
					if err := event("response"); err != nil {
						return nil, err
					}
					if f.responseReads == c.NullResponseAt {
						return nil, nil
					}
					return func(value legacy.Text) error {
						if err := event("write", value); err != nil {
							return err
						}
						f.output = append(f.output, value...)
						return nil
					}, nil
				},
			},
			VS: func(context *auth.WAPWMLContext) (legacy.Text, error) {
				return result(x("VS")), event("vs", wml(context))
			},
		},
		SiteText: func(model any, field string) (legacy.Text, error) {
			if model != s.Site || model == nil {
				t.Fatal("unexpected ShareSite site receiver")
			}
			value, ok := c.Inputs[field]
			if !ok {
				t.Fatal("unexpected ShareSite site getter", field)
			}
			return value, event("site-text", x(field), value)
		},
		DomainText: func(model any) (legacy.Text, error) {
			if model != s.Domain || model == nil {
				t.Fatal("unexpected ShareSite domain receiver")
			}
			return c.Inputs["domain"], event("domain-text", c.Inputs["domain"])
		},
		Regular: func(value legacy.Text, index int32) (int64, error) {
			if index != 4 || f.regularReads >= len(regular) {
				t.Fatal("ShareSite requires two independent slot4 reads", index, f.regularReads)
			}
			if err := event("regular", value, x(strconv.Itoa(int(index)))); err != nil {
				return 0, err
			}
			valueOut := regular[f.regularReads]
			f.regularReads++
			return valueOut, nil
		},
		CheckManager: func(levels, admin legacy.Text) (bool, error) {
			return c.Manager, event("manager", levels, admin)
		},
	}
	return f
}

func TestWAPShareSiteRenderOriginalWholeTemplate(t *testing.T) {
	receipt := readShareSiteRenderReceipt(t)
	for _, c := range receipt.Cases {
		t.Run(c.Name, func(t *testing.T) {
			f := newShareSiteRenderFixture(t, c)
			ended, err := RenderWAPShareSite(f.s, f.p)
			var failure *string
			if err != nil {
				kind := ""
				if errors.Is(err, f.fault) {
					kind = "ShareProbe+FaultBoundary"
				} else {
					var typed interface{ CLRType() string }
					if !errors.As(err, &typed) {
						t.Fatal("unexpected render error", err)
					}
					kind = typed.CLRType()
				}
				failure = &kind
			}
			if ended != c.Ended || !reflect.DeepEqual(failure, c.Failure) || f.regularReads != c.RegularReads || f.responseReads != c.ResponseReads {
				t.Fatalf("terminal/counts differ: ended=%v/%v failure=%v/%v regular=%d/%d response=%d/%d", ended, c.Ended, failure, c.Failure, f.regularReads, c.RegularReads, f.responseReads, c.ResponseReads)
			}
			if !reflect.DeepEqual(f.output, c.Output) {
				for i := 0; i < len(f.output) && i < len(c.Output); i++ {
					if f.output[i] != c.Output[i] {
						t.Fatalf("first output UTF16 difference at %d: %04X/%04X", i, f.output[i], c.Output[i])
					}
				}
				t.Fatalf("output length differs: %d/%d", len(f.output), len(c.Output))
			}
			if !reflect.DeepEqual(f.events, c.Events) {
				for i := 0; i < len(f.events) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(f.events[i], c.Events[i]) {
						t.Fatalf("first event difference at %d: %#v/%#v", i, f.events[i], c.Events[i])
					}
				}
				t.Fatalf("event count differs: %d/%d", len(f.events), len(c.Events))
			}
		})
	}
}

func shareSiteExtraCase(ver string) shareSiteRenderCase {
	x := legacy.TextFromString
	return shareSiteRenderCase{Manager: true, RegularResults: []string{"17", "29"}, Inputs: map[string]legacy.Text{
		"ver": x(ver), "http_start": x("/root/"), "siteid": x("1000"), "userid": x("1001"), "sid": x("SID"),
		"whoTelMe": x("referrer"), "domain": x("wap.www.example.test"), "moneyregular": x("money"), "lvlRegular": x("level"), "sitemoneyname": x("credits"),
	}}
}

func TestWAPShareSiteRenderCurrencyAndWriteBoundaries(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			f := newShareSiteRenderFixture(t, shareSiteExtraCase(ver))
			ended, err := RenderWAPShareSite(f.s, f.p)
			if err != nil || ended || f.regularReads != 2 {
				t.Fatal("ordinary render failed", ended, err)
			}
			name, wantResponses := "credits", 24
			if ver == "1" {
				name, wantResponses = "\u5e01", 16
			}
			if !strings.Contains(f.output.String(), "\u5956\u52b1:17\u4e2a"+name+"<br/>") || f.responseReads != wantResponses ||
				!strings.HasSuffix(f.output.String(), "DOWN\r\n\r\n\r\n") || strings.Contains(f.output.String(), "unused-") {
				t.Fatal("currency, independent write, ignored state or terminal literal differs")
			}
		})
	}
}

func TestWAPShareSiteRenderNullDomainKeepsWrittenPrefix(t *testing.T) {
	c := shareSiteExtraCase("2")
	c.Inputs["domain"] = nil
	f := newShareSiteRenderFixture(t, c)
	ended, err := RenderWAPShareSite(f.s, f.p)
	var typed *WAPPersonalRenderError
	if ended || !errors.As(err, &typed) || typed.Kind != "System.NullReferenceException" ||
		!strings.HasSuffix(f.output.String(), "</div><div class=\"line2\">") || f.regularReads != 0 || f.responseReads != 6 {
		t.Fatal("null domain must leave the first address and second opening div written", ended, err, f.output.String())
	}
}

func TestWAPShareSiteRenderResponseAndOperandOrder(t *testing.T) {
	f := newShareSiteRenderFixture(t, shareSiteExtraCase("1"))
	response, domain := f.p.Response, f.p.DomainText
	f.p.Response = func() (func(legacy.Text) error, error) {
		receiver, err := response()
		if f.responseReads == 4 {
			f.s.UserID = legacy.TextFromString("receiver-read-first")
		}
		return receiver, err
	}
	f.p.DomainText = func(model any) (legacy.Text, error) {
		f.s.UserID = legacy.TextFromString("getter-read-later")
		return domain(model)
	}
	ended, err := RenderWAPShareSite(f.s, f.p)
	if ended || err != nil || !strings.Contains(f.output.String(), "http://receiver-read-first.zone.example.test") || strings.Contains(f.output.String(), "http://getter-read-later.zone.") {
		t.Fatal("Response or Concat operand acquisition order changed", ended, err, f.output.String())
	}
}

func TestWAPShareSiteRenderRequiredBoundaryIsNotSilentlyIgnored(t *testing.T) {
	f := newShareSiteRenderFixture(t, shareSiteExtraCase("1"))
	f.p.CheckManager = nil
	ended, err := RenderWAPShareSite(f.s, f.p)
	if ended || !errors.Is(err, auth.ErrWAPShareSitePending) || strings.Contains(f.output.String(), "DOWN") || f.regularReads != 2 {
		t.Fatal("missing manager dependency must stop after prior output", ended, err)
	}
}
