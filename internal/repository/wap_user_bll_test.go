package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBLLEvidence struct {
	BLLInstructions int `json:"bll_instructions"`
	DALInstructions int `json:"dal_instructions"`
	Configs         []struct {
		Name, Result legacy.Text
		Fail         bool
		Events       []string
	}
	Constructors []wapBLLConstructorEvidence
}

type wapBLLConstructorEvidence struct {
	Name           legacy.Text
	StaticInstance legacy.Text `json:"static_instance"`
	DALInstance    legacy.Text `json:"dal_instance"`
	Connection     legacy.Text
	Fail, Result   bool
	NullConnection bool `json:"null_connection"`
	SameInstance   bool `json:"same_instance"`
	Exception      *string
	Events         []string
}

func readBLLEvidence(t *testing.T) wapBLLEvidence {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_bll.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "C79199BC85D800FFBFE700D36BC0B5D4AD7E0AC45D7B7FAE88B60E4A9F9EAD54" {
		t.Fatal("original BLL evidence missing or changed", err)
	}
	var e wapBLLEvidence
	if err := json.Unmarshal(raw, &e); err != nil || e.BLLInstructions != 12 || e.DALInstructions != 20 || len(e.Configs) != 20 || len(e.Constructors) != 20 {
		t.Fatal("incomplete original BLL evidence", err)
	}
	return e
}

func TestWAPBLLConstructorsAndConfigAgainstOriginal(t *testing.T) {
	e := readBLLEvidence(t)
	values := map[string]*string{}
	for key, value := range map[string]string{"InstanceName": "kelinkWAP_Check", "empty": "", "unicode": "\u9996\u9875\U0001f600"} {
		values[key] = &value
	}
	values["null"] = nil
	settings, err := legacy.NewAppSettings(values)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range e.Configs {
		events := []string{}
		got, err := legacy.GetAppString(c.Name, func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "settings")
			if c.Fail {
				return nil, errors.New("controlled config error")
			}
			return settings.Value(name)
		})
		if err != nil || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) {
			t.Fatal("original GetAppString catch/CheckString differs", err)
		}
	}
	var previous *WAPUserBLL
	runtime := &WAPBLLRuntime{}
	for _, c := range e.Constructors {
		events := []string{}
		failure := errors.New("controlled connection error")
		runtime.Resolve = func(name legacy.Text) (*WAPBLLConnection, error) {
			events = append(events, "connection")
			if c.Fail {
				return nil, failure
			}
			if c.NullConnection {
				return nil, nil
			}
			return &WAPBLLConnection{Identity: append(legacy.TextFromString("profile:"), name...)}, nil
		}
		b, err := runtime.NewUserBLL(c.Name)
		if (b != nil) != c.Result || errors.Is(err, failure) != c.Fail || !reflect.DeepEqual(runtime.LastInstance(), c.StaticInstance) || !reflect.DeepEqual(events, c.Events) {
			t.Fatal("original constructor state/order differs", err)
		}
		if b != nil {
			var connection legacy.Text
			if b.dal.connection != nil {
				connection = b.dal.connection.Identity
			}
			if !reflect.DeepEqual(b.dal.instance, c.DALInstance) || !reflect.DeepEqual(connection, c.Connection) || !c.SameInstance || (len(c.Name) > 0 && &b.dal.instance[0] != &c.Name[0]) || b == previous || (previous != nil && b.dal == previous.dal) {
				t.Fatal("original DAL fields/reference/independent allocations differ")
			}
			previous = b
		}
	}
}

