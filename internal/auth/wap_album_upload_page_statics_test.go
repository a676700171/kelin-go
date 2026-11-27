package auth

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"kelin-go/internal/legacy"
)

var albumHelperPageKeys = []string{
	"KL_DelOnlineTime", "KL_PAGE_TOP", "KL_PAGE_DOWN", "KL_PAGE_NOTVIP_TOP", "KL_PAGE_NOTVIP_DOWN",
	"KL_CHECKCODE", "KL_CSS_DIV_SYSAD_Name", "KL_In_Open", "KL_Open_Web", "KL_CloseWeb_Tip",
	"KL_Open_Redirect", "KL_GetIP_FromCDN", "KL_WAPAdmin_NeedPassWord", "KL_Site_NeedPassWord",
	"KL_VisiteCount_Detail", "KL_Mast_Login_INFO", "KL_CLOSE_LOG_INFO", "KL_VisiteCount_Close",
	"KL_VisiteCount_LightSeconds", "KL_OnlineUpdate_LightSeconds", "KL_ClassCount_LightSeconds",
}

func albumHelperPageValues(s *WAPPageStaticValues) []legacy.Text {
	return []legacy.Text{s.DelOnlineTime, s.PageTop, s.PageDown, s.NotVIPTop, s.NotVIPDown, s.CheckCode,
		s.CSSDivSysAdName, s.InOpen, s.OpenWeb, s.CloseTip, s.OpenRedirect, s.GetIPFromCDN,
		s.AdminNeedPassword, s.SiteNeedPassword, s.VisitCountDetail, s.MustLoginInfo, s.CloseLogInfo,
		s.VisitCountClose, s.VisitCountLightSeconds, s.OnlineUpdateLightSeconds, s.ClassCountLightSeconds}
}

func albumHelperPageTail(t *testing.T, s *WAPPageStaticValues, assigned bool) {
	t.Helper()
	for _, value := range []legacy.Text{s.Reg, s.Fun, s.AllDomainList, s.TopDomain, s.URLInfo} {
		if (value != nil) != assigned || len(value) != 0 {
			t.Fatal("tail non-null empty assignment prefix differs", value, assigned)
		}
	}
}

func TestWAPAlbumUploadHelperPageSourceOrder(t *testing.T) {
	z, err := zip.OpenReader(`E:\legacy.example.invalid.zip`)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var source []byte
	for _, file := range z.File {
		if file.Name == "legacy.example.invalid/App_Code/Decompiled/KeLin_WebSite/KeLin.WebSite/PageWap.cs" {
			r, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			source, err = io.ReadAll(r)
			closeErr := r.Close()
			if err != nil || closeErr != nil {
				t.Fatal(err, closeErr)
			}
		}
	}
	if fmt.Sprintf("%X", sha256.Sum256(source)) != "E458C0592F58A07ABB19686763788966856F0A04C50FEEE132186FBBF00E269A" {
		t.Fatal("independent S PageWap source differs")
	}
	danger := regexp.MustCompile(`(?s)bool IsDangerousUploadExtension\(string \w+\).*?return "([^"]+)"\.IndexOf`).FindSubmatch(source)
	if len(danger) != 2 || string(danger[1]) != wapAlbumDangerousExtensions {
		t.Fatal("dangerous literal differs from independent source")
	}
	body := regexp.MustCompile(`(?s)static PageWap\(\)\s*\{(.*?)\r?\n\t\t\}`).FindSubmatch(source)
	if len(body) != 2 {
		t.Fatal("source cctor not uniquely identified")
	}
	var sourceKeys []string
	for _, match := range regexp.MustCompile(`PubConstant\.GetAppString\("([^"]+)"\)`).FindAllSubmatch(body[1], -1) {
		sourceKeys = append(sourceKeys, string(match[1]))
	}
	if !slices.Equal(sourceKeys, albumHelperPageKeys) {
		t.Fatal("independent source key sequence differs", sourceKeys)
	}
	last := bytes.LastIndex(body[1], []byte("PubConstant.GetAppString"))
	for _, statement := range []string{`_KLREG = "";`, `_KLFUN = "";`, `_KL_UP = false;`, `_KL_ALLDomainList = "";`, `_KL_TOPDomain = "";`, `_KL_URL_INFO = "";`} {
		position := bytes.Index(body[1], []byte(statement))
		if position <= last {
			t.Fatal("independent source tail order differs", statement)
		}
		last = position
	}
	events := []string{}
	buffer := legacy.Text{' ', 0xD800, ' '}
	r := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{Config: func(key legacy.Text) (legacy.Text, error) {
		events = append(events, key.String())
		return buffer, nil
	}})
	common := r.Common()
	if common == nil || common != r.Common() || len(events) != 0 || common.DomainCache == nil {
		t.Fatal("construction initialized or replaced owner")
	}
	albumHelperPageTail(t, common, false)
	common.UP = true // Synthetic marker proves the explicit false assignment executes.
	if err := r.Ensure(); err != nil || !slices.Equal(events, albumHelperPageKeys) || common.UP {
		t.Fatal("complete initializer order/tail differs", err, events)
	}
	buffer[1] = 'x'
	for _, value := range albumHelperPageValues(common) {
		if !slices.Equal(value, legacy.Text{' ', 0xD800, ' '}) {
			t.Fatal("published source string not cloned or was trimmed", value)
		}
	}
	albumHelperPageTail(t, common, true)
	if err := r.Ensure(); err != nil || len(events) != 21 {
		t.Fatal("successful owner reinitialized", err)
	}
}

