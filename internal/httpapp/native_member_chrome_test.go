package httpapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeChromeTestModels struct {
	models []*auth.WAPReferencePageModel
	err    error
	calls  []int64
}

func (f *nativeChromeTestModels) GetNativePageLayoutModels(_ context.Context, site int64) ([]*auth.WAPReferencePageModel, error) {
	f.calls = append(f.calls, site)
	return f.models, f.err
}

type nativeChromeTestWMLCall struct {
	site, id int64
	ver      string
}

type nativeChromeTestWML struct {
	blocks map[int64]string
	err    error
	calls  []nativeChromeTestWMLCall
}

func (f *nativeChromeTestWML) ReadNativeHomepageWML(_ context.Context, site, id int64, ver string) (string, error) {
	f.calls = append(f.calls, nativeChromeTestWMLCall{site, id, ver})
	if f.err != nil {
		return "", f.err
	}
	source, found := f.blocks[id]
	if !found {
		return "", &NativeHomepageWMLMissingError{ID: id}
	}
	return source, nil
}

func nativeChromeTestHeader(site, label string) string {
	return `<header class="aside-left header"><div class="logo"><a href="/"><img src="/UploadFiles/` + site + `/actual.png" alt="` + label + `"></a></div></header>`
}

func nativeChromeTestMenu(site, label string) string {
	return `<aside class="aside"><div class="nv"><ul><li><a href="/wapindex.aspx?siteid=` + site + `">` + label + `</a></li></ul></div></aside>`
}

// ASCII selector values isolate source orchestration, not CLR culture equivalence.
func nativeChromeTestMatching() auth.WAPCultureSteps {
	return auth.WAPCultureSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			return strings.Index(source.String(), value.String()), nil
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			return strings.HasPrefix(source.String(), value.String()), nil
		},
		EndsWith: func(source, value legacy.Text) (bool, error) {
			return strings.HasSuffix(source.String(), value.String()), nil
		},
		IndexOfFrom: func(source, value legacy.Text, start int) (int, error) {
			if start < 0 || start > len(source) {
				return 0, auth.ErrWAPCultureStartIndex
			}
			index := strings.Index(source[start:].String(), value.String())
			if index >= 0 {
				index += start
			}
			return index, nil
		},
	}
}

func nativeChromeTestSource(t *testing.T) (NativeMemberChromeSource, *nativeChromeTestModels, *nativeChromeTestWML, NativeMemberChromeRequest) {
	t.Helper()
	models := &nativeChromeTestModels{}
	wml := &nativeChromeTestWML{blocks: map[int64]string{267: nativeChromeTestHeader("37", "actual logo"), 313: nativeChromeTestMenu("37", "actual menu")}}
	version := make([]string, 68)
	version[10], version[11] = "[getwml=267]", "[getwml=313]"
	req := NativeMemberChromeRequest{Site: &auth.SiteInfo{SiteID: 37, UserID: 37, SiteVIP: "1", Version: strings.Join(version, "|")},
		Page: frontend.PageContext{SiteID: "37", ClassID: "0", SID: "private-must-not-enter-menu"}, Path: frontend.HomepagePath, Version: "3"}
	return NativeMemberChromeSource{Models: models, WML: wml, Settings: nativePageTestSettings(t, map[string]string{}), Matching: nativeChromeTestMatching()}, models, wml, req
}

func TestNativeMemberChromeNoPageModelsResolvesRealVersionBlockChain(t *testing.T) {
	source, models, wml, req := nativeChromeTestSource(t)
	plan, err := source.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.PageModelsRead != 0 || !reflect.DeepEqual(models.calls, []int64{37}) ||
		!reflect.DeepEqual(wml.calls, []nativeChromeTestWMLCall{{37, 267, "3"}, {37, 313, "3"}}) ||
		plan.TopSource != wml.blocks[267] || plan.DownSource != wml.blocks[313] {
		t.Fatal("site.Version10/11 selected source, scoped read order or provenance changed", plan, models.calls, wml.calls, err)
	}
	if plan.Header == nil || plan.Header.LogoURL != "/UploadFiles/37/actual.png" || plan.Header.LogoAlt != "actual logo" || len(plan.Header.Menu) != 1 || plan.Header.Menu[0].Label != "actual menu" || plan.Header.Menu[0].URL != "/wapindex.html?classid=0&siteid=37" {
		t.Fatal("real content blocks did not produce the typed logo/menu", plan.Header)
	}
	if plan.TopSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(plan.TopSource))) || plan.DownSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(plan.DownSource))) || strings.Contains(plan.Header.Menu[0].URL, req.Page.SID) {
		t.Fatal("selected display source hashes or public identity isolation lost", plan)
	}
}

