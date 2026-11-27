package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type expiryOracleOp struct {
	Stage     string        `json:"stage"`
	Bits      string        `json:"bits"`
	Text      legacy.Text   `json:"text"`
	Format    legacy.Text   `json:"format"`
	Integer   *int64        `json:"integer"`
	Ticks     *int64        `json:"ticks"`
	NowTicks  *int64        `json:"now_ticks"`
	SpanTicks *int64        `json:"span_ticks"`
	Kind      *int32        `json:"kind"`
	Completed bool          `json:"completed"`
	Objects   []legacy.Text `json:"objects"`
}

type expiryOracleCulture struct {
	Negative legacy.Text `json:"negative_sign"`
	Positive legacy.Text `json:"positive_sign"`
	Calendar string      `json:"calendar"`
}

type expiryOracleCase struct {
	Name       string      `json:"name"`
	Mode       string      `json:"mode"`
	Site       int64       `json:"site"`
	User       int64       `json:"user"`
	EndTicks   int64       `json:"end_ticks"`
	EndKind    int32       `json:"end_kind"`
	NowTicks   int64       `json:"now_ticks"`
	NowKind    int32       `json:"now_kind"`
	Lang       legacy.Text `json:"lang"`
	Culture    int         `json:"culture"`
	FailAt     string      `json:"fail_at"`
	Mutation   string      `json:"mutation"`
	ResultText legacy.Text `json:"result_text"`
	ResultDays *int64      `json:"result_days"`
	Exception  *struct {
		Type string `json:"type"`
	} `json:"exception"`
	Events []expiryOracleOp    `json:"events"`
	Before expiryOracleCulture `json:"culture_before"`
	After  expiryOracleCulture `json:"culture_after"`
}

func expiryPointer[T any](v T) *T { return &v }