func TestWAPAlbumUploadHelperPageFailurePrefixes(t *testing.T) {
	for failed, key := range albumHelperPageKeys {
		t.Run(key, func(t *testing.T) {
			marker := errors.New("synthetic escaped GetAppString error")
			events := []string{}
			r := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{Config: func(key legacy.Text) (legacy.Text, error) {
				events = append(events, key.String())
				if len(events) == failed+1 {
					return legacy.TextFromString("must not be assigned"), marker
				}
				return legacy.TextFromString("value:" + key.String()), nil
			}})
			r.Common().UP = true
			first, second := r.Ensure(), r.Ensure()
			var init *WAPPageInitializationError
			if first != second || !errors.Is(first, marker) || !errors.As(first, &init) || init.CLRType() != "System.TypeInitializationException" || !slices.Equal(events, albumHelperPageKeys[:failed+1]) {
				t.Fatal("wrong poison identity/cause/prefix", first, second, events)
			}
			for index, value := range albumHelperPageValues(r.Common()) {
				if index < failed {
					if value.String() != "value:"+albumHelperPageKeys[index] {
						t.Fatal("earlier assignment lost", index, value)
					}
				} else if value != nil {
					t.Fatal("failed/later assignment ran", index, value)
				}
			}
			albumHelperPageTail(t, r.Common(), false)
			if !r.Common().UP {
				t.Fatal("sixth tail assignment ran before failed GetAppString")
			}
		})
	}
}

func TestWAPAlbumUploadHelperPageMissingDependency(t *testing.T) {
	var absent *WAPAlbumUploadReferencePageStatics
	if !errors.Is(absent.Ensure(), ErrWAPAlbumUploadPending) || absent.Common() != nil {
		t.Fatal("missing owner admitted")
	}
	r := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{})
	first := r.Ensure()
	r.steps.Config = func(legacy.Text) (legacy.Text, error) { t.Fatal("late callback overcame poison"); return nil, nil }
	if !errors.Is(first, ErrWAPAlbumUploadPending) || r.Ensure() != first {
		t.Fatal("missing callback not permanently poisoned")
	}
	albumHelperPageTail(t, r.Common(), false)
}

func TestWAPAlbumUploadHelperPageRealGetterLayer(t *testing.T) {
	for _, mode := range []string{"missing", "null", "ordinary-error", "pending"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			values := map[string]*string{}
			if mode == "null" {
				for _, key := range albumHelperPageKeys {
					values[key] = nil
				}
			}
			settings, err := legacy.NewAppSettings(values)
			if err != nil {
				t.Fatal(err)
			}
			r := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{Config: func(name legacy.Text) (legacy.Text, error) {
				if mode == "missing" || mode == "null" {
					calls++
					return settings.GetAppString(name)
				}
				return legacy.GetAppString(name, func(legacy.Text) (legacy.Text, error) {
					calls++
					if mode == "pending" && calls == 7 {
						return nil, legacy.ErrAppSettingsPending
					}
					if mode == "ordinary-error" {
						return nil, errors.New("ordinary lookup fault swallowed by GetAppString")
					}
					return nil, nil
				})
			}})
			err = r.Ensure()
			if mode == "pending" {
				if !errors.Is(err, legacy.ErrAppSettingsPending) || calls != 7 || r.Ensure() != err {
					t.Fatal("adapter Pending lost prefix/poison", err, calls)
				}
				for index, value := range albumHelperPageValues(r.Common()) {
					if (value != nil) != (index < 6) {
						t.Fatal("GetAppString failure assignment prefix differs", index, value)
					}
				}
				albumHelperPageTail(t, r.Common(), false)
				return
			}
			if err != nil || calls != 21 {
				t.Fatal("ordinary getter outcome incorrectly poisoned owner", err, calls)
			}
			for _, value := range albumHelperPageValues(r.Common()) {
				if value == nil || len(value) != 0 {
					t.Fatal("GetAppString null normalization differs")
				}
			}
			albumHelperPageTail(t, r.Common(), true)
		})
	}
}

func TestWAPAlbumUploadHelperPageIndependentOnce(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(fmt.Sprint(failed), func(t *testing.T) {
			calls := atomic.Int32{}
			marker := errors.New("escaped initializer marker")
			r := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{Config: func(legacy.Text) (legacy.Text, error) {
				calls.Add(1)
				if failed {
					return nil, marker
				}
				return legacy.TextFromString(""), nil
			}})
			results := make([]error, 8)
			var wg sync.WaitGroup
			for index := range results {
				wg.Add(1)
				go func() { defer wg.Done(); results[index] = r.Ensure() }()
			}
			wg.Wait()
			wantCalls := int32(21)
			if failed {
				wantCalls = 1
			}
			if calls.Load() != wantCalls {
				t.Fatal("concurrent Ensure duplicated config reads", calls.Load())
			}
			for _, err := range results {
				if err != results[0] || errors.Is(err, marker) != failed {
					t.Fatal("Once result not shared", err)
				}
				var initialization *WAPPageInitializationError
				if !failed && err != nil || failed && !errors.As(err, &initialization) {
					t.Fatal("Once result has wrong success/error identity", err)
				}
			}
			other := NewWAPAlbumUploadReferencePageStatics(WAPAlbumUploadReferencePageSteps{Config: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("other"), nil }})
			if other.Common() == r.Common() || other.Ensure() != nil || other.Common().PageTop.String() != "other" {
				t.Fatal("independent deployment inherited fields/poison")
			}
		})
	}
}
