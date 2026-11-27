package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type wapMidCacheEntry struct{ Key, Value legacy.Text }

type wapMidOracleCase struct {
	Source, Module, Site, Open, Ver, Lang, User, SID, Result legacy.Text
	OpenAfter                                                legacy.Text `json:"open_after"`
	VerAfter                                                 legacy.Text `json:"ver_after"`
	LangAfter                                                legacy.Text `json:"lang_after"`
	UserAfter                                                legacy.Text `json:"user_after"`
	SIDAfter                                                 legacy.Text `json:"sid_after"`
	ContextNull                                              bool        `json:"context_null"`
	Mode                                                     int
	Failure                                                  string
	Exception                                                *string
	CacheBefore                                              []wapMidCacheEntry `json:"cache_before"`
	CacheAfter                                               []wapMidCacheEntry `json:"cache_after"`
	Calls                                                    []struct {
		Name           string
		Source, Result legacy.Text
		Args           [][]int
		Number         int
	}
}

func newWAPMidTestCache(t *testing.T, entries []wapMidCacheEntry) *WAPContentCache {
	t.Helper()
	if entries == nil {
		return nil
	}
	cache := &WAPContentCache{}
	for _, entry := range entries {
		if err := cache.Add(entry.Key, entry.Value); err != nil {
			t.Fatal("invalid original cache seed", err)
		}
	}
	return cache
}

func checkWAPMidTestCache(t *testing.T, cache *WAPContentCache, entries []wapMidCacheEntry) {
	t.Helper()
	if (cache == nil) != (entries == nil) {
		t.Fatal("original null Dictionary identity differs")
	}
	if cache == nil {
		return
	}
	if len(cache.entries) != len(entries) {
		t.Fatalf("cache size differs: %d/%d", len(cache.entries), len(entries))
	}
	for _, entry := range entries {
		key := wapContentCacheKey(entry.Key)
		value, exists := cache.entries[key]
		if !exists || !reflect.DeepEqual(value, entry.Value) {
			t.Fatal("original cache entry differs", entry.Key, value, entry.Value, exists)
		}
	}
}

func TestOriginalWAPMid(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run("shared-runtime="+strconv.FormatBool(live), func(t *testing.T) { testOriginalWAPMid(t, live) })
	}
}

