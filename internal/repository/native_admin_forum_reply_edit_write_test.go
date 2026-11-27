package repository

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

// These tests use the production connector and an in-memory protocol peer, not
// a SQL engine. They prove Save's real call order, never live database writes.
// The temporary tcp dial hook is fail-closed and must not run in parallel.
type replyEditWriteWireStep struct {
	query   string
	args    []any
	columns []string
	rows    [][]sql.NullString
	matched uint64
	failure string
}

type replyEditWriteWire struct {
	steps     []replyEditWriteWireStep
	position  atomic.Int64
	matched   atomic.Bool
	opens     atomic.Int32
	client    net.Conn
	server    net.Conn
	done      chan error
	closeOnce sync.Once
	command   *sql.DB
	read      *sql.DB
	result    error
}

func replyEditWriteWirePacket(conn net.Conn, sequence byte, body []byte) error {
	if len(body) == 0 || len(body) >= 1<<24 {
		return errors.New("reply edit fixture packet size")
	}
	packet := []byte{byte(len(body)), byte(len(body) >> 8), byte(len(body) >> 16), sequence}
	packet = append(packet, body...)
	for len(packet) > 0 {
		n, err := conn.Write(packet)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		packet = packet[n:]
	}
	return nil
}

func replyEditWriteWireRead(conn net.Conn, sequence byte) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, err
	}
	n := int(header[0]) | int(header[1])<<8 | int(header[2])<<16
	if header[3] != sequence || n < 1 || n > 1024*1024 {
		return nil, errors.New("reply edit fixture packet sequence/length")
	}
	body := make([]byte, n)
	_, err := io.ReadFull(conn, body)
	return body, err
}

func replyEditWriteWireText(body []byte, value string) []byte {
	n := len(value)
	switch {
	case n < 251:
		body = append(body, byte(n))
	case n <= 65535:
		body = append(body, 0xfc, byte(n), byte(n>>8))
	default:
		body = append(body, 0xfd, byte(n), byte(n>>8), byte(n>>16))
	}
	return append(body, value...)
}

func replyEditWriteWireField(name string) []byte {
	var body []byte
	for _, value := range []string{"def", "kelin", "", "", name, name} {
		body = replyEditWriteWireText(body, value)
	}
	// Raw CAST projections are strings; var-string also permits binary rows.
	return append(body, 0x0c, 0x2d, 0x00, 0xff, 0xff, 0xff, 0x00, 0xfd, 0x00, 0x00, 0x00, 0x00, 0x00)
}

func replyEditWriteWireEOF() []byte { return []byte{0xfe, 0, 0, 2, 0} }
func replyEditWriteWireOK(count uint64) []byte { return []byte{0, byte(count), 0, 2, 0, 0, 0} }

func replyEditWriteWireError(message string) []byte {
	return append([]byte{0xff, 0x6c, 0x06, '#', 'H', 'Y', '0', '0', '0'}, []byte(message)...)
}

