package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type linkReturnBindingBody struct {
	reads int
	err   error
}

func (b *linkReturnBindingBody) Read([]byte) (int, error) {
	b.reads++
	return 0, b.err
}
func (*linkReturnBindingBody) Close() error { return nil }

func linkReturnBindingHTTP(method, query string) *WAPHomepageHTTP {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(method, "http://www.fixture.test/link/gourl.aspx?"+query, nil)
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
		panic("gourl must not use the Form-first filtered request accessor")
	}})
}

func linkReturnBindingCache(configReads *int) *auth.WAPCacheRuntime {
	return &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			*configReads++
			if name.String() == "InstanceName" {
				return legacy.TextFromString("static-flag-owner"), nil
			}
			return legacy.TextFromString("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Date(2000, 1, 2, 3, 4, 5, 0, legacy.Shanghai()), nil },
	}
}

func TestWAPLinkReturnBindingIncrementLazyConstruction(t *testing.T) {
	h := linkReturnBindingHTTP("POST", "id=1000_7")
	body := &linkReturnBindingBody{err: io.EOF}
	h.context.Request.Body, h.context.Request.ContentLength = body, 1
	reads, resolves := 0, 0
	f := LegacyFlow{WAPCache: linkReturnBindingCache(&reads), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, nil
	}}}
	p := f.bindLinkReturnHTTP(context.Background(), h, auth.WAPLinkReturnSteps{})
	if reads != 0 || resolves != 0 || body.reads != 0 || h.referenceSession != nil || len(h.responseCookies) != 0 || h.encoding != "" || h.values.Query != nil || h.readErr != nil {
		t.Fatal("binding reached configuration, storage, session, cookie or request parsing")
	}
	if p.QueryGet == nil || p.IsNumeric == nil || p.GetFlag == nil || p.Connection == nil || p.ExecuteQuery == nil || p.ExecuteDataset == nil || p.Dataset.Cell == nil || p.SiteDefault == nil || p.ClearCookie == nil || p.Transfer == nil || p.IsPending == nil || p.IndexOf != nil {
		t.Fatal("binding omitted a seam or invented missing culture")
	}
}

func TestWAPLinkReturnBindingIncrementQueryOnlyEncodingAndCache(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{"GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			h := linkReturnBindingHTTP(method, "ID=%2B001000_0007&label=%D6%D0%CE%C4")
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=gb2312")
			body := &linkReturnBindingBody{err: errors.New("deferred Form read")}
			h.context.Request.Body, h.context.Request.ContentLength = body, 1
			p := (LegacyFlow{}).bindLinkReturnHTTP(context.Background(), h, auth.WAPLinkReturnSteps{})
			got, err := p.QueryGet(x("id"))
			if err != nil || got.String() != "+001000_0007" || body.reads != 0 || h.encoding != "" || h.values.Query != nil {
				t.Fatal("query decoding touched Form, filtered id or normalized its text", got, err)
			}
			h.context.Request.URL.RawQuery = "id=changed"
			if cached, err := p.QueryGet(x("id")); err != nil || cached.String() != got.String() || body.reads != 0 {
				t.Fatal("source QueryString collection was not cached independently", cached, err)
			}
		})
	}
	h := linkReturnBindingHTTP("POST", "id=1000_7&ID=8")
	p := (LegacyFlow{}).bindLinkReturnHTTP(context.Background(), h, auth.WAPLinkReturnSteps{})
	if got, err := p.QueryGet(x("id")); err != nil || got.String() != "1000_7,8" {
		t.Fatal("raw QueryString.Get did not retain comma-joined repeated values", got, err)
	}
}

func TestWAPLinkReturnBindingIncrementQueryFailureIsDeferredAndPending(t *testing.T) {
	x := legacy.TextFromString
	for _, contentType := range []string{"application/x-www-form-urlencoded; charset=unknown", "application/x-www-form-urlencoded; charset=\""} {
		h := linkReturnBindingHTTP("POST", "id=1000_7")
		h.context.Request.Header.Set("Content-Type", contentType)
		body := &linkReturnBindingBody{err: io.EOF}
		h.context.Request.Body, h.context.Request.ContentLength = body, 1
		p := (LegacyFlow{}).bindLinkReturnHTTP(context.Background(), h, auth.WAPLinkReturnSteps{})
		if body.reads != 0 || h.readErr != nil {
			t.Fatal("binding parsed the request")
		}
		if _, err := p.QueryGet(x("id")); !p.IsPending(err) || body.reads != 0 || h.readErr != nil {
			t.Fatal("query transport fault became a swallowed business exception or read Form", err)
		}
	}
}

