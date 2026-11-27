package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type titleLiveDataset struct{ Tables [][]map[string]legacy.Text }
type titleLiveCase struct {
	Source, Site, User, Ver, SID legacy.Text
	Dataset                      *titleLiveDataset
	Result                       legacy.Text
	Query                        *struct {
		ErrorNumber *int              `json:"error_number"`
		Candidates  *titleLiveDataset `json:"candidate_dataset"`
	}
	Calls []struct {
		Name, Date string
		Source     legacy.Text
		Args       []legacy.Text
		Number     int
	}
}

func titleRowsEqual(a, b []map[string]legacy.Text) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func TestMySQLWAPTitleAgainstLiveOriginalSQL(t *testing.T) {
	r := openVisitReplay(t, false)
	raw, err := os.ReadFile(filepath.Join("..", "..", ".tools", "legacy-db", "wap-title-live-bound-site-20261030.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if !bytes.EqualFold([]byte(hex.EncodeToString(sum[:])), []byte("B4D062DE469E33410D884CFF7ED9C5A120056DAA5F4260078D5AA724CA1C0B45")) {
		t.Fatal("captured live original title fixture changed")
	}
	var fixture struct {
		Cases      []titleLiveCase
		Provenance struct {
			ReadOnly bool   `json:"read_only"`
			Source   string `json:"source_sha256"`
		}
	}
	if json.Unmarshal(raw, &fixture) != nil || len(fixture.Cases) != 2586 || !fixture.Provenance.ReadOnly || fixture.Provenance.Source != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" {
		t.Fatal("live original query evidence shape differs")
	}
	guidRaw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_guid_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var guid struct {
		Pool  []string
		Order []int
	}
	if json.Unmarshal(guidRaw, &guid) != nil || len(guid.Pool) != 512 || len(guid.Order) != 512 {
		t.Fatal("native SQL GUID ordering evidence missing")
	}
	pool := make([]legacy.SQLGUID, len(guid.Pool))
	for i, s := range guid.Pool {
		b, err := hex.DecodeString(s)
		if err != nil || len(b) != 16 {
			t.Fatal("native GUID bytes differ")
		}
		copy(pool[i][:], b)
	}
	matched, sourceErrors, pending, nonempty, rendered, orderPending, randomObserved := 0, 0, 0, 0, 0, 0, 0
	for n, c := range fixture.Cases {
		if c.Query == nil {
			t.Fatalf("live case %d has no query evidence", n)
		}
		if c.Query.Candidates != nil {
			if len(c.Query.Candidates.Tables) != 1 || c.Dataset == nil || len(c.Dataset.Tables) != 1 {
				t.Fatalf("live case %d native random/candidate dataset shape differs", n)
			}
			// The captured outer NEWID result must be a multiset subset of the
			// independent native inner TOP result, even when the adapter is pending.
			candidates := c.Query.Candidates.Tables[0]
			seen := make([]bool, len(candidates))
			for _, row := range c.Dataset.Tables[0] {
				found := false
				for i, candidate := range candidates {
					if !seen[i] && reflect.DeepEqual(candidate, row) {
						seen[i], found = true, true
						break
					}
				}
				if !found {
					t.Fatalf("live case %d native random result is outside native candidates (values suppressed)", n)
				}
			}
			randomObserved++
		}
		var query legacy.Text
		for _, call := range c.Calls {
			if call.Name == "query" {
				query = call.Source
			}
		}
		if query == nil {
			t.Fatalf("live case %d has no original query", n)
		}
		used := 0
		adapter := WAPTitleQueries{DB: r.DB, Timeout: 10 * time.Second, GUID: func() (legacy.SQLGUID, error) {
			if used >= len(pool) {
				t.Fatal("query exceeded native candidate GUID pool")
			}
			g := pool[used]
			used++
			return g, nil
		}}
		data, err := adapter.Query(context.Background(), query)
		if errors.Is(err, auth.ErrWAPTitlePending) {
			pending++
			if errors.Is(err, errTitleOrderPending) {
				orderPending++
			}
			if data != nil {
				t.Fatalf("case %d pending query leaked partial data", n)
			}
			continue
		}
		if c.Query.ErrorNumber != nil {
			var e *TitleSQLError
			if !errors.As(err, &e) || e.Number != *c.Query.ErrorNumber || data != nil {
				t.Fatalf("case %d original SQL error %d differs from adapter: %v", n, *c.Query.ErrorNumber, err)
			}
			sourceErrors++
			continue
		}
		if err != nil || data == nil || len(data.Tables) != 1 || c.Dataset == nil || len(c.Dataset.Tables) != 1 {
			t.Fatalf("case %d real title query failed or dataset shape differs: %v", n, err)
		}
		expected := c.Dataset.Tables[0]
		if c.Query.Candidates != nil {
			candidates := c.Query.Candidates.Tables[0]
			plan, err := parseTitleSQL(query)
			expectedUsed := len(candidates)
			if err == nil && plan.top == 0 {
				expectedUsed = 0
			}
			if err != nil || !plan.random || used != expectedUsed {
				t.Fatalf("case %d random candidate shape/entropy count differs: %v", n, err)
			}
			expected = nil
			if plan.top != 0 {
				// Expected ordering comes from actual SQL's GUID order, never the
				// production Go comparator or the captured outer random output.
				for _, i := range guid.Order {
					if i < len(candidates) {
						expected = append(expected, candidates[i])
					}
				}
				if len(expected) > int(plan.top) {
					expected = expected[:int(plan.top)]
				}
			}
		}
		if !titleRowsEqual(data.Tables[0], expected) {
			for i := 0; i < max(len(data.Tables[0]), len(expected)); i++ {
				var gotID, wantID string
				var differing []string
				if i < len(data.Tables[0]) {
					gotID = data.Tables[0][i]["id"].String()
				}
				if i < len(expected) {
					wantID = expected[i]["id"].String()
				}
				if i < len(data.Tables[0]) && i < len(expected) {
					for name, value := range expected[i] {
						if !reflect.DeepEqual(value, data.Tables[0][i][name]) {
							differing = append(differing, name)
						}
					}
				}
				t.Logf("row %d: numeric IDs got=%s want=%s; differing columns=%v (cell values suppressed)", i, gotID, wantID, differing)
			}
			t.Fatalf("case %d actual MySQL row order/columns/typed ToString differs (values suppressed)", n)
		}
		matched++
		if len(expected) != 0 {
			nonempty++
		}
		if c.Query.Candidates != nil {
			continue
		}
		index := func(source, search legacy.Text) (int, error) {
			for _, call := range c.Calls {
				if call.Name == "index" && slices.Equal(call.Source, source) && len(call.Args) == 1 && slices.Equal(call.Args[0], search) {
					return call.Number, nil
				}
			}
			return 0, auth.ErrWAPTitlePending
		}
		steps := auth.WAPTitleSteps{
			IndexOf: index,
			IndexOfFrom: func(source, search legacy.Text, start int) (int, error) {
				for _, call := range c.Calls {
					if call.Name == "from" && call.Number == start && slices.Equal(call.Source, source) && len(call.Args) == 1 && slices.Equal(call.Args[0], search) {
						return strconv.Atoi(call.Date)
					}
				}
				return 0, auth.ErrWAPTitlePending
			},
			Query: func(sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if !slices.Equal(sql, query) {
					t.Fatal("Go GetTitle assembled different original SQL")
				}
				return adapter.Query(context.Background(), sql)
			},
			ShowImage: func(value, size, module legacy.Text) (legacy.Text, error) {
				return auth.ShowWAPTitleImage(value, size, module, index, legacy.CLRLowerZhCN)
			},
			ParseDate: func(value legacy.Text) (time.Time, error) {
				return time.ParseInLocation("2006/1/2 15:04:05", value.String(), legacy.Shanghai())
			},
			FormatDate: auth.FormatWAPTitleDate,
		}
		value, err := auth.GetWAPTitle(auth.WAPTitleInput{Definition: c.Source, Ver: c.Ver, Lang: legacy.TextFromString("0"), UserID: c.User, SiteID: c.Site, ClassID: legacy.TextFromString("7"), HTTPStart: legacy.TextFromString("http://site.test/"), SID: c.SID, WML: &auth.WAPWMLContext{}}, steps)
		if err != nil || !slices.Equal(value, c.Result) || (value == nil) != (c.Result == nil) {
			t.Fatalf("case %d real Query + Go GetTitle render differs from native original (values suppressed): %v", n, err)
		}
		rendered++
	}
	if nonempty < 200 || matched < 1000 || sourceErrors < 500 || rendered < 500 || pending == 0 {
		t.Fatal("live query coverage incomplete", matched, sourceErrors, pending, nonempty, rendered)
	}
	if orderPending == 0 || randomObserved == 0 {
		t.Fatal("native random or tied TOP evidence was not exercised")
	}
	t.Logf("Actual MySQL vs live SQL2008: %d datasets (%d nonempty), %d source errors, %d explicit pending cases (%d TOP ordering, remaining view/LIKE); %d non-random full GetTitle rendered results; %d native outer random candidate subsets checked. Culture search is a native observation boundary, not a production implementation.", matched, nonempty, sourceErrors, pending, orderPending, rendered, randomObserved)
}

// Keep the native GUID fixture pinned even in a read-only integration run.
func TestTitleNativeGUIDFixtureIdentity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_guid_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if !bytes.EqualFold([]byte(hex.EncodeToString(sum[:])), []byte("C09E2100A0C93961BF373E9A5628ADEAD8CCC9E7186DEFF775FF75BED9CD49BB")) {
		t.Fatal("captured native GUID fixture changed")
	}
}