func (w *replyEditWriteWire) handshake() error {
	const capabilities uint32 = 0x000ea20f
	body := append([]byte{10}, []byte("8.0.36-reply-edit-fixture\x00")...)
	body = append(body, 73, 0, 0, 0)
	body = append(body, []byte("12345678\x00")...)
	body = append(body, byte(capabilities&255), byte((capabilities>>8)&255), 45, 2, 0,
		byte((capabilities>>16)&255), byte((capabilities>>24)&255), 21)
	body = append(body, make([]byte, 10)...)
	body = append(body, []byte("abcdefghijkl\x00mysql_native_password\x00")...)
	if err := replyEditWriteWirePacket(w.server, 0, body); err != nil {
		return err
	}
	response, err := replyEditWriteWireRead(w.server, 1)
	if err != nil {
		return err
	}
	if len(response) < 33 {
		return errors.New("reply edit fixture short actual handshake")
	}
	flags := binary.LittleEndian.Uint32(response[:4])
	if flags&2 == 0 || flags&0x200 == 0 || flags&0x8000 == 0 || flags&8 == 0 || flags&0x800 != 0 {
		return errors.New("actual driver omitted CLIENT_FOUND_ROWS/protocol/database or requested TLS")
	}
	usernameEnd := 32 + strings.IndexByte(string(response[32:]), 0)
	if usernameEnd < 32 || string(response[32:usernameEnd]) != "reply_edit_fixture" || usernameEnd+1 >= len(response) {
		return errors.New("reply edit fixture actual principal differs")
	}
	authLength := int(response[usernameEnd+1])
	databaseStart := usernameEnd + 2 + authLength
	if databaseStart >= len(response) {
		return errors.New("reply edit fixture missing actual catalog")
	}
	databaseEnd := databaseStart + strings.IndexByte(string(response[databaseStart:]), 0)
	if databaseEnd < databaseStart || string(response[databaseStart:databaseEnd]) != "kelin" {
		return errors.New("reply edit fixture actual catalog differs")
	}
	w.matched.Store(true)
	return replyEditWriteWirePacket(w.server, 2, replyEditWriteWireOK(0))
}

func replyEditWriteWireValue(body []byte, offset *int) (string, error) {
	if *offset >= len(body) {
		return "", io.ErrUnexpectedEOF
	}
	n := int(body[*offset])
	*offset += 1
	switch n {
	case 0xfc:
		if len(body)-*offset < 2 { return "", io.ErrUnexpectedEOF }
		n = int(binary.LittleEndian.Uint16(body[*offset:]))
		*offset += 2
	case 0xfd:
		if len(body)-*offset < 3 { return "", io.ErrUnexpectedEOF }
		n = int(body[*offset]) | int(body[*offset+1])<<8 | int(body[*offset+2])<<16
		*offset += 3
	case 0xfe:
		if len(body)-*offset < 8 { return "", io.ErrUnexpectedEOF }
		value := binary.LittleEndian.Uint64(body[*offset:])
		if value > uint64(len(body)) { return "", errors.New("reply edit fixture oversized parameter") }
		n = int(value)
		*offset += 8
	case 0xfb, 0xff:
		return "", errors.New("reply edit fixture unexpected length encoding")
	}
	if n > len(body)-*offset { return "", io.ErrUnexpectedEOF }
	value := string(body[*offset:*offset+n])
	*offset += n
	return value, nil
}

func replyEditWriteWireArguments(body []byte, count int) ([]any, error) {
	bitmapLength := (count + 7) / 8
	if count < 1 || len(body) < 11+bitmapLength+2*count || body[5] != 0 || binary.LittleEndian.Uint32(body[6:10]) != 1 {
		return nil, errors.New("reply edit fixture malformed prepared execution")
	}
	bitmap := body[10:10+bitmapLength]
	if body[10+bitmapLength] != 1 {
		return nil, errors.New("reply edit fixture needs explicit parameter types")
	}
	types := body[11+bitmapLength:11+bitmapLength+2*count]
	offset := 11 + bitmapLength + 2*count
	args := make([]any, count)
	for i := range args {
		if bitmap[i/8]&(1<<uint(i%8)) != 0 { continue }
		switch types[2*i] {
		case 8:
			if len(body)-offset < 8 { return nil, io.ErrUnexpectedEOF }
			value := binary.LittleEndian.Uint64(body[offset:])
			if types[2*i+1] != 0 { return nil, errors.New("reply edit fixture unexpected unsigned parameter") }
			args[i], offset = int64(value), offset+8
		case 0xfd, 0xfe, 0xfc, 0x0f:
			value, err := replyEditWriteWireValue(body, &offset)
			if err != nil { return nil, err }
			args[i] = value
		default:
			return nil, fmt.Errorf("reply edit fixture unsupported parameter type %d", types[2*i])
		}
	}
	if offset != len(body) { return nil, errors.New("reply edit fixture trailing argument bytes") }
	return args, nil
}

