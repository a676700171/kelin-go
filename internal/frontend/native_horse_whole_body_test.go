package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// ONLY synthetic tests derive fixture source from trusted native fixture HTML.
// Real providers must capture pre-ToWML raw slots, never derive them this way.
func horseSyntheticRaw(c *HomepageContent, p PageContext) *string {
	if c == nil {
		return nil
	}
	s, err := horseRich(c, p)
	if err != nil {
		panic("invalid synthetic display fixture")
	}
	value := string(s)
	return &value
}
func horseSyntheticWhole(v HorsePageView) *HorseWholeSource {
	if !horseWhole(v.Kind) {
		return nil
	}
	raw := func(c *HomepageContent) *string { return horseSyntheticRaw(c, v.PageContext) }
	p := &HorseWholeSource{SourceConfirmed: true}
	switch v.Kind {
	case HorseIndex:
		if v.Index == nil {
			return p
		}
		x := &HorseRawIndex{AdTop: raw(v.Index.AdTop), AdDown: raw(v.Index.AdDown)}
		if v.Index.ChatRows != nil {
			x.Chats = make([]HorseRawChat, len(v.Index.ChatRows))
			for i, row := range v.Index.ChatRows {
				x.Chats[i] = HorseRawChat{raw(row.Nickname), raw(row.Content)}
			}
		}
		p.Index = x
	case HorseHistory:
		if v.History != nil {
			p.History = &HorseRawHistory{raw(v.Error), raw(v.History.Pagination)}
		}
	case HorseBets:
		if v.Bets == nil {
			return p
		}
		x := &HorseRawBets{Error: raw(v.Error), Pagination: raw(v.Bets.Pagination)}
		if v.Bets.Rows != nil {
			x.Nicknames = make([]*string, len(v.Bets.Rows))
			for i, row := range v.Bets.Rows {
				if row.UserID != v.UserID {
					x.Nicknames[i] = raw(row.Nickname)
				}
			}
		}
		p.Bets = x
	case HorseInfo:
		p.Info = true
	}
	return p
}
func (s *horseTestService) ConvertHorseWholeBody(_ context.Context, _ HorsePageKind, _ PageContext, stringRaw string) (*HomepageContent, error) {
	return horseFixtureWholeHTML(stringRaw), nil
}

// Identity over trusted, fully escaped fixture markup is NOT original ToWML.
func horseFixtureWholeHTML(raw string) *HomepageContent { return &HomepageContent{Template: raw} }

type horseWholeLease struct {
	ctx          context.Context
	kind         HorsePageKind
	page         PageContext
	raw          string
	result       *HomepageContent
	calls        int
	resolveCalls int
	err          error
}

func (s *horseWholeLease) ResolveHorsePage(context.Context, *http.Request, HorsePageKind) (HorsePageResult, error) {
	s.resolveCalls++
	return HorsePageResult{}, errors.New("source renderer must not re-resolve business")
}
func (s *horseWholeLease) ConvertHorseWholeBody(ctx context.Context, kind HorsePageKind, page PageContext, raw string) (*HomepageContent, error) {
	s.calls++
	if s.calls != 1 || ctx != s.ctx || kind != s.kind || raw != s.raw || !reflect.DeepEqual(page, s.page) {
		return nil, errors.New("whole request-local binding mismatch or replay")
	}
	return horseCloneContent(s.result), s.err
}
func horseWholeTestLease(t *testing.T, ctx context.Context, v HorsePageView) *horseWholeLease {
	t.Helper()
	raw, err := HorseWholeBodySource(v)
	if err != nil {
		t.Fatal(err)
	}
	return &horseWholeLease{ctx: ctx, kind: v.Kind, page: horseClonePageContext(v.PageContext), raw: raw, result: horseFixtureWholeHTML(raw)}
}