func TestNativeMemberChromeCapturedFullTopDownReplayMatchesOriginalLogoAndTenMenus(t *testing.T) {
	data, err := os.ReadFile("testdata/native_member_chrome_wml_20261116.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "A3776950C2AEB6E520E95389E429AA69E8C4A9A5B216BC7A635EF865321D0369" {
		t.Fatal("original captured chrome fixture changed")
	}
	source, models, wml, req := nativeChromeTestSource(t)
	wml.blocks = map[int64]string{}
	for _, line := range bytes.Split(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			ID      int64  `json:"id"`
			Owner   int64  `json:"userid"`
			Content string `json:"book_content2"`
		}
		if err := json.Unmarshal(line, &row); err != nil || row.Owner != 1000 || row.ID != 267 && row.ID != 313 || wml.blocks[row.ID] != "" {
			t.Fatal("captured source ownership/framing changed", row.ID, row.Owner, err)
		}
		wml.blocks[row.ID] = row.Content
	}
	if len(wml.blocks) != 2 || !strings.Contains(wml.blocks[313], "<footet>") || !strings.Contains(wml.blocks[313], "[/logins]") || !strings.Contains(wml.blocks[313], "</section></div></div>") || !strings.Contains(wml.blocks[313], "\u5408\u4f5c\u4f19\u4f34") {
		t.Fatal("fixture is a simplified projection, not the complete original chrome source")
	}
	req.Site.SiteID, req.Site.UserID, req.Page.SiteID = 1000, 1000, "1000"
	plan, err := source.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.Header == nil || plan.PageModelsRead != 0 || len(plan.Header.Menu) != 10 ||
		!reflect.DeepEqual(models.calls, []int64{1000}) || !reflect.DeepEqual(wml.calls, []nativeChromeTestWMLCall{{1000, 267, "3"}, {1000, 313, "3"}}) ||
		plan.TopSource != wml.blocks[267] || plan.DownSource != wml.blocks[313] {
		t.Fatal("full captured Version/getwml/native parser chain did not reproduce", plan, models.calls, wml.calls, err)
	}
	if plan.Header.LogoURL != "/UploadFiles/1000/2025/09/24/1000_2324490.jpeg" || plan.Header.LogoAlt != "logo" {
		t.Fatal("selected full source was replaced with a sample/default logo", plan.Header)
	}
	labels := []string{"\u7f51\u7ad9\u9996\u9875", "\u6211\u7684\u5bb6\u65cf", "\u5728\u7ebf\u6e38\u620f", "\u6211\u7684\u7ea6\u4f1a", "IP\u67e5\u8be2", "\u4eca\u65e5\u7b7e\u5230", "\u6211\u7684\u76f8\u518c", "\u5bb6\u5ead\u6c7d\u8f66", "\u8bba\u575b\u4e2d\u5fc3", "\u5ba2\u670d\u4e2d\u5fc3"}
	classes := []string{"0", "881", "882", "883", "", "885", "886", "887", "879", ""}
	for i, item := range plan.Header.Menu {
		if item.Label != labels[i] {
			t.Fatal("full source public menu order/label changed", i, item)
		}
		if classes[i] == "" {
			if item.URL != "" || item.PendingReason == "" {
				t.Fatal("unmigrated IP/placeholder entry was removed or faked active", item)
			}
			continue
		}
		want := "/wapindex.html?" + url.Values{"siteid": {"1000"}, "classid": {classes[i]}}.Encode()
		parsed, parseErr := url.Parse(item.URL)
		if parseErr != nil || item.URL != want || item.PendingReason != "" || parsed.Query().Has("sid") || strings.Contains(item.URL, ".aspx") {
			t.Fatal("captured public navigation was not canonical native context", i, item, want)
		}
	}
}