func (w *replyEditWriteWire) reply(step replyEditWriteWireStep, prepared bool) error {
	if step.failure != "" {
		return replyEditWriteWirePacket(w.server, 1, replyEditWriteWireError(step.failure))
	}
	if len(step.columns) == 0 {
		return replyEditWriteWirePacket(w.server, 1, replyEditWriteWireOK(step.matched))
	}
	if len(step.columns) >= 251 { return errors.New("reply edit fixture projection too wide") }
	sequence := byte(1)
	send := func(body []byte) error {
		err := replyEditWriteWirePacket(w.server, sequence, body)
		sequence++
		return err
	}
	if err := send([]byte{byte(len(step.columns))}); err != nil { return err }
	for _, name := range step.columns {
		if err := send(replyEditWriteWireField(name)); err != nil { return err }
	}
	if err := send(replyEditWriteWireEOF()); err != nil { return err }
	for _, row := range step.rows {
		if len(row) != len(step.columns) { return errors.New("reply edit fixture row projection differs") }
		var body []byte
		if prepared { body = make([]byte, 1+(len(row)+9)/8) }
		for i, cell := range row {
			if !cell.Valid {
				if prepared { body[1+(i+2)/8] |= 1 << uint((i+2)%8) } else { body = append(body, 0xfb) }
			} else { body = replyEditWriteWireText(body, cell.String) }
		}
		if err := send(body); err != nil { return err }
	}
	return send(replyEditWriteWireEOF())
}

func (w *replyEditWriteWire) serve() error {
	if err := w.server.SetDeadline(time.Now().Add(15*time.Second)); err != nil { return err }
	if err := w.handshake(); err != nil { return err }
	statements := make(map[uint32]string)
	nextID := uint32(1)
	initialized := false
	for {
		body, err := replyEditWriteWireRead(w.server, 0)
		if err != nil {
			if errors.Is(err, io.EOF) && int(w.position.Load()) == len(w.steps) { return nil }
			return err
		}
		var query string
		var args []any
		prepared := false
		switch body[0] {
		case 1:
			if len(body) != 1 || int(w.position.Load()) != len(w.steps) || len(statements) != 0 { return errors.New("reply edit fixture quit before full script/statement disposal") }
			return nil
		case 3:
			query = string(body[1:])
			if !initialized {
				if query != "SET NAMES utf8mb4 COLLATE utf8mb4_bin" { return fmt.Errorf("reply edit fixture unexpected initialization %q", query) }
				initialized = true
				if err := replyEditWriteWirePacket(w.server, 1, replyEditWriteWireOK(0)); err != nil { return err }
				continue
			}
		case 0x16:
			query = string(body[1:])
			index := int(w.position.Load())
			if index >= len(w.steps) || query != w.steps[index].query || len(w.steps[index].args) == 0 {
				return fmt.Errorf("reply edit fixture unexpected prepare at %d: %q", index, query)
			}
			count := len(w.steps[index].args)
			statements[nextID] = query
			response := []byte{0, byte(nextID), byte(nextID>>8), byte(nextID>>16), byte(nextID>>24), 0, 0, byte(count), byte(count>>8), 0, 0, 0}
			nextID++
			if err := replyEditWriteWirePacket(w.server, 1, response); err != nil { return err }
			sequence := byte(2)
			for i := 0; i < count; i++ {
				if err := replyEditWriteWirePacket(w.server, sequence, replyEditWriteWireField("?")); err != nil { return err }
				sequence++
			}
			if err := replyEditWriteWirePacket(w.server, sequence, replyEditWriteWireEOF()); err != nil { return err }
			continue
		case 0x17:
			if len(body) < 10 { return errors.New("reply edit fixture short statement execution") }
			query = statements[binary.LittleEndian.Uint32(body[1:5])]
			index := int(w.position.Load())
			if query == "" || index >= len(w.steps) || query != w.steps[index].query { return errors.New("reply edit fixture unowned prepared statement") }
			args, err = replyEditWriteWireArguments(body, len(w.steps[index].args))
			if err != nil { return err }
			prepared = true
		case 0x19:
			if len(body) != 5 { return errors.New("reply edit fixture malformed statement close") }
			id := binary.LittleEndian.Uint32(body[1:])
			if _, ok := statements[id]; !ok { return errors.New("reply edit fixture unowned statement close") }
			delete(statements, id)
			continue
		default:
			return fmt.Errorf("reply edit fixture command outside finite protocol: %d", body[0])
		}
		index := int(w.position.Load())
		if index >= len(w.steps) || query != w.steps[index].query || !reflect.DeepEqual(args, w.steps[index].args) {
			return fmt.Errorf("reply edit fixture exact query/arguments differ at %d: %q", index, query)
		}
		step := w.steps[index]
		w.position.Add(1)
		if err := w.reply(step, prepared); err != nil { return err }
	}
}

