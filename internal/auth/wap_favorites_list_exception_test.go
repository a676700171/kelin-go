package auth

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// This replay proves only the captured CLR catch frames, not original HTTP,
// rendering, login, or SQL behavior. All storage and lifecycle calls fail closed.
type favoritesExceptionSnapshot struct {
	Key            legacy.Text `json:"key"`
	Condition      legacy.Text `json:"condition"`
	ERROR          legacy.Text `json:"ERROR"`
	LinkURL        legacy.Text `json:"linkURL"`
	LinkTOP        legacy.Text `json:"linkTOP"`
	FavoriteTypeID legacy.Text `json:"favtypeid"`
	PageSize       int64       `json:"pageSize"`
	Total          int64       `json:"total"`
	CurrentPage    int64       `json:"CurrentPage"`
	Index          int64       `json:"index"`
}

type favoritesExceptionCapture struct {
	ID               string                     `json:"id"`
	Query            string                     `json:"query"`
	TotalInput       string                     `json:"total_input"`
	PageInput        string                     `json:"page_input"`
	SiteNull         bool                       `json:"site_null"`
	SitePageSize     int64                      `json:"site_page_size"`
	ExpectedType     string                     `json:"expected_type"`
	ERROR            legacy.Text                `json:"error_utf16"`
	ErrorSHA256      string                     `json:"error_sha256"`
	FirstChanceTypes []string                   `json:"first_chance_types"`
	UniqueObjects    int                        `json:"unique_exception_objects"`
	MatchedObjects   int                        `json:"matched_exception_objects"`
	MatchingIndices  []int                      `json:"matching_event_indices"`
	Before           favoritesExceptionSnapshot `json:"before"`
	After            favoritesExceptionSnapshot `json:"after"`
	UnflushedEmpty   bool                       `json:"unflushed_worker_output_empty"`
	WritesExcluded   bool                       `json:"response_write_excluded_by_source_path"`
	SessionPreserved bool                       `json:"session_preserved"`
}

type favoritesExceptionSpec struct {
	id, total, page, exceptionType, stage string
	size                                  int64
	nullSite                              bool
	afterSize, afterTotal                 int64
	cause                                 error
}

func favoritesExceptionSpecs() []favoritesExceptionSpec {
	return []favoritesExceptionSpec{
		{"null_site", "1", "1", "System.NullReferenceException", "site-reference", 10, true, 10, 0, legacy.ErrCLRNullString},
		{"site_size_overflow", "1", "1", "System.OverflowException", "site-int32", 2147483648, false, 10, 0, legacy.ErrCLROverflow},
		{"total_format", "junk", "1", "System.FormatException", "total-parse", 10, false, 10, 0, legacy.ErrCLRFormat},
		{"total_overflow", "9223372036854775808", "1", "System.OverflowException", "total-parse", 10, false, 10, 0, legacy.ErrCLROverflow},
		{"page_format", "1", "junk", "System.FormatException", "page-parse", 10, false, 10, 1, legacy.ErrCLRFormat},
		{"page_overflow", "1", "9223372036854775808", "System.OverflowException", "page-parse", 10, false, 10, 1, legacy.ErrCLROverflow},
		{"total_int32_overflow", "2147483648", "1", "System.OverflowException", "total-int32", 10, false, 10, 2147483648, legacy.ErrCLROverflow},
		{"zero_page_size", "1", "1", "System.DivideByZeroException", "check-current-page", 0, false, 0, 1, nil},
	}
}

