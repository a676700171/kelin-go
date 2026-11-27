package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func equalReferenceBackURLText(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

// This stub is only for ASCII callback-order tests. Native prefix behavior is
// qualified separately with the actual private CLR culture table below.
func referenceBackURLASCIIStarts(source, prefix legacy.Text) (bool, error) {
	return len(source) >= len(prefix) && slices.Equal(source[:len(prefix)], prefix), nil
}

func TestWAPReferenceBackURLNativeVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "reference_normalize_back_20261109.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "DB9FEEA442AD687151A557C4BFE84D307ACEC0707FF811C0AB02968960DA50C6" {
		t.Fatal("native UTF16 fixture changed")
	}
	// Preserve the original BOM in the provenance hash, not the JSON decoder.
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	var vectors []struct{ Input, Output, Normalized legacy.Text }
	if err := json.Unmarshal(raw, &vectors); err != nil || len(vectors) != 1166 {
		t.Fatal("incomplete native vectors", err, len(vectors))
	}
	if vectors[0].Input != nil || vectors[0].Output != nil || vectors[1].Input == nil || vectors[1].Output == nil || len(vectors[1].Input) != 0 || len(vectors[1].Output) != 0 {
		t.Fatal("fixture null/empty distinction was lost")
	}
	culture := testRuntimeWAPCulture(t)
	steps := WAPReferenceBackURLSteps{StartsWith: culture.StartsWith}
	for i, vector := range vectors {
		decoded, err := legacy.ReferenceHTMLDecode(vector.Input)
		if err != nil || !equalReferenceBackURLText(decoded, vector.Output) {
			t.Fatalf("HtmlDecode vector %d: %v, got %v want %v", i, err, decoded, vector.Output)
		}
		actual, err := NormalizeWAPReferenceBackURL(legacy.TextFromString("1000"), vector.Input, steps)
		if err != nil || !equalReferenceBackURLText(actual, vector.Normalized) {
			t.Fatalf("Normalizer vector %d: %v, got %v want %v", i, err, actual, vector.Normalized)
		}
	}
}

func TestWAPReferenceBackURLDecodeCatchAndNil(t *testing.T) {
	x := legacy.TextFromString
	sentinel := errors.New("actual decoder failure")
	for _, stage := range []string{"URL", "HTML", "nil-HTML"} {
		t.Run(stage, func(t *testing.T) {
			var events []string
			p := WAPReferenceBackURLSteps{
				URLDecode: func(value legacy.Text) (legacy.Text, error) {
					events = append(events, "URL")
					if !equalReferenceBackURLText(value, x("input")) {
						t.Fatal("URL input changed", value)
					}
					if stage == "URL" {
						return nil, sentinel
					}
					return x("decoded"), nil
				},
				HTMLDecode: func(value legacy.Text) (legacy.Text, error) {
					events = append(events, "HTML")
					if !equalReferenceBackURLText(value, x("decoded")) {
						t.Fatal("HTML input changed", value)
					}
					if stage == "nil-HTML" {
						return nil, nil
					}
					return nil, sentinel
				},
				LowerInvariant: func(value legacy.Text) (legacy.Text, error) {
					events = append(events, "lower")
					if value == nil || len(value) != 0 {
						t.Fatal("catch must coalesce to non-null empty", value)
					}
					return value, nil
				},
				StartsWith: func(legacy.Text, legacy.Text) (bool, error) {
					t.Fatal("empty catch result reached StartsWith")
					return false, nil
				},
			}
			actual, err := NormalizeWAPReferenceBackURL(x("1000"), x("input"), p)
			wantEvents := []string{"URL", "HTML", "lower"}
			if stage == "URL" {
				wantEvents = []string{"URL", "lower"}
			}
			if err != nil || !equalReferenceBackURLText(actual, x("wapindex.aspx?siteid=1000")) || !slices.Equal(events, wantEvents) {
				t.Fatal(actual, err, events)
			}
		})
	}
	for _, input := range []legacy.Text{nil, {}} {
		p := WAPReferenceBackURLSteps{URLDecode: func(value legacy.Text) (legacy.Text, error) {
			if value == nil || len(value) != 0 {
				t.Fatal("value ?? empty must precede URLDecode", value)
			}
			return value, nil
		}}
		actual, err := NormalizeWAPReferenceBackURL(nil, input, p)
		if err != nil || !equalReferenceBackURLText(actual, x("wapindex.aspx?siteid=")) {
			t.Fatal(actual, err)
		}
	}
}