func TestWAPLinkReturnBindingIncrementSourceWritesBeforeFormRead(t *testing.T) {
	x := legacy.TextFromString
	h := linkReturnBindingHTTP("POST", "id=1000_7")
	h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	stop := errors.New("deferred Form reader failed")
	body := &linkReturnBindingBody{err: stop}
	h.context.Request.Body, h.context.Request.ContentLength = body, 1
	reads := 0
	f := LegacyFlow{WAPCache: linkReturnBindingCache(&reads)}
	events := []string{}
	owner := &repository.WAPBLLConnection{}
	p := f.bindLinkReturnHTTP(context.Background(), h, auth.WAPLinkReturnSteps{
		GetFlag: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
			events = append(events, "flag")
			return x(""), nil
		},
		IndexOf: func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
		Connection: func(legacy.Text) (any, error) {
			events = append(events, "resolve")
			return owner, nil
		},
		ExecuteQuery: func(saved any, _ legacy.Text) (int64, error) {
			if saved != owner || body.reads != 0 {
				t.Fatal("source command lost its owner or read Form first")
			}
			events = append(events, "write")
			return 0, nil
		},
		ExecuteDataset: func(saved any, _ int32, _ legacy.Text) (any, error) {
			if saved != owner || body.reads != 0 {
				t.Fatal("source SELECT lost its owner or read Form first")
			}
			events = append(events, "select")
			return nil, nil
		},
	})
	s := auth.NewWAPLinkReturnState(x("writer-instance"))
	result := auth.LoadWAPLinkReturn(s, p)
	var transfer *wapLinkReturnTransfer
	if !errors.As(result, &transfer) || !reflect.DeepEqual(events, []string{"flag", "resolve", "write", "resolve", "write", "resolve", "select"}) || body.reads != 0 || h.referenceSession != nil {
		t.Fatal("source seam order/lazy Form changed", result, events, body.reads)
	}
	if len(h.responseCookies) != 1 || h.responseCookies[0].state.Name.String() != "sidwww" || h.responseCookies[0].state.Value == nil || len(h.responseCookies[0].state.Value) != 0 {
		t.Fatal("source cookie mutation was not retained on the shared transport")
	}
	// No target/transport replay: reach only the previously deferred Form seam.
	if _, err := h.Values(); !errors.Is(err, stop) || body.reads != 1 {
		t.Fatal("the target's later Form boundary lost the original reader failure", err, body.reads)
	}
}

func TestWAPLinkReturnBindingIncrementFStaticNumericAndSlot5(t *testing.T) {
	x := legacy.TextFromString
	reads := 0
	f := LegacyFlow{WAPCache: linkReturnBindingCache(&reads)}
	p := f.bindLinkReturnHTTP(context.Background(), linkReturnBindingHTTP("GET", ""), auth.WAPLinkReturnSteps{})
	if ok, err := p.IsNumeric(nil); err != nil || ok || reads == 0 {
		t.Fatal("F static initializer did not precede the null numeric short circuit", ok, err, reads)
	}
	initializedReads := reads
	if ok, err := p.IsNumeric(x(" -001000 ")); err != nil || !ok || reads != initializedReads {
		t.Fatal("S negative-prefix gate leaked into F or static owner was reconstructed", ok, err)
	}
	if got, err := p.SiteDefault(x("0|0|0|0|0|1|tail"), 5); err != nil || got.String() != "1" || reads != initializedReads {
		t.Fatal("slot5 did not use the shared static owner", got, err)
	}
	if _, err := p.SiteDefault(nil, 4); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("binding silently expanded its source slot domain", err)
	}
	stop := errors.New("static configuration failed")
	f.WAPCache = &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { return nil, stop }, Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil }, Clock: func() (time.Time, error) { return time.Time{}, nil }}
	p = f.bindLinkReturnHTTP(context.Background(), nil, auth.WAPLinkReturnSteps{})
	_, first := p.IsNumeric(nil)
	_, second := p.SiteDefault(x("0|0|0|0|0|1"), 5)
	var static *auth.WAPToolInitializationError
	if !errors.As(first, &static) || !errors.Is(first, stop) || first != second {
		t.Fatal("static failure did not remain sticky across the bound WapTool methods", first, second)
	}
}