func favoritesExceptionSHA(value []byte) string {
	hash := sha256.Sum256(value)
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

func favoritesExceptionTextSHA(value legacy.Text) string {
	bytes := make([]byte, len(value)*2)
	for i, unit := range value {
		binary.LittleEndian.PutUint16(bytes[i*2:], unit)
	}
	return favoritesExceptionSHA(bytes)
}

func favoritesExceptionSnapshotOf(s *WAPFavoritesListState) favoritesExceptionSnapshot {
	return favoritesExceptionSnapshot{s.Key, s.Condition, s.ERROR, s.LinkURL, s.LinkTOP, s.FavoriteTypeID,
		s.PageSize, s.Total, s.CurrentPage, s.Index}
}

func favoritesExceptionInitialSnapshot() favoritesExceptionSnapshot {
	x := legacy.TextFromString
	return favoritesExceptionSnapshot{x(""), x(""), x(""), x(""), x(""), x("0"), 10, 0, 1, 0}
}

func favoritesExceptionLoadCapture(t *testing.T) []favoritesExceptionCapture {
	t.Helper()
	raw, err := os.ReadFile("testdata/favorites_exception_clr_20261110.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := favoritesExceptionSHA(raw); got != "9B014485A4C8F5395D72A101B6126F9E1EAB5FA6364C78117CCC422BE1A6D764" {
		t.Fatalf("original capture bytes changed: %s", got)
	}
	var capture struct {
		Schema    int                         `json:"schema"`
		Complete  bool                        `json:"complete"`
		Scope     string                      `json:"scope"`
		Culture   string                      `json:"culture"`
		UICulture string                      `json:"ui_culture"`
		Cases     []favoritesExceptionCapture `json:"cases"`
	}
	if err := json.Unmarshal(raw, &capture); err != nil {
		t.Fatal(err)
	}
	if capture.Schema != 1 || !capture.Complete || capture.Culture != "zh-CN" || capture.UICulture != "zh-CN" ||
		capture.Scope != "Original FavList.showclass CLR-only catch frames; no Page_Load, rendering, login or SQL; invalid connection string" {
		t.Fatal("capture scope or completion differs")
	}
	specs := favoritesExceptionSpecs()
	if len(capture.Cases) != len(specs) {
		t.Fatalf("capture membership: %d", len(capture.Cases))
	}
	seen := map[string]bool{}
	for i, c := range capture.Cases {
		want := specs[i]
		if seen[c.ID] || c.ID != want.id || c.TotalInput != want.total || c.PageInput != want.page ||
			c.SitePageSize != want.size || c.SiteNull != want.nullSite || c.ExpectedType != want.exceptionType ||
			c.Query != "key=x&getTotal="+want.total+"&page="+want.page {
			t.Fatalf("capture exact membership/input differs: %#v", c)
		}
		seen[c.ID] = true
		if len(c.ERROR) == 0 || favoritesExceptionTextSHA(c.ERROR) != c.ErrorSHA256 || !reflect.DeepEqual(c.ERROR, c.After.ERROR) {
			t.Fatalf("capture ERROR/UTF16LE/hash differs: %s", c.ID)
		}
		if !strings.HasPrefix(c.ERROR.String(), c.ExpectedType+":") || !strings.HasSuffix(c.ERROR.String(), "KeLin.WebSite.bbs.FavList.showclass()") {
			t.Fatalf("capture caller/type differs: %s", c.ID)
		}
		// The JSON stores match metadata, not persistent CLR object identities.
		if c.UniqueObjects != 1 || c.MatchedObjects != 1 || !reflect.DeepEqual(c.FirstChanceTypes, []string{c.ExpectedType}) ||
			!reflect.DeepEqual(c.MatchingIndices, []int{0}) || !c.UnflushedEmpty || !c.WritesExcluded || !c.SessionPreserved {
			t.Fatalf("capture native-object association/effect assertions differ: %s", c.ID)
		}
		if !reflect.DeepEqual(c.Before, favoritesExceptionInitialSnapshot()) || c.After.PageSize != want.afterSize ||
			c.After.Total != want.afterTotal || c.After.CurrentPage != 1 || c.After.Index != 0 ||
			!reflect.DeepEqual(c.After.Key, legacy.TextFromString("x")) || !reflect.DeepEqual(c.After.FavoriteTypeID, legacy.TextFromString("0")) ||
			!reflect.DeepEqual(c.After.Condition, legacy.TextFromString(" siteid = 1000 and userid=42 and title like '%x%'")) {
			t.Fatalf("capture partial fields differ: %s", c.ID)
		}
		if (len(c.After.LinkURL) != 0) != (c.ID == "total_int32_overflow") || (len(c.After.LinkTOP) != 0) != (c.ID == "total_int32_overflow") {
			t.Fatalf("capture pager assignment boundary differs: %s", c.ID)
		}
	}
	return capture.Cases
}

func favoritesExceptionFrame(t *testing.T, spec favoritesExceptionSpec) (*WAPFavoritesListState, WAPFavoritesListPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPFavoritesListState(x("native-favorites-exceptions"))
	s.SiteID, s.UserID, s.ClassID, s.SID = x("1000"), x("42"), x("0"), x("")
	s.HTTPStart, s.Ver, s.Lang = x("http://fixture.invalid/"), x("2"), x("1")
	s.Action, s.BackURL, s.FavoriteTypeID = x("class"), x("myfile.aspx?siteid=1000"), x("0")
	s.Key, s.Condition, s.ERROR, s.LinkURL, s.LinkTOP = x(""), x(""), x(""), x(""), x("")
	s.PageSize, s.Total, s.CurrentPage, s.Index, s.KK = 10, 0, 1, 0, 1
	s.List, s.Book = nil, nil
	if !spec.nullSite {
		s.Site = &struct{ size int64 }{spec.size}
	} else {
		s.Site = nil
	}
	trace := []string{}
	details := &struct{}{}
	forbiddenText := func(legacy.Text) (legacy.Text, error) {
		t.Fatal("unexpected lifecycle/render call")
		return nil, ErrWAPFavoritesPending
	}
	p := WAPFavoritesListPageSteps{WAPMyFavoritesPageSteps: WAPMyFavoritesPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "request:"+name.String())
			switch name.String() {
			case "key":
				return x("x"), nil
			case "getTotal":
				return x(spec.total), nil
			case "page":
				return x(spec.page), nil
			default:
				t.Fatal("unexpected request name")
				return nil, ErrWAPFavoritesPending
			}
		},
		QueryValue: forbiddenText, FormValue: forbiddenText, URLDecode: forbiddenText, URLtoWAP: forbiddenText,
		IsLogin: func(legacy.Text, legacy.Text) error { t.Fatal("unexpected login"); return ErrWAPFavoritesPending },
		NewDetails: func(instance legacy.Text) (any, error) {
			trace = append(trace, "new-details")
			if instance.String() != "native-favorites-exceptions" {
				t.Fatal("constructor instance changed")
			}
			return details, nil
		},
		NewSubjects: func(legacy.Text) (any, error) {
			t.Fatal("unexpected subject constructor")
			return nil, ErrWAPFavoritesPending
		},
		DetailList: func(any, WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) {
			t.Fatal("unexpected DAL list")
			return nil, ErrWAPFavoritesPending
		},
		SubjectList: func(any, WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error) {
			t.Fatal("unexpected subject list")
			return nil, ErrWAPFavoritesPending
		},
		ErrorToString: forbiddenText,
		ExceptionText: func(err error) (legacy.Text, error) {
			trace = append(trace, "exception")
			return WAPFavoritesListExceptionText(err)
		},
	}}
	p.SiteNumber = func(owner any, field string) (int64, error) {
		trace = append(trace, "size")
		if owner != s.Site || field != "MaxPerPage_Default" {
			t.Fatal("site property receiver differs")
		}
		return spec.size, nil
	}
	p.Count = func(any, legacy.Text) (int32, error) {
		t.Fatal("unexpected DAL count")
		return 0, ErrWAPFavoritesPending
	}
	p.CheckCurrentPage = func(total, size, current int64) (int64, error) {
		trace = append(trace, "check")
		return WAPCheckCurrentPage(total, size, current)
	}
	p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
		trace = append(trace, "encode:"+value.String())
		return x(legacy.URLEncode(value)), nil
	}
	p.PageLinkTOP = func(ver, lang legacy.Text, total, size, current int64, url legacy.Text) (legacy.Text, error) {
		trace = append(trace, "top")
		return WAPGetPageLinkShowTOP(ver, lang, total, size, current, url)
	}
	p.PageLink = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
		t.Fatal("uncaptured lower pager reached")
		return nil, ErrWAPFavoritesPending
	}
	p.Subject = func(any, int64) (*WAPFavoriteSubject, error) {
		t.Fatal("unexpected subject lookup")
		return nil, ErrWAPFavoritesPending
	}
	return s, p, &trace
}

