package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPTemplateBLLAgainstOriginalConstructorsAndLookup(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_template_bll.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "7EF51499258AEEC337946392E1FB659557B04EA3FDED07831AAA12F193B9993F" {
		t.Fatal("original template BLL evidence missing or changed", err)
	}
	var evidence struct {
		BLLInstructions int `json:"bll_instructions"`
		DALInstructions int `json:"dal_instructions"`
		Forwarding      int `json:"forwarding_instructions"`
		Constructors    []wapBLLConstructorEvidence
		Lookups         []struct {
			Site, Column string
			Profile      int
			Exception    *string
			Model        map[string]*string
			Events       []struct {
				SQL        string
				Parameters []struct {
					Name, Type string
					Value      *string
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || evidence.BLLInstructions != 12 || evidence.DALInstructions != 20 || evidence.Forwarding != 10 || len(evidence.Constructors) != 20 || len(evidence.Lookups) != 6 {
		t.Fatal("incomplete original template BLL evidence", err)
	}
	runtime := &WAPBLLRuntime{}
	userStatic := legacy.TextFromString("separate-user-static")
	runtime.last.Store(&userStatic)
	var previous *WAPTemplateBLL
	for _, c := range evidence.Constructors {
		events := []string{}
		failure := errors.New("controlled connection error")
		runtime.Resolve = func(name legacy.Text) (*WAPBLLConnection, error) {
			events = append(events, "connection")
			if !reflect.DeepEqual(runtime.LastTemplateInstance(), c.StaticInstance) {
				t.Fatal("template static assignment did not precede connection provider")
			}
			if c.Fail {
				return nil, failure
			}
			if c.NullConnection {
				return nil, nil
			}
			return &WAPBLLConnection{Identity: append(legacy.TextFromString("profile:"), name...)}, nil
		}
		b, err := runtime.NewTemplateBLL(context.Background(), c.Name)
		if (b != nil) != c.Result || errors.Is(err, failure) != c.Fail || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(runtime.LastTemplateInstance(), c.StaticInstance) || !reflect.DeepEqual(runtime.LastInstance(), userStatic) {
			t.Fatal("original template constructor order/static ownership differs", err)
		}
		if b != nil {
			var connection legacy.Text
			if b.dal.connection != nil {
				connection = b.dal.connection.Identity
			}
			if !reflect.DeepEqual(b.dal.instance, c.DALInstance) || !reflect.DeepEqual(connection, c.Connection) || !c.SameInstance || (len(c.Name) > 0 && &c.Name[0] != &b.dal.instance[0]) || b == previous || (previous != nil && b.dal == previous.dal) {
				t.Fatal("template BLL/DAL fields, identity or allocations differ")
			}
			previous = b
		}
	}
	for _, c := range evidence.Lookups {
		site, _ := strconv.ParseInt(c.Site, 10, 64)
		column, _ := strconv.ParseInt(c.Column, 10, 64)
		if len(c.Events) != 1 || translatedWebDataSQL(c.Events[0].SQL) != normalizeUASQL(webTemplateByID) || len(c.Events[0].Parameters) != 2 {
			t.Fatal("original constructed BLL query differs")
		}
		for i, value := range []string{c.Site, c.Column} {
			p := c.Events[0].Parameters[i]
			if p.Name != []string{"@siteid", "@classid"}[i] || p.Type != "BigInt" || p.Value == nil || *p.Value != value {
				t.Fatal("original BLL forwarded parameters differ")
			}
		}
		r, mock := testRepo(t)
		runtime := NewWAPBLLRuntime(r, func() time.Time { t.Fatal("template read clock"); return time.Time{} })
		p := runtime.BindTemplate(context.Background(), auth.WAPWebTemplateSteps{})
		b, err := p.NewBLL(legacy.TextFromString("kelinkWAP_Check"))
		if err != nil {
			t.Fatal(err)
		}
		rows := sqlmock.NewRows(strings.Split(webTemplateColumns, ","))
		if c.Profile == 0 {
			rows.AddRow(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		}
		failure := errors.New("controlled query failure")
		expect := mock.ExpectQuery(webTemplateByID).WithArgs(site, column)
		if c.Profile == 2 {
			expect.WillReturnError(failure)
		} else {
			expect.WillReturnRows(rows)
		}
		m, err := b.GetModel(site, column)
		if !reflect.DeepEqual(webDataException(t, err, failure), c.Exception) || !reflect.DeepEqual(webTemplateModelValues(m), c.Model) {
			t.Fatal("constructed template BLL query/default/null result differs", err)
		}
	}
}

func TestWAPTemplateBLLSharedDefaultProviderAndPendingAlias(t *testing.T) {
	r := NewWAPBLLRuntime(Users{}, nil)
	u, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.NewTemplateBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil || b.dal.connection != u.dal.connection {
		t.Fatal("separate BLLs did not share default PubConstant owner", err)
	}
	if _, err := r.NewTemplateBLL(context.Background(), legacy.TextFromString("alternate")); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("unmapped alias became default template database", err)
	}
	if r.LastInstance().String() != "kelinkWAP_Check" || r.LastTemplateInstance().String() != "alternate" {
		t.Fatal("BLL static fields were conflated")
	}
	var null *WAPTemplateBLL
	if _, err := null.GetModel(1000, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed-null template BLL did not throw original null error", err)
	}
	var workers sync.WaitGroup
	for range 32 {
		workers.Go(func() {
			other, err := r.NewTemplateBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
			if err != nil || other == b || other.dal == b.dal || other.dal.connection != b.dal.connection {
				t.Error("warm template BLL calls lost independent objects/shared connection owner", err)
			}
		})
	}
	workers.Wait()
}

func TestWAPTemplateBLLKeepsRequestContextIndependent(t *testing.T) {
	r, mock := testRepo(t)
	runtime := NewWAPBLLRuntime(r, nil)
	ctx, cancel := context.WithCancel(context.Background())
	first, err := runtime.NewTemplateBLL(ctx, legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := runtime.NewTemplateBLL(context.Background(), legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := first.GetModel(1000, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("first template context was replaced by second request", err)
	}
	mock.ExpectQuery(webTemplateByID).WithArgs(int64(1000), int64(0)).WillReturnRows(sqlmock.NewRows(strings.Split(webTemplateColumns, ",")))
	if model, err := second.GetModel(1000, 0); err != nil || model != nil {
		t.Fatal("canceled request contaminated another template BLL", err)
	}
}

func TestWAPDALOpenOrderAgainstOriginalFailureEvidence(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_db_open_order.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BA3853B0C1711560F424E7BD342B9DD8880745F994F9E5F5EB0BB569DD46ADE1" {
		t.Fatal("original DB open evidence missing or changed", err)
	}
	var e struct {
		Instructions int
		Cases        []struct {
			Input           *string
			Exception       string
			Events          []string
			SameValue       bool `json:"same_value"`
			NullNotAttached bool `json:"null_not_attached"`
		}
	}
	if err := json.Unmarshal(raw, &e); err != nil || e.Instructions != 48 || len(e.Cases) != 4 {
		t.Fatal("incomplete open-order evidence", err)
	}
	for _, c := range e.Cases {
		if c.Exception != "System.InvalidOperationException" || !reflect.DeepEqual(c.Events, []string{"open:Closed"}) || !c.SameValue || c.NullNotAttached != (c.Input == nil) {
			t.Fatal("original failure did not precede attachment")
		}
		r, mock := testRepo(t)
		mock.ExpectClose()
		if err := r.DB.Close(); err != nil {
			t.Fatal(err)
		}
		runtime := NewWAPBLLRuntime(r, func() time.Time { t.Fatal("closed DB read GETDATE"); return time.Time{} })
		b, _ := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
		for _, lookup := range []func() error{
			func() error { _, err := b.GetSiteInfo(context.Background(), webDataText(c.Input)); return err },
			func() error {
				_, err := b.GetUserInfo(context.Background(), webDataText(c.Input), webDataText(c.Input))
				return err
			},
			func() error {
				_, err := r.GetWAPWebCSS(context.Background(), webDataText(c.Input), legacy.TextFromString("bad"))
				return err
			},
		} {
			if err := lookup(); err == nil || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("parameter conversion preceded DB open failure", err)
			}
		}
		if _, err := r.GetWAPWebCSS(context.Background(), webDataText(c.Input), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null CSS Trim must precede DB open", err)
		}
	}
}