func TestNativeMemberChromeGlobalSiteAndNonVIPCompositionOrder(t *testing.T) {
	for _, vip := range []string{"1", "0"} {
		t.Run("siteVIP="+vip, func(t *testing.T) {
			source, _, wml, req := nativeChromeTestSource(t)
			req.Site.SiteVIP = vip
			source.Settings = nativePageTestSettings(t, map[string]string{
				"KL_PAGE_TOP": " \t<p>global-top</p> \r\n", "KL_PAGE_DOWN": " <p>global-down</p> ",
				"KL_PAGE_NOTVIP_TOP": " <p>nonVIP-top</p> ", "KL_PAGE_NOTVIP_DOWN": " <p>nonVIP-down</p> ",
			})
			parts := strings.Split(req.Site.Version, "|")
			parts[10] = " \t[getwml=267]<p>site\uff5ctop</p> \r\n"
			parts[11] = " \r\n<p>site\uff5cdown</p>[getwml=313] \t"
			req.Site.Version = strings.Join(parts, "|")
			wantTop := "<p>global-top</p>" + wml.blocks[267] + "<p>site|top</p>"
			wantDown := "<p>site|down</p>" + wml.blocks[313] + "<p>global-down</p>"
			if vip == "0" {
				wantTop += "<p>nonVIP-top</p>"
				wantDown += "<p>nonVIP-down</p>"
			}
			plan, err := source.ReadNativeMemberChrome(context.Background(), req)
			if err != nil || plan.TopSource != wantTop || plan.DownSource != wantDown || plan.Header == nil {
				t.Fatal("global/site/nonVIP order, CLR Trim or fullwidth separator changed", plan, err)
			}
		})
	}
}

func nativeChromeTestModel(id, rank int64, part, ver, class, function, source string) *auth.WAPReferencePageModel {
	x := legacy.TextFromString
	return &auth.WAPReferencePageModel{ID: id, SiteID: 37, Rank: rank, Part: x(part), Ver: x(ver), KeyClassID: x(class), KeyFunction: x(function), HTMLCode: x(source), PageName: x("layout")}
}

func TestNativeMemberChromePageModelsPreserveVersionClassFunctionRankSelection(t *testing.T) {
	for _, tc := range []struct {
		name, path, class, function string
	}{
		{"class match", frontend.HomepagePath, "9", ""},
		{"function match independent of class", "/bbs/list.html", "999", "bbs;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, models, wml, req := nativeChromeTestSource(t)
			req.Path, req.Page.ClassID = tc.path, "9"
			req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 7}
			models.models = []*auth.WAPReferencePageModel{
				nativeChromeTestModel(1, -2, "1", "0", "", "", nativeChromeTestHeader("37", "fallback")),
				nativeChromeTestModel(2, -1, "3", "0", "", "", nativeChromeTestMenu("37", "fallback menu")),
				nativeChromeTestModel(91, 0, "1", "3", tc.class, tc.function, nativeChromeTestHeader("37", "first selected")),
				nativeChromeTestModel(6, 0, "1", "3", tc.class, tc.function, nativeChromeTestHeader("37", "last selected")),
				nativeChromeTestModel(7, 1, "1", "4", tc.class, tc.function, nativeChromeTestHeader("37", "wrong version")),
				nativeChromeTestModel(8, 2, "1", "3", "10", "unknown;", nativeChromeTestHeader("37", "wrong selector")),
				nativeChromeTestModel(9, 3, "3", "3", tc.class, tc.function, nativeChromeTestMenu("37", "selected menu")),
			}
			plan, err := source.ReadNativeMemberChrome(context.Background(), req)
			if err != nil || plan.PageModelsRead != 7 || len(wml.calls) != 0 || len(models.calls) != 1 || plan.Header == nil || plan.Header.LogoAlt != "last selected" || plan.Header.Menu[0].Label != "selected menu" {
				t.Fatal("native PM version/class/function or equal-rank replacement semantics changed", plan, models.calls, wml.calls, err)
			}
		})
	}
}

func TestNativeMemberChromePageModelsAllTopDownResolveOriginalSiteBlocks(t *testing.T) {
	source, models, wml, req := nativeChromeTestSource(t)
	models.models = []*auth.WAPReferencePageModel{
		nativeChromeTestModel(1, 0, "1", "3", "", "", "<p>PM-before</p>[alltop]<p>PM-after</p>"),
		nativeChromeTestModel(2, 1, "3", "3", "", "", "<p>PM-down</p>[alldown]"),
	}
	plan, err := source.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.TopSource != "<p>PM-before</p>"+wml.blocks[267]+"<p>PM-after</p>" || plan.DownSource != "<p>PM-down</p>"+wml.blocks[313] || len(wml.calls) != 2 {
		t.Fatal("PM alltop/alldown lost approved site slot resolution", plan, wml.calls, err)
	}
}