func favoritesExceptionTrace(spec favoritesExceptionSpec) []string {
	trace := []string{"request:key"}
	if spec.stage != "site-reference" {
		trace = append(trace, "size")
	}
	if spec.stage != "site-reference" && spec.stage != "site-int32" {
		trace = append(trace, "new-details", "request:getTotal", "request:getTotal")
		if spec.stage != "total-parse" {
			trace = append(trace, "request:page", "request:page", "check")
			if spec.stage == "page-parse" {
				trace = trace[:len(trace)-1]
			}
			if spec.stage == "total-int32" {
				trace = append(trace, "encode:x", "encode:myfile.aspx?siteid=1000", "top")
			}
		}
	}
	return append(trace, "exception")
}

func TestWAPFavoritesListExceptionCapturedCLRFrames(t *testing.T) {
	capture := favoritesExceptionLoadCapture(t)
	for i, spec := range favoritesExceptionSpecs() {
		t.Run(spec.id, func(t *testing.T) {
			s, p, trace := favoritesExceptionFrame(t, spec)
			if !reflect.DeepEqual(favoritesExceptionSnapshotOf(s), capture[i].Before) {
				t.Fatal("initial frame differs")
			}
			formatter := p.ExceptionText
			calls := 0
			p.ExceptionText = func(err error) (legacy.Text, error) {
				calls++
				wrapped, ok := err.(*wapFavoritesListException)
				if !ok || wrapped.stage != spec.stage || wrapped.Unwrap() == nil || wrapped.Error() != wrapped.Unwrap().Error() {
					t.Fatalf("throw site or unwrap differs: %#v", err)
				}
				if spec.cause != nil && !errors.Is(err, spec.cause) {
					t.Fatal("native cause lost")
				}
				if spec.cause == nil {
					var arithmetic *WAPPaginationArithmeticError
					if !errors.As(err, &arithmetic) || arithmetic.Kind != spec.exceptionType {
						t.Fatal("arithmetic cause differs")
					}
				}
				text, textErr := WAPFavoritesListExceptionText(err)
				if textErr != nil || !reflect.DeepEqual(text, capture[i].ERROR) {
					t.Fatalf("direct native ERROR differs: %v", textErr)
				}
				return formatter(err)
			}
			if err := ShowWAPFavoritesList(s, p); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || !reflect.DeepEqual(*trace, favoritesExceptionTrace(spec)) {
				t.Fatalf("native call order differs: %v", *trace)
			}
			if !reflect.DeepEqual(favoritesExceptionSnapshotOf(s), capture[i].After) || s.List != nil || s.Book != nil {
				t.Fatalf("native after fields differ: %#v", favoritesExceptionSnapshotOf(s))
			}
			if favoritesExceptionTextSHA(s.ERROR) != capture[i].ErrorSHA256 {
				t.Fatal("Go ERROR UTF16LE hash differs")
			}
		})
	}
}

