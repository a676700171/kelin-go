package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This is an explicit, read-only replay against existing restored posts. It
// never creates rows, changes privileges, opens a web listener or calls Visit.
func TestWAPReferenceTitleRandomRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_TITLE_READONLY") != "1" {
		t.Skip("explicit restored database read-only qualification only")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("read-only runtime configuration pin differs")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("not the authorized restored working database")
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	culture, err := clrculture.LoadFile(cfg.Legacy.CultureResource)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	readCandidates := func() []string {
		t.Helper()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var databaseName, serverID, user string
		var port int
		if err := tx.QueryRowContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port").Scan(&databaseName, &serverID, &user, &port); err != nil {
			t.Fatal(err)
		}
		if databaseName != cfg.MySQL.Database || serverID != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || !strings.HasPrefix(user, cfg.MySQL.Username+"@") || port != 13306 {
			t.Fatal("read-only database/session identity differs")
		}
		rows, err := tx.QueryContext(ctx, "SELECT id FROM wap_bbs WHERE ischeck=0 AND userid=1000 ORDER BY id DESC LIMIT 101")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var ids []string
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if len(ids) != 101 {
			t.Fatalf("need at least 101 existing eligible rows, observed %d; no test rows inserted", len(ids))
		}
		return ids
	}
	expected := readCandidates()
	x := legacy.TextFromString
	for _, pool := range []int{50, 100} {
		used := 0
		adapter := WAPTitleQueries{DB: db, Timeout: 10 * time.Second, GUID: func() (legacy.SQLGUID, error) {
			used++
			var key legacy.SQLGUID
			key[10] = byte(201 - used)
			return key, nil
		}}
		steps := auth.WAPTitleSteps{
			IndexOf:     func(v, needle legacy.Text) (int, error) { return culture.IndexOf(v, needle) },
			IndexOfFrom: func(v, needle legacy.Text, start int) (int, error) { return culture.IndexOfFrom(v, needle, start) },
			Query: func(source legacy.Text) (*auth.WAPTitleDataset, error) {
				want := fmt.Sprintf(" select top 10 * from (select top %d userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 order by id desc) t order by newid() ", pool)
				if source.String() != want {
					t.Fatal("restored GetTitle SQL differs")
				}
				return adapter.Query(ctx, source)
			},
			ShowImage: func(v, size, module legacy.Text) (legacy.Text, error) {
				return auth.ShowWAPTitleImage(v, size, module, func(v, needle legacy.Text) (int, error) { return culture.IndexOf(v, needle) }, legacy.CLRLowerZhCN)
			},
		}
		profile := (auth.WAPRenderSteps{Title: steps}).ForLayout()
		pattern := `&amp;id=([0-9]+)&amp;sid=`
		if pool == 100 {
			profile = profile.ForReferenceBBSTitles(func() (legacy.Text, error) { return x("1"), nil })
			pattern = `/bbs-([0-9]+)\.html`
		}
		got, err := auth.GetWAPTitle(auth.WAPTitleInput{Definition: x("bbs=0_10_5_20_0"), Ver: x("3"), SiteID: x("1000"), HTTPStart: x("http://site.test/"), SID: x("token")}, profile.Title)
		if err != nil {
			t.Fatal(err)
		}
		matches := regexp.MustCompile(pattern).FindAllStringSubmatch(got.String(), -1)
		var actual, want []string
		for _, match := range matches {
			actual = append(actual, match[1])
		}
		for i := 0; i < 10; i++ {
			want = append(want, expected[pool-1-i])
		}
		if used != pool || !reflect.DeepEqual(actual, want) {
			t.Fatal("real candidate set, cutoff witness exclusion, GUID order or rendered IDs differs", pool, used, actual, want)
		}
		t.Logf("read-only real GetTitle->MySQL->GUID->HTML: pool=%d consumed=%d selected=%v body_sha256=%X", pool, used, actual, sha256.Sum256([]byte(got.String())))
	}
	if !reflect.DeepEqual(expected, readCandidates()) {
		t.Fatal("existing candidate IDs changed during read-only comparison")
	}
}
