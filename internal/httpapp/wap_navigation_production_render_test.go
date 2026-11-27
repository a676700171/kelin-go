package httpapp

import (
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func navigationProductionRows(t *testing.T, model *wapNavigationRenderModel, site int64) *sqlmock.Rows {
	t.Helper()
	columns := []string{"classid", "childid", "userid", "classname", "typeid", "position", "smallimg", "siteimg", "sitelist", "siterowremark", "sitedowntip", "hits", "articlenum", "adminusername", "introduce", "rank", "creatdate", "ismodel", "ishidden", "password", "needMoney", "subMoney", "allowUser", "topicID", "bbsFace", "bbsType", "typeName", "typePath", "total"}
	rows := sqlmock.NewRows(columns)
	if model == nil {
		return rows
	}
	id, err := strconv.ParseInt(model.ClassID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := strconv.ParseInt(model.Parent, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	values := make([]driver.Value, 29)
	values[0], values[1], values[2], values[4], values[26], values[28] = id, parent, site, int64(1), "fixture-kind", int64(0)
	if model.Name != nil {
		values[3] = model.Name.String()
	}
	if model.Path != nil {
		values[27] = model.Path.String()
	}
	return rows.AddRow(values...)
}

// Unlike the observer matrix, this never replaces Extend.Nav or injects a
// handwritten Lookup. It runs the actual HTTP bundle, named-DAL constructor,
// saved Users owner, full 29-column mapper and the real navigation helper.
func TestWAPNavigationProductionOrdinaryRenderer(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_navigation_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapNavigationRenderFixtureSHA256 {
		t.Fatal("fixed original navigation renderer fixture changed", err)
	}
	var fixture struct{ Cases []wapNavigationRenderCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 2121 {
		t.Fatal("incomplete original renderer matrix", err)
	}
	f := runtimeWAPRender(t)
	selected, passed := 0, 0
	for n, c := range fixture.Cases {
		if c.Mutation != 0 || c.FailAt != 0 || c.NullWML || c.Column == nil || c.Column.String() == "bad" || c.Profile != 0 && c.Profile != 2 {
			continue
		}
		selected++
		if t.Run(strconv.Itoa(n), func(t *testing.T) {
			flow := f
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			users := repository.Users{DB: db, Timeout: time.Second}
			resolutions := 0
			flow.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolutions++
				if instance.String() != "initial-instance" {
					t.Fatal("production bundle did not read current _InstanceName", instance)
				}
				return &repository.WAPBLLConnection{Users: users, Identity: legacy.TextFromString("connection:initial-instance")}, nil
			}}
			if err := flow.WAPCache.SetInstanceName(legacy.TextFromString("initial-instance")); err != nil {
				t.Fatal(err)
			}
			queries := 0
			for _, event := range c.Events {
				if event.Stage != "model" {
					continue
				}
				if len(event.Args) != 4 {
					t.Fatal("original model query arguments changed")
				}
				var siteText, classText string
				if err := json.Unmarshal(event.Args[2], &siteText); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(event.Args[3], &classText); err != nil {
					t.Fatal(err)
				}
				site, err := strconv.ParseInt(siteText, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				column, err := strconv.ParseInt(classText, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				var model *wapNavigationRenderModel
				if queries < c.Depth {
					model = &c.ModelsBefore[queries]
				}
				mock.ExpectQuery("^SELECT .* FROM .* WHERE a.userid=\\? AND a.classid=\\? LIMIT 1$").WithArgs(site, column).WillReturnRows(navigationProductionRows(t, model, site))
				queries++
			}
			refs := map[any]string{}
			initialize := func(w *auth.WAPWMLContext) {
				w.ClassID = c.Column
				for _, pair := range []struct {
					value any
					name  string
				}{{w.Site, "owner"}, {w.User, "owner"}, {w.Class, "class"}} {
					if pair.value != nil {
						refs[pair.value] = pair.name
					}
				}
				if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.Before) {
					t.Fatal("production WML input differs from original")
				}
			}
			// No configure callback: Extend.Nav remains the production binding.
			observed, w := observeWMLRenderCase(t, flow, c.wapCodeRenderCase, initialize)
			if observed.Err != nil {
				kind := ""
				switch {
				case errors.Is(observed.Err, auth.ErrWAPClassInfoArgumentNull), errors.Is(observed.Err, auth.ErrWAPCultureValueNull):
					kind = "System.ArgumentNullException"
				case errors.Is(observed.Err, legacy.ErrCLRFormat):
					kind = "System.FormatException"
				case errors.Is(observed.Err, legacy.ErrCLROverflow):
					kind = "System.OverflowException"
				}
				if kind != "" {
					observed.Err = &wapNavigationRenderError{Kind: kind, Cause: observed.Err}
				}
			}
			checkRenderCase(t, c.wapCodeRenderCase, observed)
			if resolutions != queries || !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.After) {
				t.Fatalf("production model/constructor count changed: resolution=%d originalqueries=%d", resolutions, queries)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		}) {
			passed++
		}
	}
	if selected != 1098 || passed != selected {
		t.Fatalf("ordinary production combinations selected=%d passed=%d, want 1098", selected, passed)
	}
	t.Logf("%d ordinary original renderer combinations through unchanged production Nav callback, actual named-DAL/29-column mapper, full WML/result/stages/clock/Random/nickname; sqlmock query inputs only, not a live DB/HTTP proof", passed)
}