func TestNativeMemberChromeSelectedUnsupportedIncludesNeverReturnPartialPlan(t *testing.T) {
	for _, text := range []string{"[include]unknown[/include]", "<% stored-code %>"} {
		t.Run(text, func(t *testing.T) {
			source, models, wml, req := nativeChromeTestSource(t)
			models.models = []*auth.WAPReferencePageModel{nativeChromeTestModel(1, 0, "1", "3", "", "", text)}
			plan, err := source.ReadNativeMemberChrome(context.Background(), req)
			if !errors.Is(err, ErrNativeMemberPagePending) || !reflect.DeepEqual(plan, NativeMemberChromePlan{}) || len(wml.calls) != 0 {
				t.Fatal("unsupported include executed or exposed a partial/fallback header", plan, err)
			}
		})
	}
}

func TestNativeMemberChromeReaderAndMissingBlocksNeverInventHeader(t *testing.T) {
	for _, name := range []string{"model read", "WML read", "missing top", "missing down"} {
		t.Run(name, func(t *testing.T) {
			source, models, wml, req := nativeChromeTestSource(t)
			failure := errors.New("owned chrome source read failure")
			switch name {
			case "model read":
				models.err = failure
			case "WML read":
				wml.err = failure
			case "missing top":
				delete(wml.blocks, 267)
			case "missing down":
				delete(wml.blocks, 313)
			}
			plan, err := source.ReadNativeMemberChrome(context.Background(), req)
			if err == nil || !reflect.DeepEqual(plan, NativeMemberChromePlan{}) {
				t.Fatal("source read failure/missing block invented a header", plan, err)
			}
			if (name == "model read" || name == "WML read") && !errors.Is(err, failure) {
				t.Fatal("original read failure was replaced", err)
			}
			if name == "model read" && len(wml.calls) != 0 {
				t.Fatal("failed PM read broadened to a fallback WML source", wml.calls)
			}
		})
	}
}

func TestNativeMemberChromeInvalidSelectedScopeStopsBeforeModels(t *testing.T) {
	for _, name := range []string{"nil context", "nil site", "site mismatch", "invalid class", "class site mismatch", "class ID mismatch", "invalid path"} {
		t.Run(name, func(t *testing.T) {
			source, models, wml, req := nativeChromeTestSource(t)
			ctx := context.Background()
			switch name {
			case "nil context":
				ctx = nil
			case "nil site":
				req.Site = nil
			case "site mismatch":
				req.Page.SiteID = "38"
			case "invalid class":
				req.Page.ClassID = "bad"
			case "class site mismatch":
				req.Class = &auth.ClassInfo{UserID: 38}
			case "class ID mismatch":
				req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9}
			case "invalid path":
				req.Path = "wapindex.html"
			}
			plan, err := source.ReadNativeMemberChrome(ctx, req)
			if !errors.Is(err, ErrNativeMemberPageSource) || !reflect.DeepEqual(plan, NativeMemberChromePlan{}) || len(models.calls)+len(wml.calls) != 0 {
				t.Fatal("invalid selected scope reached stored layout source", plan, models.calls, wml.calls, err)
			}
		})
	}
}

type nativeChromeTestClassCall struct{ site, class int64 }

type nativeChromeTestClasses struct {
	rows  map[int64]*auth.ClassInfo
	err   error
	calls []nativeChromeTestClassCall
}

func (f *nativeChromeTestClasses) GetClassInfo(_ context.Context, site, class int64) (*auth.ClassInfo, error) {
	f.calls = append(f.calls, nativeChromeTestClassCall{site, class})
	return f.rows[class], f.err
}

func TestNativeMemberChromeAncestorCountOneAndHigherExcludeInitialParent(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		count int32
		want  string
		calls []nativeChromeTestClassCall
	}{
		{1, "7;", nil},
		{2, "3;", []nativeChromeTestClassCall{{37, 7}}},
		{3, "3;0;", []nativeChromeTestClassCall{{37, 7}, {37, 3}}},
		{5, "3;0;", []nativeChromeTestClassCall{{37, 7}, {37, 3}}},
	} {
		t.Run(strconv.Itoa(int(tc.count)), func(t *testing.T) {
			classes := &nativeChromeTestClasses{rows: map[int64]*auth.ClassInfo{7: {UserID: 37, ClassID: 7, ParentID: 3}, 3: {UserID: 37, ClassID: 3, ParentID: 0}}}
			got, err := (NativeMemberChromeSource{Classes: classes}).ancestors(context.Background(), x("37"), tc.count, x("7"))
			if err != nil || got == nil || got.String() != tc.want || !reflect.DeepEqual(classes.calls, tc.calls) {
				t.Fatal("original ancestor count1/parent exclusion/zero stop changed", got, classes.calls, err)
			}
		})
	}
	got, err := (NativeMemberChromeSource{}).ancestors(context.Background(), x("37"), 1, x("7"))
	if err != nil || got.String() != "7;" {
		t.Fatal("count1 incorrectly requires a class reader", got, err)
	}
}

