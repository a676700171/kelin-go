package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type wapUBBTestModel struct {
	Timeout     int64
	IDName, VIP legacy.Text
}

func wapUBBContext(t *testing.T, before map[string]json.RawMessage) *WAPWMLContext {
	t.Helper()
	if before == nil {
		return nil
	}
	w := &WAPWMLContext{}
	v := reflect.ValueOf(w).Elem()
	for n := 0; n < v.NumField(); n++ {
		field := v.Field(n)
		if field.Kind() == reflect.Interface {
			continue
		}
		if err := json.Unmarshal(before[v.Type().Field(n).Tag.Get("legacy")], field.Addr().Interface()); err != nil {
			t.Fatal(err)
		}
	}
	var present bool
	if err := json.Unmarshal(before["user_present"], &present); err != nil {
		t.Fatal(err)
	}
	if present {
		model := &wapUBBTestModel{}
		if err := json.Unmarshal(before["timeout"], &model.Timeout); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(before["idname"], &model.IDName); err != nil {
			t.Fatal(err)
		}
		w.User = model
	}
	if err := json.Unmarshal(before["site_present"], &present); err != nil {
		t.Fatal(err)
	}
	if present {
		model := &wapUBBTestModel{}
		if err := json.Unmarshal(before["sitevip"], &model.VIP); err != nil {
			t.Fatal(err)
		}
		w.Site = model
	}
	return w
}

func wapUBBMatchCall(name, pattern string, source legacy.Text, m WAPUBBMatch) wapExtendCall {
	success := "0"
	if m.Success {
		success = "1"
	}
	args := []legacy.Text{legacy.TextFromString(pattern), legacy.TextFromString(success)}
	for _, g := range m.Groups {
		args = append(args, g.Value)
	}
	return wapExtendCall{Name: name, Source: source, Args: args, Result: m.Value, Number: m.Index}
}

func TestOriginalWAPUBB(t *testing.T) {
	testOriginalWAPUBB(t, "testdata/csharp_wap_ubb.json", false)
}

func TestOriginalWAPUBBRealImage(t *testing.T) {
	testOriginalWAPUBB(t, "testdata/csharp_wap_ubb_image.json", true)
}