func TestWAPFavoritesListExceptionUncapturedStagesAndUnwrap(t *testing.T) {
	var nilWrapper *wapFavoritesListException
	var nilArithmetic *WAPPaginationArithmeticError
	arithmetic := &WAPPaginationArithmeticError{Kind: "System.DivideByZeroException"}
	valid := favoritesListException("total-parse", legacy.ErrCLRFormat)
	if favoritesListException("total-parse", nil) != nil {
		t.Fatal("nil cause created a wrapper")
	}
	if valid.Error() != legacy.ErrCLRFormat.Error() || !errors.Is(valid, legacy.ErrCLRFormat) || errors.Unwrap(valid) != legacy.ErrCLRFormat {
		t.Fatal("wrapper Error/Unwrap changed original cause")
	}
	tests := []struct {
		name string
		err  error
	}{
		{"nil", nil}, {"typed-nil", nilWrapper},
		{"bare-null", legacy.ErrCLRNullString}, {"bare-format", legacy.ErrCLRFormat}, {"bare-overflow", legacy.ErrCLROverflow},
		{"bare-arithmetic", arithmetic}, {"wrong-stage", favoritesListException("DAL", legacy.ErrCLRFormat)},
		{"outer-wrapper", fmt.Errorf("outer: %w", valid)},
		{"cause-wrapper", favoritesListException("total-parse", fmt.Errorf("inner: %w", legacy.ErrCLRFormat))},
		{"site-reference-wrong-cause", favoritesListException("site-reference", legacy.ErrCLRFormat)},
		{"site-int32-wrong-cause", favoritesListException("site-int32", legacy.ErrCLRFormat)},
		{"total-int32-wrong-cause", favoritesListException("total-int32", legacy.ErrCLRNullString)},
		{"total-parse-wrong-cause", favoritesListException("total-parse", legacy.ErrCLRNullString)},
		{"page-parse-wrong-cause", favoritesListException("page-parse", legacy.ErrCLRNullString)},
		{"check-wrong-cause", favoritesListException("check-current-page", legacy.ErrCLROverflow)},
		{"check-typed-nil", favoritesListException("check-current-page", nilArithmetic)},
		{"check-overflow", favoritesListException("check-current-page", &WAPPaginationArithmeticError{Kind: "System.OverflowException"})},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			text, err := WAPFavoritesListExceptionText(tc.err)
			if text != nil || !errors.Is(err, ErrWAPFavoritesPending) {
				t.Fatalf("uncaptured error gained a native stack: %v / %v", text, err)
			}
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatal("pending result lost the original error")
			}
		})
	}
}

