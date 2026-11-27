package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSiteChecksAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_site_check.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "751D13927A966E0BF06C55843808A9B76298C58B1837D5DC5DF25664CD06EF60" {
		t.Fatal("original site check vectors changed")
	}
	var fixture struct {
		Trimmed []uint16 `json:"trimmed_units"`
		Cases   []struct {
			Method string
			Site   *struct {
				SiteID                                  int64 `json:"site_id"`
				Valid, Locked                           int64
				Manager, Version, Filter, Mobile, Email *string
			}
			UserID   *string `json:"user_id"`
			IPUA     *string `json:"ip_ua"`
			Value    *string
			Index    int32
			ConfigUA *string `json:"config_ua"`
			ConfigIP *string `json:"config_ip"`
			Admin    *string
			Failure  string
			Real     bool
			AllowUA  bool `json:"allow_ua"`
			AllowIP  bool `json:"allow_ip"`
			Result   struct {
				Text    *string
				Number  *int64
				Allowed *bool
				Error   *string
				Message *string `json:"error_message"`
				Events  []string
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 1669 || len(fixture.Trimmed) != 25 {
		t.Fatal("incomplete site check coverage")
	}
	for cp := 0; cp <= 65535; cp++ {
		trimmed := len(legacy.Text{uint16(cp)}.Trim()) == 0
		if trimmed != slices.Contains(fixture.Trimmed, uint16(cp)) {
			t.Fatalf("CLR Trim differs at U+%04X", cp)
		}
	}
	searches, nonOrdinal, integrated := 0, 0, 0
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprintf("%s/%d", c.Method, n), func(t *testing.T) {
			var site *WAPSiteCheckData
			if c.Site != nil {
				site = &WAPSiteCheckData{SiteID: c.Site.SiteID, Valid: c.Site.Valid, LockUser: c.Site.Locked,
					ManagerLevel: unhexSIDText(t, c.Site.Manager), Version: unhexSIDText(t, c.Site.Version), UAFilter: unhexSIDText(t, c.Site.Filter),
					Mobile: unhexSIDText(t, c.Site.Mobile), Email: unhexSIDText(t, c.Site.Email)}
			}
			before, _ := json.Marshal(site)
			events := []string{}
			event := func(kind, value string) error {
				actual := kind + ":" + value
				if len(events) >= len(c.Result.Events) || actual != c.Result.Events[len(events)] {
					t.Fatalf("event %d: %q does not match original sequence", len(events), actual)
				}
				events = append(events, actual)
				if c.Failure == kind {
					return errors.New("probe:" + kind)
				}
				return nil
			}
			indexOf := func(source, value legacy.Text) (int, error) {
				if err := event("index", responseProbeHex(source)+":"+responseProbeHex(value)); err != nil {
					return 0, err
				}
				// Replay only this explicitly unresolved dependency. Verify exact
				// UTF-16 operands before consuming the original CLR result.
				if len(events) >= len(c.Result.Events) || !strings.HasPrefix(c.Result.Events[len(events)], "index-result:") {
					t.Fatal("missing original culture-search result")
				}
				valueText := strings.TrimPrefix(c.Result.Events[len(events)], "index-result:")
				result, err := strconv.Atoi(valueText)
				if err != nil {
					t.Fatal(err)
				}
				searches++
				ordinal := -1
				for pos := 0; pos+len(value) <= len(source); pos++ {
					if slices.Equal(source[pos:pos+len(value)], value) {
						ordinal = pos
						break
					}
				}
				if (ordinal >= 0) != (result >= 0) {
					nonOrdinal++
				}
				return result, event("index-result", valueText)
			}
			ipNumber := func(value legacy.Text) (int64, error) {
				if err := event("ip-number", responseProbeHex(value)); err != nil {
					return 0, err
				}
				result, err := legacy.WAPIPToNumber(value)
				if err != nil {
					return 0, err
				}
				return result, event("ip-number-result", strconv.FormatInt(result, 10))
			}
			access := WAPMobileAccess{IndexOf: indexOf, IPNumber: ipNumber, Config: func(key string) (legacy.Text, error) {
				if err := event("config", responseProbeHex(legacy.TextFromString(key))); err != nil {
					return nil, err
				}
				switch key {
				case "KL_Allow_UA":
					return unhexSIDText(t, c.ConfigUA), nil
				case "KL_Allow_IP":
					return unhexSIDText(t, c.ConfigIP), nil
				default:
					t.Fatal("unexpected config", key)
					return nil, nil
				}
			}}
			boolText := func(value bool) string {
				if value {
					return "1"
				}
				return "0"
			}
			checker := WAPSiteCheck{IndexOf: indexOf, AdminInfo: func(kind legacy.Text) (legacy.Text, error) {
				return unhexSIDText(t, c.Admin), event("admin", responseProbeHex(kind))
			},
				SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
					if err := event("default", responseProbeHex(value)+":"+strconv.Itoa(int(index))); err != nil {
						return nil, err
					}
					result := legacy.WAPSiteDefault(value, index)
					return result, event("default-result", responseProbeHex(result))
				},
				AllowUA: func(value legacy.Text) (bool, error) {
					if err := event("ua", responseProbeHex(value)); err != nil {
						return false, err
					}
					result := c.AllowUA
					if c.Real {
						var err error
						result, err = access.AllowUA(value)
						if err != nil {
							return false, err
						}
					}
					return result, event("ua-result", boolText(result))
				},
				AllowIP: func(value legacy.Text) (bool, error) {
					if err := event("ip", responseProbeHex(value)); err != nil {
						return false, err
					}
					result := c.AllowIP
					if c.Real {
						var err error
						result, err = access.AllowIP(value)
						if err != nil {
							return false, err
						}
					}
					return result, event("ip-result", boolText(result))
				},
			}
			var text legacy.Text
			var number *int64
			var allowed *bool
			var err error
			value := unhexSIDText(t, c.Value)
			switch c.Method {
			case "site":
				text, err = checker.Check(site, unhexSIDText(t, c.IPUA), unhexSIDText(t, c.UserID))
				if c.Real {
					integrated++
				}
			case "number":
				var result int64
				result, err = legacy.WAPIPToNumber(value)
				if err == nil {
					number = &result
				}
			case "ip":
				var result bool
				result, err = access.AllowIP(value)
				if err == nil {
					allowed = &result
				}
			case "ua":
				var result bool
				result, err = access.AllowUA(value)
				if err == nil {
					allowed = &result
				}
			case "default":
				text = legacy.WAPSiteDefault(value, c.Index)
			default:
				t.Fatal("unknown case method", c.Method)
			}
			if c.Result.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				switch *c.Result.Error {
				case "System.NullReferenceException":
					if !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("wrong null error", err)
					}
				case "System.IndexOutOfRangeException":
					if !errors.Is(err, ErrWAPSiteCheckIndex) {
						t.Fatal("wrong index error", err)
					}
				case "System.FormatException":
					if !errors.Is(err, legacy.ErrCLRFormat) {
						t.Fatal("wrong format error", err)
					}
				case "System.OverflowException":
					if !errors.Is(err, legacy.ErrCLROverflow) {
						t.Fatal("wrong overflow error", err)
					}
				case "System.InvalidOperationException":
					if err == nil || c.Result.Message == nil || err.Error() != *c.Result.Message {
						t.Fatal("wrong dependency error", err)
					}
				default:
					t.Fatal("unexpected original error", *c.Result.Error)
				}
			}
			if !reflect.DeepEqual(text, unhexSIDText(t, c.Result.Text)) || !reflect.DeepEqual(number, c.Result.Number) || !reflect.DeepEqual(allowed, c.Result.Allowed) {
				t.Errorf("result differs: text=%04X number=%v allowed=%v", text, number, allowed)
			}
			if !reflect.DeepEqual(events, c.Result.Events) {
				t.Errorf("event sequence differs: got %q want %q", events, c.Result.Events)
			}
			after, _ := json.Marshal(site)
			if string(before) != string(after) {
				t.Error("site model was mutated")
			}
		})
	}
	if searches == 0 || nonOrdinal == 0 || integrated != 72 {
		t.Fatalf("missing culture-search counterexamples or composition coverage: %d/%d/%d", searches, nonOrdinal, integrated)
	}
	t.Logf("%d exact CLR search calls replayed; %d differ in match/no-match from ordinal; %d composed site/UA/IP cases", searches, nonOrdinal, integrated)
}
