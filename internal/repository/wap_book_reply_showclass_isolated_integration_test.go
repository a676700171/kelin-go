package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func replyShowClassIsolatedGrants(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query("SHOW GRANTS")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if len(values) == 0 {
		t.Fatal("empty independent grant witness")
	}
	sort.Strings(values)
	sum := sha256.Sum256([]byte(strings.Join(values, "\n")))
	return hex.EncodeToString(sum[:])
}

type replyShowClassIsolatedCase struct {
	Name, OT, Cache string
	Book, Total     int64
	Size, Page      int32
	Cached, Initial string
	Policy          []string
	IDs             []int64
	Queries         int
	Exception       string
	Pending         bool
}

func replyShowClassIsolatedCases() []replyShowClassIsolatedCase {
	desc := func(first, last int64) []int64 {
		var ids []int64
		for i := first; i >= last; i-- {
			ids = append(ids, i)
		}
		return ids
	}
	pinned := func(ids []int64) []int64 {
		out := make([]int64, 0, 10+len(ids))
		for i := int64(302); i <= 311; i++ {
			out = append(out, i)
		}
		return append(out, ids...)
	}
	base := func(name string, page int32, ids []int64, q int) replyShowClassIsolatedCase {
		return replyShowClassIsolatedCase{Name: name, OT: "0", Cache: "0", Book: 101, Total: 15, Size: 10, Page: page, IDs: ids, Queries: q}
	}
	cases := []replyShowClassIsolatedCase{
		base("descending-first-fixed-ten-top-reversed", 1, pinned(desc(114, 105)), 2),
		base("descending-second-preserves-stale-top", 2, desc(104, 100), 1),
		base("ascending-first", 1, pinned([]int64{100, 101, 102, 103}), 2),
		base("ascending-second", 2, []int64{104, 105, 106, 107}, 1),
		base("stale-high-total-not-recounted", 2, desc(109, 100), 1),
		base("stale-low-total-not-repaired", 1, pinned([]int64{107, 106, 105}), 2),
		base("no-matching-book-null-not-empty", 1, nil, 2),
		base("nullable-text-and-optional-zero-real-mapper", 1, []int64{501}, 2),
		base("cache-miss-add-shared-result", 1, pinned(desc(114, 105)), 2),
		base("cache-hit-list-no-select", 1, []int64{-200}, 0),
		base("cache-hit-empty-nonnull-no-select", 1, []int64{}, 0),
		base("cache-hit-null-real-query-duplicate-add-caught", 1, pinned(desc(114, 105)), 2),
		base("cache-miss-replaces-stale-list", 1, pinned(desc(114, 105)), 2),
		base("cache-disabled-stale-list-no-select", 1, []int64{-100}, 0),
		base("later-page-does-not-lookup-cache", 2, desc(104, 100), 1),
		base("ascending-never-reads-cache", 1, pinned(desc(109, 100)), 2),
		base("required-user-null-original-catch", 1, nil, 1),
		base("required-class-null-original-catch", 1, nil, 1),
		base("required-date-null-original-catch", 1, nil, 1),
		base("selected-nonminute-storage-explicit-pending", 2, nil, 1),
		base("zero-total-no-row-book-stays-null", 1, nil, 2),
		base("cache-enable-then-disable-no-add", 1, pinned(desc(114, 105)), 2),
		base("cache-disable-then-enable-add", 1, pinned(desc(114, 105)), 2),
		base("null-cache-dictionary-before-query-catch", 1, nil, 0),
	}
	cases[2].OT, cases[3].OT = "1", "1"
	cases[2].Size, cases[3].Size = 4, 4
	cases[4].Total, cases[5].Total = 30, 3
	cases[6].Book, cases[7].Book, cases[7].Total = 9999, 103, 1
	for _, i := range []int{8, 9, 10, 11, 12, 14, 15, 23} {
		cases[i].Cache = "1"
	}
	cases[9].Cached, cases[10].Cached, cases[11].Cached = "list", "empty", "null"
	cases[12].Initial, cases[13].Initial = "list", "list"
	cases[14].Cached, cases[15].Cached = "list", "list"
	cases[15].OT = "1"
	cases[15].IDs = pinned([]int64{100, 101, 102, 103, 104, 105, 106, 107, 108, 109})
	for i, book := range []int64{105, 106, 107} {
		cases[16+i].Book, cases[16+i].Total, cases[16+i].Exception = book, 1, "System.FormatException"
	}
	cases[19].Book, cases[19].Total, cases[19].Size, cases[19].Pending = 102, 4, 2, true
	cases[20].Book, cases[20].Total = 9999, 0
	cases[21].Policy, cases[22].Policy = []string{"1", "0"}, []string{"0", "1"}
	cases[23].Cached, cases[23].Exception = "dictionary-null", "System.NullReferenceException"
	return cases
}