func TestWAPFavoritesListExceptionInjectedSentinelsDoNotGainStages(t *testing.T) {
	for _, stage := range []string{"key", "site", "constructor", "total-getter", "page-getter", "count", "DAL"} {
		t.Run(stage, func(t *testing.T) {
			spec := favoritesExceptionSpecs()[2]
			spec.total, spec.page = "1", "1"
			s, p, _ := favoritesExceptionFrame(t, spec)
			failure := legacy.ErrCLRFormat
			request := p.RequestValue
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == stage || (stage == "total-getter" && name.String() == "getTotal") || (stage == "page-getter" && name.String() == "page") {
					return nil, failure
				}
				if stage == "count" && name.String() == "getTotal" {
					return legacy.TextFromString(""), nil
				}
				return request(name)
			}
			switch stage {
			case "site":
				p.SiteNumber = func(any, string) (int64, error) { return 0, legacy.ErrCLROverflow }
				failure = legacy.ErrCLROverflow
			case "constructor":
				p.NewDetails = func(legacy.Text) (any, error) { return nil, failure }
			case "count":
				p.Count = func(any, legacy.Text) (int32, error) { return 0, failure }
			case "DAL":
				p.PageLink = WAPGetPageLink
				p.DetailList = func(any, WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) { return nil, failure }
			}
			calls := 0
			p.ExceptionText = func(err error) (legacy.Text, error) {
				calls++
				if err != failure {
					t.Fatalf("injected error mislabeled: %#v", err)
				}
				return WAPFavoritesListExceptionText(err)
			}
			err := ShowWAPFavoritesList(s, p)
			if !errors.Is(err, failure) || s.ERROR.String() != "" || s.List != nil || s.Book != nil {
				t.Fatalf("injected failure changed catch state: %v", err)
			}
			if stage == "key" {
				if calls != 0 || errors.Is(err, ErrWAPFavoritesPending) || s.Condition.String() != "" {
					t.Fatal("key getter moved into inner catch")
				}
			} else if calls != 1 || !errors.Is(err, ErrWAPFavoritesPending) {
				t.Fatal("uncaptured dependency failure was formatted")
			}
		})
	}
}

