package httpapp

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const albumCommentHTTPInsert = "INSERT INTO `wap_albumre` (`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`ischeck`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?)"
const albumCommentHTTPCounter = "UPDATE `wap_album` SET `book_re`=`book_re`+1 WHERE `userid`=? AND `id`=?"

func albumCommentHTTPNativeCommandAllowed(query string) bool {
	if query == albumCommentHTTPInsert || query == albumCommentHTTPCounter || query == "SELECT LAST_INSERT_ID()" {
		return true
	}
	// Preserve the detail policy, but exclude every detail mutation here.
	return !albumHTTPNativeWrites[query] && albumHTTPNativeCommandAllowed(query)
}

type albumCommentHTTPNativeGuard struct{ albumHTTPNativeGuard }

func (g *albumCommentHTTPNativeGuard) check(ctx context.Context, c driver.Conn, query string) (err error) {
	defer func() {
		if err != nil {
			g.failed(err)
		}
	}()
	if !albumHTTPNativeOwned(g.name) {
		return errors.New("invalid owned Album comment database")
	}
	if query == "" {
		// This shared connection initializer admits no application SQL.
		initializer := albumHTTPNativeGuard{name: g.name}
		return initializer.check(ctx, c, "")
	}
	if err := albumHTTPNativeIdentity(ctx, c, g.name, true); err != nil {
		return err
	}
	if !albumCommentHTTPNativeCommandAllowed(query) {
		return fmt.Errorf("unreviewed Album comment HTTP command: %s", query)
	}
	return nil
}

func (g *albumCommentHTTPNativeGuard) observe(ctx context.Context, c driver.Conn, query string, args []driver.NamedValue, result driver.Result, err error) {
	if query != albumCommentHTTPInsert && query != albumCommentHTTPCounter {
		g.albumHTTPNativeGuard.observe(ctx, c, query, args, result, err)
		return
	}
	if errors.Is(err, driver.ErrSkip) {
		return
	}
	if err != nil {
		g.failed(err)
		return
	}
	if result == nil {
		g.failed(errors.New("comment mutation result missing"))
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		g.failed(err)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.writes = append(g.writes, fmt.Sprintf("%s; affected=%d", query, n))
}

func TestAlbumCommentHTTPNativeCommandBoundary(t *testing.T) {
	t.Run("only-comment-mutations", func(t *testing.T) {
		for _, query := range []string{albumCommentHTTPInsert, albumCommentHTTPCounter} {
			if !albumCommentHTTPNativeCommandAllowed(query) || albumCommentHTTPNativeCommandAllowed(query+" ") || albumHTTPNativeCommandAllowed(query) {
				t.Fatal("comment/detail scope differs", query)
			}
		}
		for query := range albumHTTPNativeWrites {
			if albumCommentHTTPNativeCommandAllowed(query) {
				t.Fatal("detail mutation admitted", query)
			}
		}
		for query := range albumHTTPNativeSharedWrites {
			if !albumCommentHTTPNativeCommandAllowed(query) {
				t.Fatal("shared login/Visit rejected", query)
			}
		}
		for query := range favoritesHTTPNativeWrites {
			if albumCommentHTTPNativeCommandAllowed(query) {
				t.Fatal("favorite mutation admitted", query)
			}
		}
		for query := range guestbookHTTPNativeWriteSQL {
			if albumCommentHTTPNativeCommandAllowed(query) != albumHTTPNativeSharedWrites[query] {
				t.Fatal("guestbook mutation admitted", query)
			}
		}
	})
	t.Run("reader-and-foreign-scope", func(t *testing.T) {
		for _, q := range []string{"SELECT LAST_INSERT_ID()", "SELECT `devid` FROM `wap_albumre` WHERE `bookid`=CAST(? AS DECIMAL(38,0))", "SHOW CREATE TABLE `wap_albumre`"} {
			if !albumCommentHTTPNativeCommandAllowed(q) {
				t.Fatal(q)
			}
		}
		for _, q := range []string{"DROP DATABASE x", "GRANT ALL ON *.* TO root", "UPDATE `" + guestbookChainSource + "`.`wap_album` SET book_re=0", "SELECT * FROM `" + guestbookChainSource + "`.`wap_albumre`", "INSERT INTO wap_albumre VALUES(1)", "SELECT LAST_INSERT_ID(100)", "SELECT LAST_INSERT_ID(); DELETE FROM user", "UPDATE `wap_album` SET `book_re`=`book_re`+1", "SELECT * FROM mysql.user", "BEGIN", "COMMIT", "SET SESSION autocommit=0"} {
			if albumCommentHTTPNativeCommandAllowed(q) {
				t.Fatal(q)
			}
		}
	})
	t.Run("per-command-identity", func(t *testing.T) {
		name := albumHTTPNativePrefix + strings.Repeat("b", 32)
		values := []driver.Value{name, guestbookChainUUID, "root@localhost", "13306", "1", "+08:00", "NONE", guestbookChainStrict, guestbookChainNow.Format("2006-01-02 15:04:05.000000")}
		g := &albumCommentHTTPNativeGuard{albumHTTPNativeGuard: albumHTTPNativeGuard{name: name}}
		c := &albumHTTPNativeIdentityConn{values: values}
		for _, q := range []string{albumCommentHTTPCounter, albumCommentHTTPInsert} {
			if err := g.check(context.Background(), c, q); err != nil {
				t.Fatal(err)
			}
		}
		if c.reads != 2 {
			t.Fatal(c.reads)
		}
		for _, name := range []string{"", guestbookChainSource, "kelin", albumHTTPNativePrefix + strings.Repeat("g", 32)} {
			badGuard := &albumCommentHTTPNativeGuard{albumHTTPNativeGuard: albumHTTPNativeGuard{name: name}}
			badValues := append([]driver.Value(nil), values...)
			badValues[0] = name
			if err := badGuard.check(context.Background(), &albumHTTPNativeIdentityConn{values: badValues}, albumCommentHTTPInsert); err == nil {
				t.Fatal("non-owned database admitted", name)
			}
		}
		for i := range values {
			bad := append([]driver.Value(nil), values...)
			bad[i] = "wrong"
			if err := g.check(context.Background(), &albumHTTPNativeIdentityConn{values: bad}, albumCommentHTTPInsert); err == nil {
				t.Fatal(i)
			}
		}
	})
}
