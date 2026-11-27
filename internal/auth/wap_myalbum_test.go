package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func myAlbumFixture(t *testing.T, reference bool) (*WAPMyAlbumState, WAPMyAlbumPageSteps, *[]string, map[string]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPMyAlbumState(x("saved"))
	s.SiteID, s.UserID, s.User = x("1000"), x("42"), struct{}{}
	log, values := []string{}, map[string]string{}
	identity := func(stage string) func(legacy.Text) (legacy.Text, error) {
		return func(v legacy.Text) (legacy.Text, error) { log = append(log, stage); return v, nil }
	}
	p := WAPMyAlbumPageSteps{
		ReferenceTemplate: reference,
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			log = append(log, k.String())
			return x(values[k.String()]), nil
		},
		QueryValue: func(k legacy.Text) (legacy.Text, error) { log = append(log, "query"); return x(values["query"]), nil },
		FormValue:  func(k legacy.Text) (legacy.Text, error) { log = append(log, "form"); return x(values["form"]), nil },
		ToHtm:      identity("ToHtm"), URLDecode: identity("decode"), URLtoWAP: identity("wap"),
		UserNickname: func(any) (legacy.Text, error) { log = append(log, "viewer"); return x("current"), nil },
		NicknameFromID: func(site, user legacy.Text) (legacy.Text, error) {
			log = append(log, "nickname")
			return x("target"), nil
		},
		NewPhotos: func(v legacy.Text) (any, error) {
			if v.String() != "saved" {
				t.Fatal(v)
			}
			log = append(log, "new-photo")
			return "photos", nil
		},
		NewSubjects: func(v legacy.Text) (any, error) {
			if v.String() != "saved" {
				t.Fatal(v)
			}
			log = append(log, "new-subject")
			return "subjects", nil
		},
		PhotoList: func(owner any, q WAPMyAlbumQuery) ([]*WAPMyAlbumPhoto, error) {
			if owner != "photos" || q.PageSize != 5 || q.PageIndex != 1 || q.TotalCount != 100 || q.OrderType != 1 || q.Fields.String() != "*" || q.OrderField.String() != "id" || q.ReferenceTemplate != reference {
				t.Fatal(q)
			}
			log = append(log, "photos")
			return []*WAPMyAlbumPhoto{{ID: 3}}, nil
		},
		SubjectList: func(owner any, q WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error) {
			if owner != "subjects" || q.PageSize != 100 || q.PageIndex != 1 || q.TotalCount != 100 || q.OrderType != 0 || q.Fields.String() != "*" || q.OrderField.String() != "ordernum" || q.ReferenceTemplate != reference {
				t.Fatal(q)
			}
			log = append(log, "subjects")
			return []*WAPMyAlbumSubject{{ID: 20}}, nil
		},
		ExceptionText: func(error) (legacy.Text, error) { log = append(log, "exception"); return x("captured"), nil },
		ErrorToString: identity("error"),
	}
	return s, p, &log, values
}

func TestWAPMyAlbumProfilesAndRequestOrder(t *testing.T) {
	for _, ref := range []bool{false, true} {
		for _, back := range []string{"query", "form", "default"} {
			s, p, log, v := myAlbumFixture(t, ref)
			v["key"], v["touserid"] = "unused search", "00042"
			wantBack := "myfile.aspx?siteid=1000"
			want := []string{"action", "query"}
			if back == "query" {
				v["query"], v["form"] = "query-return", "ignored"
				wantBack = "query-return"
			} else {
				want = append(want, "form")
				if back == "form" {
					v["form"] = "form-return"
					wantBack = "form-return"
				}
			}
			if ref {
				want = append(want, "ToHtm")
			}
			want = append(want, "decode", "wap", "key", "touserid", "nickname", "new-photo", "photos", "new-subject", "subjects")
			if err := LoadWAPMyAlbumPage(s, p); err != nil {
				t.Fatal(err)
			}
			photo := " userid=1000 and makerid =00042"
			subject := " siteid = 1000 and userid=00042"
			if ref {
				photo = " userid=1000 and ishidden=0 and makerid =00042"
				subject = " siteid = 1000  and userid=00042"
			}
			if !reflect.DeepEqual(*log, want) || s.BackURL.String() != wantBack || s.PhotoCondition.String() != photo || s.Condition.String() != subject || s.ToNickname.String() != "target" || s.Key.String() != "unused search" {
				t.Fatal(ref, back, *log, s)
			}
		}
	}
}

func TestWAPMyAlbumTargetsGodelAndCatchBoundary(t *testing.T) {
	for _, target := range []string{"", "42"} {
		s, p, log, v := myAlbumFixture(t, false)
		v["touserid"] = target
		if err := LoadWAPMyAlbumPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := "current"
		if target != "" {
			want = "target"
		}
		if s.ToUserID.String() != "42" || s.ToNickname.String() != want {
			t.Fatal(*log, s)
		}
	}
	s, p, log, v := myAlbumFixture(t, true)
	v["action"] = "godel"
	if err := LoadWAPMyAlbumPage(s, p); err != nil || s.List != nil || !reflect.DeepEqual(*log, []string{"action", "query", "form", "ToHtm", "decode", "wap"}) {
		t.Fatal(err, *log)
	}
	marker := errors.New("database failure")
	for _, stage := range []string{"nickname", "photos", "subjects", "pending"} {
		s, p, log, v = myAlbumFixture(t, false)
		v["touserid"] = "42"
		switch stage {
		case "nickname":
			p.NicknameFromID = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, marker }
		case "photos":
			p.PhotoList = func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumPhoto, error) { return nil, marker }
		case "subjects":
			p.SubjectList = func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error) { return nil, marker }
		case "pending":
			p.SubjectList = func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error) { return nil, ErrWAPMyAlbumPending }
		}
		err := LoadWAPMyAlbumPage(s, p)
		if stage == "nickname" {
			if err != marker || s.ERROR.String() != "" {
				t.Fatal(err, s.ERROR)
			}
			continue
		}
		if stage == "pending" {
			if !errors.Is(err, ErrWAPMyAlbumPending) || s.ERROR.String() != "" {
				t.Fatal(err)
			}
			continue
		}
		if err != nil || s.ERROR.String() != "captured" || s.Subjects != nil || (stage == "subjects" && len(s.List) != 1) || (stage == "photos" && s.List != nil) {
			t.Fatal(stage, err, *log, s)
		}
	}
}
