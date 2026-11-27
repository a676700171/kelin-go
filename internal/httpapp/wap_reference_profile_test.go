package httpapp

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func referenceHTTPProfileState() *auth.WAPBookViewState {
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Lang, s.Ver = legacy.TextFromString("2"), legacy.TextFromString("2")
	return s
}

func TestWAPReferenceProfileBindingLazyAndRetainedOverrides(t *testing.T) {
	s := referenceHTTPProfileState()
	usersCalls, clockCalls, resolves := 0, 0, 0
	f := LegacyFlow{
		Now: func() time.Time { clockCalls++; return time.Time{} },
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("profile binding must not acquire a DAL")
		}},
	}
	users := func() ([]*auth.WAPUserModel, error) { usersCalls++; return nil, nil }
	p := render.WAPReferenceBookViewRenderSteps{}
	bound := f.bindReferenceBookProfile(s, users, p)
	if bound.Author.HeadImage == nil || bound.Author.ColorNickname == nil || bound.Author.Medal == nil || bound.Replies.HeadImage == nil || bound.Replies.ColorNickname == nil {
		t.Fatal("missing lazy profile callback")
	}
	if usersCalls != 0 || clockCalls != 0 || resolves != 0 || p.Author.HeadImage != nil || p.Replies.ColorNickname != nil {
		t.Fatal("binding ran dependencies or mutated its input value", usersCalls, clockCalls, resolves)
	}
	t.Run("retained-overrides", func(t *testing.T) {
		text := legacy.TextFromString
		calls := 0
		p.Author.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { calls++; return text("AH"), nil }
		p.Author.ColorNickname = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
			calls++
			return text("AN"), nil
		}
		p.Author.Medal = func(legacy.Text, legacy.Text, legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			calls++
			return text("AM"), nil
		}
		p.Replies.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { calls++; return text("RH"), nil }
		p.Replies.ColorNickname = func(legacy.Text, legacy.Text) (legacy.Text, error) { calls++; return text("RN"), nil }
		p.Actions.IsNeedSecret = func(*auth.WAPBookViewState) (bool, error) { return true, nil }
		got := f.bindReferenceBookProfile(s, users, p)
		for _, pair := range [][2]any{
			{got.Author.HeadImage, p.Author.HeadImage}, {got.Author.ColorNickname, p.Author.ColorNickname},
			{got.Author.Medal, p.Author.Medal}, {got.Replies.HeadImage, p.Replies.HeadImage},
			{got.Replies.ColorNickname, p.Replies.ColorNickname}, {got.Actions.IsNeedSecret, p.Actions.IsNeedSecret},
		} {
			if reflect.ValueOf(pair[0]).Pointer() != reflect.ValueOf(pair[1]).Pointer() {
				t.Fatal("injected callback was replaced")
			}
		}
		_, _ = got.Author.HeadImage(nil, nil)
		_, _ = got.Author.ColorNickname(nil, nil, nil, nil)
		_, _ = got.Author.Medal(nil, nil, nil, nil)
		_, _ = got.Replies.HeadImage(nil, nil)
		_, _ = got.Replies.ColorNickname(nil, nil)
		if calls != 5 || usersCalls != 0 || clockCalls != 0 || resolves != 0 {
			t.Fatal("retained callback invoked replacement dependencies", calls, usersCalls, clockCalls, resolves)
		}
	})
}