func TestWAPLinkReturnBindingIncrementSavedWriterAndFlagOwners(t *testing.T) {
	x := legacy.TextFromString
	f := runtimeWAPRender(t)
	ctx := context.WithValue(context.Background(), struct{}{}, "return-request")
	flagReads, resolves := 0, 0
	flagOwner := &homepageFcountFlagOwner{query: func(got context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
		flagReads++
		if got != ctx || command != 1 || !strings.Contains(source.String(), "fuserid=1000 and userid=0") {
			t.Fatal("return flag reader lost its static owner/context/numeric formatting", command, source)
		}
		return auth.NewWAPFcountSubMoneyFlagDataset([]*auth.WAPFcountSubMoneyFlagRow{{Cells: map[string]any{"SubMoneyFlag": &auth.WAPCountString{Value: x("LINKBACK7,")}}}}), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(flagOwner); err != nil {
		t.Fatal(err)
	}
	owners := []*repository.WAPBLLConnection{{}, {}}
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		if instance.String() != "writer-instance" || resolves >= len(owners) {
			t.Fatal("writer resolved a static flag instance or extra owner", instance, resolves)
		}
		owner := owners[resolves]
		resolves++
		return owner, nil
	}}
	p := f.bindLinkReturnHTTP(ctx, nil, auth.WAPLinkReturnSteps{})
	if got, err := p.GetFlag(x(" +001000 "), x("00"), x("::1")); err != nil || got.String() != "LINKBACK7," || flagReads != 1 || resolves != 0 {
		t.Fatal("flag reader was rebound to the writer connection", got, err)
	}
	for _, owner := range owners {
		saved, err := p.Connection(x("writer-instance"))
		if err != nil || saved != owner {
			t.Fatal("per-command owner identity changed", saved, err)
		}
		before := resolves
		if _, err := p.ExecuteQuery(saved, nil); !errors.Is(err, auth.ErrWAPLinkPending) || resolves != before {
			t.Fatal("UPDATE re-resolved instead of using its saved command owner", err)
		}
		if _, err := p.ExecuteDataset(saved, 1, nil); !errors.Is(err, auth.ErrWAPLinkPending) || resolves != before {
			t.Fatal("SELECT re-resolved instead of using its saved command owner", err)
		}
	}
}

func TestWAPLinkReturnBindingIncrementDatasetProjection(t *testing.T) {
	x := legacy.TextFromString
	p := (LegacyFlow{}).bindLinkReturnHTTP(context.Background(), nil, auth.WAPLinkReturnSteps{})
	d := p.Dataset
	row := &auth.WAPCounterRow{Cells: map[string]any{"classid": &auth.WAPCountInt64{Value: 42}, "smallimg": &auth.WAPCountDBNull{}}}
	tables, err := d.Tables(auth.NewWAPCounterDataset([]*auth.WAPCounterRow{row}))
	if err != nil {
		t.Fatal(err)
	}
	table, err := d.Table(tables, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.Rows(table)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := d.Count(rows); err != nil || count != 1 {
		t.Fatal("return projection count", count, err)
	}
	saved, err := d.Row(rows, 0)
	if err != nil || saved != row {
		t.Fatal("return projection row ownership", saved, err)
	}
	for key, expected := range map[string]string{"classid": "42", "smallimg": ""} {
		cell, err := d.Cell(saved, x(key))
		if err != nil {
			t.Fatal("return-specific columns reused the vcount whitelist", key, err)
		}
		got, err := d.ToString(cell)
		if err != nil || got == nil || got.String() != expected {
			t.Fatal("return cell formatting/DBNull", key, got, err)
		}
	}
	if _, err := d.Cell(row, x("vtitle")); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("return mapper expanded to unrelated counter columns", err)
	}
	delete(row.Cells, "smallimg")
	var column *auth.WAPCounterDataColumnError
	if _, err := d.Cell(row, x("smallimg")); !errors.As(err, &column) || p.IsPending(err) {
		t.Fatal("original missing-column exception became an unimplemented-domain pending", err)
	}
	if _, err := d.Cell((*auth.WAPCounterRow)(nil), x("classid")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed null row lost CLR semantics", err)
	}
}

func TestWAPLinkReturnBindingIncrementPendingAndCulture(t *testing.T) {
	p := (LegacyFlow{}).bindLinkReturnHTTP(context.Background(), nil, auth.WAPLinkReturnSteps{IsPending: func(err error) bool { return err == io.EOF }})
	for _, err := range []error{auth.ErrWAPLinkPending, auth.ErrWAPUserVisitDALPending, auth.ErrWAPFcountSubMoneyFlagPending, auth.ErrWAPCounterMapperPending, ErrWAPHomepageHTTPPending, auth.ErrWAPLoadInputPending, io.EOF} {
		if !p.IsPending(err) {
			t.Fatal("shared unimplemented boundary would be swallowed by gourl catch", err)
		}
	}
	for _, err := range []error{legacy.ErrCLRNullString, auth.ErrWAPCultureValueNull, auth.ErrWAPCultureStartIndex, errors.New("provider failure")} {
		if p.IsPending(err) {
			t.Fatal("original runtime exception was incorrectly made pending", err)
		}
	}
	stop := errors.New("uncaptured NLS engine fault")
	index := linkReturnCultureIndexOf(func(legacy.Text, legacy.Text) (int, error) { return -1, stop })
	if _, err := index(nil, nil); !errors.Is(err, stop) || !p.IsPending(err) {
		t.Fatal("culture adapter fault escaped pending classification", err)
	}
	for _, original := range []error{legacy.ErrCLRNullString, auth.ErrWAPCultureValueNull, auth.ErrWAPCultureStartIndex} {
		index = linkReturnCultureIndexOf(func(legacy.Text, legacy.Text) (int, error) { return -1, original })
		if _, err := index(nil, nil); err != original || p.IsPending(err) {
			t.Fatal("valid CLR culture exception was wrapped as migration pending", err)
		}
	}
}