func (w *replyEditWriteWire) finish() error {
	w.closeOnce.Do(func() {
		if w.command != nil { w.result = errors.Join(w.result, w.command.Close()) }
		if w.read != nil { w.result = errors.Join(w.result, w.read.Close()) }
		_ = w.client.Close()
		_ = w.server.Close()
		select {
		case err := <-w.done:
			w.result = errors.Join(w.result, err)
		case <-time.After(2*time.Second):
			w.result = errors.Join(w.result, errors.New("reply edit fixture peer did not stop"))
		}
		mysql.DeregisterDialContext("tcp")
	})
	return w.result
}

func newReplyEditWriteWireRepository(t *testing.T, steps []replyEditWriteWireStep, userDDL string) (*NativeAdminForumReplyEditRepository, *replyEditWriteWire) {
	t.Helper()
	client, server := net.Pipe()
	w := &replyEditWriteWire{steps: steps, client: client, server: server, done: make(chan error, 1)}
	const address = "reply-edit-wire.invalid:1"
	mysql.RegisterDialContext("tcp", func(ctx context.Context, actual string) (net.Conn, error) {
		if actual != address || ctx.Err() != nil || !w.opens.CompareAndSwap(0, 1) {
			return nil, errors.New("reply edit fixture rejects unknown address, canceled dial or extra connection")
		}
		return w.client, nil
	})
	go func() {
		err := w.serve()
		_ = w.server.Close()
		w.done <- err
	}()
	t.Cleanup(func() { if err := w.finish(); err != nil { t.Error(err) } })
	const passwordEnv = "KELIN_REPLY_EDIT_MEMORY_WIRE_TEST_PASSWORD"
	t.Setenv(passwordEnv, "synthetic-not-a-credential")
	cfg := config.MySQL{Host: "reply-edit-wire.invalid", Port: 1, Database: "kelin", Username: "reply_edit_fixture", PasswordEnv: passwordEnv, TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: time.Second, MaxOpenConnections: 1, MaxIdleConnections: 1}
	var err error
	w.read, err = database.Open(cfg)
	if err != nil { t.Fatal(err) }
	w.command, err = database.OpenLegacyCommandPool(cfg)
	if err != nil { t.Fatal(err) }
	if database.LegacyCommandUsesMatchedRows(w.read) || !database.LegacyCommandUsesMatchedRows(w.command) || w.read == w.command {
		t.Fatal("real production connector ownership/capability differs")
	}
	pool := NativeAdminDirectPool{ReadDB: w.read, CommandDB: w.command, Timeout: 5*time.Second, Binding: nativeAdminDirectTestBinding()}
	repo, err := NewNativeAdminForumReplyEditRepository(pool, userDDL)
	if err != nil { t.Fatal(err) }
	return repo, w
}

func replyEditWriteWireCells(values ...string) []sql.NullString {
	cells := make([]sql.NullString, len(values))
	for i, value := range values { cells[i] = sql.NullString{String: value, Valid: true} }
	return cells
}