// bookReNLSHTTP loads the configured original NLS resource; no fake engine is
// substituted when that resource is absent from the engineering gate.
func TestWAPReferenceProfileActualCultureAuthorFourReplyFive(t *testing.T) {
	text := legacy.TextFromString
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, legacy.Shanghai())
	clockCalls, usersCalls := 0, 0
	f := LegacyFlow{Culture: bookReNLSHTTP(t), Now: func() time.Time { clockCalls++; return now.UTC() }}
	s := referenceHTTPProfileState()
	first := auth.NewWAPUserModel()
	first.UserID, first.IDName, first.Nickname = 7, text("i.png#abc"), text("stored-name-not-used")
	first.EndTime = now.Add(-36 * time.Hour)
	second := auth.NewWAPUserModel()
	second.UserID, second.IDName, second.EndTime = 7, text("wrong.gif#def"), now.Add(48*time.Hour)
	bound := f.bindReferenceBookProfile(s, func() ([]*auth.WAPUserModel, error) {
		usersCalls++
		return []*auth.WAPUserModel{first, second}, nil
	}, render.WAPReferenceBookViewRenderSteps{})
	got, err := bound.Author.ColorNickname(text("i.png#abc"), text("N"), text("2"), text("2"))
	if err != nil || got.String() != `<font color="#abc">N</font>` || clockCalls != 0 || usersCalls != 0 {
		t.Fatalf("author used PNG/expiry/list from wrong overload: got=%q err=%v clock=%d users=%d", got.String(), err, clockCalls, usersCalls)
	}
	got, err = bound.Author.ColorNickname(text("i.gif#abc"), text("N"), text("0"), text("1"))
	want := `<img src="i.gif" alt="` + "\u56fe" + `"/> N`
	if err != nil || got.String() != want || clockCalls != 0 || usersCalls != 0 {
		t.Fatalf("author ignored call language/version or read clock: got=%q err=%v", got.String(), err)
	}
	got, err = bound.Replies.ColorNickname(text("7"), text("N"))
	want = `<img src="/NetImages/vipx.gif" alt="` + "\u5df2\u8fc7\u671f-2\u5929" + `"/> <font color="#abc">N</font>`
	if err != nil || got.String() != want || clockCalls != 1 || usersCalls != 6 {
		t.Fatalf("reply did not use first user/five-arg CLR clock+f0: got=%q err=%v clock=%d users=%d want=%q", got.String(), err, clockCalls, usersCalls, want)
	}
	// MinValue is a mapped business-zone model value, not Go's UTC zero time.
	first.EndTime = auth.NewWAPUserModel().EndTime
	got, err = bound.Replies.ColorNickname(text("7"), text("N"))
	want = `<img src="i.png" alt="PIC"/> <font color="#abc">N</font>`
	if err != nil || got.String() != want || clockCalls != 1 || usersCalls != 12 {
		t.Fatalf("mapped CLR MinValue should skip clock: got=%q err=%v clock=%d users=%d", got.String(), err, clockCalls, usersCalls)
	}
}

func TestWAPReferenceProfilePreparedUsersReachedReads(t *testing.T) {
	text := legacy.TextFromString
	s := referenceHTTPProfileState()
	f := LegacyFlow{Now: func() time.Time { t.Fatal("plain nickname reached clock"); return time.Time{} }}
	t.Run("missing-getter-lazy", func(t *testing.T) {
		p := f.bindReferenceBookProfile(s, nil, render.WAPReferenceBookViewRenderSteps{})
		if p.Replies.ColorNickname == nil {
			t.Fatal("missing users must be a lazy dependency")
		}
		if _, err := p.Replies.ColorNickname(text("7"), text("N")); !errors.Is(err, auth.ErrWAPBookViewPending) {
			t.Fatalf("missing prepared getter silently returned a name: %v", err)
		}
	})
	for _, c := range []struct {
		name     string
		list     []*auth.WAPUserModel
		nullRead int
		calls    int
		wantNull bool
	}{
		{"initial-null", nil, 0, 1, false},
		{"empty", []*auth.WAPUserModel{}, 0, 3, false},
		{"no-match", []*auth.WAPUserModel{{UserID: 99}}, 0, 6, false},
		{"while-null-short-circuit", []*auth.WAPUserModel{{UserID: 7}}, 2, 2, false},
		{"count-null", []*auth.WAPUserModel{{UserID: 7}}, 3, 3, true},
		{"row-null", []*auth.WAPUserModel{{UserID: 7}}, 4, 4, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			p := f.bindReferenceBookProfile(s, func() ([]*auth.WAPUserModel, error) {
				calls++
				if calls == c.nullRead {
					return nil, nil
				}
				return c.list, nil
			}, render.WAPReferenceBookViewRenderSteps{})
			got, err := p.Replies.ColorNickname(text("7"), text("N"))
			if c.wantNull {
				if !errors.Is(err, legacy.ErrCLRNullString) {
					t.Fatalf("null dereference lost: %v", err)
				}
			} else if err != nil || got.String() != "N" {
				t.Fatalf("plain source path changed: got=%q err=%v", got.String(), err)
			}
			if calls != c.calls {
				t.Fatalf("prepared list was snapshotted or reread too often: got=%d want=%d", calls, c.calls)
			}
		})
	}
	failure := errors.New("prepared-users-read-failed")
	for at := 1; at <= 6; at++ {
		calls := 0
		p := f.bindReferenceBookProfile(s, func() ([]*auth.WAPUserModel, error) {
			calls++
			if calls == at {
				return nil, failure
			}
			return []*auth.WAPUserModel{{UserID: 7}}, nil
		}, render.WAPReferenceBookViewRenderSteps{})
		_, err := p.Replies.ColorNickname(text("7"), text("N"))
		if !errors.Is(err, failure) || calls != at {
			t.Fatalf("read %d failure not preserved: err=%v calls=%d", at, err, calls)
		}
	}
}

