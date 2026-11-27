package auth

import (
	"context"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalInputPipelineFeedsCredentialCheck(t *testing.T) {
	values, err := legacy.ParseRequestValues("logname=ignored", []byte("action=login&logname=+mem%3Dber+&logpass=a%26b&savesid=1"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{name: &Account{UserID: 1001, Password: legacy.MD5("a&amp;b")}}
	input, decision, err := (Credentials{store, store}).CheckWAPRequest(context.Background(), values, RequestState{SiteID: 1000, IP: "127.0.0.1", LoginLimit: 6})
	if err != nil || decision == nil || decision.Info != OK || input.LoginName.String() != "member" || input.SaveSID.String() != "1" {
		t.Fatal("decoded and filtered request did not reach the original credential branch")
	}
	if !reflect.DeepEqual(store.calls, []string{"read", "write", "name"}) {
		t.Fatalf("legacy database call order changed: %v", store.calls)
	}
}

func TestWAPActionIsNotTrimmedOrCaseFolded(t *testing.T) {
	for _, action := range []string{"", "+login+", "LOGIN"} {
		values, _ := legacy.ParseRequestValues("action="+action, nil, "utf-8")
		store := &fakeStore{}
		_, decision, err := (Credentials{store, store}).CheckWAPRequest(context.Background(), values, RequestState{})
		if err != nil || decision != nil || len(store.calls) != 0 {
			t.Fatal("non-login action queried or mutated authentication state")
		}
	}
}

func TestAdminFieldCleanupKeepsCaptchaInternalSpaces(t *testing.T) {
	values, _ := legacy.ParseRequestValues("", []byte("ActionStatus=+login+&UserName=+a%3Db+c+&Password=x%0Ay&CheckCode=+A+B%3DC+"), "utf-8")
	in, err := PrepareAdminLogin(values, legacy.InputFilter{})
	if err != nil || in.Action.String() != "login" || in.Username.String() != "abc" || in.Password.String() != "x\ny" || in.CheckCode.String() != "A B=C" {
		t.Fatal("admin field-specific normalization changed")
	}
}