func TestWAPBookReplyShowClassIsolatedLedger(t *testing.T) {
	cases := replyShowClassIsolatedCases()
	q := 0
	for _, c := range cases {
		q += c.Queries
	}
	if len(cases) != 24 || q != 32 || len(bbsReplyNativeSeeds()) != 52 {
		t.Fatal("showclass isolated exact fixture ledger changed", len(cases), q)
	}
}

func TestMySQLWAPBookReplyShowClassIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_REPLY_LIST_ISOLATED") != "1" {
		t.Skip("requires authorized independent local reply fixtures")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	report, err := filepath.Abs(os.Getenv("KELIN_TEST_REPLY_SHOWCLASS_ISOLATED_REPORT"))
	if err != nil || !strings.HasPrefix(strings.ToLower(report), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(report) != "receipt.json" {
		t.Fatal("showclass report must be fresh private project .tools/receipt.json", err)
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatal("refusing overwrite of isolated showclass evidence")
	}
	db, trace, witness := openBBSSearchTraceReplay(t, "KELIN_TEST_BBS_REPLY_LIST_FIXTURES")
	grantsBefore := replyShowClassIsolatedGrants(t, witness)
	if replyShowClassIsolatedGrants(t, db) != grantsBefore {
		t.Fatal("grant baseline differs between managed sessions")
	}
	t.Cleanup(func() {
		if replyShowClassIsolatedGrants(t, witness) != grantsBefore || replyShowClassIsolatedGrants(t, db) != grantsBefore {
			t.Error("isolated showclass changed grants")
		}
	})
	scope := beginBBSReplyNativeFixture(t, db, witness)
	seeds := bbsReplyNativeSeeds()
	byID := map[int64]bbsReplyNativeSeed{}
	var columns, placeholders []string
	for _, column := range wapBBSReplyColumns {
		columns = append(columns, "`"+column+"`")
		placeholders = append(placeholders, "?")
	}
	insert := "INSERT INTO `wap_bbsre`(" + strings.Join(columns, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")"
	for _, seed := range seeds {
		bbsReplyNativeCheckActive(t, db, scope)
		byID[seed.ID] = seed
		values := make([]any, 0, 14)
		for _, column := range wapBBSReplyColumns {
			v, ok := seed.Values[column]
			if !ok {
				t.Fatal("missing full seed column", column)
			}
			values = append(values, v)
		}
		if _, err := db.Exec(insert, values...); err != nil {
			t.Fatal("exact-owned showclass seed failed", seed.ID, err)
		}
	}
	fixtureBefore := bbsReplyNativeTableWitness(t, db)
	if bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore {
		t.Fatal("isolated showclass seed changed source rows/DDL")
	}
	owner := &WAPBLLConnection{CommandDB: db}
	instance := legacy.TextFromString("reply-showclass-native-isolated")
	var receipts []any
	actualQueries, pending, mapperFailures := 0, 0, 0
	for _, c := range replyShowClassIsolatedCases() {
		t.Run(c.Name, func(t *testing.T) {
			bbsReplyNativeCheckActive(t, db, scope)
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if !slices.Equal(name, instance) {
					t.Fatal("saved showclass instance changed")
				}
				return owner, nil
			}}
			s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return instance, nil })
			if err != nil {
				t.Fatal(err)
			}
			tx := legacy.TextFromString
			s.SiteID, s.ClassID, s.ID, s.OT, s.Ver, s.Lang, s.HTTPStart, s.SID = tx("1000"), tx("42"), tx(fmt.Sprint(c.Book)), tx(c.OT), tx("2"), tx("0"), tx("/"), tx("fixture-sid")
			s.Class = auth.NewWAPClassModel()
			s.Class.IsModel, s.Class.BBSFace, s.Class.BBSType = int64(c.Size), tx("_"), tx("_")
			s.Book = auth.NewWAPBBSModel()
			s.Book.BookRe = c.Total
			s.ReplyListTop = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: -999}}}
			staleTop := s.ReplyListTop
			if c.Initial == "list" {
				s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: -100}}}
			}
			type dictionary struct {
				Rows map[string]*auth.WAPBBSReplyList
			}
			var cache *dictionary
			if c.Cached != "dictionary-null" {
				cache = &dictionary{Rows: map[string]*auth.WAPBBSReplyList{}}
			}
			cacheKey := "bbsRe1000" + fmt.Sprint(c.Book)
			var cached *auth.WAPBBSReplyList
			switch c.Cached {
			case "list":
				cached = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: -200}}}
				cache.Rows[cacheKey] = cached
			case "empty":
				cached = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{}}
				cache.Rows[cacheKey] = cached
			case "null":
				cache.Rows[cacheKey] = nil
			}
			policy := c.Policy
			if len(policy) == 0 {
				policy = []string{c.Cache}
			}
			reads, lookups, adds, inner, queryStages := 0, 0, 0, 0, 0
			var caught error
			var savedBLL any
			var stages []string
			p := runtime.BindBookReplyShowClass(context.Background(), auth.WAPBookReplyShowClassSteps{
				RequestValue: func(legacy.Text) (legacy.Text, error) { return tx(fmt.Sprint(c.Page)), nil }, GetPageLink: auth.WAPGetPageLink,
				NewRandom: func() (auth.WAPChromeRandom, error) { return legacy.NewFrameworkRandom(7), nil },
				OpenCache: func() (legacy.Text, error) {
					i := reads
					reads++
					if i >= len(policy) {
						i = len(policy) - 1
					}
					return tx(policy[i]), nil
				},
				CacheDictionary: func() (any, error) { return cache, nil },
				CacheGet: func(v any, k legacy.Text) (auth.WAPBookViewReplyCacheLookup, error) {
					lookups++
					if v != cache || k.String() != cacheKey {
						t.Fatal("exact cache lookup owner/key changed")
					}
					list, ok := cache.Rows[k.String()]
					return auth.WAPBookViewReplyCacheLookup{Found: ok, List: list}, nil
				},
				CacheAdd: func(v any, k legacy.Text, list any) error {
					adds++
					if v != cache || k.String() != cacheKey || list != s.ReplyList {
						t.Fatal("cache Add lost shared result/key")
					}
					if _, ok := cache.Rows[k.String()]; ok {
						return auth.ErrWAPContentCacheDuplicate
					}
					cache.Rows[k.String()] = list.(*auth.WAPBBSReplyList)
					return nil
				},
				ExceptionString: func(e error) (legacy.Text, error) {
					caught = e
					return tx("controlled:" + bbsReplyNativeExceptionType(e)), nil
				},
				ErrorToString: func(v legacy.Text) (legacy.Text, error) { return v, nil },
				IsPending:     func(e error) bool { return errors.Is(e, ErrWAPBBSReplyStoragePending) },
				Observe: func(e *auth.WAPBookReplyEvent) error {
					stages = append(stages, e.Stage)
					if e.Stage == "reply-new-completed" {
						savedBLL = e.Value
						if bll, ok := savedBLL.(*WAPBBSReplyBLL); !ok || bll == nil {
							t.Fatal("real saved reply BLL not constructed")
						}
					}
					if e.Stage == "ordinary-query" || e.Stage == "top-query" {
						queryStages++
						if len(e.Args) != 8 || e.Args[0] != savedBLL {
							t.Fatal("query did not reuse original saved BLL")
						}
						if e.Stage == "top-query" && (e.Args[1] != int64(10) || e.Args[2] != int64(1) || e.Args[6] != int64(10) || e.Args[7] != int32(1)) {
							t.Fatal("fixed original top framing changed")
						}
					}
					if e.Stage == "inner-cache-catch" {
						inner++
					}
					return nil
				},
			})
			start := len(trace.Snapshot())
			loadErr := auth.LoadWAPBookReplyShowClass(s, p)
			commands := trace.Snapshot()[start:]
			if len(commands) != c.Queries || queryStages != c.Queries || resolves != 1 || !slices.Equal(runtime.LastBBSReplyInstance(), instance) || runtime.bbsLast.Load() != nil || runtime.last.Load() != nil {
				t.Fatal("native showclass SELECT/saved-constructor ledger changed", len(commands), queryStages, resolves, c.Queries)
			}
			for _, command := range commands {
				if !strings.HasPrefix(command, "SELECT ") || !strings.Contains(command, "FROM `wap_bbsre`") || strings.Contains(strings.ToUpper(command), "LIMIT") || strings.Contains(strings.ToUpper(command), "OFFSET") || strings.Contains(strings.ToUpper(command), "COUNT(") {
					t.Fatal("showclass changed candidate snapshot/two TOP architecture", command)
				}
			}
			if c.Pending {
				if !errors.Is(loadErr, ErrWAPBBSReplyStoragePending) || caught != nil || s.ERROR.String() != "" {
					t.Fatal("selected native storage pending was swallowed", loadErr, caught)
				}
				pending++
			} else {
				if loadErr != nil || bbsReplyNativeExceptionType(caught) != c.Exception {
					t.Fatal("showclass native mapper/outer catch changed", loadErr, caught, c.Exception)
				}
				if c.Exception != "" {
					mapperFailures++
					if s.ERROR.String() != "controlled:"+c.Exception {
						t.Fatal("controlled catch formatter/partial ERROR changed")
					}
				}
			}
			list, _ := s.ReplyList.(*auth.WAPBBSReplyList)
			var ids []int64
			if list != nil {
				ids = make([]int64, 0, len(list.Rows))
				for _, row := range list.Rows {
					ids = append(ids, row.ID)
					if row.ID >= 0 {
						seed, ok := byID[row.ID]
						if !ok || !reflect.DeepEqual(row, bbsReplyNativeModel(t, seed, "")) {
							t.Fatal("real mapped row/model default/text/date changed", row.ID)
						}
					}
				}
			}
			if !reflect.DeepEqual(ids, c.IDs) {
				t.Fatal("original showclass top reversal/direction/page/null list changed", ids, c.IDs)
			}
			if c.Page != 1 && s.ReplyListTop != staleTop {
				t.Fatal("later page unexpectedly queried/replaced old top holder")
			}
			if (c.Cached == "list" || c.Cached == "empty") && c.Page == 1 && c.OT != "1" && s.ReplyList != cached {
				t.Fatal("cache hit copied or replaced shared list")
			}
			if c.Cached == "null" && inner != 1 {
				t.Fatal("null cache hit duplicate Add not caught")
			}
			if c.OT == "1" && (reads != 0 || lookups != 0 || adds != 0) {
				t.Fatal("ascending touched shared cache")
			}
			if c.Page != 1 && (lookups != 0 || adds != 0) {
				t.Fatal("later page touched cache lookup/Add")
			}
			if adds > 0 && c.Cached != "null" && cache.Rows[cacheKey] != s.ReplyList {
				t.Fatal("cache does not share merged list")
			}
			if s.Total != c.Total || s.CurrentPage != c.Page || s.PageSize != c.Size || s.Index != int64(int32(uint32(c.Size)*(uint32(c.Page)-1))) {
				t.Fatal("book total/page/unchecked index was repaired")
			}
			if bbsReplyNativeTableWitness(t, db) != fixtureBefore || bbsReplyNativeSourceWitness(t, witness) != scope.SourceBefore || replyShowClassIsolatedGrants(t, witness) != grantsBefore {
				t.Fatal("native showclass mutated fixture/source rows/DDL/allocator/grants")
			}
			actualQueries += len(commands)
			receipts = append(receipts, map[string]any{"name": c.Name, "book": c.Book, "total_not_repaired": c.Total, "page_size": c.Size, "current_page": s.CurrentPage, "index": s.Index, "list_is_null": list == nil, "selected_and_merged_ids": ids, "query_count": len(commands), "actual_commands": commands, "policy_reads": reads, "cache_lookups": lookups, "cache_add_attempts": adds, "inner_cache_catches": inner, "exception_type": c.Exception, "explicit_storage_pending": c.Pending, "saved_bll_resolve_count": resolves, "stages": stages})
		})
		if t.Failed() {
			break
		}
	}
	if t.Failed() {
		t.Fatal("isolated showclass replay failed; owned cleanup runs before grant witness")
	}
	fixtureAfter := bbsReplyNativeTableWitness(t, db)
	sourceAfter := bbsReplyNativeSourceWitness(t, witness)
	if actualQueries != 32 || len(receipts) != 24 || pending != 1 || mapperFailures != 4 || fixtureBefore != fixtureAfter || sourceAfter != scope.SourceBefore {
		t.Fatal("showclass exact isolated outcome/witness ledger changed", actualQueries, len(receipts), pending, mapperFailures)
	}
	scope.Cleanup()
	if t.Failed() {
		t.Fatal("owned cleanup failed")
	}
	for _, reader := range []*sql.DB{db, witness} {
		var exists int
		if err := reader.QueryRow("SELECT COUNT(*) FROM INFORMATION_SCHEMA.SCHEMATA WHERE SCHEMA_NAME=?", scope.Schema).Scan(&exists); err != nil || exists != 0 || bbsReplyNativeSourceWitness(t, reader) != scope.SourceBefore || replyShowClassIsolatedGrants(t, reader) != grantsBefore {
			t.Fatal("owned DROP/source/grants independent confirmation failed", err)
		}
	}
	raw, err := json.MarshalIndent(map[string]any{"purpose": "complete Go Book_Re.showclass -> saved BLL/DAL -> actual isolated MySQL -> model/list/cache state; no HTTP/render/POST or original nonempty SQL Server replay", "owned_database": scope.Schema, "principal": scope.Principal, "server_uuid": scope.UUID, "pinned_connection_id": scope.ConnectionID, "witness_connection_id": scope.WitnessID, "only_cloned_table": "wap_bbsre", "fixture_row_count": len(seeds), "case_count": len(receipts), "actual_query_count": actualQueries, "explicit_storage_pending_case_count": pending, "verified_mapper_failure_case_count": mapperFailures - 1, "verified_null_cache_failure_case_count": 1, "source_witness_tables": []string{"wap_bbsre", "class", "wap_bbs"}, "source_before_sha256": scope.SourceBefore, "source_after_sha256": sourceAfter, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter, "grants_before_sha256": grantsBefore, "grants_after_sha256": replyShowClassIsolatedGrants(t, witness), "isolated_database_drop_verified": true, "source_and_fixture_unchanged": true, "grants_executed": 0, "development_business_writes": 0, "native_sql_server_nonempty_replayed": false, "http_completed": false, "receipts": receipts}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(report, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("complete showclass isolated: 24 cases/32 actual SELECTs/52 cloned fixture rows; 1 selected-storage pending, 3 mandatory-NULL mapper catches, 1 null-cache catch; source/fixture/grants unchanged and owned DROP independently confirmed")
}