func TestHorseWholeExactlyOnceForFourOriginalPages(t *testing.T) {
	for _, kind := range []HorsePageKind{HorseIndex, HorseHistory, HorseBets, HorseInfo} {
		for _, ver := range []string{"1", "2", "original-next"} {
			ctx := context.WithValue(context.Background(), struct{}{}, "fixture")
			v := horseTestView(kind, ver)
			oracle := horseTestView(kind, ver)
			lease := horseWholeTestLease(t, ctx, v)
			var out bytes.Buffer
			if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err != nil {
				t.Fatal(err)
			}
			if lease.calls != 1 || lease.resolveCalls != 0 || !reflect.DeepEqual(v, oracle) {
				t.Fatal("whole path repeats business/conversion or mutates source")
			}
			horseTestContains(t, out.String(), `data-horse-page="`+string(kind)+`"`, `data-native-slot="body"`)
		}
	}
}
func TestHorseWholeRawSlotsNotEarlierConvertedFragments(t *testing.T) {
	v := horseTestView(HorseIndex, "2")
	rawAd := "<b>actual-raw-only</b>"
	v.WholeSource.Index.AdTop = &rawAd
	raw, err := HorseWholeBodySource(v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, rawAd) || strings.Contains(raw, "top-ad") {
		t.Fatal("raw source slot replaced with prior converted rich fragment")
	}
	ctx := context.Background()
	lease := horseWholeTestLease(t, ctx, v)
	lease.result = &HomepageContent{Template: "<article>converted-only</article>"}
	var out bytes.Buffer
	if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err != nil {
		t.Fatal(err)
	}
	horseTestContains(t, out.String(), "converted-only", "source-error")
	for _, s := range []string{"actual-raw-only", "top-ad", "今日压注总数", "name=\"content\""} {
		if strings.Contains(out.String(), s) {
			t.Fatal("whole final output duplicated/re-ran input slot", s)
		}
	}
}
func TestHorseWholeSourceHelperNeverExecutesSharedTemplate(t *testing.T) {
	v := horseTestView(HorseInfo, "2")
	first, err := HorseWholeBodySource(v)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HorseWholeBodySource(v)
	if err != nil || first != second {
		t.Fatal("pure whole source changed")
	}
	if _, err := horseTemplate.Clone(); err != nil {
		t.Fatal("source helper executed shared template")
	}
	if _, err := HorseWholeBodySource(horseTestView(HorseDoit, "2")); err == nil {
		t.Fatal("direct page admitted into whole helper")
	}
}
func TestHorseWholeSourceShapeFailureStopsBeforeCallback(t *testing.T) {
	for _, mutate := range []func(*HorsePageView){func(v *HorsePageView) { v.WholeSource = nil }, func(v *HorsePageView) { v.WholeSource.SourceConfirmed = false }, func(v *HorsePageView) { v.WholeSource.Info = true }, func(v *HorsePageView) { v.WholeSource.Index.AdTop = nil }, func(v *HorsePageView) { v.WholeSource.Index.Chats = []HorseRawChat{} }, func(v *HorsePageView) { v.Index.ChatRows = []HorseChatRow{{}} }} {
		v := horseTestView(HorseIndex, "2")
		mutate(&v)
		lease := &horseWholeLease{}
		var out bytes.Buffer
		if err := RenderHorsePageWithWhole(&out, context.Background(), v, lease); err == nil || out.Len() != 0 || lease.calls != 0 {
			t.Fatal("invalid source passed into converter/output")
		}
	}
}
func TestHorseWholeMissingFailedNilOrEmptyConverterFailClosed(t *testing.T) {
	v := horseTestView(HorseInfo, "2")
	var out bytes.Buffer
	if err := RenderHorsePage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("legacy entry bypassed mandatory whole provider")
	}
	if err := RenderHorsePageWithWhole(&out, context.Background(), v, nil); err == nil || out.Len() != 0 {
		t.Fatal("nil whole provider fallback")
	}
	for _, failure := range []int{0, 1, 2} {
		ctx := context.Background()
		lease := horseWholeTestLease(t, ctx, v)
		switch failure {
		case 0:
			lease.err = errors.New("real conversion failed")
		case 1:
			lease.result = nil
		case 2:
			lease.result = &HomepageContent{Template: ""}
		}
		out.Reset()
		if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err == nil || out.Len() != 0 || lease.calls != 1 {
			t.Fatal("failed whole conversion exposed page or repeated work")
		}
	}
}
func TestHorseWholeDirectPagesNeverCallCallback(t *testing.T) {
	for _, kind := range []HorsePageKind{HorseDoit, HorseConfig} {
		v := horseTestView(kind, "2")
		lease := &horseWholeLease{}
		var out bytes.Buffer
		if err := RenderHorsePageWithWhole(&out, context.Background(), v, lease); err != nil || lease.calls != 0 {
			t.Fatal("direct page invoked whole callback", err)
		}
		v.WholeSource = &HorseWholeSource{SourceConfirmed: true, Info: true}
		out.Reset()
		if err := RenderHorsePageWithWhole(&out, context.Background(), v, lease); err == nil || out.Len() != 0 || lease.calls != 0 {
			t.Fatal("direct page carried whole input")
		}
	}
}
func TestHorseWholeLeaseRejectsKindContextRawAndSecondClaim(t *testing.T) {
	v := horseTestView(HorseInfo, "2")
	ctx := context.Background()
	lease := horseWholeTestLease(t, ctx, v)
	if _, err := lease.ConvertHorseWholeBody(ctx, v.Kind, horseClonePageContext(v.PageContext), lease.raw); err != nil {
		t.Fatal(err)
	}
	if _, err := lease.ConvertHorseWholeBody(ctx, v.Kind, horseClonePageContext(v.PageContext), lease.raw); err == nil {
		t.Fatal("second claim admitted")
	}
	for _, mismatch := range []string{"kind", "raw", "context"} {
		lease = horseWholeTestLease(t, ctx, v)
		kind := v.Kind
		page := horseClonePageContext(v.PageContext)
		raw := lease.raw
		switch mismatch {
		case "kind":
			kind = HorseBets
		case "raw":
			raw += "changed"
		case "context":
			page.Breadcrumbs = []NativeBreadcrumbItem{}
		}
		if _, err := lease.ConvertHorseWholeBody(ctx, kind, page, raw); err == nil {
			t.Fatal("lease mismatch admitted", mismatch)
		}
	}
}
func TestHorseWholeClonePreservesRawNullEmptyAndOwnsPointers(t *testing.T) {
	for _, shape := range []int{0, 1, 2} {
		makeSource := func() *HorseWholeSource {
			p := &HorseWholeSource{SourceConfirmed: true, Index: &HorseRawIndex{}}
			if shape == 1 {
				p.Index.Chats = []HorseRawChat{}
			} else if shape == 2 {
				s := "raw"
				p.Index.AdTop = &s
				p.Index.Chats = []HorseRawChat{{Nickname: horseCloneString(&s), Content: horseCloneString(&s)}}
			}
			return p
		}
		source, expected := makeSource(), makeSource()
		owned := cloneHorseWholeSource(source)
		if !reflect.DeepEqual(source, owned) {
			t.Fatal("raw null/empty shape changed")
		}
		if owned.Index.AdTop != nil {
			*owned.Index.AdTop = "owned"
			*owned.Index.Chats[0].Nickname = "owned"
			*owned.Index.Chats[0].Content = "owned"
		}
		owned.Index.Chats = append(owned.Index.Chats, HorseRawChat{})
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("raw clone reached independent oracle")
		}
	}
	storage := []*string{horseCloneString(func() *string { s := "source"; return &s }())}
	p := &HorseWholeSource{Bets: &HorseRawBets{Nicknames: storage[:0]}}
	owned := cloneHorseWholeSource(p)
	s := "owned"
	owned.Bets.Nicknames = append(owned.Bets.Nicknames, &s)
	if *storage[0] != "source" {
		t.Fatal("raw empty pointer-slice retains backing alias")
	}
}
