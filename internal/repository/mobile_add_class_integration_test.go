package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Opt-in development replay: four uniquely marked rows, removed by exact ID,
// site and name. Neither original rows nor AUTO_INCREMENT are repaired/reset.
func TestMySQLMobileAddClassStages(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" || os.Getenv("KELIN_TEST_CLASS_WRITES") != "1" {
		t.Skip("requires configured development MySQL and explicit class-write replay opt-in")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	ctx := context.Background()
	names := []string{"__codex_mobile_class_stages_root__", "__codex_mobile_class_stages_child__", "__codex_mobile_class_stages_rank__", "__codex_mobile_class_stages_fail__"}
	var collision, baseline int64
	if err = db.QueryRow("SELECT COUNT(*) FROM `class` WHERE BINARY classname IN (?,?,?,?)", names[0], names[1], names[2], names[3]).Scan(&collision); err != nil || collision != 0 {
		t.Fatalf("reserved replay collision or query failure: %d, %v", collision, err)
	}
	if err = db.QueryRow("SELECT COUNT(*) FROM `class`").Scan(&baseline); err != nil {
		t.Fatal(err)
	}
	readIdentity := func() int64 {
		var id int64
		if _, err := db.Exec("SET SESSION information_schema_stats_expiry=0"); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='class'").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := readIdentity()
	site, err := r.GetSiteInfo(ctx, 1000, time.Now().In(legacy.Shanghai()))
	if err != nil || site == nil {
		t.Fatal("real root site context unavailable", err)
	}
	rootModel := auth.NewWAPClassModel()
	root := auth.WAPClassPageState{Model: rootModel, Site: auth.WAPClassSiteFromInfo(site), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("0"), SID1: legacy.TextFromString("token"), SID2: legacy.TextFromString("-5-0-0-0-390")}
	rootSteps := auth.WAPClassPageSteps{
		Lookup: func(legacy.Text, legacy.Text) (*auth.WAPClassModel, error) {
			t.Fatal("root unexpectedly reached class SQL")
			return nil, nil
		},
		Request:  func() error { t.Fatal("root unexpectedly read request path"); return nil },
		PathInfo: func() (legacy.Text, error) { t.Fatal("root unexpectedly read path"); return nil, nil },
		IndexOf: func(legacy.Text, legacy.Text) (int, error) {
			t.Fatal("root unexpectedly searched path")
			return -1, nil
		},
		ShowTip: func(legacy.Text, legacy.Text) error { t.Fatal("root unexpectedly rendered an error"); return nil },
	}
	if err := auth.ApplyWAPClassPage(&root, rootSteps); err != nil || root.Model != rootModel || root.Model.Name.String() != site.SiteName || root.Model.SiteList != site.SiteListFlag || root.Model.SubMoney != nil || root.Model.NeedMoney == nil {
		t.Fatal("real site root/default/null context differs", root, err)
	}
	var ids []int64
	t.Cleanup(func() {
		for i, id := range ids {
			result, err := db.Exec("DELETE FROM `class` WHERE classid=? AND userid=1000 AND BINARY classname=?", id, names[i])
			if err != nil {
				t.Error(err)
				continue
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				t.Errorf("exact replay cleanup: %d, %v", n, err)
			}
		}
		var after int64
		if err := db.QueryRow("SELECT COUNT(*) FROM `class`").Scan(&after); err != nil || after != baseline {
			t.Errorf("class baseline changed: before=%d after=%d err=%v", baseline, after, err)
		}
		t.Logf("Removed %d replay rows by ID/site/name. AUTO_INCREMENT %d -> %d; not reset.", len(ids), before, readIdentity())
	})
	var parent int64
	for i, rank := range []string{"", " -5 ", "1.5", "1\x00"} {
		form := legacy.RequestValues{Form: legacy.Values{
			{Name: legacy.TextFromString("action"), Value: legacy.TextFromString("gomod")}, {Name: legacy.TextFromString("classname"), Value: legacy.TextFromString(names[i])},
			{Name: legacy.TextFromString("typeid"), Value: legacy.TextFromString("4")}, {Name: legacy.TextFromString("ismodel"), Value: legacy.TextFromString("10")},
			{Name: legacy.TextFromString("ishidden"), Value: legacy.TextFromString("0")}, {Name: legacy.TextFromString("rank"), Value: legacy.TextFromString(rank)},
		}}
		state, err := legacy.PrepareMobileAddClass(form, legacy.InputFilter{}, func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		input := AddClassInput{SiteID: 1000, TypeID: 4, IsModel: 10, Name: names[i]}
		if i == 1 {
			input.ParentID = parent
		}
		var inserted int64
		err = state.Save(func() (*int64, error) {
			id, err := r.InsertClass(ctx, input)
			if id > 0 {
				inserted = id
				ids = append(ids, id)
			}
			if err != nil {
				return nil, err
			}
			return &id, nil
		}, func(literal string, id int64) error { return r.UpdateClassRankLiteral(ctx, literal, id) })
		if inserted == 0 {
			t.Fatalf("no real class identity: %v", err)
		}
		if i == 0 {
			parent = inserted
		}
		if i == 3 {
			if err == nil || state.Info != "" {
				t.Fatalf("rank failure fabricated success: INFO=%q err=%v", state.Info, err)
			}
		} else if err != nil || state.Info != "OK" {
			t.Fatalf("real mobile save: INFO=%q err=%v", state.Info, err)
		}
		model, err := r.GetClassInfo(ctx, 1000, inserted)
		if err != nil || model == nil {
			t.Fatalf("real class context lookup: %v", err)
		}
		wantRank := int64(0)
		if i == 0 {
			wantRank = inserted
		}
		if i == 1 {
			wantRank = -5
		}
		if model.ClassID != inserted || model.UserID != 1000 || model.ParentID != input.ParentID || model.Name != names[i] || model.Rank != wantRank || model.TypeID != 4 || model.TypePath != "article/index.aspx" || model.Created.Second() != 0 {
			t.Fatalf("real class model differs: %+v", model)
		}
		if other, err := r.GetClassInfo(ctx, 1001, inserted); err != nil || other != nil {
			t.Fatalf("cross-site context leaked: %+v, %v", other, err)
		}
		page := auth.WAPClassPageState{Model: auth.NewWAPClassModel(), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString(strconv.FormatInt(inserted, 10))}
		steps := rootSteps
		steps.Lookup = func(site, column legacy.Text) (*auth.WAPClassModel, error) { return r.WAPClassInfo(ctx, site, column) }
		if err := auth.ApplyWAPClassPage(&page, steps); err != nil || page.Model == nil || page.Model.ClassID != inserted || page.Model.Name.String() != names[i] || page.Model.Rank != wantRank || page.Model.SubMoney == nil || page.Model.HangBiaoShi != 0 {
			t.Fatal("real non-root WAP model hydration differs", page, err)
		}
		page.SiteID = legacy.TextFromString("1001")
		ended := errors.New("original tip boundary terminated")
		requests, tips := 0, 0
		steps.Request = func() error { requests++; return nil }
		steps.PathInfo = func() (legacy.Text, error) { return legacy.TextFromString("/Admin/addClassWAP.aspx"), nil }
		steps.IndexOf = func(path, needle legacy.Text) (int, error) { return strings.Index(path.String(), needle.String()), nil }
		steps.ShowTip = func(message, url legacy.Text) error {
			tips++
			if !strings.HasPrefix(message.String(), "无效栏目！") || url.String() != "" {
				t.Fatal("wrong original missing-class tip", message, url)
			}
			return ended
		}
		if err := auth.ApplyWAPClassPage(&page, steps); !errors.Is(err, ended) || page.Model != nil || page.ClassID.String() != strconv.FormatInt(inserted, 10) || requests != 1 || tips != 1 {
			t.Fatal("cross-site missing class silently became a root or success", page, err)
		}
		t.Logf("Real mobile state %d: identity=%d parent=%d rank=%d INFO=%q", i, inserted, model.ParentID, model.Rank, state.Info)
	}
	t.Log("Real imported-site root, full WAP class hydration and cross-site missing-class termination passed; no HTTP route or authentication shortcut.")
	values, _ := legacy.ParseRequestValues("action=gomod&typeid=4&ismodel=10&ishidden=0", nil, "utf-8")
	blank, err := legacy.PrepareMobileAddClass(values, legacy.InputFilter{}, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	err = blank.Save(func() (*int64, error) { return nil, fmt.Errorf("blank unexpectedly reached INSERT") }, func(string, int64) error { return fmt.Errorf("blank unexpectedly reached UPDATE") })
	if err != nil || blank.Info != "NULL" {
		t.Fatalf("required-field behavior changed: %+v, %v", blank, err)
	}
	var count int64
	if err = db.QueryRow("SELECT COUNT(*) FROM `class`").Scan(&count); err != nil || count != baseline+4 {
		t.Fatalf("unexpected cardinality after replay: %s, %v", strconv.FormatInt(count, 10), err)
	}
}