func TestNativeMemberChromeAncestorFailureMissingAndScopeRules(t *testing.T) {
	x := legacy.TextFromString
	for _, name := range []string{"missing", "reader", "site mismatch", "class mismatch"} {
		t.Run(name, func(t *testing.T) {
			failure := errors.New("owned ancestor read failed")
			classes := &nativeChromeTestClasses{rows: map[int64]*auth.ClassInfo{7: {UserID: 37, ClassID: 7, ParentID: 3}}}
			switch name {
			case "reader":
				classes.err = failure
			case "site mismatch":
				classes.rows[7].UserID = 38
			case "class mismatch":
				classes.rows[7].ClassID = 9
			}
			got, err := (NativeMemberChromeSource{Classes: classes}).ancestors(context.Background(), x("37"), 4, x("7"))
			if name == "missing" {
				if err != nil || got.String() != "3;" || !reflect.DeepEqual(classes.calls, []nativeChromeTestClassCall{{37, 7}, {37, 3}}) {
					t.Fatal("missing ancestor invented another parent", got, classes.calls, err)
				}
				return
			}
			if err == nil || got != nil {
				t.Fatal("ancestor failure exposed partial chain", got, err)
			}
			if name == "reader" && !errors.Is(err, failure) || name != "reader" && !errors.Is(err, ErrNativeMemberPageSource) {
				t.Fatal("ancestor failure scope changed", err)
			}
		})
	}
}

func TestNativeMemberChromeWildcardUsesResolvedParentWithoutMissingCultureMocks(t *testing.T) {
	source, models, _, req := nativeChromeTestSource(t)
	req.Class = &auth.ClassInfo{UserID: 37, ClassID: 9, ParentID: 7}
	req.Page.ClassID = "9"
	models.models = []*auth.WAPReferencePageModel{
		nativeChromeTestModel(1, 0, "1", "3", "7*", "", nativeChromeTestHeader("37", "parent-selected")),
		nativeChromeTestModel(2, 1, "3", "3", "7*", "", nativeChromeTestMenu("37", "parent menu")),
	}
	plan, err := source.ReadNativeMemberChrome(context.Background(), req)
	if err != nil || plan.Header == nil || plan.Header.LogoAlt != "parent-selected" || plan.Header.Menu[0].Label != "parent menu" {
		t.Fatal("wildcard ancestor selector skipped the original count1 branch", plan, err)
	}
}

type nativeChromeTestReader struct {
	plan   NativeMemberChromePlan
	err    error
	calls  []NativeMemberChromeRequest
	onRead func(NativeMemberChromeRequest)
}

func (f *nativeChromeTestReader) ReadNativeMemberChrome(_ context.Context, req NativeMemberChromeRequest) (NativeMemberChromePlan, error) {
	f.calls = append(f.calls, req)
	if f.onRead != nil {
		f.onRead(req)
	}
	return f.plan, f.err
}

func nativeChromeTestTypedHeader(site string) *frontend.NativeHeaderPresentation {
	return &frontend.NativeHeaderPresentation{LogoURL: "/UploadFiles/" + site + "/actual.png", LogoAlt: "actual logo", Menu: []frontend.NativeHeaderLink{{Label: "actual menu", URL: "/wapindex.html?" + url.Values{"siteid": {site}, "classid": {"0"}}.Encode()}}}
}

