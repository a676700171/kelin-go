package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestPrepareNativeMemberLoginInputFormPriorityAndCleaning(t *testing.T) {
	values, err := legacy.ParseRequestValues("logname=wrong&logpass=wrong&action=weixin&savesid=0", []byte("logname=+mem+ber%3D%0A+&logpass=+p+as%3Ds%0A+&action=login&savesid=1"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	got, err := PrepareNativeMemberLogin(values, legacy.NativeMemberInputFilter{})
	if err != nil || got.LoginName.String() != "member" || got.Password.String() != "pass" || got.Action.String() != "login" || got.SaveSID.String() != "1" {
		t.Fatalf("native input: %#v %v", got, err)
	}
}