func testOriginalWAPMid(t *testing.T, live bool) {
	raw, err := os.ReadFile("testdata/csharp_wap_mid.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases     []wapMidOracleCase
		Sequences [][]wapMidOracleCase
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 1070 || len(fixture.Sequences) != 4 {
		t.Fatal("original GetAllMid evidence incomplete", err)
	}
	probe := errors.New("original observed content/cache/search boundary failure")
	var runtime *WAPCacheRuntime
	initializeRuntime := func(entries []wapMidCacheEntry, open legacy.Text) {
		if !live {
			return
		}
		events := []string{}
		runtime = wapCacheRuntimeFixture(&events)
		if err := runtime.Ensure(); err != nil {
			t.Fatal(err)
		}
		if err := runtime.Fields().SetText("enabled", open); err != nil {
			t.Fatal(err)
		}
		if entries == nil {
			runtime.Temp.Store(nil)
		} else {
			for _, row := range entries {
				if err := runtime.AddTemp(row.Key, row.Value); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	checkRuntime := func(t *testing.T, entries []wapMidCacheEntry) {
		t.Helper()
		if !live {
			return
		}
		owner := runtime.Temp.Load()
		if (owner == nil) != (entries == nil) {
			t.Fatal("original shared Temp null owner differs")
		}
		if owner == nil {
			return
		}
		if owner.Count() != len(entries) {
			t.Fatal("original shared Temp count differs")
		}
		for _, row := range entries {
			value, found, err := owner.TryGet(row.Key)
			if err != nil || !found || !reflect.DeepEqual(value, row.Value) {
				t.Fatal("original shared Temp entry differs", err)
			}
		}
	}
	run := func(t *testing.T, c wapMidOracleCase, cache **WAPContentCache, open *legacy.Text) {
		checkWAPMidTestCache(t, *cache, c.CacheBefore)
		checkRuntime(t, c.CacheBefore)
		if !reflect.DeepEqual(*open, c.Open) {
			t.Fatal("shared original cache setting differs before request")
		}
		text := legacy.TextFromString
		context := &WAPWMLContext{Ver: c.Ver, Lang: c.Lang, UserID: c.User, SID: c.SID}
		w := context
		if c.ContextNull {
			w = nil
		}
		position, searches, titles, lookups, adds := 0, 0, 0, 0, 0
		record := func(name string, source legacy.Text, args []legacy.Text) (legacy.Text, int) {
			if position >= len(c.Calls) {
				t.Fatal("unobserved GetAllMid call", name)
			}
			want := c.Calls[position]
			position++
			var units [][]int
			if args != nil {
				units = make([][]int, len(args))
				for i, value := range args {
					units[i] = wapToWMLUnitInts(value)
				}
			}
			if want.Name != name || !reflect.DeepEqual(source, want.Source) || (name != "from" && !reflect.DeepEqual(units, want.Args)) {
				t.Fatalf("GetAllMid call %d differs: %s/%s; source %v/%v; args %v/%v", position, name, want.Name, source, want.Source, units, want.Args)
			}
			return want.Result, want.Number
		}
		fail := func(name string) error {
			if name == c.Failure {
				return probe
			}
			return nil
		}
		p := WAPMidSteps{
			IndexOf: func(source, search legacy.Text) (int, error) {
				searches++
				name := "index:" + strconv.Itoa(searches)
				_, result := record(name, source, []legacy.Text{search})
				if searches > 32 {
					return result, probe
				}
				return result, fail(name)
			},
			IndexOfFrom: func(source, search legacy.Text, start int) (int, error) {
				_, result := record("from", source, nil)
				want := c.Calls[position-1]
				if !reflect.DeepEqual(want.Args, [][]int{wapToWMLUnitInts(search), {start}}) {
					t.Fatal("original IndexOf start/search differs")
				}
				return result, fail("from")
			},
			OpenCache: func() (legacy.Text, error) {
				result, _ := record("open", nil, nil)
				if !reflect.DeepEqual(*open, result) {
					t.Fatal("original live cache flag read differs")
				}
				if live {
					actual, err := runtime.midSteps(WAPMidSteps{}).OpenCache()
					if err != nil || !reflect.DeepEqual(actual, result) {
						t.Fatal("shared runtime flag differs from original", err)
					}
					return actual, fail("open")
				}
				return *open, fail("open")
			},
			LookupCache: func(key legacy.Text) (legacy.Text, error) {
				if *cache == nil {
					return nil, legacy.ErrCLRNullString
				}
				lookups++
				name := "lookup:" + strconv.Itoa(lookups)
				want, present := record(name, key, nil)
				result, err := (*cache).Lookup(key)
				_, exists := (*cache).entries[wapContentCacheKey(key)]
				if err != nil || !reflect.DeepEqual(result, want) || exists != (present == 1) {
					t.Fatal("native Dictionary lookup differs", result, want, present, err)
				}
				if live {
					actual, err := runtime.midSteps(WAPMidSteps{}).LookupCache(key)
					_, found, getErr := runtime.Temp.Load().TryGet(key)
					if err != nil || getErr != nil || found != exists || !reflect.DeepEqual(actual, result) {
						t.Fatal("shared Temp lookup differs", err, getErr)
					}
					return actual, fail(name)
				}
				return result, fail(name)
			},
			AddCache: func(key, value legacy.Text) error {
				if *cache == nil {
					return legacy.ErrCLRNullString
				}
				adds++
				name := "add:" + strconv.Itoa(adds)
				record(name, key, []legacy.Text{value})
				if err := fail(name); err != nil {
					return err
				}
				err := (*cache).Add(key, value)
				if live {
					actual := runtime.midSteps(WAPMidSteps{}).AddCache(key, value)
					if !errors.Is(actual, err) {
						t.Fatal("shared Temp Add exception differs", actual, err)
					}
					return actual
				}
				return err
			},
			GetTitle: func(input WAPTitleInput) (legacy.Text, error) {
				if input.WML != w {
					t.Fatal("GetTitle replaced the original context reference")
				}
				titles++
				name := "title:" + strconv.Itoa(titles)
				record(name, input.Definition, []legacy.Text{input.Ver, input.Lang, input.UserID, input.HTTPStart, input.SiteID, input.ClassID, input.SID})
				if err := fail(name); err != nil {
					return nil, err
				}
				switch c.Mode {
				case 1:
					return nil, nil
				case 2:
					return legacy.Text{}, nil
				case 3:
					if titles == 1 {
						return concatWAPGateText(text("["), c.Module, text("=2]")), nil
					}
				case 4:
					return concatWAPGateText(text("["), input.Definition, text("]")), nil
				case 5:
					return nil, probe
				case 6, 7, 8:
					if w != nil {
						w.Ver, w.Lang, w.UserID, w.SID = text("changed-ver"), text("changed-lang"), text("changed-user"), text("changed-sid")
					}
					if c.Mode == 6 {
						*open = text("0")
						if live {
							if err := runtime.Fields().SetText("enabled", *open); err != nil {
								t.Fatal(err)
							}
						}
					}
					if c.Mode == 7 {
						*cache = nil
						if live {
							runtime.Temp.Store(nil)
						}
					}
					if c.Mode == 8 {
						return nil, probe
					}
					if titles == 1 {
						return concatWAPGateText(text("["), c.Module, text("=2]")), nil
					}
				}
				return concatWAPGateText(text("TITLE("), input.Definition, text("|"), input.Ver, text("|"), input.Lang, text("|"), input.UserID, text("|"), input.SID, text(")")), nil
			},
		}
		result, err := GetWAPAllMid(WAPMidInput{Source: c.Source, Module: c.Module, SiteID: c.Site, Ver: c.Ver, Lang: c.Lang, UserID: c.User, SID: c.SID, HTTPStart: text("http://site.test/"), ClassID: text("7"), WML: w}, p)
		exception := ""
		if errors.Is(err, legacy.ErrCLRNullString) {
			exception = "System.NullReferenceException"
		} else if err != nil {
			t.Fatal("unclassified original GetAllMid failure", err)
		}
		wantException := ""
		if c.Exception != nil {
			wantException = *c.Exception
		}
		if exception != wantException || !reflect.DeepEqual(result, c.Result) || position != len(c.Calls) || !reflect.DeepEqual(*open, c.OpenAfter) || !reflect.DeepEqual(context.Ver, c.VerAfter) || !reflect.DeepEqual(context.Lang, c.LangAfter) || !reflect.DeepEqual(context.UserID, c.UserAfter) || !reflect.DeepEqual(context.SID, c.SIDAfter) {
			t.Fatalf("GetAllMid differs: err %s/%s; calls %d/%d; result %v/%v", exception, wantException, position, len(c.Calls), result, c.Result)
		}
		checkWAPMidTestCache(t, *cache, c.CacheAfter)
		checkRuntime(t, c.CacheAfter)
	}
	for i, c := range fixture.Cases {
		t.Run("case/"+strconv.Itoa(i), func(t *testing.T) {
			cache, open := newWAPMidTestCache(t, c.CacheBefore), c.Open
			initializeRuntime(c.CacheBefore, c.Open)
			run(t, c, &cache, &open)
		})
	}
	for i, sequence := range fixture.Sequences {
		t.Run("shared/"+strconv.Itoa(i), func(t *testing.T) {
			if len(sequence) != 3 {
				t.Fatal("shared-cache sequence incomplete")
			}
			cache, open := newWAPMidTestCache(t, sequence[0].CacheBefore), sequence[0].Open
			initializeRuntime(sequence[0].CacheBefore, sequence[0].Open)
			for j, c := range sequence {
				t.Run(strconv.Itoa(j), func(t *testing.T) { run(t, c, &cache, &open) })
			}
		})
	}
}

func TestOriginalWAPContentDictionary(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_mid.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Dictionary []struct {
			Operation          string
			Key, Value, Result legacy.Text
			Found              bool
			Exception          *string
			Before             []wapMidCacheEntry `json:"cache_before"`
			After              []wapMidCacheEntry `json:"cache_after"`
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Dictionary) != 40 {
		t.Fatal("native Dictionary evidence incomplete", err)
	}
	for i, c := range fixture.Dictionary {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			cache := newWAPMidTestCache(t, c.Before)
			var result legacy.Text
			var err error
			var found bool
			if c.Operation == "add" {
				err = cache.Add(c.Key, c.Value)
			} else {
				result, err = cache.Lookup(c.Key)
				if err == nil {
					_, found = cache.entries[wapContentCacheKey(c.Key)]
				}
			}
			exception := ""
			switch {
			case errors.Is(err, legacy.ErrCLRNullString):
				exception = "System.NullReferenceException"
			case errors.Is(err, ErrWAPContentCacheNullKey):
				exception = "System.ArgumentNullException"
			case errors.Is(err, ErrWAPContentCacheDuplicate):
				exception = "System.ArgumentException"
			case err != nil:
				t.Fatal(err)
			}
			want := ""
			if c.Exception != nil {
				want = *c.Exception
			}
			if exception != want || !reflect.DeepEqual(result, c.Result) || found != c.Found {
				t.Fatal("native Dictionary result/exception differs", exception, want, result, c.Result, found, c.Found)
			}
			checkWAPMidTestCache(t, cache, c.After)
		})
	}
}

func TestWAPMidPendingAndCacheImmutableStrings(t *testing.T) {
	if _, err := GetWAPAllMid(WAPMidInput{Source: legacy.TextFromString("text")}, WAPMidSteps{}); !errors.Is(err, ErrWAPMidPending) {
		t.Fatal("missing original content/search adapters must stay pending", err)
	}
	cache := &WAPContentCache{}
	key, value := legacy.Text{'k'}, legacy.Text{0xd800}
	if err := cache.Add(key, value); err != nil {
		t.Fatal(err)
	}
	key[0], value[0] = 'x', 'x'
	result, err := cache.Lookup(legacy.Text{'k'})
	if err != nil || !reflect.DeepEqual(result, legacy.Text{0xd800}) {
		t.Fatal("cached CLR strings aliased caller's writable slices")
	}
	result[0] = 'z'
	result, _ = cache.Lookup(legacy.Text{'k'})
	if !reflect.DeepEqual(result, legacy.Text{0xd800}) {
		t.Fatal("returned CLR string changed cached value")
	}
}
