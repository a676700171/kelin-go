package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type wapCacheRow struct {
	Key   legacy.Text
	Value *int
}
type wapCacheSearch struct {
	Source, Value legacy.Text
	Index         int
	Exception     *string
}
type wapCacheClearCase struct {
	Kind, Action, Current string
	Key                   legacy.Text
	At                    int
	Before                []wapCacheRow
	ReplacementBefore     []wapCacheRow `json:"replacement_before"`
	OriginalAfter         []wapCacheRow `json:"original_after"`
	ReplacementAfter      []wapCacheRow `json:"replacement_after"`
	Searches              []wapCacheSearch
}
type wapCacheEvidence struct {
	Initialization struct {
		Instructions   int
		Events         []string
		Open, Interval legacy.Text
		Hour           int32
		WeatherDay     legacy.Text `json:"weather_day"`
		Counts         []int
		Independent    bool
	}
	Cases      []wapCacheClearCase
	Operations []struct {
		Operation     string
		Key           legacy.Text
		Value, Output *int
		Found         bool
		Exception     *string
		Rows          []wapCacheRow
	}
}

func readWAPCacheEvidence(t *testing.T) wapCacheEvidence {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_cache.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "0B359CE63C013AFDFFBF4BEC7AF907B6142298CE9B2B871B70826AD4649E5A5C" {
		t.Fatal("original cache evidence missing or changed", err)
	}
	var e wapCacheEvidence
	if err := json.Unmarshal(raw, &e); err != nil || e.Initialization.Instructions != 56 || len(e.Cases) != 340 || len(e.Operations) != 22 {
		t.Fatal("incomplete original cache evidence", err)
	}
	return e
}