func TestWAPIDEndTimeAgainstBothCompleteOverloads(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_id_end_time.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C0DA655E2789C6D5C0FEBC5505BF171A7DDE65409C207A7065DE91E7CEC28ACF" {
		t.Fatal("original expiry capture hash changed")
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Shape    struct {
			Methods []struct {
				Name         string `json:"name"`
				Instructions int    `json:"instructions"`
				Hash         string `json:"il_sha256"`
				Handlers     int    `json:"exception_handlers"`
				LangReads    int    `json:"lang_reads"`
			} `json:"methods"`
			Cctor struct {
				Executed bool `json:"executed"`
			} `json:"cctor"`
		} `json:"shape"`
		Cases []expiryOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 623 || len(fixture.Shape.Methods) != 2 || fixture.Shape.Cctor.Executed {
		t.Fatal("expiry full-overload evidence is incomplete")
	}
	for _, method := range fixture.Shape.Methods {
		want, hash := 75, "E50F06E1FCA8FC9130155ABB66A3FE3F3A929B6A84AD0F5DECCF9A5B122B1D8D"
		if method.Name == "Text" {
			want, hash = 157, "E87B007C2C9BDA2E678B7F4223135AB292A31AE154654888D9D7E3B6B96D2670"
		}
		if method.Instructions != want || method.Hash != hash || method.Handlers != 0 || method.LangReads != 0 {
			t.Fatal("original expiry method/lang shape changed")
		}
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			negative, positive, calendar := c.Before.Negative.String(), c.Before.Positive.String(), c.Before.Calendar
			now := legacy.CLRDateTimeValue{Ticks: c.NowTicks, Kind: c.NowKind}
			var events []expiryOracleOp
			mutated, integerCalls := false, 0
			var dateText legacy.Text
			stop := errors.New("controlled expiry boundary failure")
			calendarError := errors.New("original calendar range failure")
			begin := func(stage string) (*expiryOracleOp, error) {
				events = append(events, expiryOracleOp{Stage: stage})
				e := &events[len(events)-1]
				if c.FailAt == stage {
					return e, stop
				}
				return e, nil
			}
			end := func(e *expiryOracleOp) {
				e.Completed = true
				if mutated {
					return
				}
				apply := c.Mutation == "sign-after-site" && e.Stage == "site-text" || c.Mutation == "native-after-site" && e.Stage == "site-text" || c.Mutation == "sign-after-fixed" && e.Stage == "fixed" || c.Mutation == "sign-after-parse" && e.Stage == "parse" || c.Mutation == "calendar-after-date" && e.Stage == "date" || c.Mutation == "clock-after-read" && e.Stage == "now"
				if !apply {
					return
				}
				mutated = true
				if strings.HasPrefix(c.Mutation, "sign-") {
					negative = "NEG"
				} else if c.Mutation == "calendar-after-date" {
					calendar = "System.Globalization.GregorianCalendar"
				} else if c.Mutation == "clock-after-read" {
					now.Ticks = c.NowTicks + 864000000000
				}
			}
			cultureNumber := func(value int64) (legacy.Text, error) {
				text, err := legacy.FormatCLRMembershipInt64ZhCN(value)
				if err == nil && value < 0 {
					text = legacy.TextFromString(negative + strings.TrimPrefix(text.String(), "-"))
				}
				return text, err
			}
			p := WAPIDEndTimeSteps{
				Int64Text: func(value int64) (legacy.Text, error) {
					integerCalls++
					stage := "site-text"
					if integerCalls == 2 {
						stage = "user-text"
					} else if integerCalls > 2 {
						stage = "concat"
					}
					e, err := begin(stage)
					if err != nil {
						return nil, err
					}
					e.Integer = expiryPointer(value)
					text, err := cultureNumber(value)
					if err != nil {
						return nil, err
					}
					if stage == "concat" {
						label := " \u5df2\u8fc7:"
						if value >= 1 {
							label = " \u8fd8\u6709:"
						}
						prefix := concatWAPGateText(legacy.TextFromString("\u6709\u6548\u671f\u81f3:"), dateText)
						e.Objects = []legacy.Text{prefix, legacy.TextFromString(label), nil, legacy.TextFromString("\u5929")}
						e.Text = concatWAPGateText(prefix, legacy.TextFromString(label), text, legacy.TextFromString("\u5929"))
					} else {
						e.Text = text
					}
					end(e)
					return text, nil
				},
				DateText: func(format legacy.Text, value legacy.CLRDateTimeValue) (legacy.Text, error) {
					e, err := begin("date")
					if err != nil {
						return nil, err
					}
					e.Format = format
					e.Ticks = expiryPointer(value.Ticks)
					e.Kind = expiryPointer(value.Kind)
					if calendar == "System.Globalization.GregorianCalendar" {
						dateText, err = legacy.FormatCLRMembershipDateZhCN(format, value)
					} else {
						// Non-Gregorian formatting is an explicitly supplied provider,
						// not a production fallback pretending all calendars are Gregorian.
						want := c.Events[len(events)-1]
						if !reflect.DeepEqual(format, want.Format) || value.Ticks != *want.Ticks || value.Kind != *want.Kind {
							t.Fatal("custom date provider arguments changed")
						}
						if !want.Completed {
							return nil, calendarError
						}
						dateText = want.Text
					}
					if err != nil {
						return nil, err
					}
					e.Text = dateText
					end(e)
					return dateText, nil
				},
				Now: func() (legacy.CLRDateTimeValue, error) {
					e, err := begin("now")
					if err != nil {
						return legacy.CLRDateTimeValue{}, err
					}
					result := now
					e.Ticks = expiryPointer(result.Ticks)
					e.Kind = expiryPointer(result.Kind)
					end(e)
					return result, nil
				},
				ObservedSubtract: func(a, b legacy.CLRDateTimeValue, ticks int64) error {
					e, err := begin("subtract")
					if err != nil {
						return err
					}
					e.Ticks = expiryPointer(a.Ticks)
					e.Kind = expiryPointer(a.Kind)
					e.NowTicks = expiryPointer(b.Ticks)
					e.SpanTicks = expiryPointer(ticks)
					end(e)
					return nil
				},
				ObservedTotalDays: func(ticks int64, value float64) error {
					e, err := begin("total")
					if err != nil {
						return err
					}
					e.SpanTicks = expiryPointer(ticks)
					e.Bits = fmt.Sprintf("%016X", math.Float64bits(value))
					end(e)
					return nil
				},
				FixedText: func(value float64, format legacy.Text) (legacy.Text, error) {
					e, err := begin("fixed")
					if err != nil {
						return nil, err
					}
					e.Bits = fmt.Sprintf("%016X", math.Float64bits(value))
					e.Format = format
					text, err := legacy.FormatCLRMembershipDoubleZhCN(value, format)
					if err != nil {
						return nil, err
					}
					if strings.HasPrefix(text.String(), "-") {
						text = legacy.TextFromString(negative + strings.TrimPrefix(text.String(), "-"))
					}
					e.Text = text
					end(e)
					return text, nil
				},
				ParseInt64: func(text legacy.Text) (int64, error) {
					e, err := begin("parse")
					if err != nil {
						return 0, err
					}
					e.Text = text
					value := text.String()
					if negative != "" && strings.HasPrefix(value, negative) {
						value = "-" + strings.TrimPrefix(value, negative)
					} else if strings.HasPrefix(value, "-") && negative != "-" {
						return 0, legacy.ErrCLRFormat
					}
					if positive != "" && strings.HasPrefix(value, positive) {
						value = "+" + strings.TrimPrefix(value, positive)
					} else if strings.HasPrefix(value, "+") && positive != "+" {
						return 0, legacy.ErrCLRFormat
					}
					result, err := legacy.ParseCLRMembershipInt64ZhCN(legacy.TextFromString(value))
					if err != nil {
						return 0, err
					}
					e.Integer = expiryPointer(result)
					end(e)
					return result, nil
				},
			}
			var resultText legacy.Text
			var resultDays int64
			endValue := legacy.CLRDateTimeValue{Ticks: c.EndTicks, Kind: c.EndKind}
			if c.Mode == "text" {
				resultText, err = ShowWAPIDEndTimeText(c.Site, c.User, endValue, c.Lang, p)
			} else {
				resultDays, err = ShowWAPIDEndTime(c.Site, c.User, endValue, p)
			}
			if c.Exception == nil {
				if err != nil || !reflect.DeepEqual(resultText, c.ResultText) || c.ResultDays != nil && resultDays != *c.ResultDays {
					t.Fatal("original expiry result differs", resultText, resultDays, err)
				}
			} else {
				want := stop
				switch c.Exception.Type {
				case "System.FormatException":
					want = legacy.ErrCLRFormat
				case "System.ArgumentOutOfRangeException":
					want = calendarError
				case "LegacyWapIDEndTimeOracle+ProbeException":
				default:
					t.Fatal("unrecognized original expiry error", c.Exception.Type)
				}
				if !errors.Is(err, want) {
					t.Fatal("original expiry exception was lost", c.Exception.Type, err)
				}
			}
			if len(events) == 0 {
				events = []expiryOracleOp{}
			}
			if !reflect.DeepEqual(events, c.Events) || negative != c.After.Negative.String() || calendar != c.After.Calendar {
				t.Fatalf("original expiry events/culture mutations differ: got=%+v want=%+v", events, c.Events)
			}
		})
	}
}