func testOriginalWAPUBB(t *testing.T, path string, realImage bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantHash := "a177bb7bd642f8c4582d1c005d9c7b717fea846be0de8e0c139fb1e5906f5e0a"
	if realImage {
		wantHash = "a7f43d1e048e7d3cbb36f22c5bb9506cd8ba347e5a58776f7a2f01adeafc8842"
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != wantHash {
		t.Fatal("original UBB evidence changed")
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		UBB      string `json:"ubb_sha256"`
		Cases    []struct {
			Source, Result legacy.Text
			Profile        int
			Failure        string
			Before, After  map[string]json.RawMessage
			Exception      *string
			Calls          []wapExtendCall
		}
		Images []struct {
			Source, Result legacy.Text
			Calls          []wapExtendCall
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("original UBB provenance changed")
	}
	injected := errors.New("UBB observed boundary failure")
	for n, test := range fixture.Cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			w := wapUBBContext(t, test.Before)
			pos := 0
			text := legacy.TextFromString
			peek := func() wapExtendCall {
				if pos >= len(test.Calls) {
					t.Fatal("extra call beyond original trace")
				}
				return test.Calls[pos]
			}
			record := func(call wapExtendCall) error {
				want := peek()
				if !reflect.DeepEqual(call, want) {
					t.Fatalf("call %d: %s != %s\nactual=%#v\nexpected=%#v", pos, call.Name, want.Name, call, want)
				}
				pos++
				if call.Name == test.Failure {
					return injected
				}
				return nil
			}
			content := func(name string, args []legacy.Text, normal string) (legacy.Text, error) {
				value := text(normal)
				switch test.Profile {
				case 1:
					value = nil
				case 2:
					value = text("${2}|$1|$$|$&|$`|$'|$+|$_")
				case 3:
					value = text("$2147483648")
				case 4:
					value = text("[b]injected[/b][msg]x[/msg][show=index_1]late[/show]")
				}
				return value, record(wapExtendCall{Name: name, Args: args, Result: value})
			}
			model := func(name string, current *WAPWMLContext, value any) (any, error) {
				if current != w {
					t.Fatal("WML identity replaced")
				}
				present := 0
				if value != nil {
					present = 1
				}
				return value, record(wapExtendCall{Name: name, Number: present})
			}
			dateISO := func(value time.Time) string { return value.In(legacy.Shanghai()).Format("2006-01-02T15:04:05.0000000") }
			p := WAPUBBSteps{
				IndexOf: func(source, value legacy.Text) (int, error) {
					call := peek()
					return call.Number, record(wapExtendCall{Name: "index", Source: source, Args: []legacy.Text{value}, Number: call.Number})
				},
				Lower: func(source legacy.Text) (legacy.Text, error) {
					call := peek()
					return call.Result, record(wapExtendCall{Name: "lower", Source: source, Result: call.Result})
				},
				ObserveIntercept: func(name string, source legacy.Text, current *WAPWMLContext) error {
					if current != w {
						t.Fatal("intercept changed identity")
					}
					return record(wapExtendCall{Name: name, Source: source, Result: source})
				},
				ObserveRegex: func(pattern string) error {
					return record(wapExtendCall{Name: "regex:new", Args: []legacy.Text{text(pattern)}})
				},
				ObserveMatch: func(pattern string, source legacy.Text, m WAPUBBMatch) error {
					return record(wapUBBMatchCall("regex:match", pattern, source, m))
				},
				ObserveNext: func(pattern string, previous, next WAPUBBMatch) error {
					return record(wapUBBMatchCall("regex:next", pattern, previous.Value, next))
				},
				ObserveRegexReplace: func(pattern string, source, replacement legacy.Text, count int32, result legacy.Text) error {
					return record(wapExtendCall{Name: "regex:replace", Source: source, Args: []legacy.Text{text(pattern), replacement}, Result: result, Number: int(count)})
				},
				ObserveReplace: func(source, pattern, replacement, result legacy.Text) error {
					return record(wapExtendCall{Name: "replace", Source: source, Args: []legacy.Text{pattern, replacement}, Result: result})
				},
				ObserveNumeric: func(value legacy.Text, numeric bool) error {
					number := 0
					if numeric {
						number = 1
					}
					return record(wapExtendCall{Name: "numeric", Source: value, Number: number})
				},
				NewRandom: func() (WAPChromeRandom, error) {
					if err := record(wapExtendCall{Name: "random:new", Number: 42}); err != nil {
						return nil, err
					}
					if test.Profile == 10 && w != nil {
						w.Ver, w.SID, w.Money, w.CSS = text("0"), text("random-sid"), 0, text("")
					}
					if test.Profile == 11 {
						return nil, nil
					}
					return &wapExtendTestRandom{legacy.NewFrameworkRandom(42), func(min, max, result int) error {
						return record(wapExtendCall{Name: "random:next", Args: []legacy.Text{text(strconv.Itoa(min)), text(strconv.Itoa(max))}, Number: result})
					}}, nil
				},
				ShowImage: func(source legacy.Text) (legacy.Text, error) {
					return content("image", []legacy.Text{source}, "IMG("+source.String()+")")
				},
				Message: func(in WAPExtendMessageInput, kind legacy.Text) (legacy.Text, error) {
					normal := "7"
					if test.Profile == 5 {
						normal = "0"
					}
					value, err := content("message", []legacy.Text{in.Ver, in.UserID, in.SiteID, in.HTTPStart, in.SID, in.ClassID, kind}, normal)
					if err == nil && test.Profile == 9 && w != nil {
						w.Ver, w.HTTPStart, w.SID, w.UserID = text("0"), text("http://late.test/"), text("msg-sid"), text("0")
					}
					return value, err
				},
				Friend: func(site, user, kind legacy.Text) (legacy.Text, error) {
					return content("friend", []legacy.Text{site, user, kind}, "FRIEND("+kind.String()+")")
				},
				Weather: func(city, key, kind legacy.Text) (legacy.Text, error) {
					normal := "city rest"
					if test.Profile == 6 {
						normal = "plain"
					}
					if test.Profile == 7 {
						normal = " city rest"
					}
					value, err := content("weather", []legacy.Text{city, key, kind}, normal)
					if err == nil && test.Profile == 12 && w != nil {
						w.CityCode, w.SID, w.SiteID = text("late-city"), text("weather-sid"), text("2000")
					}
					return value, err
				},
				AllowUA: func(value legacy.Text) (bool, error) {
					number := 0
					if test.Profile == 13 {
						number = 1
					}
					return number == 1, record(wapExtendCall{Name: "allow:ua", Source: value, Number: number})
				},
				AllowIP: func(value legacy.Text) (bool, error) {
					number := 0
					if test.Profile == 14 {
						number = 1
					}
					return number == 1, record(wapExtendCall{Name: "allow:ip", Source: value, Number: number})
				},
				User: func(current *WAPWMLContext) (any, error) { return model("model:user", current, current.User) },
				Site: func(current *WAPWMLContext) (any, error) { return model("model:site", current, current.Site) },
				SessionTimeout: func(value any) (int64, error) {
					if value == nil {
						return 0, legacy.ErrCLRNullString
					}
					if value != w.User {
						t.Fatal("user model identity replaced")
					}
					timeout := value.(*wapUBBTestModel).Timeout
					return timeout, record(wapExtendCall{Name: "model:timeout", Args: []legacy.Text{text(strconv.FormatInt(timeout, 10))}})
				},
				IDName: func(value any) (legacy.Text, error) {
					if value == nil {
						return nil, legacy.ErrCLRNullString
					}
					if value != w.User {
						t.Fatal("user model identity replaced")
					}
					result := value.(*wapUBBTestModel).IDName
					return result, record(wapExtendCall{Name: "model:idname", Result: result})
				},
				SiteVIP: func(value any) (legacy.Text, error) {
					if value == nil {
						return nil, legacy.ErrCLRNullString
					}
					if value != w.Site {
						t.Fatal("site model identity replaced")
					}
					result := value.(*wapUBBTestModel).VIP
					return result, record(wapExtendCall{Name: "model:sitevip", Result: result})
				},
				CardName: func(site, card, lang legacy.Text) (legacy.Text, error) {
					return content("card", []legacy.Text{site, card, lang}, "CARD("+card.String()+")")
				},
				MyID: func(id, lang legacy.Text) (legacy.Text, error) {
					return content("myid", []legacy.Text{id, lang}, "MYID("+id.String()+")")
				},
				ParseDate: func(source legacy.Text) (time.Time, error) {
					// This remains an observed DateTime.Parse boundary, not a general
					// Go parser. Invalid parses throw before an original event exists.
					call := peek()
					if call.Name != "date:parse" {
						return time.Time{}, legacy.ErrCLRFormat
					}
					layout := "2006-01-02T15:04:05.0000000"
					value, err := time.ParseInLocation(layout, call.Date, legacy.Shanghai())
					if err != nil {
						layout += "Z07:00"
						value, err = time.ParseInLocation(layout, call.Date, legacy.Shanghai())
					}
					if err != nil {
						t.Fatal(err)
					}
					return value, record(wapExtendCall{Name: "date:parse", Source: source, Date: value.Format(layout)})
				},
				Now: func() (time.Time, error) {
					value := time.Date(2000, 1, 2, 3, 4, 5, 0, legacy.Shanghai())
					return value, record(wapExtendCall{Name: "now", Date: dateISO(value)})
				},
				Countdown: func(target, now time.Time) (legacy.Text, error) {
					civil := func(value time.Time) int64 {
						value = value.In(legacy.Shanghai())
						plain := time.Date(value.Year(), value.Month(), value.Day(), value.Hour(), value.Minute(), value.Second(), value.Nanosecond(), time.UTC)
						return plain.Unix()*10000000 + 621355968000000000 + int64(value.Nanosecond()/100)
					}
					bits := math.Float64bits(float64(civil(target)-civil(now)) * 1.1574074074074074e-12)
					call := peek()
					args := []legacy.Text{text("f0"), text(fmt.Sprintf("%016X", bits))}
					return call.Result, record(wapExtendCall{Name: "date:format", Args: args, Result: call.Result})
				},
			}
			if realImage {
				p.ShowImage = func(source legacy.Text) (legacy.Text, error) {
					normal := "IMG(" + source.String() + ")"
					if test.Profile < 1 || test.Profile > 4 {
						value, err := ShowWAPImage(source, WAPImageSteps{Lower: p.Lower, EndsWith: func(input, pattern legacy.Text) (bool, error) {
							call := peek()
							return call.Number == 1, record(wapExtendCall{Name: "ends", Source: input, Args: []legacy.Text{pattern}, Number: call.Number})
						}})
						if err != nil {
							return nil, err
						}
						return value, record(wapExtendCall{Name: "image", Args: []legacy.Text{source}, Result: value})
					}
					return content("image", []legacy.Text{source}, normal)
				}
			}
			result, err := UBBWAP(test.Source, w, p)
			var exception *string
			if err != nil {
				name := "UNEXPECTED: " + err.Error()
				switch {
				case errors.Is(err, injected):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				case errors.Is(err, ErrWAPUBBIndex):
					name = "System.IndexOutOfRangeException"
				case errors.Is(err, ErrWAPUBBRegexNull):
					name = "System.ArgumentNullException"
				case errors.Is(err, ErrWAPUBBRegexReplace):
					name = "System.ArgumentException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					name = "System.OverflowException"
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, test.Exception) || !reflect.DeepEqual(result, test.Result) {
				t.Fatalf("UBB result/error mismatch: got error=%v want=%v got=%v want=%v", exception, test.Exception, result, test.Result)
			}
			if pos != len(test.Calls) {
				t.Fatalf("incomplete trace: %d/%d next=%s", pos, len(test.Calls), test.Calls[pos].Name)
			}
			want := wapUBBContext(t, test.After)
			if w == nil || want == nil {
				if w != want {
					t.Fatal("context changed")
				}
				return
			}
			v, expected := reflect.ValueOf(w).Elem(), reflect.ValueOf(want).Elem()
			for i := 0; i < v.NumField(); i++ {
				if v.Field(i).Kind() == reflect.Interface {
					continue
				}
				if !reflect.DeepEqual(v.Field(i).Interface(), expected.Field(i).Interface()) {
					t.Fatalf("context mutation %s", v.Type().Field(i).Name)
				}
			}
		})
	}
	if len(fixture.Cases) != 763 {
		t.Fatal("original UBB coverage changed")
	}
	if realImage && len(fixture.Images) != 23 {
		t.Fatalf("original image vector count changed: %d", len(fixture.Images))
	}
	for n, image := range fixture.Images {
		t.Run("image-"+strconv.Itoa(n), func(t *testing.T) {
			pos := 0
			record := func(call wapExtendCall) error {
				if pos >= len(image.Calls) || !reflect.DeepEqual(call, image.Calls[pos]) {
					t.Fatalf("image step %d changed: %#v", pos, call)
				}
				pos++
				return nil
			}
			peek := func() wapExtendCall {
				if pos >= len(image.Calls) {
					t.Fatal("unexpected image call")
				}
				return image.Calls[pos]
			}
			result, err := ShowWAPImage(image.Source, WAPImageSteps{
				Lower: func(source legacy.Text) (legacy.Text, error) {
					call := peek()
					return call.Result, record(wapExtendCall{Name: "lower", Source: source, Result: call.Result})
				},
				EndsWith: func(source, pattern legacy.Text) (bool, error) {
					call := peek()
					return call.Number == 1, record(wapExtendCall{Name: "ends", Source: source, Args: []legacy.Text{pattern}, Number: call.Number})
				},
			})
			if err != nil || !reflect.DeepEqual(result, image.Result) || pos != len(image.Calls) {
				t.Fatalf("image %d: result/error/trace changed", n)
			}
		})
	}
}

