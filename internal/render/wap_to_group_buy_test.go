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
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type toGroupBuyRenderCase struct {
	toGroupInfoRenderCase
	UserMoney string      `json:"user_money"`
	ModelNull bool        `json:"model_null"`
	ModelName legacy.Text `json:"model_name"`
	ModelRank int64       `json:"model_rank"`
}

func toGroupBuyRenderFixture(t *testing.T, v toGroupBuyRenderCase) (*bookLockRenderFixture, *auth.WAPToGroupBuyState, WAPToGroupBuyRenderSteps) {
	t.Helper()
	f, info, shared := toGroupInfoRenderFixture(t, v.toGroupInfoRenderCase)
	s := &auth.WAPToGroupBuyState{WAPLoadBodyState: info.WAPLoadBodyState, BackURL: v.Input["backurl"], INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], CheckIPTime: v.Input["KL_CheckIPTime"], Num: v.Input["num"], ToID: v.Input["toid"]}
	if !v.ModelNull {
		s.Identity = &auth.WAPSmallTypeModel{Rank: v.ModelRank, SubclassName: v.ModelName}
	}
	money, err := legacy.ParseDecimal(v.UserMoney)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	p := WAPToGroupBuyRenderSteps{WAPToGroupInfoRenderSteps: shared, UserDecimal: func(model any, name string) (legacy.Decimal, error) {
		if model == nil {
			return legacy.Decimal{}, &WAPPersonalRenderError{"System.NullReferenceException"}
		}
		f.events = append(f.events, bookLockRenderEvent{"user-decimal", []legacy.Text{legacy.TextFromString(name), legacy.TextFromString(money.String())}})
		reads++
		if v.FailureStage == "user-decimal" && reads == v.FailureOccurrence {
			return legacy.Decimal{}, &WAPPersonalRenderError{"System.InvalidOperationException"}
		}
		return money, nil
	}}
	return f, s, p
}

func TestWAPToGroupBuyRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_group_buy_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "AE6FC700A1776ABABCAB1ED31A0A6E05B746B19534D28FB8699B1931E0670FED" {
		t.Fatal("new buy archive differs", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "A440AA927505969B47CA76AA7DD543355211AD3F6F30EDA99F0C0D08B7C7E8E4" {
		t.Fatal("new buy receipt differs", err, closeErr)
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Original   bool `json:"original_fragments_unchanged"`
				Contiguous bool `json:"whole_contiguous_inline"`
				Unknown    int  `json:"unknown_calls"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
			}
		}
		Cases []toGroupBuyRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Page != "to-group-buy" || m.Encoding != "UTF-8 BOM" || m.Cases != 142 || len(data.Cases) != 142 || m.Template != "36E3C1662C7F75F2CEA562B9E0CA6445D873F23EF279C4BF6E02F005F31E24F1" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole buy template accounting differs")
	}
	seen := map[string]bool{}
	for _, v := range data.Cases {
		if seen[v.Name] {
			t.Fatal("duplicate profile", v.Name)
		}
		seen[v.Name] = true
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := toGroupBuyRenderFixture(t, v)
			ended, err := RenderWAPToGroupBuy(s, p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal(err)
				}
				kind = typed.Kind
			}
			if kind != v.Exception || ended != v.Ended || !slices.Equal(f.output, v.Output) || !reflect.DeepEqual(f.events, v.Events) {
				t.Fatalf("buy template differs: end=%v/%v error=%q/%q output=%q/%q events=%v/%v", ended, v.Ended, kind, v.Exception, f.output.String(), v.Output.String(), f.events, v.Events)
			}
		})
	}
}

func TestWAPToGroupBuyRenderStatusFormsAndVersionDifferences(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, status := range []string{"", "OK", "CLOSE", "MASTERNO", "NOTRIGHT", "WAITING", "NOTUSER"} {
			v := toGroupBuyRenderCase{toGroupInfoRenderCase: toGroupInfoRenderNormal(ver), UserMoney: "1.235", ModelRank: 6, ModelName: legacy.TextFromString("card.gif")}
			v.Input["INFO"] = legacy.TextFromString(status)
			v.Input["KL_CheckIPTime"] = legacy.TextFromString("10")
			f, s, p := toGroupBuyRenderFixture(t, v)
			ended, err := RenderWAPToGroupBuy(s, p)
			if ended || err != nil {
				t.Fatal(err)
			}
			body := f.output.String()
			form := status != "OK" && status != "CLOSE" && status != "MASTERNO" && status != "NOTRIGHT"
			if strings.Contains(body, "changePW") != form || strings.Contains(body, "touserid") != (form && ver == "1") || strings.Contains(body, "tomoney") != (form && ver == "1") {
				t.Fatal(ver, status, body)
			}
			if status == "WAITING" && strings.Contains(body, "10\u79d2\u540e") != (ver == "1") {
				t.Fatal(ver, body)
			}
			if status == "NOTUSER" && strings.Contains(body, "\u7528\u6237\u4e0d\u5b58") != (ver == "1") {
				t.Fatal(ver, body)
			}
		}
	}
}

func TestWAPToGroupBuyRenderWEBAndMissingDependencies(t *testing.T) {
	v := toGroupBuyRenderCase{toGroupInfoRenderCase: toGroupInfoRenderNormal("2"), UserMoney: "0", ModelRank: 1}
	v.Input["INFO"] = legacy.TextFromString("OK")
	v.Web = legacy.TextFromString("[view]/[view]")
	f, s, p := toGroupBuyRenderFixture(t, v)
	ended, err := RenderWAPToGroupBuy(s, p)
	if err != nil || !ended || strings.Contains(f.output.String(), "DOWN") || strings.Contains(f.output.String(), "\u8fd4\u56de\u9996\u9875") || strings.Contains(f.output.String(), "response-prefix") {
		t.Fatal(ended, err, f.output.String())
	}
	v.Input["INFO"] = legacy.Text{}
	v.Web = legacy.Text{}
	f, s, p = toGroupBuyRenderFixture(t, v)
	p.UserDecimal = nil
	if _, err = RenderWAPToGroupBuy(s, p); err == nil || strings.Contains(f.output.String(), "<form") {
		t.Fatal("missing balance fabricated form", err)
	}
	if _, err = RenderWAPToGroupBuy(nil, p); err == nil {
		t.Fatal("nil page accepted")
	}
}