func replyEditWriteWireGuard(ddl, userDDL string) []replyEditWriteWireStep {
	return []replyEditWriteWireStep{
		{query: "SELECT @@max_allowed_packet", columns: []string{"max_allowed_packet"}, rows: [][]sql.NullString{replyEditWriteWireCells("67108864")}},
		{query: "SHOW CREATE TABLE `wap_bbsre`", columns: []string{"Table", "Create Table"}, rows: [][]sql.NullString{replyEditWriteWireCells("wap_bbsre", ddl)}},
		{query: "SHOW GRANTS", columns: []string{"Grants"}, rows: [][]sql.NullString{replyEditWriteWireCells("GRANT TRIGGER ON `kelin`.`wap_bbsre` TO `fixture`@`localhost`")}},
		{query: "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbsre'", columns: []string{"COUNT(*)"}, rows: [][]sql.NullString{replyEditWriteWireCells("0")}},
		{query: "SHOW CREATE TABLE `wap_bbsre`", columns: []string{"Table", "Create Table"}, rows: [][]sql.NullString{replyEditWriteWireCells("wap_bbsre", ddl)}},
		{query: "SHOW CREATE TABLE `user`", columns: []string{"Table", "Create Table"}, rows: [][]sql.NullString{replyEditWriteWireCells("user", userDDL)}},
	}
}

func replyEditWriteWireUpdate(columns []string, actor, owner []sql.NullString, before *NativeAdminForumReplyEditSnapshot, content string) (string, []any) {
	setNames := strings.Split("devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi", ",")
	setValues := []string{"7", "8", "nickname", "9", "101", content, "2026-11-20 12:34:56", "12", "0", "3"}
	query := "UPDATE `wap_bbsre` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET "
	args := []any{int64(8), int64(7)}
	for i, name := range setNames {
		if i > 0 { query += "," }
		query += "t.`" + name + "`=?"
		args = append(args, setValues[i])
	}
	query += " WHERE t.`id`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL) AND o.`siteid`=? AND o.`userid`=o.`siteid` AND (o.`LockUser`<>1 OR o.`LockUser` IS NULL)"
	args = append(args, int64(71), int64(7), "04", int64(7))
	targetNames := strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,isCheck,HangBiaoShi,isdown,reply", ",")
	for _, row := range []struct { alias string; names []string; cells []sql.NullString }{{"a", columns, actor}, {"o", columns, owner}, {"t", targetNames, before.Cells[:]}} {
		for i, name := range row.names {
			query += " AND BINARY " + row.alias + ".`" + name + "` <=> BINARY ?"
			if row.cells[i].Valid { args = append(args, row.cells[i].String) } else { args = append(args, nil) }
		}
	}
	return query, args
}

