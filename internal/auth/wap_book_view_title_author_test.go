package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBookViewTitleAuthorDefaultModelLeaves(t *testing.T) {
	for _, missing := range []bool{false, true} {
		s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("instance"), nil })
		if err != nil {
			t.Fatal(err)
		}
		s.WML = &WAPWMLContext{}
		s.Book.ID = -9223372036854775808
		s.Book.BookTitle = legacy.Text{0xd800, 0, 0xdfff}
		s.Book.BookPub, s.ID = legacy.TextFromString("23"), legacy.TextFromString("route-id-not-model-id")
		s.SiteID, s.ClassID, s.LPage = legacy.TextFromString("1000"), legacy.TextFromString("042"), legacy.TextFromString("+7")
		s.HTTPStart, s.STypeLink, s.SID = legacy.TextFromString("/"), legacy.TextFromString("&amp;stype=9"), legacy.TextFromString("S&Q")
		author := NewWAPUserModel()
		author.City = legacy.TextFromString("original city")
		user, ad := new(int), new(int)
		stop := errors.New("first advertisement boundary")
		p := WAPBookViewTitleAuthorSteps{
			NewUser: func(legacy.Text) (any, error) { return user, nil },
			UserInfo: func(owner any, pub, site legacy.Text) (any, error) {
				if owner != user || pub.String() != "23" || site.String() != "1000" {
					t.Fatal("author query changed owner/arguments")
				}
				if missing {
					return nil, nil
				}
				return author, nil
			},
			NewAd: func(legacy.Text) (any, error) { return ad, nil },
			AdModel: func(owner any, where legacy.Text) (*WAPAdShowModel, error) {
				if owner != ad || where.String() != " and systype='bbs' and siteid=1000" {
					t.Fatal("advertisement owner/where changed")
				}
				return nil, stop
			},
		}
		if err := LoadWAPBookViewTitleAuthor(s, p); !errors.Is(err, stop) {
			t.Fatal("advertisement boundary became success", err)
		}
		if !reflect.DeepEqual(s.WML.Title, s.Book.BookTitle) || s.WML.ID != s.Book.ID || s.HTTPStartURL.String() != "/bbs/book_view.aspx?siteid=1000&amp;classid=042&amp;lpage=+7&amp;stype=9&amp;sid=S&Q" {
			t.Fatal("default setters changed UTF16, model id or raw URL")
		}
		if missing {
			want := NewWAPUserModel()
			want.City = legacy.TextFromString("")
			if !reflect.DeepEqual(s.ToUser, want) || s.ToUser == author {
				t.Fatal("fallback changed more than original city setter")
			}
		} else if s.ToUser != author || author.City.String() != "original city" {
			t.Fatal("existing author replaced or mutated")
		}
	}
}
