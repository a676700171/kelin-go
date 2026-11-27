package httpapp

import "testing"

func TestOwnedLoginGuardAllowsOnlyExistingUnquotedLogStatement(t *testing.T) {
	query := "INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,2,'\u767b\u5f55\u6210\u529f!',?)"
	if homepageFullOwnedWriteTable(query) != "wap_log" {
		t.Fatal("existing login statement rejected")
	}
	for _, other := range []string{
		"INSERT INTO wap_log VALUES (?)",
		"UPDATE wap_log SET log_info=?",
		query + "; DELETE FROM user",
		"INSERT INTO other.wap_log(siteid) VALUES (?)",
	} {
		if homepageFullOwnedWriteTable(other) != "" {
			t.Fatal("owned guard accepts an unapproved unquoted write", other)
		}
	}
}