func TestWAPIDEndTimeRealZhCNFormattersAgainstOriginalOverloads(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_id_end_time.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C0DA655E2789C6D5C0FEBC5505BF171A7DDE65409C207A7065DE91E7CEC28ACF" {
		t.Fatal("original expiry capture hash changed")
	}
	var fixture struct {
		Cases []expiryOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, c := range fixture.Cases {
		// This production formatter domain is default zh-CN without injected
		// faults or culture/clock mutation. Other profiles have separate providers.
		if c.Culture != 0 || c.FailAt != "" || c.Mutation != "" {
			continue
		}
		compared++
		t.Run(c.Name, func(t *testing.T) {
			if c.Exception != nil {
				t.Fatal("unexpected original failure in production zh-CN domain")
			}
			p := WAPIDEndTimeSteps{
				Int64Text:  legacy.FormatCLRMembershipInt64ZhCN,
				DateText:   legacy.FormatCLRMembershipDateZhCN,
				FixedText:  legacy.FormatCLRMembershipDoubleZhCN,
				ParseInt64: legacy.ParseCLRMembershipInt64ZhCN,
				Now: func() (legacy.CLRDateTimeValue, error) {
					return legacy.CLRDateTimeValue{Ticks: c.NowTicks, Kind: c.NowKind}, nil
				},
			}
			end := legacy.CLRDateTimeValue{Ticks: c.EndTicks, Kind: c.EndKind}
			if c.Mode == "text" {
				got, err := ShowWAPIDEndTimeText(c.Site, c.User, end, c.Lang, p)
				if err != nil || !reflect.DeepEqual(got, c.ResultText) {
					t.Fatal("production zh-CN text differs from complete original", got, c.ResultText, err)
				}
			} else {
				got, err := ShowWAPIDEndTime(c.Site, c.User, end, p)
				if err != nil || c.ResultDays == nil || got != *c.ResultDays {
					t.Fatal("production zh-CN days differ from complete original", got, c.ResultDays, err)
				}
			}
		})
	}
	if compared != 519 {
		t.Fatal("production zh-CN original domain incomplete", compared)
	}
}