func wapCacheRuntimeFixture(events *[]string) *WAPCacheRuntime {
	reads := 0
	return &WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			*events = append(*events, "config:"+key.String())
			value := map[string]string{"InstanceName": "kelinkWAP_Check", "KL_License": "unused-fixture", "KL_OpenCache": "0", "KL_OpenCacheTime": "1", "KL_OrderByNew": "100"}[key.String()]
			if value == "" {
				value = "0"
			}
			return legacy.TextFromString(value), nil
		},
		Connection: func(instance legacy.Text) (WAPToolConnection, error) {
			*events = append(*events, "connection:"+instance.String())
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			*events = append(*events, "clock")
			reads++
			if reads == 1 {
				return time.Date(2024, 10, 1, 22, 0, 0, 0, legacy.Shanghai()), nil
			}
			return time.Date(2024, 10, 2, 0, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
}

func TestWAPCacheRuntimeOriginalInitializationAndLifetime(t *testing.T) {
	e := readWAPCacheEvidence(t).Initialization
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	p := r.BindHomepage(WAPHomepageSteps{})
	if len(events) != 0 || r.Classes.Load() != nil || p.Input.Source.RequestValue != nil || p.Completion.Tail.CheckView != nil || p.Page.Convert != nil {
		t.Fatal("cache assembly initialized early or fabricated unbound behavior")
	}
	if err := r.Ensure(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, e.Events) || !reflect.DeepEqual(wapAtomicCacheText(&r.enabled), e.Open) || !reflect.DeepEqual(wapAtomicCacheText(&r.interval), e.Interval) || r.hour.Load() != e.Hour || !reflect.DeepEqual(wapAtomicCacheText(&r.weatherDay), e.WeatherDay) || !e.Independent {
		t.Fatal("original static fields/read order differ", events)
	}
	counts := []int{r.Weather.Load().Count(), r.Temp.Load().Count(), r.Classes.Load().Count(), r.BBS.Load().Count(), r.BBSRe.Load().Count(), r.Article.Load().Count()}
	if !reflect.DeepEqual(counts, e.Counts) || r.Temp.Load() == r.Weather.Load() || r.Article.Load() == r.BBS.Load() || r.Article.Load() == r.BBSRe.Load() || r.BBS.Load() == r.BBSRe.Load() {
		t.Fatal("six original Dictionary allocations/defaults differ")
	}
	owner := r.Classes.Load()
	var group sync.WaitGroup
	for range 32 {
		group.Go(func() {
			if err := r.Ensure(); err != nil || r.Classes.Load() != owner {
				t.Error("cache owner changed across concurrent calls", err)
			}
		})
	}
	group.Wait()
	if !reflect.DeepEqual(events, e.Events) {
		t.Fatal("cctor ran more than once")
	}
	secondEvents := []string{}
	second := wapCacheRuntimeFixture(&secondEvents)
	if err := second.Ensure(); err != nil || second.Classes.Load() == owner {
		t.Fatal("independent process owners shared dictionaries", err)
	}
}

func TestWAPCacheRuntimeFailedInitializationStaysFailed(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	failure := errors.New("controlled connection failure")
	r.Connection = func(legacy.Text) (WAPToolConnection, error) { return nil, failure }
	for range 2 {
		var init *WAPToolInitializationError
		if err := r.Ensure(); !errors.As(err, &init) || !errors.Is(err, failure) || init.CLRType() != "System.TypeInitializationException" {
			t.Fatal("static initializer failure changed", err)
		}
	}
	if len(events) != 1 || r.Classes.Load() != nil {
		t.Fatal("failed cctor retried/read later config/allocated dictionaries")
	}
}

func cacheListsFromRows(t *testing.T, rows []wapCacheRow, values map[int]*WAPClassList) *WAPDictionary[*WAPClassList] {
	t.Helper()
	d := &WAPDictionary[*WAPClassList]{}
	for _, row := range rows {
		var v *WAPClassList
		if row.Value != nil {
			v = values[*row.Value]
			if v == nil {
				v = &WAPClassList{}
				values[*row.Value] = v
			}
		}
		if err := d.Add(row.Key, v); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func cacheListRows(t *testing.T, d *WAPDictionary[*WAPClassList], values map[int]*WAPClassList) []wapCacheRow {
	t.Helper()
	rows := []wapCacheRow{}
	e, err := d.enumerate()
	if err != nil {
		t.Fatal(err)
	}
	for {
		key, found, err := e.moveNext()
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			break
		}
		v, ok, err := d.TryGet(key)
		if !ok || err != nil {
			t.Fatal("cache enumerated missing key", err)
		}
		var id *int
		if v != nil {
			for n, known := range values {
				if v == known {
					id = &n
					break
				}
			}
			if id == nil {
				t.Fatal("cache replaced a List reference")
			}
		}
		rows = append(rows, wapCacheRow{Key: key, Value: id})
	}
	return rows
}

func runWAPCacheClearEvidence(t *testing.T, c wapCacheClearCase, actual WAPCultureIndexOf) {
	t.Helper()
	values := map[int]*WAPClassList{}
	first := cacheListsFromRows(t, c.Before, values)
	second := cacheListsFromRows(t, c.ReplacementBefore, values)
	current := first
	if c.Action == "null-owner" {
		current = nil
	}
	search := 0
	index := func(source, value legacy.Text) (int, error) {
		search++
		if search == c.At {
			switch c.Action {
			case "replace":
				current = second
			case "mutate":
				if err := first.Add(legacy.TextFromString("injected"), nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		if search > len(c.Searches) {
			t.Fatal("unobserved original clear IndexOf")
		}
		o := c.Searches[search-1]
		if !reflect.DeepEqual(source, o.Source) || !reflect.DeepEqual(value, o.Value) {
			t.Fatal("clear culture inputs/order differ")
		}
		if o.Exception != nil {
			if actual != nil && !(c.Action == "fail" && search == c.At) {
				_, err := actual(source, value)
				if *o.Exception != "System.ArgumentNullException" || !errors.Is(err, ErrWAPCultureValueNull) {
					t.Fatal("actual CLR profile clear exception differs", err)
				}
				return -1, err
			}
			return -1, errors.New("original CLR search failure")
		}
		if actual != nil {
			at, err := actual(source, value)
			if err != nil || at != o.Index {
				t.Fatal("actual CLR profile clear result differs", err, at, o.Index)
			}
			return at, err
		}
		return o.Index, nil
	}
	if err := clearWAPDictionary(func() *WAPDictionary[*WAPClassList] { return current }, c.Key, index); err != nil {
		t.Fatal("original clear catch did not swallow runtime error", err)
	}
	which := "original"
	if current == nil {
		which = "null"
	} else if current == second {
		which = "replacement"
	}
	if which != c.Current || search != len(c.Searches) || !reflect.DeepEqual(cacheListRows(t, first, values), c.OriginalAfter) || !reflect.DeepEqual(cacheListRows(t, second, values), c.ReplacementAfter) {
		t.Fatal("original clear owner/partial effects differ", c.Kind, c.Action)
	}
}

func TestWAPRuntimeCultureCacheClearAgainstOriginalMethods(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	for i, c := range readWAPCacheEvidence(t).Cases {
		t.Run(strconv.Itoa(i)+"/"+c.Kind, func(t *testing.T) { runWAPCacheClearEvidence(t, c, culture.IndexOf) })
	}
	t.Log("340 original ClearData states matched actual Go CLR culture, dictionary owners and List references; injected failures remain controlled")
}

func TestWAPCacheClearAgainstOriginalMethods(t *testing.T) {
	for i, c := range readWAPCacheEvidence(t).Cases {
		t.Run(strconv.Itoa(i)+"/"+c.Kind, func(t *testing.T) { runWAPCacheClearEvidence(t, c, nil) })
	}
}

func TestWAPDictionaryAgainstOriginalOperations(t *testing.T) {
	d := &WAPDictionary[*WAPClassList]{}
	values := map[int]*WAPClassList{}
	for _, c := range readWAPCacheEvidence(t).Operations {
		var value, output *WAPClassList
		if c.Value != nil {
			value = values[*c.Value]
			if value == nil {
				value = &WAPClassList{}
				values[*c.Value] = value
			}
		}
		found := false
		var err error
		switch c.Operation {
		case "add":
			err = d.Add(c.Key, value)
		case "get":
			output, found, err = d.TryGet(c.Key)
		case "remove":
			found, err = d.Remove(c.Key)
		case "clear":
			err = d.Clear()
		default:
			t.Fatal("unknown original Dictionary operation")
		}
		var exception *string
		if err != nil {
			name := ""
			if errors.Is(err, ErrWAPContentCacheNullKey) {
				name = "System.ArgumentNullException"
			} else if errors.Is(err, ErrWAPContentCacheDuplicate) {
				name = "System.ArgumentException"
			} else {
				t.Fatal(err)
			}
			exception = &name
		}
		var id *int
		if output != nil {
			for n, v := range values {
				if output == v {
					id = &n
					break
				}
			}
			if id == nil {
				t.Fatal("TryGetValue copied List")
			}
		}
		if found != c.Found || !reflect.DeepEqual(id, c.Output) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(cacheListRows(t, d, values), c.Rows) {
			t.Fatal("original Dictionary operation/order/default/identity differs", c.Operation, err)
		}
	}
}

func TestWAPCacheRuntimeFiveClearsAndMissingCulture(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	if err := r.Ensure(); err != nil {
		t.Fatal(err)
	}
	key := legacy.TextFromString("10007")
	list := &WAPClassList{}
	r.Classes.Load().Add(key, list)
	r.Temp.Load().Add(key, legacy.TextFromString("value"))
	r.Article.Load().Add(key, list)
	r.BBS.Load().Add(key, list)
	r.BBSRe.Load().Add(key, list)
	for _, kind := range []SIDCacheKind{SIDCacheTemp, SIDCacheArticle, SIDCacheBBS, SIDCacheBBSRe, SIDCacheClass} {
		if err := r.ClearText(kind, legacy.TextFromString("1000")); !errors.Is(err, ErrWAPIndexPending) {
			t.Fatal("missing culture became successful prefix/ordinal clear", err)
		}
		if err := r.Clear(kind, "0"); err != nil {
			t.Fatal("clear-all unnecessarily required culture", err)
		}
	}
	if r.Classes.Load().Count() != 0 || r.Temp.Load().Count() != 0 || r.Article.Load().Count() != 0 || r.BBS.Load().Count() != 0 || r.BBSRe.Load().Count() != 0 {
		t.Fatal("five caches did not clear")
	}
	r.Classes.Store(nil)
	if err := r.Clear(SIDCacheClass, "0"); err != nil {
		t.Fatal("original ClearData null receiver catch differs", err)
	}
}

func TestWAPCacheBoundPageRetainsListAndLegacyKeyCollision(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	if err := r.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := r.Fields().SetText("enabled", legacy.TextFromString("1")); err != nil {
		t.Fatal(err)
	}
	lookup := 0
	rows := &WAPClassList{Rows: []*WAPClassModel{{ClassID: 7, Name: legacy.TextFromString("first")}}}
	stop := errors.New("stop after verified cache stage")
	p := r.BindHomepage(WAPHomepageSteps{Page: WAPLiveIndexSteps{Children: func(int64, int64) (*WAPClassList, error) { lookup++; return rows, nil }, Template: func() (legacy.Text, error) { return nil, stop }}}).Page
	for _, pair := range [][2]string{{"1", "23"}, {"12", "3"}, {"1", "23"}} {
		s := NewWAPHomepageState()
		s.SiteID, s.ClassID, s.Ver = legacy.TextFromString(pair[0]), legacy.TextFromString(pair[1]), legacy.TextFromString("3")
		if err := LoadWAPLiveIndex(s, p); !errors.Is(err, stop) || s.Children != rows {
			t.Fatal("shared cache did not retain exact List/key collision", err)
		}
	}
	rows.Rows = append(rows.Rows, &WAPClassModel{ClassID: 8})
	cache, _ := r.ClassCache()
	out := &WAPClassList{}
	if err := cache.Get(legacy.TextFromString("123"), &out); err != nil || out != rows || len(out.Rows) != 2 || lookup != 1 {
		t.Fatal("cached List Count/items were snapshotted", err)
	}
	if err := cache.Get(legacy.TextFromString("missing"), &out); err != nil || out != nil {
		t.Fatal("TryGetValue miss did not overwrite actual out field", err)
	}
	if err := cache.Add(legacy.TextFromString("empty-null"), nil); err != nil {
		t.Fatal(err)
	}
	out = rows
	if err := cache.Get(legacy.TextFromString("empty-null"), &out); err != nil || out != nil {
		t.Fatal("cached null value became an empty List", err)
	}
	out = rows
	if err := cache.Get(nil, &out); !errors.Is(err, ErrWAPContentCacheNullKey) || out != rows {
		t.Fatal("throwing TryGetValue overwrote actual out field", err)
	}
}

func TestWAPDictionaryConcurrentDefinedOperations(t *testing.T) {
	d := &WAPDictionary[*WAPClassList]{}
	var group sync.WaitGroup
	for worker := range 16 {
		group.Go(func() {
			value := &WAPClassList{}
			for n := range 100 {
				key := legacy.TextFromString(fmt.Sprintf("%d/%d", worker, n))
				if err := d.Add(key, value); err != nil {
					t.Error(err)
					return
				}
				if got, found, err := d.TryGet(key); err != nil || !found || got != value {
					t.Error("concurrent Get lost identity", err)
					return
				}
				if found, err := d.Remove(key); err != nil || !found {
					t.Error("concurrent Remove lost entry", err)
					return
				}
			}
		})
	}
	group.Wait()
	if d.Count() != 0 {
		t.Fatal("completed disjoint mutations left entries")
	}
	// This schedule is defined by the Go adapter. It does not claim equivalence
	// for all races in the original unsynchronized CLR Dictionary/List.
	for _, key := range []string{"site/a", "site/b"} {
		if err := d.Add(legacy.TextFromString(key), nil); err != nil {
			t.Fatal(err)
		}
	}
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- clearWAPDictionary(func() *WAPDictionary[*WAPClassList] { return d }, legacy.TextFromString("site"), func(legacy.Text, legacy.Text) (int, error) { close(entered); <-release; return 0, nil })
	}()
	<-entered
	if err := d.Add(legacy.TextFromString("injected"), nil); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil || d.Count() != 3 {
		t.Fatal("invalidated enumerator removed earlier selected keys or failed to swallow CLR error", err)
	}
}

func TestWAPCacheClearDoesNotSwallowMissingAdapters(t *testing.T) {
	for _, pending := range []error{ErrWAPIndexPending, ErrWAPLoadInputPending} {
		d := &WAPDictionary[*WAPClassList]{}
		if err := d.Add(legacy.TextFromString("site/key"), nil); err != nil {
			t.Fatal(err)
		}
		err := clearWAPDictionary(func() *WAPDictionary[*WAPClassList] { return d }, legacy.TextFromString("site"), func(legacy.Text, legacy.Text) (int, error) {
			return -1, fmt.Errorf("bounded missing adapter: %w", pending)
		})
		if !errors.Is(err, pending) || d.Count() != 1 {
			t.Fatal("migration pending was swallowed by original catch", err)
		}
	}
}

func TestWAPCacheRuntimeTempAgainstOriginalTextDictionary(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_mid.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Dictionary []struct {
			Operation          string
			Key, Value, Result legacy.Text
			Found              bool
			Exception          *string
			Before             []wapMidCacheEntry `json:"cache_before"`
			After              []wapMidCacheEntry `json:"cache_after"`
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Dictionary) != 40 {
		t.Fatal("incomplete original text Dictionary evidence", err)
	}
	for n, c := range evidence.Dictionary {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			events := []string{}
			runtime := wapCacheRuntimeFixture(&events)
			if err := runtime.Ensure(); err != nil {
				t.Fatal(err)
			}
			if c.Before == nil {
				runtime.Temp.Store(nil)
			} else {
				for _, row := range c.Before {
					if err := runtime.AddTemp(row.Key, row.Value); err != nil {
						t.Fatal(err)
					}
				}
			}
			var got legacy.Text
			var err error
			found := false
			if c.Operation == "add" {
				err = runtime.AddTemp(c.Key, c.Value)
			} else {
				got, err = runtime.LookupTemp(c.Key)
				if err == nil {
					_, found, err = runtime.Temp.Load().TryGet(c.Key)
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
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			if exception != wantException || !reflect.DeepEqual(got, c.Result) || found != c.Found {
				t.Fatal("shared Temp original lookup/Add/default differs", err)
			}
			owner := runtime.Temp.Load()
			if (owner == nil) != (c.After == nil) {
				t.Fatal("null Temp owner changed")
			}
			if owner != nil {
				if owner.Count() != len(c.After) {
					t.Fatal("shared Temp count differs")
				}
				for _, row := range c.After {
					value, found, err := owner.TryGet(row.Key)
					if err != nil || !found || !reflect.DeepEqual(value, row.Value) {
						t.Fatal("shared Temp stored value differs", err)
					}
				}
			}
		})
	}
}

func TestWAPCacheRuntimeMidEntryAndOwnerReplacement(t *testing.T) {
	events := []string{}
	runtime := wapCacheRuntimeFixture(&events)
	failure := errors.New("bounded static initialization failure")
	runtime.Connection = func(legacy.Text) (WAPToolConnection, error) { return nil, failure }
	input := WAPMidInput{Source: legacy.TextFromString("no module token")}
	if value, err := runtime.GetAllMid(input, WAPMidSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) {
		t.Fatal("entered GetAllMid after failed cctor")
		return -1, nil
	}}); !errors.Is(err, failure) || value != nil {
		t.Fatal("GetAllMid catch swallowed entry initialization", err)
	}
	events = []string{}
	runtime = wapCacheRuntimeFixture(&events)
	if err := runtime.Ensure(); err != nil {
		t.Fatal(err)
	}
	p := runtime.midSteps(WAPMidSteps{})
	key, value := legacy.TextFromString("1000[bbs=1]"), legacy.TextFromString("shared")
	if err := p.AddCache(key, value); err != nil {
		t.Fatal(err)
	}
	got, err := p.LookupCache(key)
	if err != nil || &got[0] != &value[0] {
		t.Fatal("Temp lookup copied the CLR string reference", err)
	}
	replacement := &WAPDictionary[legacy.Text]{}
	runtime.Temp.Store(replacement)
	if got, err := p.LookupCache(key); err != nil || got != nil {
		t.Fatal("Temp helper captured the replaced static owner", err)
	}
	if err := p.AddCache(key, value); err != nil || replacement.Count() != 1 {
		t.Fatal("Temp Add used the old owner", err)
	}
	if err := runtime.Clear(SIDCacheTemp, "0"); err != nil || replacement.Count() != 0 {
		t.Fatal("content facade and ClearDataTemp used different owners", err)
	}
}