func TestWAPReferenceBackURLReachedDependencies(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{nil, {}, x("'"), x("<x>"), x("a\nb")} {
		actual, err := NormalizeWAPReferenceBackURL(x("1000"), value, WAPReferenceBackURLSteps{})
		if err != nil || !equalReferenceBackURLText(actual, x("wapindex.aspx?siteid=1000")) {
			t.Fatal("early invalid value reached missing StartsWith", actual, err)
		}
	}
	if _, err := NormalizeWAPReferenceBackURL(x("1000"), x("bbs/x"), WAPReferenceBackURLSteps{}); !errors.Is(err, ErrWAPReferenceActivityPending) {
		t.Fatal("reached StartsWith dependency was hidden", err)
	}
	sentinel := errors.New("outside decode catch")
	if _, err := NormalizeWAPReferenceBackURL(x("1000"), x(""), WAPReferenceBackURLSteps{LowerInvariant: func(legacy.Text) (legacy.Text, error) { return nil, sentinel }}); err != sentinel {
		t.Fatal("LowerInvariant error was folded into decode fallback", err)
	}
	if _, err := NormalizeWAPReferenceBackURL(x("1000"), x("bbs/x"), WAPReferenceBackURLSteps{StartsWith: func(legacy.Text, legacy.Text) (bool, error) { return false, sentinel }}); err != sentinel {
		t.Fatal("StartsWith error was folded into fallback", err)
	}
}

func TestWAPReferenceRequireLoginExactGuest(t *testing.T) {
	for _, user := range []legacy.Text{nil, {}, legacy.TextFromString("00"), legacy.TextFromString(" 0"), legacy.TextFromString("0 "), legacy.TextFromString("0\x00"), legacy.TextFromString("7")} {
		p := WAPReferenceRequireLoginSteps{
			Normalize: WAPReferenceBackURLSteps{URLDecode: func(legacy.Text) (legacy.Text, error) {
				t.Fatal("non-exact guest normalized back URL")
				return nil, nil
			}},
			WAPRequireLoginSteps: WAPRequireLoginSteps{Response: func() (*WAPPageResponse, error) { t.Fatal("non-exact guest reached Response"); return nil, nil }},
		}
		if err := RequireWAPReferenceLogin(nil, user, nil, p); err != nil {
			t.Fatal("non-exact guest reached state dependency", user, err)
		}
	}
	if err := RequireWAPReferenceLogin(nil, legacy.TextFromString("0"), nil, WAPReferenceRequireLoginSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("guest null state changed", err)
	}
}

func TestWAPReferenceRequireLoginLiveFieldsAndOrder(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("http://old/"), x("7"), x("8"), x("must-not-append")
	var events []string
	stop := errors.New("controlled redirect termination")
	p := WAPReferenceRequireLoginSteps{
		Normalize: WAPReferenceBackURLSteps{
			URLDecode: func(value legacy.Text) (legacy.Text, error) { events = append(events, "URL"); return value, nil },
			HTMLDecode: func(value legacy.Text) (legacy.Text, error) {
				events = append(events, "HTML")
				return value.Replace("&amp;", "&"), nil
			},
			LowerInvariant: func(value legacy.Text) (legacy.Text, error) { events = append(events, "lower"); return value, nil },
			StartsWith:     referenceBackURLASCIIStarts,
		},
		WAPRequireLoginSteps: WAPRequireLoginSteps{
			Response: func() (*WAPPageResponse, error) {
				events = append(events, "response")
				s.HTTPStart, s.SiteID, s.ClassID = x("http://live/"), x("11"), x("12")
				return &WAPPageResponse{Redirect: func(target legacy.Text) error {
					events = append(events, "redirect")
					want := x("http://live/waplogin.aspx?siteid=11&classid=12&backurl=return.aspx%3fx%3d1%26y%3d2")
					if !equalReferenceBackURLText(target, want) {
						t.Fatal("stale prefix or appended sid", target, want)
					}
					return stop
				}}, nil
			},
			URLEncode: func(value legacy.Text) (legacy.Text, error) {
				events = append(events, "encode")
				if !equalReferenceBackURLText(value, x("return.aspx?x=1&y=2")) {
					t.Fatal("back URL normalization order changed", value)
				}
				s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("wrong/"), x("99"), x("98"), x("late")
				return x(legacy.URLEncode(value)), nil
			},
		},
	}
	err := RequireWAPReferenceLogin(s, x("0"), x("return.aspx?x=1&amp;y=2"), p)
	if err != stop || !slices.Equal(events, []string{"URL", "HTML", "lower", "response", "encode", "redirect"}) {
		t.Fatal(err, events)
	}
}