func TestWAPBLLQueriesOpenThenCoerceAndUseFullModels(t *testing.T) {
	repo, mock := testRepo(t)
	clocks := 0
	runtime := NewWAPBLLRuntime(repo, func() time.Time { clocks++; return time.Date(2024, 2, 29, 0, 0, 0, 0, legacy.Shanghai()) })
	p := runtime.BindHomepage(context.Background(), auth.WAPHomepageSteps{}).WithUserModelAccessors()
	b, err := p.Bootstrap.NewBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil || clocks != 0 {
		t.Fatal("constructor connected or evaluated GETDATE", err)
	}
	mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", int64(1000)).WillReturnRows(adminRows(t, siteFixtures(t).Cases[0].adminFixture))
	site, err := p.Defaults.LookupSite(b, legacy.TextFromString(" +001000 "))
	if err != nil || clocks != 1 {
		t.Fatal(err)
	}
	if _, ok := site.(*auth.WAPUserModel); !ok {
		t.Fatal("BLL returned a site projection")
	}
	u, _ := userInfoFixtures(t)
	mock.ExpectQuery(userInfoByID).WithArgs("2024-02-29", int64(1000), int64(1001)).WillReturnRows(adminRows(t, u[0].adminFixture))
	user, err := p.Body.User.LookupUser(b, legacy.TextFromString("1001"), legacy.TextFromString("1000"))
	if err != nil || clocks != 2 {
		t.Fatal(err)
	}
	if m, ok := user.(*auth.WAPUserModel); !ok || m.MoneyRegular != nil || m.Lang != nil {
		t.Fatal("BLL defaulted unassigned member properties")
	}
	for _, args := range [][2]string{{"bad", "9223372036854775808"}, {"9223372036854775808", "1000"}} {
		_, err := p.Body.User.LookupUser(b, legacy.TextFromString(args[0]), legacy.TextFromString(args[1]))
		var parameter *WAPBLLParameterError
		name := "@siteid"
		if args[1] == "1000" {
			name = "@userid"
		}
		if !errors.As(err, &parameter) || parameter.Parameter != name || !errors.Is(err, legacy.ErrCLROverflow) || clocks != 2 {
			t.Fatal("SqlClient parameter order or clock timing changed", err)
		}
	}
	mock.ExpectQuery(siteInfoByID).WithArgs("2024-02-29", nil).WillReturnRows(adminRows(t, siteFixtures(t).Cases[1].adminFixture))
	if missing, err := p.Defaults.LookupSite(b, nil); err != nil || missing != nil {
		t.Fatal("original DBNull parameter did not query/return null", err)
	}
	if _, err := p.Defaults.LookupSite(struct{}{}, legacy.TextFromString("bad")); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("wrong BLL receiver masqueraded as a valid model lookup", err)
	}
	mock.ExpectClose()
	if err := repo.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Body.User.LookupUser(b, legacy.TextFromString("bad"), legacy.TextFromString("bad")); err == nil || errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("closed DB must fail before malformed parameter conversion", err)
	}
}

func TestWAPBLLDefaultConnectionOwnerAgainstOriginal(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_connection_cache.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "31ACCBF5AC35B101E8F9DC102443E1713C53C4CBBBBF2577F5BFC1E2B4178115" {
		t.Fatal("original connection-cache evidence missing or changed", err)
	}
	var e struct {
		Cases []struct {
			Name           *string
			SameFirst      bool `json:"same_first"`
			CacheUnchanged bool `json:"cache_unchanged"`
		}
	}
	if err := json.Unmarshal(raw, &e); err != nil || len(e.Cases) != 7 {
		t.Fatal("incomplete original connection-cache evidence", err)
	}
	runtime := NewWAPBLLRuntime(Users{}, nil)
	first, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range e.Cases {
		var name legacy.Text
		if c.Name != nil {
			name = legacy.TextFromString(*c.Name)
		}
		b, err := runtime.NewUserBLL(name)
		if c.SameFirst {
			if err != nil || b.dal.connection != first.dal.connection || b == first || b.dal == first.dal {
				t.Fatal("default connection owner or independent BLL/DAL identity differs", err)
			}
		} else if !errors.Is(err, auth.ErrWAPBootstrapPending) || b != nil {
			t.Fatal("unmapped alias must stay pending, not silently use default", err)
		}
		if !c.CacheUnchanged {
			t.Fatal("original connection-cache changed unexpectedly")
		}
		again, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
		if err != nil || again.dal.connection != first.dal.connection {
			t.Fatal("alias failure modified the default connection owner", err)
		}
	}
	var group sync.WaitGroup
	for range 32 {
		group.Go(func() {
			b, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil || b.dal.connection != first.dal.connection {
				t.Error("warm concurrent default connection owner differs", err)
			}
		})
	}
	group.Wait()
}
