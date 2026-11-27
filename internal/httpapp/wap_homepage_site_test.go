package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageSiteBindingOriginalRealFilterCases(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("../auth/testdata/csharp_site_check.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "751D13927A966E0BF06C55843808A9B76298C58B1837D5DC5DF25664CD06EF60" {
		t.Fatal("original site check evidence changed", err)
	}
	var fixture struct {
		Cases []struct {
			Method  string
			Real    bool
			Failure string
			Site    *struct {
				SiteID                                  int64 `json:"site_id"`
				Valid, Locked                           int64
				Manager, Version, Filter, Mobile, Email *string
			}
			UserID   *string `json:"user_id"`
			IPUA     *string `json:"ip_ua"`
			Value    *string
			ConfigUA *string `json:"config_ua"`
			ConfigIP *string `json:"config_ip"`
			Result   struct {
				Text    *string
				Allowed *bool
				Error   *string
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 1669 {
		t.Fatal("incomplete original site vectors", err)
	}
	decode := func(value *string) legacy.Text {
		if value == nil {
			return nil
		}
		bytes, err := hex.DecodeString(*value)
		if err != nil || len(bytes)%2 != 0 {
			t.Fatal("invalid original UTF-16 hex", err)
		}
		text := make(legacy.Text, len(bytes)/2)
		for i := range text {
			text[i] = uint16(bytes[2*i])<<8 | uint16(bytes[2*i+1])
		}
		return text
	}
	composed, standalone := 0, 0
	for i, c := range fixture.Cases {
		if c.Failure != "" || (c.Method == "site" && !c.Real) || (c.Method != "site" && c.Method != "ua" && c.Method != "ip") {
			continue
		}
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			settings := map[string]*string{}
			for key, value := range map[string]*string{"KL_Allow_UA": c.ConfigUA, "KL_Allow_IP": c.ConfigIP} {
				if value != nil {
					s := decode(value).String()
					settings[key] = &s
				}
			}
			flow := f
			flow.WAPSettings, err = legacy.NewAppSettings(settings)
			if err != nil {
				t.Fatal(err)
			}
			allowUA, allowIP := flow.wapMobileAccess()
			var text legacy.Text
			var allowed *bool
			var runErr error
			if c.Method == "site" {
				composed++
				model := auth.NewWAPUserModel()
				model.SiteID, model.IsValid, model.LockUser = c.Site.SiteID, c.Site.Valid, c.Site.Locked
				model.ManagerLevel, model.Version, model.UAFilter = decode(c.Site.Manager), decode(c.Site.Version), decode(c.Site.Filter)
				model.Mobile, model.Email = decode(c.Site.Mobile), decode(c.Site.Email)
				before := *model
				p := flow.bindHomepageSite(context.Background(), auth.WAPHomepageSteps{})
				text, runErr = p.Body.CheckSite(model, decode(c.IPUA), decode(c.UserID))
				if !reflect.DeepEqual(before, *model) || p.Page.Charge != nil || p.Page.Visit != nil || p.Completion.Tail.CheckView != nil {
					t.Fatal("site callback changed state or invented later business behavior")
				}
			} else {
				standalone++
				var result bool
				if c.Method == "ua" {
					result, runErr = allowUA(decode(c.Value))
				} else {
					result, runErr = allowIP(decode(c.Value))
				}
				if runErr == nil {
					allowed = &result
				}
			}
			if c.Result.Error == nil {
				if runErr != nil {
					t.Fatal(runErr)
				}
			} else {
				want := map[string]error{"System.NullReferenceException": legacy.ErrCLRNullString, "System.FormatException": legacy.ErrCLRFormat, "System.OverflowException": legacy.ErrCLROverflow}[*c.Result.Error]
				if want == nil || !errors.Is(runErr, want) {
					t.Fatalf("wrong original failure: %v want %s", runErr, *c.Result.Error)
				}
			}
			if !reflect.DeepEqual(text, decode(c.Result.Text)) || !reflect.DeepEqual(allowed, c.Result.Allowed) {
				t.Fatal("actual production settings/culture/IP filter result differs from original")
			}
		})
	}
	if composed != 72 || standalone == 0 {
		t.Fatalf("incomplete actual callback composition %d/%d", composed, standalone)
	}
	t.Logf("%d original site checks and %d standalone IP/UA cases use actual Go CLR culture, settings, IP conversion and bound CheckSite; no query or HTTP claim", composed, standalone)
}

func TestWAPHomepageSiteBindingAdminUsesMutableInstanceAndFullRow(t *testing.T) {
	f := runtimeWAPRender(t)
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	instances := []string{}
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		instances = append(instances, instance.String())
		return &repository.WAPBLLConnection{Users: repository.Users{DB: db, Timeout: time.Second}}, nil
	}}
	if err := f.WAPCache.SetInstanceName(legacy.TextFromString("changed-domain-instance")); err != nil {
		t.Fatal(err)
	}
	columns := strings.Split(auth.WAPAdminDomainColumns, ",")
	rows := sqlmock.NewRows(columns).AddRow(1, "domain", "path", 0, 0, "", "title", "img", "banner", "admin@example.test", "100", "copy", 1000, 0, 0, 0, 0, 0, "", "locked-message", "closed-message", "domain-message")
	mock.ExpectQuery("SELECT " + auth.WAPAdminDomainColumns + " FROM DomainName WHERE ID=? LIMIT 1").WithArgs(int64(1)).WillReturnRows(rows)
	p := f.bindHomepageSite(context.Background(), auth.WAPHomepageSteps{})
	text, err := p.Body.CheckSite((*auth.WAPUserModel)(nil), legacy.TextFromString("127.0.0.1|Agent"), legacy.TextFromString("0"))
	if err != nil || !strings.HasSuffix(text.String(), "<br/>----------<br/>domain-message") || !reflect.DeepEqual(instances, []string{"changed-domain-instance"}) {
		t.Fatal("complete original domain lookup/instance binding differs", text, err, instances)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPHomepageSiteBindingIsLazyAndFailsBeforeSuccessfulStub(t *testing.T) {
	p := (LegacyFlow{}).bindHomepageSite(context.Background(), auth.WAPHomepageSteps{})
	if p.Body.CheckSite == nil || p.Body.ShowTip != nil || p.Page.Charge != nil || p.Page.Visit != nil || p.Completion.Tail.CheckView != nil {
		t.Fatal("site assembly invented unresolved edges")
	}
	if value, err := p.Body.CheckSite(nil, nil, nil); value != nil || err == nil {
		t.Fatal("missing runtime became site success", value, err)
	}
}

func TestWAPHomepageSiteAndMobileFastPathsDoNotForceWapToolInitialization(t *testing.T) {
	f := runtimeWAPRender(t)
	f.WAPCache = nil
	allowUA, allowIP := f.wapMobileAccess()
	for _, check := range []func(legacy.Text) (bool, error){allowUA, allowIP} {
		allowed, err := check(nil)
		if err != nil || !allowed {
			t.Fatal("field-free null filter fast path forced WapTool initialization", allowed, err)
		}
	}
	model := auth.NewWAPUserModel()
	model.SiteID, model.IsValid = 1000, 1
	model.ManagerLevel = legacy.TextFromString("00")
	p := f.bindHomepageSite(context.Background(), auth.WAPHomepageSteps{})
	value, err := p.Body.CheckSite(model, nil, legacy.TextFromString("1000"))
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal("original claimed-owner exemption acquired an unused WapTool field", value, err)
	}
	if value, err := p.Body.CheckSite(nil, nil, nil); value != nil || err == nil {
		t.Fatal("actual GetAdminSuperInfo field read skipped missing WapTool initialization", value, err)
	}
}