func TestWAPReferenceRequireLoginNullResponseAndFailures(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.SiteID, s.ClassID, s.HTTPStart = x("1000"), x("0"), x("http://fixture/")
	sentinel := errors.New("response/encode failure")
	for _, stage := range []string{"Response", "Encode", "nil-Response", "nil-Redirect", "missing-Encode", "missing-Response"} {
		t.Run(stage, func(t *testing.T) {
			var events []string
			p := WAPReferenceRequireLoginSteps{
				Normalize: WAPReferenceBackURLSteps{StartsWith: referenceBackURLASCIIStarts},
				WAPRequireLoginSteps: WAPRequireLoginSteps{
					Response: func() (*WAPPageResponse, error) {
						events = append(events, "response")
						if stage == "Response" {
							return nil, sentinel
						}
						if stage == "nil-Response" || stage == "Encode" {
							return nil, nil
						}
						if stage == "nil-Redirect" {
							return &WAPPageResponse{}, nil
						}
						return &WAPPageResponse{Redirect: func(legacy.Text) error { t.Fatal("failed boundary reached Redirect"); return nil }}, nil
					},
					URLEncode: func(legacy.Text) (legacy.Text, error) {
						events = append(events, "encode")
						if stage == "Encode" {
							return nil, sentinel
						}
						return x("encoded"), nil
					},
				},
			}
			if stage == "missing-Encode" {
				p.URLEncode = nil
			}
			if stage == "missing-Response" {
				p.Response = nil
			}
			err := RequireWAPReferenceLogin(s, x("0"), x("bbs/x"), p)
			switch stage {
			case "Response":
				if err != sentinel || !slices.Equal(events, []string{"response"}) {
					t.Fatal(err, events)
				}
			case "Encode":
				if err != sentinel || !slices.Equal(events, []string{"response", "encode"}) {
					t.Fatal("null receiver checked before encode error", err, events)
				}
			case "nil-Response":
				if !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(events, []string{"response", "encode"}) {
					t.Fatal(err, events)
				}
			case "nil-Redirect":
				if !errors.Is(err, ErrWAPReferenceActivityPending) || !slices.Equal(events, []string{"response", "encode"}) {
					t.Fatal(err, events)
				}
			case "missing-Encode":
				if !errors.Is(err, ErrWAPReferenceActivityPending) || !slices.Equal(events, []string{"response"}) {
					t.Fatal(err, events)
				}
			case "missing-Response":
				if !errors.Is(err, ErrWAPReferenceActivityPending) || len(events) != 0 {
					t.Fatal(err, events)
				}
			}
		})
	}
}

func TestWAPReferenceRequireLoginNilBackFallback(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.SiteID, s.ClassID, s.HTTPStart, s.SID = x("1000"), x("0"), x("http://fixture/"), x("do-not-append")
	var actual legacy.Text
	p := WAPReferenceRequireLoginSteps{WAPRequireLoginSteps: WAPRequireLoginSteps{
		Response: func() (*WAPPageResponse, error) {
			return &WAPPageResponse{Redirect: func(target legacy.Text) error { actual = slices.Clone(target); return nil }}, nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			if !equalReferenceBackURLText(value, x("wapindex.aspx?siteid=1000")) {
				t.Fatal("nil back did not normalize to fallback", value)
			}
			return x(legacy.URLEncode(value)), nil
		},
	}}
	if err := RequireWAPReferenceLogin(s, x("0"), nil, p); err != nil || !equalReferenceBackURLText(actual, x("http://fixture/waplogin.aspx?siteid=1000&classid=0&backurl=wapindex.aspx%3fsiteid%3d1000")) {
		t.Fatal(err, actual)
	}
}
