package repository

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type rolePassSQLFixture struct {
	Source        string `json:"source_sha256"`
	Version       string `json:"engine_version"`
	Collation     string `json:"collation"`
	Compatibility int    `json:"compatibility_level"`
	ReadOnly      bool   `json:"source_read_only"`
	Temporary     bool   `json:"tempdb_objects_only"`
	Unchanged     bool   `json:"source_before_after_equal"`
	Datasets      []struct {
		Name         string `json:"name"`
		RoleExists   bool   `json:"role_exists"`
		UserExists   bool   `json:"user_exists"`
		Roles, Users [][]*string
	}
	Cases []struct {
		Input struct {
			Dataset int
			User    legacy.Text
			Class   legacy.Text `json:"classid"`
		}
		Error *int
		Rows  []json.RawMessage
	}
}

func TestWAPRolePassIntegerDomainAgainstOriginalSQL(t *testing.T) {
	const hash = "C80439C93B5AA0EBB5FF545CE3EED9361987480F08938AFE417F2867DA201092"
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_role_pass.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original SQL fixture changed", err)
	}
	var f rolePassSQLFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Source != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || f.Version != "10.50.4000.0" || f.Collation != "Chinese_PRC_CI_AS" || f.Compatibility != 80 || !f.ReadOnly || !f.Temporary || !f.Unchanged || len(f.Cases) != 8125 || len(f.Datasets) != 13 {
		t.Fatal("original SQL provenance differs")
	}
	parse := func(cell *string) int64 {
		if cell == nil {
			t.Fatal("NOT NULL role key became NULL")
		}
		n, err := strconv.ParseInt(*cell, 10, 64)
		if err != nil {
			t.Fatal("invalid original fixture key", err)
		}
		return n
	}
	admitted, matches, missing, pending := 0, 0, 0, 0
	for _, c := range f.Cases {
		user, e1 := rolePassIntegerLiteral(c.Input.User)
		class, e2 := rolePassIntegerLiteral(c.Input.Class)
		if e1 != nil || e2 != nil {
			pending++
			continue
		}
		d := f.Datasets[c.Input.Dataset]
		if !d.RoleExists || !d.UserExists {
			if c.Error == nil || *c.Error != 208 {
				t.Fatal("original legal literal missing-table error changed", d.Name, c.Input, c.Error)
			}
			missing++
			continue
		}
		if c.Error != nil {
			t.Fatal("admitted literal failed original SQL", c.Input, *c.Error)
		}
		want := false
		if user != nil && class != nil {
			for _, role := range d.Roles {
				if parse(role[1]) != class.(int64) {
					continue
				}
				for _, member := range d.Users {
					if parse(member[0]) == user.(int64) && parse(member[1]) == parse(role[0]) {
						want = true
					}
				}
			}
		}
		if want != (len(c.Rows) > 0) {
			t.Fatal("integer comparison/IN/no-site predicate differs", d.Name, c.Input, want, len(c.Rows))
		}
		admitted++
		if want {
			matches++
		}
	}
	if admitted == 0 || matches == 0 || missing == 0 || pending == 0 {
		t.Fatal("original evidence domains not exercised", admitted, matches, missing, pending)
	}
	t.Logf("original SQL integer/NULL domain: %d comparisons (%d matches), %d missing-table 208 observations, %d intentionally pending expressions; not a live MySQL test", admitted, matches, missing, pending)
}
