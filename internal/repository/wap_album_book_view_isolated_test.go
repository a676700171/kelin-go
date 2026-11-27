package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const albumNativePassword = "KELIN_ALBUM_ACCEPT_ROOT_PASSWORD"
const albumNativePrefix = "kelin_album_accept_"

var albumNativeTables = []string{"user", "wap_album", "wap_albumre", "sys_ad_show"}

func albumNativeOwned(name string) bool {
	if !strings.HasPrefix(name, albumNativePrefix) || len(name) != len(albumNativePrefix)+32 {
		return false
	}
	_, err := hex.DecodeString(name[len(albumNativePrefix):])
	return err == nil
}

func albumNativeConfig(name string) config.MySQL {
	return config.MySQL{Host: "127.0.0.1", Port: 13306, Username: "root", PasswordEnv: albumNativePassword, Database: name, Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: 10 * time.Second, MaxOpenConnections: 2, MaxIdleConnections: 2}
}

func albumNativeWitness(ctx context.Context, c *sql.Conn) (string, error) {
	tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var parts []string
	for _, table := range albumNativeTables {
		h, err := friendAcceptanceRows(ctx, tx, "SELECT * FROM `"+friendAcceptanceSource+"`.`"+table+"`")
		if err != nil {
			return "", err
		}
		var name, ddl string
		if err = tx.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&name, &ddl); err != nil {
			return "", err
		}
		parts = append(parts, table+":"+h+":"+name+":"+ddl)
	}
	for _, q := range []string{"SHOW GRANTS FOR CURRENT_USER", "SHOW GRANTS FOR 'kelin_actor_a996309d38784182'@'127.0.0.1'", "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + friendAcceptanceSource + "' AND EVENT_OBJECT_TABLE IN ('user','wap_album','wap_albumre','sys_ad_show')"} {
		h, err := friendAcceptanceRows(ctx, tx, q)
		if err != nil {
			return "", err
		}
		parts = append(parts, h)
	}
	if err = tx.Rollback(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n")))), nil
}

func albumNativeCommands(t *testing.T) map[string]bool {
	t.Helper()
	m := map[string]bool{
		"": true, bbsUpdateSessionSQL: true, "SHOW CREATE TABLE `user`": true, "SHOW GRANTS": true, "SELECT @@global.partial_revokes": true,
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'": true,
		"UPDATE `wap_album` SET `book_click`=`book_click`+1 WHERE `userid`=? AND `id`=?":                                 true,
		"UPDATE `user` SET `headimg`=? WHERE `userid`=?":                                                                 true,
		"UPDATE `user` SET `headimg`=? WHERE `userid`=42":                                                                true,
		"SELECT " + albumBookColumns + " FROM `wap_album` WHERE `id`=? LIMIT 1":                                          true,
	}
	for i, op := range []string{"<", ">"} {
		order := "DESC"
		if i == 1 {
			order = "ASC"
		}
		m["SELECT `id`,`userid`,`book_classid`,`book_title` FROM `wap_album` WHERE `ishidden`=0 AND `ischeck`=0 AND `userid`=? AND `book_classid`=? AND `id`"+op+"? ORDER BY `id` "+order+" LIMIT 1"] = true
	}
	for _, reference := range []bool{false, true} {
		source := wapAdShowOriginalPrefix + " and systype='album' and siteid=1000"
		if reference {
			source += " order by id desc"
		}
		q, _, err := planWAPAdShowQueryFor(legacy.TextFromString(source), "album", reference)
		if err != nil {
			t.Fatal(err)
		}
		m[q] = true
	}
	q, err := planAlbumReplies(auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 5, PageIndex: 1, TotalCount: 10, OrderType: 1, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(" devid='1000' and ischeck=0 and bookid=3")})
	if err != nil {
		t.Fatal(err)
	}
	m[q.query] = true
	return m
}

func TestWAPAlbumNativeGuardScope(t *testing.T) {
	for _, name := range []string{"", friendAcceptanceSource, albumNativePrefix, albumNativePrefix + strings.Repeat("g", 32), albumNativePrefix + strings.Repeat("a", 31)} {
		if albumNativeOwned(name) {
			t.Fatal(name)
		}
	}
	if !albumNativeOwned(albumNativePrefix + strings.Repeat("a", 32)) {
		t.Fatal("valid name rejected")
	}
	m := albumNativeCommands(t)
	for _, q := range []string{"USE " + friendAcceptanceSource, "DROP DATABASE x", "UPDATE `" + friendAcceptanceSource + "`.`user` SET headimg='bad'", "UPDATE `user` SET `headimg`=? WHERE `userid`=43", "UPDATE `user` SET `headimg`=? WHERE `userid`=?;DELETE FROM user", "SELECT * FROM `user`", "CREATE TABLE `extra` (id int)"} {
		if m[q] {
			t.Fatal(q)
		}
	}
}