func TestWAPReferenceProfilePreparedListLiveArgumentOrder(t *testing.T) {
	text := legacy.TextFromString
	s := referenceHTTPProfileState()
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, legacy.Shanghai())
	clockCalls, reads := 0, 0
	f := LegacyFlow{Culture: bookReNLSHTTP(t), Now: func() time.Time { clockCalls++; return now }}
	base := auth.NewWAPUserModel()
	base.UserID, base.IDName = 7, text("base.gif#base")
	nameRow := auth.NewWAPUserModel()
	nameRow.UserID, nameRow.IDName = 99, text("selected.gif#abc")
	endRow := auth.NewWAPUserModel()
	endRow.UserID, endRow.IDName, endRow.EndTime = 101, text("ignored.gif#wrong"), now.Add(48*time.Hour)
	p := f.bindReferenceBookProfile(s, func() ([]*auth.WAPUserModel, error) {
		reads++
		if reads == 5 {
			s.Lang, s.Ver = text("0"), text("1")
			return []*auth.WAPUserModel{nameRow}, nil
		}
		if reads == 6 {
			s.Lang, s.Ver = text("2"), text("2")
			return []*auth.WAPUserModel{endRow}, nil
		}
		return []*auth.WAPUserModel{base}, nil
	}, render.WAPReferenceBookViewRenderSteps{})
	got, err := p.Replies.ColorNickname(text("7"), text("N"))
	want := `<img src="selected.gif" alt="` + "\u56fe" + `"/> N`
	if err != nil || got.String() != want || reads != 6 || clockCalls != 1 {
		t.Fatalf("idname/lang/ver/endTime evaluation was reordered: got=%q err=%v reads=%d clock=%d want=%q", got.String(), err, reads, clockCalls, want)
	}
}

func TestWAPReferenceProfileActualCultureHeadMedalBindings(t *testing.T) {
	text := legacy.TextFromString
	f := LegacyFlow{Culture: bookReNLSHTTP(t), Now: func() time.Time { t.Fatal("head/medal reached clock"); return time.Time{} }}
	p := f.bindReferenceBookProfile(referenceHTTPProfileState(), nil, render.WAPReferenceBookViewRenderSteps{})
	for _, head := range []func(legacy.Text, legacy.Text) (legacy.Text, error){p.Author.HeadImage, p.Replies.HeadImage} {
		got, err := head(text("/base/"), text("/album/a.gif"))
		if err != nil || got.String() != "/base/album/a.gif" {
			t.Fatalf("real culture head binding failed: got=%q err=%v", got.String(), err)
		}
		got, err = head(text("/base/"), text("HTTP://QZAPP.QLOGO.CN/a?x=1"))
		if err != nil || got.String() != "HTTP://QZAPP.QLOGO.CN/a?x=1" {
			t.Fatalf("qualified ordinal qlogo binding failed: got=%q err=%v", got.String(), err)
		}
	}
	w := &auth.WAPWMLContext{HTTPStart: text("/base/"), SiteID: text("S")}
	got, err := p.Author.Medal(text("U"), text("/abs|relative|XinZhang/a"), text("1"), w)
	want := `<img src="/abs" alt="."/><img src="/base/bbs/medal/relative" alt="."/><a href="/base/bbs/viewXunZhangALL.aspx?siteid=S&amp;touserid=U">` + "\u66f4\u591a..." + `</a>`
	if err != nil || got.String() != want {
		t.Fatalf("runtime medal limit/path binding failed: got=%q err=%v want=%q", got.String(), err, want)
	}
	if _, err := referenceProfileParseInt32(text("2147483648")); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatalf("medal Int32 bound was widened: %v", err)
	}
	if n, err := referenceProfileParseInt32(text("-2147483648")); err != nil || n != -2147483648 {
		t.Fatalf("medal minimum Int32 binding failed: %d %v", n, err)
	}
}