func replyEditWriteWirePlan(t *testing.T, scenario, content string) ([]replyEditWriteWireStep, string, *NativeAdminForumReplyEditSnapshot, *NativeAdminForumReplyEditSnapshot, int) {
	t.Helper()
	ddl, userDDL := onlineReplySchema20261108(t, "wap_bbsre"), onlineReplySchema20261108(t, "user")
	if !bookReplyAddDDLProven(ddl) || !onlineBookReplyInsertDDLProven("wap_bbsre", ddl) { t.Fatal("complete pinned reply schema no longer admitted") }
	columns := nativeDefaultsSchemaColumns(userDDL)
	if len(columns) < 10 || !slices.Equal(columns[:2], []string{"userid", "siteid"}) { t.Fatal("complete pinned user schema is missing") }
	actor, owner := make([]sql.NullString, len(columns)), make([]sql.NullString, len(columns))
	actor[0], actor[1] = sql.NullString{String: "8", Valid: true}, sql.NullString{String: "7", Valid: true}
	owner[0], owner[1] = sql.NullString{String: "7", Valid: true}, sql.NullString{String: "7", Valid: true}
	for _, field := range []struct { name, actor, owner string }{
		{"nickname", "actor", "owner"}, {"password", "synthetic-actor-hash", "synthetic-owner-hash"},
		{"managerlvl", "04", "01"}, {"LockUser", "0", "0"}, {"myBankMoney", "0", "0"},
		{"expR", "0", "0"}, {"RMB", "0.0000", "0.0000"}, {"siteVIP", "0", "0"},
		{"ZoneCount", "0", "0"}, {"TJCount", "0", "0"},
	} {
		index := slices.Index(columns, field.name)
		if index < 0 { t.Fatal("missing full user field", field.name) }
		actor[index], owner[index] = sql.NullString{String: field.actor, Valid: true}, sql.NullString{String: field.owner, Valid: true}
	}
	before := nativeAdminForumReplyEditSnapshotFixture()
	before.Cells[10], before.Cells[12] = sql.NullString{}, sql.NullString{}
	after := *before
	after.Cells[6] = sql.NullString{String: content, Valid: true}
	userQuery := nativeAdminDirectUserSnapshotSQL(columns)
	actorRead := replyEditWriteWireStep{query: userQuery, args: []any{int64(8), int64(7)}, columns: columns, rows: [][]sql.NullString{actor}}
	ownerRead := replyEditWriteWireStep{query: userQuery, args: []any{int64(7), int64(7)}, columns: columns, rows: [][]sql.NullString{owner}}
	targetQuery := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumReplyEditColumns) + " FROM `wap_bbsre` WHERE `id`=? LIMIT 2"
	targetRead := replyEditWriteWireStep{query: targetQuery, args: []any{int64(71)}, columns: nativeAdminForumReplyEditColumns, rows: [][]sql.NullString{slices.Clone(before.Cells[:])}}
	b := nativeAdminDirectTestBinding()
	steps := []replyEditWriteWireStep{{query: nativeMemberOnlineBindingSQL, columns: []string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}, rows: [][]sql.NullString{replyEditWriteWireCells(b.ServerUUID, b.Schema, b.Actor, "1", "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES,NO_ZERO_DATE")}}}
	steps = append(steps, replyEditWriteWireGuard(ddl, userDDL)...)
	steps = append(steps, actorRead, ownerRead)
	if scenario == "target-cas" { targetRead.rows[0][6].String = "concurrent target change" }
	steps = append(steps, targetRead)
	if scenario == "target-cas" { return steps, userDDL, before, &after, 0 }
	steps = append(steps, replyEditWriteWireGuard(ddl, userDDL)...)
	firstValidation := len(steps)
	query, args := replyEditWriteWireUpdate(columns, actor, owner, before, content)
	steps = append(steps, replyEditWriteWireStep{query: query, args: args, matched: 1})
	readback := replyEditWriteWireStep{query: targetQuery, args: []any{int64(71)}, columns: nativeAdminForumReplyEditColumns, rows: [][]sql.NullString{slices.Clone(after.Cells[:])}}
	if scenario == "readback-failure" { readback.failure = "reply-edit-readback-sentinel" }
	steps = append(steps, readback)
	if scenario == "readback-failure" { return steps, userDDL, before, &after, firstValidation }
	if scenario != "success" { t.Fatal("unknown reply edit wire scenario", scenario) }
	steps = append(steps, actorRead, ownerRead)
	steps = append(steps, replyEditWriteWireGuard(ddl, userDDL)...)
	return steps, userDDL, before, &after, firstValidation
}