func TestWAPUBBDoesNotHidePendingOrProgrammingErrors(t *testing.T) {
	for _, value := range []string{"plain", "[", "]"} {
		result, err := UBBWAP(legacy.TextFromString(value), nil, WAPUBBSteps{})
		if err != nil || result.String() != value {
			t.Fatal("plain original early return changed")
		}
	}
	if _, err := UBBWAP(legacy.TextFromString("[]"), nil, WAPUBBSteps{}); !errors.Is(err, ErrWAPUBBPending) {
		t.Fatal(err)
	}
	if _, err := UBBWAP(nil, nil, WAPUBBSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	r := &wapUBBRun{}
	func() {
		defer func() {
			if value := recover(); value != "programming" {
				t.Fatalf("programming panic hidden: %v", value)
			}
		}()
		r.catch(func() { panic("programming") }, func() { t.Fatal("programming panic caught") })
	}()
	func() {
		defer func() {
			value := recover()
			failure, ok := value.(wapUBBFailure)
			if !ok || !errors.Is(failure.err, ErrWAPUBBPending) {
				t.Fatalf("pending swallowed: %v", value)
			}
		}()
		r.catch(func() { wapUBBCheck(ErrWAPUBBPending) }, func() { t.Fatal("pending turned into format-error success") })
	}()
}

func TestWAPImageNilAndImmutableBoundary(t *testing.T) {
	value, err := ShowWAPImage(nil, WAPImageSteps{})
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal("original nil image result changed")
	}
	if _, err := ShowWAPImage(legacy.Text{}, WAPImageSteps{}); !errors.Is(err, ErrWAPUBBPending) {
		t.Fatal("missing image culture adapter hidden")
	}
	input := legacy.Text{0xd800, 'X'}
	p := WAPImageSteps{Lower: func(source legacy.Text) (legacy.Text, error) { return source, nil }, EndsWith: func(legacy.Text, legacy.Text) (bool, error) { return false, nil }}
	result, err := ShowWAPImage(input, p)
	if err != nil || !reflect.DeepEqual(result, input) {
		t.Fatal("image UTF-16 lost")
	}
	result[0] = 'Y'
	if input[0] != 0xd800 {
		t.Fatal("image output aliases input")
	}
}
