package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type favoritesSQLCallerCase struct {
	ID           string      `json:"id"`
	Key          legacy.Text `json:"key_utf16"`
	Condition    legacy.Text `json:"condition_utf16"`
	ERROR        legacy.Text `json:"error_utf16"`
	ErrorSHA     string      `json:"error_sha256_utf16le"`
	ConnectionID string      `json:"sql_client_connection_id"`
	Messages     []struct {
		Number    int         `json:"number"`
		State     int         `json:"state"`
		Class     int         `json:"severity"`
		Line      int         `json:"line"`
		Procedure string      `json:"procedure"`
		Text      legacy.Text `json:"message_utf16"`
	} `json:"sql_errors"`
	Before favoritesExceptionSnapshot `json:"before"`
	After  favoritesExceptionSnapshot `json:"after"`
}

func favoritesSQLCallerLoad(t *testing.T) []favoritesSQLCallerCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/favorites_sql_caller_20261110.json")
	if err != nil {
		t.Fatal(err)
	}
	if favoritesExceptionSHA(raw) != "2C405215967A7597255273475296EACA1FE379E51F899555331B0CE8530E65EC" {
		t.Fatal("original SQL caller capture changed")
	}
	var fixture struct {
		Complete bool                     `json:"complete"`
		Cases    []favoritesSQLCallerCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.Complete || len(fixture.Cases) != 3 {
		t.Fatal("invalid SQL caller capture", err)
	}
	ids := map[string]bool{}
	for _, c := range fixture.Cases {
		if len(c.Messages) != 2 || !favoritesSQLConnectionID(c.ConnectionID) || ids[c.ConnectionID] || favoritesExceptionTextSHA(c.ERROR) != c.ErrorSHA || !slices.Equal(c.ERROR, c.After.ERROR) {
			t.Fatalf("invalid native diagnostics: %s", c.ID)
		}
		ids[c.ConnectionID] = true
		for i, n := range []int{105, 102} {
			m := c.Messages[i]
			if m.Number != n || m.State != 1 || m.Class != 15 || m.Line != 4 || m.Procedure != "" {
				t.Fatal("native diagnostic metadata differs")
			}
		}
	}
	return fixture.Cases
}

func (c favoritesSQLCallerCase) fillError() *WAPFavoritesListSQLFillError {
	e := &WAPFavoritesListSQLFillError{ClientConnectionID: c.ConnectionID}
	for _, m := range c.Messages {
		e.Messages = append(e.Messages, WAPFavoritesSQLMessage{Number: m.Number, State: m.State, Class: m.Class, Message: slices.Clone(m.Text)})
	}
	return e
}

func TestWAPFavoritesListSQLOriginalCallerGolden(t *testing.T) {
	for _, c := range favoritesSQLCallerLoad(t) {
		t.Run(c.ID, func(t *testing.T) {
			e := c.fillError()
			got, err := WAPFavoritesListExceptionText(favoritesListException("detail-list", e))
			if err != nil || !slices.Equal(got, c.ERROR) {
				t.Fatalf("original full UTF16 ERROR differs: %v", err)
			}
			if strings.Count(got.String(), c.ConnectionID) != 1 || strings.Contains(got.String(), ".BLL.") {
				t.Fatal("connection ID/actual native stack changed")
			}
			spec := favoritesExceptionSpecs()[2]
			spec.total, spec.page = "1", "1"
			s, p, trace := favoritesExceptionFrame(t, spec)
			if !reflect.DeepEqual(favoritesExceptionSnapshotOf(s), c.Before) {
				t.Fatal("initial frame changed")
			}
			request := p.RequestValue
			p.RequestValue = func(n legacy.Text) (legacy.Text, error) {
				if n.String() == "key" {
					*trace = append(*trace, "request:key")
					return slices.Clone(c.Key), nil
				}
				return request(n)
			}
			p.PageLink = func(v, l legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
				*trace = append(*trace, "lower")
				return WAPGetPageLink(v, l, total, size, page, url)
			}
			p.DetailList = func(_ any, q WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) {
				*trace = append(*trace, "list")
				if !slices.Equal(q.Where, c.Condition) || q.PageSize != 10 || q.PageIndex != 1 || q.TotalCount != 1 || q.OrderType != 1 || q.Fields.String() != "*" || q.OrderField.String() != "id" || !slices.Equal(s.LinkTOP, c.After.LinkTOP) || !slices.Equal(s.LinkURL, c.After.LinkURL) {
					t.Fatal("caller query/pager assignment order changed")
				}
				return []*WAPFavoriteDetail{{ID: 999}}, e
			}
			if err := ShowWAPFavoritesList(s, p); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(favoritesExceptionSnapshotOf(s), c.After) || s.List != nil || s.Book != nil {
				t.Fatal("native partial state differs")
			}
			if !slices.Equal((*trace)[len(*trace)-4:], []string{"top", "lower", "list", "exception"}) {
				t.Fatal("catch ordering differs", *trace)
			}
		})
	}
}

func TestWAPFavoritesListSQLFormatterRejectsUnqualifiedErrors(t *testing.T) {
	c := favoritesSQLCallerLoad(t)[0]
	for _, name := range []string{"missing-id", "upper-id", "wrong-version", "wrong-variant", "extra-message", "reversed", "state", "severity", "empty-message", "nil"} {
		t.Run(name, func(t *testing.T) {
			e := c.fillError()
			switch name {
			case "missing-id":
				e.ClientConnectionID = ""
			case "upper-id":
				e.ClientConnectionID = strings.ToUpper(e.ClientConnectionID)
			case "wrong-version":
				e.ClientConnectionID = e.ClientConnectionID[:14] + "1" + e.ClientConnectionID[15:]
			case "wrong-variant":
				e.ClientConnectionID = e.ClientConnectionID[:19] + "0" + e.ClientConnectionID[20:]
			case "extra-message":
				e.Messages = append(e.Messages, e.Messages[0])
			case "reversed":
				e.Messages[0], e.Messages[1] = e.Messages[1], e.Messages[0]
			case "state":
				e.Messages[0].State = 2
			case "severity":
				e.Messages[1].Class = 16
			case "empty-message":
				e.Messages[0].Message = nil
			case "nil":
				e = nil
			}
			if text, err := WAPFavoritesListExceptionText(favoritesListException("detail-list", e)); text != nil || !errors.Is(err, ErrWAPFavoritesPending) {
				t.Fatal("unqualified native ERROR fabricated", text, err)
			}
		})
	}
	e := c.fillError()
	for _, err := range []error{e, favoritesListException("count", e), favoritesListException("detail-list", fmt.Errorf("wrapped: %w", e))} {
		if text, failure := WAPFavoritesListExceptionText(err); text != nil || !errors.Is(failure, ErrWAPFavoritesPending) {
			t.Fatal("wrong caller/stage accepted")
		}
	}
}