func TestNativeAdminForumReplyEditSaveRealCommandFullGuardSuccess(t *testing.T) {
	const content = "new &lt;body&gt;$"
	steps, userDDL, before, wantAfter, firstValidation := replyEditWriteWirePlan(t, "success", content)
	repo, wire := newReplyEditWriteWireRepository(t, steps, userDDL)
	expectedCopy := *before
	calls := 0
	scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, ReplyID: 71, Role: "04"}
	result, err := repo.Save(context.Background(), scope, before, content, func(ctx context.Context) error {
		calls++
		wantStage := firstValidation
		if calls == 2 { wantStage = len(steps) }
		if calls > 2 || ctx.Err() != nil || int(wire.position.Load()) != wantStage { return errors.New("reply edit actual guard/revalidate order changed") }
		return nil
	})
	if err != nil || !result.Attempted || !result.Confirmed || result.ScopeWarning || result.Matched != 1 || calls != 2 || result.Before == nil || *result.Before != expectedCopy || result.After == nil || *result.After != *wantAfter || *before != expectedCopy {
		t.Fatal("real Save did not confirm exact full-model/write/readback/authority chain", result, err, calls)
	}
	for _, index := range []int{0, 10, 12, 13} { if result.After.Cells[index] != expectedCopy.Cells[index] { t.Fatal("non-SET/NULL field changed", index) } }
	if !wire.matched.Load() || wire.opens.Load() != 1 || int(wire.position.Load()) != len(steps) { t.Fatal("actual matched handshake or one-lease full script missing") }
	if err := wire.finish(); err != nil { t.Fatal(err) }
}

func TestNativeAdminForumReplyEditSaveRealCommandTargetCASRejectsBeforeAttempt(t *testing.T) {
	steps, userDDL, before, _, _ := replyEditWriteWirePlan(t, "target-cas", "new &lt;body&gt;$")
	repo, wire := newReplyEditWriteWireRepository(t, steps, userDDL)
	expectedCopy := *before
	calls := 0
	scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, ReplyID: 71, Role: "04"}
	result, err := repo.Save(context.Background(), scope, before, "new &lt;body&gt;$", func(context.Context) error { calls++; return nil })
	if !errors.Is(err, ErrNativeAdminForumReplyEditConflict) || !reflect.DeepEqual(result, NativeAdminForumReplyEditSaveResult{}) || calls != 0 || *before != expectedCopy {
		t.Fatal("changed target crossed CAS/write/proof boundary", result, err, calls)
	}
	if !wire.matched.Load() || wire.opens.Load() != 1 || int(wire.position.Load()) != len(steps) { t.Fatal("CAS rejection bypassed real admission and snapshots") }
	if err := wire.finish(); err != nil { t.Fatal(err) }
}

func TestNativeAdminForumReplyEditSaveRealCommandReadbackFailureRemainsAttemptedNotConfirmed(t *testing.T) {
	steps, userDDL, before, _, firstValidation := replyEditWriteWirePlan(t, "readback-failure", "new &lt;body&gt;$")
	repo, wire := newReplyEditWriteWireRepository(t, steps, userDDL)
	expectedCopy := *before
	calls := 0
	scope := NativeAdminForumReplyEditScope{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, ReplyID: 71, Role: "04"}
	result, err := repo.Save(context.Background(), scope, before, "new &lt;body&gt;$", func(ctx context.Context) error {
		calls++
		if calls != 1 || ctx.Err() != nil || int(wire.position.Load()) != firstValidation { return errors.New("reply edit prewrite validation order changed") }
		return nil
	})
	var provider *mysql.MySQLError
	if !errors.As(err, &provider) || provider.Number != 1644 || provider.Message != "reply-edit-readback-sentinel" || !result.Attempted || result.Confirmed || result.Matched != 1 || result.Before == nil || *result.Before != expectedCopy || result.After != nil || result.ScopeWarning || calls != 1 || *before != expectedCopy {
		t.Fatal("actual readback error became receipt/revalidation/retry", result, err, calls)
	}
	if !wire.matched.Load() || wire.opens.Load() != 1 || int(wire.position.Load()) != len(steps) { t.Fatal("readback failure bypassed full prewrite guard/update") }
	if err := wire.finish(); err != nil { t.Fatal(err) }
}