// Native storage + original Page_Load on controlled page dependencies. Charge,
// Visit, the base lifecycle and rendered HTTP are separate acceptance stages.
func TestIsolatedAlbumBookView(t *testing.T) {
	if os.Getenv("KELIN_ALBUM_ACCEPT_ISOLATED") != "1" {
		t.Skip("explicit independent album write acceptance")
	}
	if os.Getenv(albumNativePassword) == "" {
		t.Fatal("isolated password missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cfg := database.LegacyCommandDriverConfig(albumNativeConfig(""), os.Getenv(albumNativePassword))
	cfg.Params = map[string]string{"time_zone": "'+08:00'", "sql_mode": "'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'"}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	control := sql.OpenDB(connector)
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	var creator int64
	if err = conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creator); err != nil {
		t.Fatal(err)
	}
	before, err := albumNativeWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var triggers int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=? AND EVENT_OBJECT_TABLE IN ('user','wap_album','wap_albumre','sys_ad_show')", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("source trigger profile", triggers, err)
	}
	var raw [16]byte
	if _, err = rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := albumNativePrefix + hex.EncodeToString(raw[:])
	if !albumNativeOwned(name) {
		t.Fatal("unsafe name")
	}
	var present int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("schema must be absent", err)
	}
	if _, err = conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	t.Log("CREATED", name)
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 45*time.Second)
		defer done()
		if err := friendAcceptanceIdentity(clean, conn, ""); err != nil {
			t.Error("cleanup identity", err)
			return
		}
		var id int64
		if err := conn.QueryRowContext(clean, "SELECT CONNECTION_ID()").Scan(&id); err != nil || id != creator {
			t.Error("cleanup creator", id, err)
			return
		}
		var extra int
		if err := conn.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN ('user','wap_album','wap_albumre','sys_ad_show') OR TABLE_TYPE<>'BASE TABLE')", name).Scan(&extra); err != nil || extra != 0 {
			t.Error("unexpected objects", extra, err)
			return
		}
		for _, object := range []struct{ table, column string }{{"TRIGGERS", "TRIGGER_SCHEMA"}, {"ROUTINES", "ROUTINE_SCHEMA"}, {"EVENTS", "EVENT_SCHEMA"}} {
			if err := conn.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema."+object.table+" WHERE "+object.column+"=?", name).Scan(&extra); err != nil || extra != 0 {
				t.Error("unexpected owned schema object", object.table, extra, err)
				return
			}
		}
		if _, err := conn.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned DROP", err)
			return
		}
		if err := conn.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("owned absence", err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := albumNativeWitness(clean, conn)
		if err != nil || after != before {
			t.Error("protected source changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	for _, table := range albumNativeTables {
		if _, err = conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	allowed := albumNativeCommands(t)
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			var writes atomic.Int64
			guard := func(ctx context.Context, c driver.Conn, q string) error {
				if err := favoritesNativeDriverIdentity(ctx, c, name); err != nil {
					return err
				}
				if !allowed[q] {
					return fmt.Errorf("non-owned album command rejected: %s", q)
				}
				if q == "" {
					e, ok := c.(driver.ExecerContext)
					if !ok {
						return errors.New("native executor missing")
					}
					_, err := e.ExecContext(ctx, "SET SESSION time_zone='+08:00', sql_mode='"+mode+"'", nil)
					return err
				}
				return nil
			}
			observer := func(_ context.Context, _ driver.Conn, q string, _ []driver.NamedValue, result driver.Result, err error) {
				if result != nil && err == nil && strings.HasPrefix(q, "UPDATE ") {
					writes.Add(1)
				}
			}
			db, err := database.OpenGuardedLegacyCommandPool(albumNativeConfig(name), guard, observer)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 10 * time.Second}, db, time.Now)
			instance := legacy.TextFromString("kelinkWAP_Check")
			x := legacy.TextFromString
			main, err := runtime.NewUserBLL(instance)
			if err != nil {
				t.Fatal(err)
			}
			exec := func(t *testing.T, q string, args ...any) {
				t.Helper()
				if _, err := conn.ExecContext(ctx, q, args...); err != nil {
					t.Fatal(err)
				}
			}
			reset := func(t *testing.T, hidden, check int, click any) {
				t.Helper()
				if err := friendAcceptanceIdentity(ctx, conn, ""); err != nil {
					t.Fatal(err)
				}
				for _, table := range albumNativeTables {
					exec(t, "DELETE FROM `"+name+"`.`"+table+"`")
				}
				exec(t, "INSERT INTO `"+name+"`.`user` (`userid`,`siteid`,`username`,`nickname`,`password`,`headimg`) VALUES (42,1000,'owned','owner','fixture','old.gif'),(43,2000,'other','other','fixture','keep.gif')")
				for _, id := range []int{2, 3, 4} {
					h, c, cl := 0, 0, any(int64(9))
					if id == 3 {
						h, c, cl = hidden, check, click
					}
					exec(t, "INSERT INTO `"+name+"`.`wap_album` ("+albumBookColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", id, 1000, 886, "photo", "owner", "jpeg", "small", "thumb.jpeg", "large.jpeg|second.jpeg", "body", 2, cl, "2024-11-14 17:45:01", c, h, 20, 42, 0)
				}
				exec(t, "INSERT INTO `"+name+"`.`wap_albumre` (`id`,`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`ischeck`,`HangBiaoShi`) VALUES (1,'1000',42,'owner',886,3,'native reply','2024-11-14 17:46:00',0,0),(2,'9999',43,'other',886,3,'excluded','2024-11-14 17:47:00',0,0)")
			}
			clickValue := func(t *testing.T, id int) sql.NullInt64 {
				t.Helper()
				var n sql.NullInt64
				if err := conn.QueryRowContext(ctx, "SELECT `book_click` FROM `"+name+"`.`wap_album` WHERE `id`=?", id).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			headValue := func(t *testing.T, id int) string {
				t.Helper()
				var s string
				if err := conn.QueryRowContext(ctx, "SELECT `headimg` FROM `"+name+"`.`user` WHERE `userid`=?", id).Scan(&s); err != nil {
					t.Fatal(err)
				}
				return s
			}
			for _, tc := range []struct {
				name               string
				ref                bool
				user, page, action string
				hidden, check      int
				click              any
				wantClick          sql.NullInt64
				wantHead           string
				tip                bool
			}{
				{"reference-owner", true, "42", "", "addhead", 0, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "album/thumb.jpeg", false},
				{"first-owner", false, "42", "", "addhead", 0, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "album/large.jpeg", false},
				{"later-page", true, "42", "2", "", 0, 0, int64(9), sql.NullInt64{Int64: 9, Valid: true}, "old.gif", false},
				{"nonowner", true, "43", "", "addhead", 0, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "old.gif", false},
				{"noncanonical-owner", true, "042", "", "addhead", 0, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "old.gif", false},
				{"hidden-count-before-tip", true, "43", "", "", 1, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "old.gif", true},
				{"review-count-before-tip", true, "42", "", "", 0, 1, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "old.gif", true},
				{"null-click", true, "42", "", "", 0, 0, nil, sql.NullInt64{}, "old.gif", false},
				{"last-in-range-click", true, "42", "", "", 0, 0, int64(math.MaxInt64 - 1), sql.NullInt64{Int64: math.MaxInt64, Valid: true}, "old.gif", false},
				{"reference-ad-failure-keeps-earlier-writes", true, "42", "", "addhead", 0, 0, int64(9), sql.NullInt64{Int64: 10, Valid: true}, "album/thumb.jpeg", false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					reset(t, tc.hidden, tc.check, tc.click)
					failAd := tc.name == "reference-ad-failure-keeps-earlier-writes"
					if failAd {
						// A real later DAL error must not roll back the two earlier
						// autocommit writes. Only the nonce-owned copy is removed.
						exec(t, "DROP TABLE `"+name+"`.`sys_ad_show`")
						defer exec(t, "CREATE TABLE `"+name+"`.`sys_ad_show` LIKE `"+friendAcceptanceSource+"`.`sys_ad_show`")
					}
					s := auth.NewWAPAlbumBookViewState(instance)
					s.SiteID, s.ClassID, s.UserID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("886"), x(tc.user), x("http://fixture/"), x("2"), x("0")
					s.Site = &auth.WAPUserModel{}
					s.WML = &auth.WAPWMLContext{}
					values := map[string]string{"id": "3", "vpage": tc.page, "action": tc.action}
					charge, visit, tip, actionReads := 0, 0, 0, 0
					stop := errors.New("Response.End")
					var adError error
					p := auth.WAPAlbumBookViewPageSteps{ReferenceTemplate: tc.ref,
						RequestValue: func(k legacy.Text) (legacy.Text, error) {
							if k.String() == "action" {
								actionReads++
							}
							return x(values[k.String()]), nil
						},
						SiteNumber: func(_ any, k string) (int64, error) { return 1000, nil }, Query: func() (legacy.Text, error) { return x("fixture query"), nil }, RewriteOpen: func() (legacy.Text, error) { return x("0"), nil },
						CheckViewSubMoney: func(_, _, _ legacy.Text) error { charge++; return nil }, ShowTip: func(_, _ legacy.Text) error { tip++; return stop },
						NewPhotos: func(i legacy.Text) (any, error) { return runtime.NewAlbumBookViewBLL(i, false, tc.ref) }, NewReplies: func(i legacy.Text) (any, error) { return runtime.NewAlbumBookViewBLL(i, true, tc.ref) }, NewAds: func(i legacy.Text) (any, error) { return runtime.NewAdShowBLL(ctx, i) },
						Click: func(o any, site, id, kind legacy.Text) error {
							return o.(*WAPAlbumBookViewBLL).Click(ctx, site, id, kind)
						}, Book: func(o any, id int64) (*auth.WAPAlbumBook, error) { return o.(*WAPAlbumBookViewBLL).Book(ctx, id) },
						UpdateSQL: func(q legacy.Text) error { return main.UpdateSQLAlbumHead(ctx, q) }, SetReferenceHead: func(img legacy.Text, user int64) error { return main.dal.connection.SetAlbumHead(ctx, img, user) },
						Ad: func(o any, w legacy.Text) (*auth.WAPAdShowModel, error) {
							ad, err := o.(*WAPAdShowBLL).GetAlbumModelBySQL(w, tc.ref)
							adError = err
							return ad, err
						},
						PreNext: func(o any, start, site, class, id, order legacy.Text) (*legacy.Text, error) {
							return o.(*WAPAlbumBookViewBLL).PreNext(ctx, start, site, class, id, order, func() (legacy.Text, error) { return x("0"), nil })
						},
						Replies: func(o any, q auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
							return o.(*WAPAlbumBookViewBLL).Replies(ctx, q)
						},
						IndexOf: func(a, b legacy.Text) (int, error) {
							for i := 0; i+len(b) <= len(a); i++ {
								if slices.Equal(a[i:i+len(b)], b) {
									return i, nil
								}
							}
							return -1, nil
						},
						PageLink: auth.WAPGetPageContentLink, Visit: func(legacy.Text) error { visit++; return nil },
						IsPending: func(err error) bool {
							return err == stop || errors.Is(err, auth.ErrWAPAlbumBookViewPending) || errors.Is(err, ErrWAPUserPersonalWritePending) || errors.Is(err, ErrWAPAdShowStoragePending)
						}, ExceptionText: func(err error) (legacy.Text, error) { return nil, fmt.Errorf("uncaptured first exception: %w", err) },
					}
					if tc.ref {
						p.PageLink = auth.WAPReferenceGetPageContentLink
					}
					writesBefore := writes.Load()
					err := auth.LoadWAPAlbumBookViewPage(s, p)
					if failAd {
						// The production ad DAL maps missing-table 1146 to Pending;
						// the HTTP binding propagates it rather than fabricating a
						// CLR exception or displaying a success/error page.
						if !errors.Is(err, ErrWAPAdShowStoragePending) || !errors.Is(adError, ErrWAPAdShowStoragePending) || s.ERROR.String() != "" || s.INFO.String() != "OK" || visit != 0 {
							t.Fatal("real later DAL Pending must preserve earlier writes", err, s.ERROR, visit, adError)
						}
					} else if tc.tip {
						if err != stop || tip != 1 || visit != 0 {
							t.Fatal("permission termination", err, tip, visit)
						}
					} else if err != nil || s.ERROR.String() != "" || visit != 1 || len(s.Replies) != 1 || s.Replies[0].Content.String() != "native reply" || len(s.Files) != 2 || !strings.Contains(s.PreNextTitle.String(), "&amp;id=2") {
						t.Fatal("real page DAL continuation", err, s.ERROR, visit, s.Replies, s.PreNextTitle)
					}
					if charge != 1 || clickValue(t, 3) != tc.wantClick || headValue(t, 42) != tc.wantHead || headValue(t, 43) != "keep.gif" {
						t.Fatal("actual write result", charge, clickValue(t, 3), headValue(t, 42), headValue(t, 43))
					}
					if (tc.user != "42" || tc.tip) && actionReads != 0 {
						t.Fatal("action evaluated for nonowner/tip")
					}
					wantWrites := int64(1)
					if tc.page == "2" {
						wantWrites = 0
					}
					if tc.wantHead != "old.gif" {
						wantWrites++
					}
					if writes.Load()-writesBefore != wantWrites {
						t.Fatal("completed UPDATE count", writes.Load()-writesBefore, wantWrites)
					}
				})
			}
			t.Run("typed-avatar-unicode-and-overflow-pending", func(t *testing.T) {
				reset(t, 0, 0, int64(9))
				img := x(strings.Repeat("\U0001f600", 50))
				if err := main.dal.connection.SetAlbumHead(ctx, img, 42); err != nil || headValue(t, 42) != img.String() {
					t.Fatal(err, headValue(t, 42))
				}
				n := writes.Load()
				if err := main.dal.connection.SetAlbumHead(ctx, x(strings.Repeat("x", 101)), 42); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) || writes.Load() != n || headValue(t, 42) != img.String() {
					t.Fatal("wide native write must stay pending", err)
				}
			})
		})
	}
}
