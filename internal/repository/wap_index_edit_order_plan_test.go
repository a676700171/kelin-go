package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func orderPlanSource(rank, site, class legacy.Text) legacy.Text {
	var source legacy.Text
	for _, part := range []legacy.Text{legacy.TextFromString("update [class] set rank="), rank, legacy.TextFromString(" where userid="), site, legacy.TextFromString(" and classid="), class} {
		source = append(source, part...)
	}
	return source
}

func TestWapIndexEditOrderPlanOriginalILCommands(t *testing.T) {
	data, err := os.ReadFile("../auth/testdata/csharp_wap_index_edit_v4.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "029A1AEA384A321A3B348AD70B4D94257C9900EA12F6F58AE7A983537FADE93B" {
		t.Fatal("original WapIndexEdit full-IL witness changed", err)
	}
	var fixture struct {
		Cases []struct {
			Input struct {
				MoveID     legacy.Text `json:"moveid"`
				SiteID     legacy.Text `json:"siteid"`
				MutateSite bool        `json:"mutate_site"`
			} `json:"input"`
			Events     []string `json:"events"`
			Operations []struct {
				Name   string            `json:"name"`
				Values []json.RawMessage `json:"values"`
			} `json:"operations"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil || len(fixture.Cases) != 156 {
		t.Fatal("original WapIndexEdit command corpus changed", err)
	}
	commands, dual, single := 0, 0, 0
	for n, tc := range fixture.Cases {
		var operations [][]json.RawMessage
		for _, operation := range tc.Operations {
			if operation.Name == "execute" {
				operations = append(operations, operation.Values)
			}
		}
		if len(operations) == 0 {
			continue
		}
		if len(operations) == 2 {
			dual++
		} else if len(operations) == 1 {
			single++
		} else {
			t.Fatal("original order executed more than two statements", n, len(operations))
		}
		var executeSiteReads []int
		siteCount := 0
		for _, event := range tc.Events {
			if event == "site" {
				siteCount++
			}
			if event == "execute" {
				executeSiteReads = append(executeSiteReads, siteCount)
			}
		}
		parts := []legacy.Text{}
		start := 0
		for i := 0; i <= len(tc.Input.MoveID); i++ {
			if i == len(tc.Input.MoveID) || tc.Input.MoveID[i] == '_' {
				parts = append(parts, tc.Input.MoveID[start:i])
				start = i + 1
			}
		}
		for sequence, values := range operations {
			commands++
			t.Run(strconv.Itoa(n)+"_statement"+strconv.Itoa(sequence+1), func(t *testing.T) {
				if len(values) != 3 {
					t.Fatal("original ExecuteNonQuery argument count changed", len(values))
				}
				var connection, source legacy.Text
				var typeText string
				for i, destination := range []any{&connection, &typeText, &source} {
					if err := json.Unmarshal(values[i], destination); err != nil {
						t.Fatal(err)
					}
				}
				commandType, err := strconv.ParseInt(typeText, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				indices := [][2]int{{3, 0}, {1, 2}}[sequence]
				rank, err := legacy.ParseCLRInt64ZhCN(parts[indices[0]])
				if err != nil {
					t.Fatal("original captured rank was not parsed", err)
				}
				class, err := legacy.ParseCLRInt64ZhCN(parts[indices[1]])
				if err != nil {
					t.Fatal("original captured class was not parsed", err)
				}
				siteValue, err := rolePassIntegerLiteral(tc.Input.SiteID)
				if err != nil {
					t.Fatal(err)
				}
				site := siteValue.(int64)
				if tc.Input.MutateSite {
					site = 1000 + int64(executeSiteReads[sequence])
				}
				before := slices.Clone(source)
				plan, err := ParseWapIndexEditOrderPlan(connection, commandType, source)
				want := WapIndexEditOrderPlan{Query: wapIndexEditOrderQuery, Rank: rank, SiteID: site, ClassID: class}
				if err != nil || plan != want || !slices.Equal(source, before) {
					t.Fatal("original ordered command changed", sequence, plan, want, err)
				}
			})
		}
	}
	if commands != 17 || dual != 7 || single != 3 {
		t.Fatal("original first/second execution-prefix coverage changed", commands, dual, single)
	}
}

func TestWapIndexEditOrderPlanSiteDomainAgainstOriginalSQL(t *testing.T) {
	data, err := os.ReadFile("../legacy/testdata/sql_wap_role_pass.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "C80439C93B5AA0EBB5FF545CE3EED9361987480F08938AFE417F2867DA201092" {
		t.Fatal("original SQL integer-domain witness changed", err)
	}
	var fixture rolePassSQLFixture
	if err := json.Unmarshal(data, &fixture); err != nil || fixture.Version != "10.50.4000.0" || fixture.Collation != "Chinese_PRC_CI_AS" || fixture.Compatibility != 80 || !fixture.ReadOnly || !fixture.Temporary || !fixture.Unchanged || len(fixture.Cases) != 8125 {
		t.Fatal("original SQL integer-domain provenance changed", err)
	}
	admitted, pending := 0, 0
	seen := map[string]bool{}
	for _, tc := range fixture.Cases {
		for _, site := range []legacy.Text{tc.Input.User, tc.Input.Class} {
			key, err := json.Marshal(site)
			if err != nil {
				t.Fatal(err)
			}
			if seen[string(key)] {
				continue
			}
			seen[string(key)] = true
			parsed, domainError := rolePassIntegerLiteral(site)
			plan, err := ParseWapIndexEditOrderPlan(nil, 1, orderPlanSource(legacy.TextFromString("20"), site, legacy.TextFromString("7")))
			value, integer := parsed.(int64)
			if domainError != nil || !integer {
				pending++
				if !errors.Is(err, ErrWapIndexEditOrderPlanPending) || plan != (WapIndexEditOrderPlan{}) {
					t.Fatal("unverified SQL expression/NULL accepted as an Int64 key", site, plan, err)
				}
				continue
			}
			admitted++
			if err != nil || plan.SiteID != value || plan.Rank != 20 || plan.ClassID != 7 || plan.Query != wapIndexEditOrderQuery {
				t.Fatal("native SQL BIGINT literal domain narrowed/changed", site, value, plan, err)
			}
		}
	}
	if admitted == 0 || pending == 0 {
		t.Fatal("native numeric and unverified-expression domains not exercised", admitted, pending)
	}
	t.Logf("%d distinct original SQL site literals admitted; %d expressions/NULL explicitly pending", admitted, pending)
}

func TestWapIndexEditOrderPlanSigned64AndRawSite(t *testing.T) {
	for _, rank := range []int64{math.MinInt64, -1, 0, 1, math.MaxInt64} {
		for _, class := range []int64{math.MinInt64, -1, 0, 1, math.MaxInt64} {
			for _, site := range []struct {
				text string
				want int64
			}{{"1000", 1000}, {" +001000\t", 1000}, {" \t-0007\r\n ", -7}, {"-0", 0}, {"0000000000000000000", 0}, {"-9223372036854775808", math.MinInt64}, {"+9223372036854775807", math.MaxInt64}} {
				source := orderPlanSource(legacy.TextFromString(strconv.FormatInt(rank, 10)), legacy.TextFromString(site.text), legacy.TextFromString(strconv.FormatInt(class, 10)))
				plan, err := ParseWapIndexEditOrderPlan(legacy.Text{0xd800, 0}, 1, source)
				if err != nil || plan != (WapIndexEditOrderPlan{Query: wapIndexEditOrderQuery, Rank: rank, SiteID: site.want, ClassID: class}) {
					t.Fatal("signed64/canonical formatting/raw site domain changed", rank, class, site, plan, err)
				}
			}
		}
	}
}

func TestWapIndexEditOrderPlanUnverifiedInputsRemainPending(t *testing.T) {
	text := legacy.TextFromString
	assertPending := func(t *testing.T, command int64, source legacy.Text) {
		t.Helper()
		plan, err := ParseWapIndexEditOrderPlan(nil, command, source)
		if !errors.Is(err, ErrWapIndexEditOrderPlanPending) || plan != (WapIndexEditOrderPlan{}) {
			t.Fatal("unverified command became a write plan or fabricated CLR/SQL failure", source, plan, err)
		}
	}
	for _, value := range []legacy.Text{nil, {}, text("NULL"), text("1.0"), text("1e3"), text("0x3e8"), text("1+1"), text("(1000)"), text("CAST(1000 AS bigint)"), text("+ 1000"), text("--1000"), text("1000/*x*/"), text("1000 --"), text("1000 or 1=1"), text("1000\x00"), text("\v1000"), text("\f1000"), text("\u00a01000"), text("\u30001000"), text("\uff11\uff10\uff10\uff10"), text("9223372036854775808"), text("-9223372036854775809"), text("00000000000000000000"), {0xd800}, {0xdc00}} {
		t.Run("site_"+fmt.Sprintf("%v", value), func(t *testing.T) {
			assertPending(t, 1, orderPlanSource(text("20"), value, text("7")))
		})
	}
	for _, value := range []string{"", "+20", "020", "-0", " 20", "20 ", "20\x00", "20.0", "2e1", "9223372036854775808", "-9223372036854775809"} {
		t.Run("rank_"+strconv.Quote(value), func(t *testing.T) {
			assertPending(t, 1, orderPlanSource(text(value), text("1000"), text("7")))
		})
		t.Run("class_"+strconv.Quote(value), func(t *testing.T) {
			assertPending(t, 1, orderPlanSource(text("20"), text("1000"), text(value)))
		})
	}
	original := "update [class] set rank=20 where userid=1000 and classid=7"
	for _, source := range []legacy.Text{nil, {}, text("SELECT 1"), text(strings.ToUpper(original)), text(" " + original), text(original + " "), text(original + ";"), text(original + ";delete from [class]"), text(original + " or 1=1"), text(strings.Replace(original, "[class]", "[user]", 1)), text(strings.Replace(original, "userid=", "siteid=", 1)), text(strings.Replace(original, "rank=", "rank=rank+", 1)), text(strings.Replace(original, " where userid=", " WHERE userid=", 1)), text(strings.Replace(original, " and classid=", "  and classid=", 1)), text("update [class] set rank=20 where userid=1000 where userid=1000 and classid=7"), text("update [class] set rank=20 where userid=1000 and classid=7 and classid=8")} {
		// An extra leading space in raw SiteId is reachable; fixed fragment
		// changes elsewhere are not. The doubled AND-space case below is a
		// trailing SiteId space and must therefore remain accepted.
		if reflect.DeepEqual(source, text(strings.Replace(original, " and classid=", "  and classid=", 1))) {
			plan, err := ParseWapIndexEditOrderPlan(nil, 1, source)
			if err != nil || plan.SiteID != 1000 {
				t.Fatal("raw trailing site space was mistaken for fixed SQL drift", plan, err)
			}
			continue
		}
		assertPending(t, 1, source)
	}
	for _, command := range []int64{math.MinInt64, -1, 0, 2, 4, math.MaxInt64} {
		assertPending(t, command, text(original))
	}
}
