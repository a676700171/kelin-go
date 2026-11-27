package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const linkAdminOwnedPrefix = "kelin_link_admin_accept_"

var linkAdminCloneAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func linkAdminOwnedName(name string) bool {
	suffix := strings.TrimPrefix(name, linkAdminOwnedPrefix)
	_, err := hex.DecodeString(suffix)
	return strings.HasPrefix(name, linkAdminOwnedPrefix) && len(suffix) == 32 && err == nil && strings.ToLower(suffix) == suffix
}

func linkAdminCloneDDLMatches(observed, initial string) bool {
	if initial == "" {
		return false
	}
	stable := func(ddl string) string {
		if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
			return ddl[:i] + linkAdminCloneAllocator.ReplaceAllString(ddl[i:], "")
		}
		return ddl
	}
	return stable(observed) == stable(initial)
}

func TestWAPLinkAdminListCloneDDLWitness(t *testing.T) {
	initial := strings.Replace(linkAddDDL, " ENGINE=InnoDB", " ENGINE=InnoDB AUTO_INCREMENT=731", 1)
	for _, ddl := range []string{initial, linkAddDDL, strings.Replace(initial, "AUTO_INCREMENT=731", "AUTO_INCREMENT=6", 1)} {
		if !linkAdminCloneDDLMatches(ddl, initial) {
			t.Fatal("moving clone allocator rejected")
		}
	}
	for _, delta := range [][2]string{
		{"varchar(255) COLLATE", "varchar(255) CHARACTER SET utf8mb4 COLLATE"},
		{"`userid` bigint DEFAULT '0'", "`userid` bigint NOT NULL DEFAULT '0'"},
		{"`book_date` datetime DEFAULT NULL", "`book_date` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"UNIQUE KEY `PK_wap_link`", "PRIMARY KEY"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{" DEFAULT CHARSET=", "  DEFAULT CHARSET="},
		{"AUTO_INCREMENT,", "AUTO_INCREMENT=9,"},
		{"CREATE TABLE `wap_link`", "CREATE TABLE `other`"},
	} {
		changed := strings.Replace(initial, delta[0], delta[1], 1)
		if changed == initial || linkAdminCloneDDLMatches(changed, initial) {
			t.Fatal("changed clone witness accepted", delta)
		}
	}
	if linkAdminCloneDDLMatches("", "") {
		t.Fatal("missing initial witness accepted")
	}
	clone := strings.Replace(initial, "varchar(255) COLLATE", "varchar(255) CHARACTER SET utf8mb4 COLLATE", 1)
	if !linkAdminCloneDDLMatches(clone, clone) || linkAdminCloneDDLMatches(clone, initial) || linkAdminCloneDDLMatches(initial, clone) {
		t.Fatal("clone cleanup witness did not retain exact initial spelling")
	}
}

// Only a fresh owned catalog can reach the production storage methods.
// Source catalog DDL is read for provenance; none of its rows are read or written.
func TestWAPLinkAdminNativeMySQL(t *testing.T) {
	if os.Getenv("KELIN_LINK_ADMIN_NATIVE") != "1" {
		t.Skip("explicit owned native Link management MySQL acceptance")
	}
	if os.Getenv(linkNativePassword) == "" {
		t.Fatal("isolated Link management credential unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	controlDB, control, err := linkNativeControl(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer controlDB.Close()
	defer control.Close()
	proofs := map[string]func(string) bool{
		"wap_link": linkAddDDLProven, "class": linkReturnClassDDLProven, "systype": linkClassConfigAllSystypeDDLProven,
		"user": albumHeadDDLProven, "sys_wap_files": albumUploadLogDDLProven,
	}
	tables := []string{"wap_link", "class", "systype", "user", "sys_wap_files"}
	ddls := map[string]string{}
	for _, table := range tables {
		var observed, ddl string
		if err := control.QueryRowContext(ctx, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&observed, &ddl); err != nil || observed != table || !proofs[table](ddl) {
			t.Fatalf("source metadata not qualified: %s, %v", table, err)
		}
		ddls[table] = ddl
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	name := linkAdminOwnedPrefix + hex.EncodeToString(nonce[:])
	if !linkAdminOwnedName(name) {
		t.Fatal("invalid owned name")
	}
	var exists int
	if err := control.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("catalog not absent", err)
	}
	if _, err := control.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	t.Log("LINK_ADMIN_CREATE_INTENT", name)
	cfg := linkNativeConfig(name)
	cfg.MaxOpenConnections, cfg.MaxIdleConnections = 1, 1
	created := map[string]bool{}
	cloneDDLs := map[string]string{}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if !linkAdminOwnedName(name) {
			t.Error("cleanup name invalid")
			return
		}
		if err := linkNativeIdentity(clean, control, ""); err != nil {
			t.Error(err)
			return
		}
		rows, err := control.QueryContext(clean, "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", name)
		if err != nil {
			t.Error(err)
			return
		}
		seen := 0
		valid := true
		for rows.Next() {
			var table, kind string
			if err := rows.Scan(&table, &kind); err != nil || !created[table] || kind != "BASE TABLE" {
				valid = false
				break
			}
			seen++
		}
		err = rows.Err()
		rows.Close()
		if !valid || err != nil || seen != len(created) {
			t.Error("cleanup table membership changed", err)
			return
		}
		for _, obj := range []struct{ table, column string }{
			{"information_schema.TRIGGERS", "TRIGGER_SCHEMA"}, {"information_schema.ROUTINES", "ROUTINE_SCHEMA"}, {"information_schema.EVENTS", "EVENT_SCHEMA"},
		} {
			var n int
			if err := control.QueryRowContext(clean, "SELECT COUNT(*) FROM "+obj.table+" WHERE "+obj.column+"=?", name).Scan(&n); err != nil || n != 0 {
				t.Error("cleanup extra object", err)
				return
			}
		}
		for table := range created {
			var observed, ddl string
			if err := control.QueryRowContext(clean, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&observed, &ddl); err != nil || observed != table || !linkAdminCloneDDLMatches(ddl, cloneDDLs[table]) {
				t.Error("cleanup metadata changed", table, err)
				return
			}
		}
		if _, err := control.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error(err)
			return
		}
		if err := control.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&exists); err != nil || exists != 0 {
			t.Error("owned catalog remained", err)
			return
		}
		t.Log("LINK_ADMIN_DROPPED_ABSENT", name)
		for table, before := range ddls {
			var observed, after string
			if err := control.QueryRowContext(clean, "SHOW CREATE TABLE `"+friendAcceptanceSource+"`.`"+table+"`").Scan(&observed, &after); err != nil || after != before {
				t.Error("source metadata changed", table, err)
				return
			}
		}
		t.Log("LINK_ADMIN_SOURCE_DDL_UNCHANGED")
	}()
	fixture, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	for _, table := range tables {
		// LIKE preserves source metadata flags that replaying SHOW CREATE can change.
		if _, err := control.ExecContext(ctx, "CREATE TABLE `"+name+"`.`"+table+"` LIKE `"+friendAcceptanceSource+"`.`"+table+"`"); err != nil {
			t.Fatal("create owned table", table, err)
		}
		created[table] = true
		var observed, ddl string
		if err := control.QueryRowContext(ctx, "SHOW CREATE TABLE `"+name+"`.`"+table+"`").Scan(&observed, &ddl); err != nil || observed != table {
			t.Fatal("read initial clone metadata", table, err)
		}
		cloneDDLs[table] = ddl
		if !proofs[table](ddl) {
			t.Fatal("initial clone metadata not qualified", table)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := fixture.ExecContext(ctx, q, args...); err != nil {
			t.Fatal("seed owned fixture", err)
		}
	}
	exec("INSERT INTO `systype` (`typeid`,`typename`,`typepath`) VALUES (6,'link','link/index.aspx'),(7,'other','bbs/index.aspx')")
	exec("INSERT INTO `class` (`classid`,`userid`,`classname`,`typeid`,`total`) VALUES (8,1000,'target',6,99),(9,1000,'other-column',6,77),(10,2000,'other-site',6,66)")
	exec("INSERT INTO `wap_link` (`id`,`userid`,`book_classid`,`book_title`,`ishidden`) VALUES (1,1000,8,'target-a',1),(2,1000,8,'target-b',1),(3,1000,9,'other-column',1),(4,2000,10,'other-site',1),(5,1000,8,'null-state',NULL)")
	exec("INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`myspace`) VALUES (1000,1000,'owned-link-site','owner','fixture',50),(2000,2000,'other-link-site','other','fixture',90)")
	guard := func(ctx context.Context, c driver.Conn, q string) error {
		if q == "" {
			e, ok := c.(driver.ExecerContext)
			if !ok {
				return fmt.Errorf("owned session executor missing")
			}
			if _, err := e.ExecContext(ctx, "SET SESSION time_zone='+08:00',sql_mode='STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION',autocommit=1", nil); err != nil {
				return err
			}
		}
		allowed := q == "" || q == linkViewWriteSessionSQL || q == wapLinkClassTotalRefreshSQL ||
			q == linkListSessionSQL || q == linkLatestModelSQL || q == linkLatestUpdateSQL ||
			q == linkAddSessionSQL || q == linkAddLatest18InsertSQL || q == "SELECT LAST_INSERT_ID()" ||
			q == "SET SESSION information_schema_stats_expiry=0" ||
			q == "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'" ||
			q == bbsUpdateSessionSQL || q == wapLinkUploadLogInsertSQL ||
			q == "UPDATE `user` SET `myspace`=51 WHERE `userid`=1000" ||
			q == "UPDATE `user` SET `myspace`=52 WHERE `userid`=1000" ||
			q == "UPDATE `user` SET `myspace`=53 WHERE `userid`=1000" ||
			q == "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()" ||
			q == "SHOW GRANTS" || q == "SELECT @@global.partial_revokes"
		for _, table := range tables {
			allowed = allowed || q == "SHOW CREATE TABLE `"+table+"`" ||
				q == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'"
		}
		for _, cmd := range []string{
			"update wap_link set ishidden=0 where userid=1000 and id=1",
			"update wap_link set ishidden=0 where userid=1000 and ishidden <>0",
		} {
			for _, column := range []int64{0, 8} {
				plan, err := planWAPLinkAdminListWriteForScope(legacy.TextFromString(cmd), &wapLinkAdminListWriteScope{1000, column})
				if err == nil {
					allowed = allowed || q == plan.query
				}
			}
		}
		for _, cmd := range []string{"update wap_link set ishidden=0 where id=4", "update wap_link set ishidden=1 where ishidden <>1"} {
			plan, err := planWAPLinkAdminList00Write(legacy.TextFromString(cmd))
			if err == nil {
				allowed = allowed || q == plan.query
			}
		}
		if !allowed {
			return fmt.Errorf("outside owned review SQL allowance")
		}
		reader, ok := c.(driver.QueryerContext)
		if !ok {
			return fmt.Errorf("owned identity reader missing")
		}
		rows, err := reader.QueryContext(ctx, linkNativeIdentitySQL, nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		v := make([]driver.Value, 7)
		if err := rows.Next(v); err != nil {
			return err
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(v[0]) != name || text(v[1]) != friendAcceptanceUUID || text(v[2]) != "root@localhost" || text(v[3]) != "13306" || text(v[4]) != "+08:00" || text(v[5]) != "1" {
			return fmt.Errorf("owned review identity differs")
		}
		return nil
	}
	commands, err := database.OpenGuardedLegacyCommandPool(cfg, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer commands.Close()
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: fixture, Timeout: 10 * time.Second}, commands, time.Now)
	b, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	read := func() string {
		t.Helper()
		rows, err := fixture.QueryContext(ctx, "SELECT `id`,`ishidden` FROM `wap_link` ORDER BY `id`")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id int
			var state sql.NullInt64
			if err := rows.Scan(&id, &state); err != nil {
				t.Fatal(err)
			}
			value := "NULL"
			if state.Valid {
				value = fmt.Sprint(state.Int64)
			}
			out = append(out, fmt.Sprintf("%d:%s", id, value))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return strings.Join(out, ",")
	}
	check := func(want string) {
		t.Helper()
		if got := read(); got != want {
			t.Fatalf("review readback: %s != %s", got, want)
		}
	}
	x := legacy.TextFromString
	const single = "update wap_link set ishidden=0 where userid=1000 and id=1"
	t.Run("class-single-and-noop-matched", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			n, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x(single), 1000, 8)
			if err != nil || n != 1 {
				t.Fatal("matched rows", n, err)
			}
		}
		check("1:0,2:1,3:1,4:1,5:NULL")
	})
	t.Run("class-bulk-preserves-other-column-and-site", func(t *testing.T) {
		n, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x("update wap_link set ishidden=0 where userid=1000 and ishidden <>0"), 1000, 8)
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		check("1:0,2:0,3:1,4:1,5:NULL")
	})
	t.Run("wrong-site-and-column-cannot-mutate", func(t *testing.T) {
		if _, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x(single), 2000, 8); err == nil {
			t.Fatal("accepted foreign site command")
		}
		if n, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x(single), 1000, 9); err != nil || n != 0 {
			t.Fatal("wrong column", n, err)
		}
		check("1:0,2:0,3:1,4:1,5:NULL")
	})
	t.Run("site-bulk-and-super-admin-separate", func(t *testing.T) {
		n, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, x("update wap_link set ishidden=0 where userid=1000 and ishidden <>0"), 1000, 0)
		if err != nil || n != 1 {
			t.Fatal(n, err)
		}
		check("1:0,2:0,3:0,4:1,5:NULL")
		if n, err := b.UpdateWAPLinkAdminList00SQL(ctx, x("update wap_link set ishidden=0 where id=4")); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		if n, err := b.UpdateWAPLinkAdminList00SQL(ctx, x("update wap_link set ishidden=1 where ishidden <>1")); err != nil || n != 4 {
			t.Fatal(n, err)
		}
		check("1:1,2:1,3:1,4:1,5:NULL")
	})
	t.Run("class-total-authoritative-and-scoped", func(t *testing.T) {
		class := &auth.WAPClassModel{UserID: 1000, ClassID: 8, TypeID: 6, TypePath: x("link/index.aspx")}
		refresh := func() {
			t.Helper()
			if err := runtime.RefreshWAPLinkClassTotal(ctx, func() (legacy.Text, error) { return x("kelinkWAP_Check"), nil }, 1000, 8, class); err != nil {
				t.Fatal(err)
			}
		}
		refresh()
		refresh()
		var a, b, c int
		if err := fixture.QueryRowContext(ctx, "SELECT (SELECT total FROM class WHERE classid=8),(SELECT total FROM class WHERE classid=9),(SELECT total FROM class WHERE classid=10)").Scan(&a, &b, &c); err != nil || a != 3 || b != 77 || c != 66 {
			t.Fatal("total sentinel", a, b, c, err)
		}
		exec("UPDATE `class` SET `typeid`=7,`total`=44 WHERE `classid`=8")
		refresh()
		if err := fixture.QueryRowContext(ctx, "SELECT total FROM class WHERE classid=8").Scan(&a); err != nil || a != 44 {
			t.Fatal("changed type mutated", a, err)
		}
	})
	t.Run("latest-record-nineteen-parameter-write-readback", func(t *testing.T) {
		exec("INSERT INTO `wap_link` (`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID`,`HangBiaoShi`,`redirectURL`,`book_img`,`book_file`) VALUES (6,1000,8,'before','original author','original pub','before content',2,3,'2026-11-25 12:34:00',1,2,0,'2026-11-24 03:04:05.123',4,7,9,'','images/real-logo.png','images/a.png|images/b.png')")
		links, err := runtime.NewLinkBLL(x("kelinkWAP_Check"))
		if err != nil {
			t.Fatal(err)
		}
		before, err := links.GetLatestModel(ctx, 6)
		if err != nil || before == nil || before.ID != 6 || before.UserID != 1000 || before.ClassID != 8 {
			t.Fatal("latest original record missing", err)
		}
		model := *before
		model.Title, model.Author, model.Pub, model.Content = x("changed title"), x("changed author"), x("https://changed.test"), x("changed content")
		model.RedirectURL, model.MakerID = x("/link/book_list.html?siteid=1000&amp;classid=8"), 42
		if err := links.UpdateLatest(ctx, &model); err != nil {
			t.Fatal("latest update failed", err)
		}
		after, err := links.GetLatestModel(ctx, 6)
		if err != nil || after == nil || !reflect.DeepEqual(after, &model) {
			t.Fatal("latest full record readback differs", err)
		}
		if after.Image.String() != "images/real-logo.png" || after.File.String() != "images/a.png|images/b.png" ||
			!reflect.DeepEqual(after.LastTime, before.LastTime) || after.Re != before.Re || after.Click != before.Click {
			t.Fatal("ordinary editor changed preserved fields")
		}
		// The latest DAL is void: a same-value update and a missing row remain
		// successful commands, not a fabricated affected-row business failure.
		if err := links.UpdateLatest(ctx, after); err != nil {
			t.Fatal("same-value latest update failed", err)
		}
		absent := *after
		absent.ID = 999999
		if err := links.UpdateLatest(ctx, &absent); err != nil {
			t.Fatal("void zero-row update differs", err)
		}
	})
	t.Run("latest-invalid-input-has-no-owned-record-write", func(t *testing.T) {
		links, err := runtime.NewLinkBLL(x("kelinkWAP_Check"))
		if err != nil {
			t.Fatal(err)
		}
		before, err := links.GetLatestModel(ctx, 6)
		if err != nil || before == nil {
			t.Fatal("owned latest read failed", err)
		}
		for _, field := range []string{"image", "redirect", "files"} {
			invalid := *before
			switch field {
			case "image":
				invalid.Image = x(strings.Repeat("x", 201))
			case "redirect":
				invalid.RedirectURL = x(strings.Repeat("x", 201))
			case "files":
				invalid.File = legacy.Text{0xd800}
			}
			if err := links.UpdateLatest(ctx, &invalid); err == nil {
				t.Fatal("invalid latest field accepted", field)
			}
			after, err := links.GetLatestModel(ctx, 6)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("invalid latest input changed stored record", field, err)
			}
		}
	})
	t.Run("latest-add-eighteen-parameter-insert-readback", func(t *testing.T) {
		links, err := runtime.NewLinkBLL(x("kelinkWAP_Check"))
		if err != nil {
			t.Fatal(err)
		}
		before, err := links.GetLatestModel(ctx, 6)
		if err != nil || before == nil {
			t.Fatal("owned latest seed missing", err)
		}
		for _, nullable := range []bool{false, true} {
			model := *before
			model.ID = 0
			model.Title, model.Author = x("fresh Add18"), x("owner")
			model.Pub, model.Content = x("https://fresh.example/?a=1&b=2"), x("fresh content")
			model.Image = x("upload/1000/2026/11/logo.png")
			model.File = x(strings.Repeat("upload/1000/2026/11/slider.png|", 250))
			model.RedirectURL = x("/link/book_list.html?siteid=1000&amp;classid=8")
			if nullable {
				model.Image, model.File, model.RedirectURL = nil, nil, nil
			}
			id, err := links.AddLatest18(ctx, &model)
			if err != nil || id <= 6 {
				t.Fatal("latest insert failed", id, err)
			}
			after, err := links.GetLatestModel(ctx, int64(id))
			if err != nil || after == nil {
				t.Fatal("latest inserted record missing", err)
			}
			want := model
			want.ID, want.LastTime = int64(id), after.LastTime
			if nullable {
				// The latest mapper explicitly converts DBNull text to empty.
				want.Image, want.File, want.RedirectURL = x(""), x(""), x("")
			}
			if !reflect.DeepEqual(after, &want) {
				t.Fatal("latest Add18 full record readback differs")
			}
			var image, files, redirect, last sql.NullString
			if err := fixture.QueryRowContext(ctx, "SELECT `book_img`,`book_file`,`redirectURL`,`last_time` FROM `wap_link` WHERE `id`=?", id).Scan(&image, &files, &redirect, &last); err != nil {
				t.Fatal(err)
			}
			if last.Valid || image.Valid == nullable || files.Valid == nullable || redirect.Valid == nullable {
				t.Fatal("latest insert lost NULL/default distinction", nullable, image.Valid, files.Valid, redirect.Valid, last.Valid)
			}
		}
		after, err := links.GetLatestModel(ctx, 6)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("Add18 changed the pre-existing owned record", err)
		}
	})
	t.Run("latest-upload-quota-log-readback-and-partial-prefix", func(t *testing.T) {
		owner, err := NewWAPLinkUploadAccounting(WAPLinkUploadAccountingScope{SiteID: 1000, UserID: 42, ColumnID: 8, IsCheck: 1}, b, func() (*WAPBLLConnection, error) {
			return runtime.Resolve(x("kelinkWAP_Check"))
		})
		if err != nil {
			t.Fatal(err)
		}
		for i, space := range []int64{51, 52} {
			in := WAPLinkUploadLogInput{Extension: x("..p.n.g"), SizeKB: int64(i), RelativePath: fmt.Sprintf("upload/1000/2026/11/26/42_123456%d.png", i)}
			if err := WriteWAPLinkUploadAccounting(ctx, owner, space, in); err != nil {
				t.Fatal("real upload accounting failed", err)
			}
			var observedSpace, foreignSpace int64
			if err := fixture.QueryRowContext(ctx, "SELECT (SELECT myspace FROM user WHERE userid=1000),(SELECT myspace FROM user WHERE userid=2000)").Scan(&observedSpace, &foreignSpace); err != nil || observedSpace != space || foreignSpace != 90 {
				t.Fatal("site-only SET readback differs", observedSpace, foreignSpace, err)
			}
		}
		rows, err := fixture.QueryContext(ctx, "SELECT userid,username,book_classid,book_title,book_ext,book_size,book_file,isCheck,book_date FROM sys_wap_files ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for rows.Next() {
			var site, class, check int64
			var actor, title, ext, size, file string
			var date sql.NullString
			if err := rows.Scan(&site, &actor, &class, &title, &ext, &size, &file, &check, &date); err != nil || site != 1000 || actor != "42" || class != 1 || title != "友链上传" || ext != "png" || size != "1" || check != 1 || date.Valid || file != fmt.Sprintf("link/upload/1000/2026/11/26/42_123456%d.png", count) {
				rows.Close()
				t.Fatal("latest eight-column upload log readback differs", count, err)
			}
			count++
		}
		err = rows.Err()
		rows.Close()
		if err != nil || count != 2 {
			t.Fatal("upload log count differs", count, err)
		}
		// The source commits quota before entering the helper that rejects nil
		// extension. Failure must preserve SET 53 and the two earlier log rows.
		bad := WAPLinkUploadLogInput{RelativePath: "upload/1000/2026/11/26/bad.png"}
		if err := WriteWAPLinkUploadAccounting(ctx, owner, 53, bad); err == nil {
			t.Fatal("nil log extension accepted")
		}
		var space, logs int64
		if err := fixture.QueryRowContext(ctx, "SELECT (SELECT myspace FROM user WHERE userid=1000),(SELECT COUNT(*) FROM sys_wap_files)").Scan(&space, &logs); err != nil || space != 53 || logs != 2 {
			t.Fatal("partial accounting prefix lost", space, logs, err)
		}
		bad.Extension, bad.RelativePath = x(".png"), "upload/2000/foreign.png"
		if err := owner.SaveUploadLog(ctx, bad); err == nil {
			t.Fatal("foreign upload path admitted")
		}
	})
}