func TestWAPIDEndTimeMissingCultureAndClockRemainPending(t *testing.T) {
	end := legacy.CLRDateTimeValue{Ticks: 639000000000000000}
	if _, err := ShowWAPIDEndTime(1, 1, end, WAPIDEndTimeSteps{}); !errors.Is(err, ErrWAPIDEndTimePending) {
		t.Fatal("numeric equality bypassed original ToString", err)
	}
	p := WAPIDEndTimeSteps{Int64Text: legacy.FormatCLRMembershipInt64ZhCN}
	for _, input := range []struct {
		site, user int64
		end        legacy.CLRDateTimeValue
	}{{1, 1, end}, {1, 2, legacy.CLRDateTimeValue{Kind: 2}}} {
		text, err := ShowWAPIDEndTimeText(input.site, input.user, input.end, nil, p)
		if err != nil || text.String() != "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650" {
			t.Fatal("unlimited text reached clock/date/parse", text, err)
		}
		if _, err := ShowWAPIDEndTime(input.site, input.user, input.end, p); !errors.Is(err, ErrWAPIDEndTimePending) {
			t.Fatal("unlimited numeric should still require Now", err)
		}
	}
	if _, err := ShowWAPIDEndTimeText(1, 2, end, nil, p); !errors.Is(err, ErrWAPIDEndTimePending) {
		t.Fatal("date CurrentCulture fabricated", err)
	}
	p.DateText = legacy.FormatCLRMembershipDateZhCN
	if _, err := ShowWAPIDEndTimeText(1, 2, end, nil, p); !errors.Is(err, ErrWAPIDEndTimePending) {
		t.Fatal("clock fabricated", err)
	}
	p.Now = func() (legacy.CLRDateTimeValue, error) { return end, nil }
	if _, err := ShowWAPIDEndTime(1, 2, end, p); !errors.Is(err, ErrWAPIDEndTimePending) {
		t.Fatal("f0 culture fabricated", err)
	}
	p.FixedText = legacy.FormatCLRMembershipDoubleZhCN
	if _, err := ShowWAPIDEndTime(1, 2, end, p); !errors.Is(err, ErrWAPIDEndTimePending) {
		t.Fatal("Parse CurrentCulture fabricated", err)
	}
}
