package httpapp

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type adminIndexClassHTTPMutation struct {
	id     int64
	column string
	value  any
}

func adminIndexClassHTTPWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness, prefixes []homepageFullOwnedPrefix, values url.Values) {
	t.Helper()
	var mutations []adminIndexClassHTTPMutation
	if strings.HasPrefix(name, "class-position-") {
		id, err := strconv.ParseInt(values.Get("classid"), 10, 64)
		if err != nil || id != adminIndexClassOwnedFirst || values.Get("action") != "updpostion" {
			t.Fatal("class position HTTP fixture input differs", name)
		}
		position := values.Get("siteposition")
		if name == "class-position-trailing-space-overflow" {
			if position != strings.Repeat("a", 50)+" " {
				t.Fatal("class original nvarchar(50) trailing-space fixture differs")
			}
			position = strings.Repeat("a", 50)
		}
		mutations = append(mutations, adminIndexClassHTTPMutation{id, "position", position})
	} else {
		parts := strings.Split(values.Get("moveid"), "_")
		if len(parts) != 4 || values.Get("action") != "order" {
			t.Fatal("class order HTTP fixture input differs", name)
		}
		for index, pair := range [][2]int{{3, 0}, {1, 2}} {
			if index == 1 && name == "class-order-second-parse-failure" {
				if parts[pair[0]] != "bad" {
					t.Fatal("class order expected original second Parse failure missing")
				}
				break
			}
			rank, rankErr := strconv.ParseInt(parts[pair[0]], 10, 64)
			id, idErr := strconv.ParseInt(parts[pair[1]], 10, 64)
			if rankErr != nil || idErr != nil {
				t.Fatal("class order valid original Parse prefix fixture invalid", name)
			}
			mutations = append(mutations, adminIndexClassHTTPMutation{id, "rank", rank})
		}
	}
	if len(prefixes) != len(mutations) {
		t.Fatal("class HTTP original committed prefix count differs", name, len(prefixes), len(mutations))
	}
	allowed := map[int64][]string{}
	expected := before
	// Model each separately committed UPDATE, not only its final aggregate hash.
	for index, mutation := range mutations {
		allowed[mutation.id] = []string{mutation.column}
		previous := homepageFullOwnedHashes(expected)
		var matched int64
		expected, matched = adminIndexClassHTTPExpected(t, expected, mutation)
		prefix := prefixes[index]
		args := []driver.NamedValue{{Ordinal: 1, Value: mutation.value}, {Ordinal: 2, Value: int64(1000)}, {Ordinal: 3, Value: mutation.id}}
		if prefix.NativeSQL != "UPDATE `class` SET `"+mutation.column+"`=? WHERE `userid`=? AND `classid`=?" || prefix.ArgumentsSHA256 != homepageFullReadonlyJSONHash(args) || prefix.RowsAffected == nil || *prefix.RowsAffected != matched || prefix.Error != "" || prefix.ResultError != "" || !reflect.DeepEqual(prefix.Before, previous) || !reflect.DeepEqual(prefix.After, homepageFullOwnedHashes(expected)) {
			t.Fatal("class HTTP exact SQL/arguments/rows/committed eight-table prefix differs", name, index)
		}
		if (name == "class-order-zero-match" || name == "class-order-cross-site") && matched != 0 {
			t.Fatal("class HTTP zero-match/session-site fixture unexpectedly matched", name)
		}
		if name != "class-order-zero-match" && name != "class-order-cross-site" && matched != 1 {
			t.Fatal("class HTTP target fixture must match exactly one row", name)
		}
	}
	adminIndexClassOwnedWitness(t, name, before, after, allowed)
	if !reflect.DeepEqual(expected, after) {
		t.Fatal("class HTTP exact final owned snapshot differs", name)
	}
}

func adminIndexClassHTTPExpected(t *testing.T, before map[string]homepageChargeTableWitness, mutation adminIndexClassHTTPMutation) (map[string]homepageChargeTableWitness, int64) {
	t.Helper()
	expected := make(map[string]homepageChargeTableWitness, len(before))
	for name, table := range before {
		expected[name] = table
	}
	table := before["class"]
	idColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "classid") })
	siteColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "userid") })
	fieldColumn := slices.IndexFunc(table.Rows.Columns, func(value string) bool { return strings.EqualFold(value, mutation.column) })
	if idColumn < 0 || siteColumn < 0 || fieldColumn < 0 {
		t.Fatal("class HTTP expected mapped columns absent")
	}
	table.Rows.Rows = slices.Clone(table.Rows.Rows)
	var matched int64
	for index, row := range table.Rows.Rows {
		if !row[idColumn].Valid || row[idColumn].String != strconv.FormatInt(mutation.id, 10) || !row[siteColumn].Valid || row[siteColumn].String != "1000" {
			continue
		}
		row = slices.Clone(row)
		value, ok := mutation.value.(string)
		if !ok {
			value = strconv.FormatInt(mutation.value.(int64), 10)
		}
		row[fieldColumn] = sql.NullString{String: value, Valid: true}
		table.Rows.Rows[index] = row
		matched++
	}
	homepageFullOwnedSort(&table.Rows)
	expected["class"] = table
	return expected, matched
}

func adminIndexClassHTTPRankReadback(t *testing.T, name string, body []byte, ranks [2]int64) {
	t.Helper()
	var positions [2]int
	for index, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond} {
		input := []byte("<input type=\"hidden\" name=\"rank\" value=\"" + strconv.FormatInt(id, 10) + "_" + strconv.FormatInt(ranks[index], 10) + "\">")
		positions[index] = bytes.Index(body, input)
		if positions[index] < 0 || bytes.Count(body, input) != 1 {
			t.Fatal("class order original hidden rank HTTP readback differs", name, id)
		}
	}
	if ranks[0] == ranks[1] || (positions[0] < positions[1]) != (ranks[0] < ranks[1]) || bytes.Contains(body, []byte("name=\"rank\" value=\"9000003_")) {
		t.Fatal("class order original rank-only list/session-site readback differs", name)
	}
}