func TestWAPFavoritesListExceptionPendingRetainsERROR(t *testing.T) {
	for _, mode := range []string{"favorites", "request", "classified", "missing"} {
		t.Run(mode, func(t *testing.T) {
			s, p, _ := favoritesExceptionFrame(t, favoritesExceptionSpecs()[2])
			s.ERROR = legacy.TextFromString("prior ERROR")
			failure := error(ErrWAPFavoritesPending)
			switch mode {
			case "request":
				failure = ErrWAPRequestValuePending
			case "classified":
				failure = errors.New("caller dependency pending")
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			case "missing":
				p.NewDetails = nil
			}
			if mode != "missing" {
				p.NewDetails = func(legacy.Text) (any, error) { return nil, failure }
			}
			p.ExceptionText = func(error) (legacy.Text, error) {
				t.Fatal("pending reached formatter")
				return nil, ErrWAPFavoritesPending
			}
			err := ShowWAPFavoritesList(s, p)
			if err == nil || (mode != "missing" && !errors.Is(err, failure)) || (mode == "missing" && !errors.Is(err, ErrWAPFavoritesPending)) ||
				s.ERROR.String() != "prior ERROR" || s.List != nil || s.Book != nil {
				t.Fatalf("pending state changed: %v", err)
			}
		})
	}
}

func TestWAPFavoritesListExceptionSecondGetterAssignmentBoundaries(t *testing.T) {
	for _, field := range []string{"getTotal", "page"} {
		for _, mode := range []string{"parse", "dependency"} {
			t.Run(field+"/"+mode, func(t *testing.T) {
				spec := favoritesExceptionSpecs()[2]
				spec.total, spec.page = "1", "1"
				s, p, trace := favoritesExceptionFrame(t, spec)
				s.Total, s.CurrentPage, s.Index = 77, 9, 88
				reads := map[string]int{}
				request := p.RequestValue
				p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
					key := name.String()
					reads[key]++
					if key == field {
						*trace = append(*trace, "request:"+key)
						if reads[key] == 1 {
							return legacy.TextFromString("nonempty guard only"), nil
						}
						if reads[key] != 2 {
							t.Fatal("extra getter read")
						}
						if mode == "dependency" {
							return nil, legacy.ErrCLRFormat
						}
						return legacy.TextFromString("junk"), nil
					}
					return request(name)
				}
				calls := 0
				p.ExceptionText = func(err error) (legacy.Text, error) {
					calls++
					if mode == "dependency" {
						if err != legacy.ErrCLRFormat {
							t.Fatal("getter error mislabeled as parse")
						}
					} else {
						wrapped, ok := err.(*wapFavoritesListException)
						stage := "total-parse"
						if field == "page" {
							stage = "page-parse"
						}
						if !ok || wrapped.stage != stage || !errors.Is(err, legacy.ErrCLRFormat) {
							t.Fatal("second value lost parse stage")
						}
					}
					return WAPFavoritesListExceptionText(err)
				}
				err := ShowWAPFavoritesList(s, p)
				wantTotal := int64(77)
				if field == "page" {
					wantTotal = 1
				}
				if reads["key"] != 1 || reads[field] != 2 || (field == "getTotal" && reads["page"] != 0) ||
					(field == "page" && reads["getTotal"] != 2) || calls != 1 || s.Total != wantTotal || s.CurrentPage != 9 || s.Index != 88 ||
					s.PageSize != 10 || s.Key.String() != "x" || s.Condition.String() != " siteid = 1000 and userid=42 and title like '%x%'" ||
					s.LinkURL.String() != "" || s.LinkTOP.String() != "" || s.List != nil || s.Book != nil {
					t.Fatal("second getter partial state differs")
				}
				if mode == "dependency" {
					if !errors.Is(err, ErrWAPFavoritesPending) || !errors.Is(err, legacy.ErrCLRFormat) || s.ERROR.String() != "" {
						t.Fatalf("dependency gained a captured stack: %v", err)
					}
				} else if err != nil || !reflect.DeepEqual(s.ERROR, favoritesExceptionLoadCapture(t)[2].ERROR) {
					t.Fatalf("second value parse ERROR differs: %v", err)
				}
			})
		}
	}
}