func TestNativeMemberPagesChromeRunsAfterAdmissionAndClonesLoginMyFileHeaders(t *testing.T) {
	pages, f, _, session := nativePageTestSource(t)
	reader := &nativeChromeTestReader{plan: NativeMemberChromePlan{Header: nativeChromeTestTypedHeader("1000")}}
	pages.Chrome = reader
	reader.onRead = func(req NativeMemberChromeRequest) {
		if req.Site.SiteID != 1000 || req.Page.SiteID != "1000" || req.Page.ClassID != "0" || req.Version != "2" || req.Page.SID == "" {
			t.Fatal("chrome did not receive the resolved admitted page", req)
		}
	}
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	login, err := pages.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil || login.Access != NativeMemberLoginAllowed || login.Header == nil || len(reader.calls) != 1 || reader.calls[0].Path != frontend.GeneralLoginPath {
		t.Fatal("admitted login lost its actual chrome producer", login, reader.calls, err)
	}
	reader.onRead = func(req NativeMemberChromeRequest) {
		if f.profileReads != 1 || req.Path != frontend.MyFilePath {
			t.Fatal("chrome ran before the confirmed private profile/admission", req, f.profileReads)
		}
	}
	r, values = nativePageRequest(t, frontend.MyFilePath, true, "")
	myfile, err := pages.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || myfile.Access != NativeMemberLoginAllowed || myfile.Context.Header == nil || len(reader.calls) != 2 || myfile.Identity == nil {
		t.Fatal("confirmed MyFile lost chrome/source identity", myfile, reader.calls, err)
	}
	reader.plan.Header.LogoURL, reader.plan.Header.Menu[0].Label = "/changed.png", "mutated producer"
	if login.Header.LogoURL != "/UploadFiles/1000/actual.png" || login.Header.Menu[0].Label != "actual menu" || myfile.Context.Header.LogoURL != login.Header.LogoURL || myfile.Context.Header.Menu[0].Label != "actual menu" {
		t.Fatal("returned login/MyFile headers alias the mutable producer")
	}
	login.Header.Menu[0].Label = "changed login"
	if myfile.Context.Header.Menu[0].Label != "actual menu" {
		t.Fatal("two admitted page results share the same mutable menu slice")
	}
}

func TestNativeMemberPagesDeniedAdmissionNeverReadsChrome(t *testing.T) {
	for _, name := range []string{"site", "identity", "class", "mandatory login"} {
		t.Run(name, func(t *testing.T) {
			pages, f, _, session := nativePageTestSource(t)
			reader := &nativeChromeTestReader{err: errors.New("chrome must not be read")}
			pages.Chrome = reader
			query, member := "", false
			switch name {
			case "site":
				f.envelope.site.LockUser = 1
				f.domain = &auth.WAPAdminDomainModel{ID: 1, InfoClose: legacy.TextFromString("Closed site contact")}
			case "identity":
				member = true
				f.envelope.member.SIDTimeOut = legacy.Text{}
			case "class":
				query = "&classid=9"
			case "mandatory login":
				pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Mast_Login_INFO": "sign in first"})
			}
			r, values := nativePageRequest(t, frontend.MyFilePath, member, query)
			page, err := pages.PrepareNativeMyFilePage(context.Background(), r, values, session)
			if err != nil || page.Access != NativeMemberLoginDenied || page.Context.Header != nil || len(reader.calls) != 0 {
				t.Fatal("denied page read private/header source or skipped admission", page, reader.calls, err)
			}
		})
	}
}

func TestNativeMemberPagesChromeFailureIsVisibleAndNotAReadyDefaultPage(t *testing.T) {
	pages, _, _, session := nativePageTestSource(t)
	failure := errors.New("owned selected chrome failed")
	reader := &nativeChromeTestReader{err: failure}
	pages.Chrome = reader
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	page, err := pages.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	var stage *NativeMemberPageSourceError
	if !errors.Is(err, failure) || !errors.As(err, &stage) || stage.Stage != "selected page chrome" || len(reader.calls) != 1 || !reflect.DeepEqual(page, NativeMemberLoginPage{}) {
		t.Fatal("chrome failure silently rendered an unrelated default login", page, reader.calls, err)
	}
}

func TestNativeMemberLoginServiceClonesResolvedHeaderIntoRenderedPageContext(t *testing.T) {
	service, f := nativeMemberLoginTestService(t)
	f.page.Header = nativeChromeTestTypedHeader(f.page.SiteText.String())
	result, err := service.LoadLoginPage(context.Background(), nativeMemberLoginTestRequest(http.MethodGet, "", nil))
	if err != nil || result.View.Outcome != frontend.LoginForm || result.View.Header == nil {
		t.Fatal("resolved login header was not propagated into native rendering", result, err)
	}
	f.page.Header.LogoAlt, f.page.Header.Menu[0].Label = "mutated source", "mutated menu"
	if result.View.Header.LogoAlt != "actual logo" || result.View.Header.Menu[0].Label != "actual menu" {
		t.Fatal("rendered Login PageContext aliases the source header")
	}
}