func TestWAPReferenceProfileMissingCultureStaysExplicit(t *testing.T) {
	text := legacy.TextFromString
	p := (LegacyFlow{}).bindReferenceBookProfile(referenceHTTPProfileState(), nil, render.WAPReferenceBookViewRenderSteps{})
	if _, err := p.Author.ColorNickname(text("role"), text("N"), text("2"), text("2")); !errors.Is(err, auth.ErrWAPReferenceProfilePending) {
		t.Fatalf("nickname replaced missing culture with a lexical stub: %v", err)
	}
	if _, err := p.Author.HeadImage(text("/base/"), text("a.gif")); !errors.Is(err, auth.ErrWAPReferenceProfilePending) {
		t.Fatalf("head replaced missing culture with a lexical stub: %v", err)
	}
	got, err := p.Author.HeadImage(nil, nil)
	if err != nil || got.String() != "/bbs/head/64.gif" {
		t.Fatalf("unreached culture should not block head default: got=%q err=%v", got.String(), err)
	}
	got, err = p.Author.Medal(nil, nil, text("2"), nil)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty medal reached culture/WML: got=%q err=%v", got.String(), err)
	}
}

func TestWAPReferenceProfileFixedOrdinalQualifiedDomain(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name          string
		source, value legacy.Text
		want          bool
		err           error
	}{
		{"ASCII-case", text("HTTP://x"), text("http://"), true, nil},
		{"data-case", text("DaTa:x"), text("data:"), true, nil},
		{"different-scheme", text("https://x"), text("http://"), false, nil},
		{"short-source", text("htt"), text("http://"), false, nil},
		{"short-non-ASCII", text("\u4e2d"), text("http://"), false, nil},
		{"non-ASCII-suffix", text("HTTP://QZAPP.QLOGO.CN/\u4e2d"), text("http://qzapp.qlogo.cn/"), true, nil},
		{"non-ASCII-compared-prefix", text("H\u4e2dTP://x"), text("http://"), false, auth.ErrWAPReferenceProfilePending},
		{"mismatch-before-non-ASCII", text("x\u4e2dtp://x"), text("http://"), false, nil},
		{"unknown-value", text("/x"), text("/"), false, auth.ErrWAPReferenceProfilePending},
		{"upper-value-not-fixed", text("HTTP://x"), text("HTTP://"), false, auth.ErrWAPReferenceProfilePending},
		{"non-ASCII-value", text("http://x"), text("http://\u4e2d/"), false, auth.ErrWAPReferenceProfilePending},
		{"null-source", nil, text("http://"), false, legacy.ErrCLRNullString},
		{"null-value", text("http://x"), nil, false, auth.ErrWAPCultureValueNull},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := referenceHeadOrdinalPrefix(c.source, c.value)
			if got != c.want || (c.err == nil && err != nil) || (c.err != nil && !errors.Is(err, c.err)) {
				t.Fatalf("qualified ordinal domain changed: got=%v err=%v want=%v error=%v", got, err, c.want, c.err)
			}
		})
	}
	// Matching an arbitrary Unicode prefix is deliberately not claimed here.
	if _, err := referenceHeadOrdinalPrefix(text(strings.Repeat("a", 8)), text("")); !errors.Is(err, auth.ErrWAPReferenceProfilePending) {
		t.Fatalf("empty unsupported needle silently matched: %v", err)
	}
}
