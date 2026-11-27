package repository

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/legacy"
)

// Supplement only the target inbox's actual removal, not the closed send/default
// fixtures. No allocator reset, transaction, production rows or new permissions.
func TestWAPPrivateMessageComposeInboxDeleteDeltaIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_COMPOSE_ISOLATED") != "1" {
		t.Skip("requires approved local independent compose fixtures")
	}
	var report []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION", "STRICT_TRANS_TABLES,NO_ZERO_DATE,NO_ZERO_IN_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, schema := newPrivateMessageComposeIsolation(t)
			if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO `wap_message` (`siteid`,`userid`,`touserid`,`isnew`,`addtime`) VALUES (1000,23,7,0,'2026-11-02 00:00:00'),(1000,23,7,1,'2026-11-02 00:00:00'),(1000,23,7,2,'2026-11-02 00:00:00'),(1000,23,7,NULL,'2026-11-02 00:00:00'),(2000,23,7,1,'2026-11-02 00:00:00'),(1000,23,8,1,'2026-11-02 00:00:00')"); err != nil {
				t.Fatal(err)
			}
			c := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return c, nil }}
			main, err := r.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved Main was refreshed"); return nil, nil }
			if err := main.DeleteSQLPrivateMessage(context.Background(), legacy.TextFromString("delete from wap_message where siteid=1000 and isnew<2 and touserid=7")); err != nil {
				t.Fatal(err)
			}
			var total, inbox, sent, nullType, otherSite, otherUser int
			if err := db.QueryRow("SELECT COUNT(*),SUM(`siteid`=1000 AND `touserid`=7 AND `isnew`<2),SUM(`siteid`=1000 AND `touserid`=7 AND `isnew`=2),SUM(`siteid`=1000 AND `touserid`=7 AND `isnew` IS NULL),SUM(`siteid`=2000),SUM(`touserid`=8) FROM `wap_message`").Scan(&total, &inbox, &sent, &nullType, &otherSite, &otherUser); err != nil || total != 4 || inbox != 0 || sent != 1 || nullType != 1 || otherSite != 1 || otherUser != 1 {
				t.Fatal("inbox removal/null/type/site/recipient scope", total, inbox, sent, nullType, otherSite, otherUser, err)
			}
			report = append(report, map[string]any{"mode": mode, "database": schema, "target_inbox_removed": true, "null_sent_other_site_and_recipient_preserved": true, "old_send_fixtures_rerun": false})
		})
	}
	if out := os.Getenv("KELIN_TEST_PRIVATE_MESSAGE_COMPOSE_OUTPUT"); out != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "normal-report.json"), append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
