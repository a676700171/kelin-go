package legacy

import (
	"errors"
	"testing"
)

func TestAppSettingsFreezeAndPendingBoundaries(t *testing.T) {
	value := "original"
	settings, err := NewAppSettings(map[string]*string{"InstanceName": &value, "null": nil})
	if err != nil {
		t.Fatal(err)
	}
	value = "changed after initialization"
	a, err := settings.GetAppString(TextFromString("INSTANCENAME"))
	b, _ := settings.GetAppString(TextFromString("InstanceName"))
	if err != nil || a.String() != "original" || &a[0] != &b[0] {
		t.Fatal("configuration snapshot or value identity changed", err)
	}
	for _, name := range []Text{nil, TextFromString("missing"), TextFromString("null")} {
		got, err := settings.GetAppString(name)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("original CheckString must produce non-null empty", err)
		}
	}
	if _, err := settings.GetAppString(TextFromString("\u0130nstanceName")); !errors.Is(err, ErrAppSettingsPending) {
		t.Fatal("unproved invariant key comparison silently fell back", err)
	}
	var absent *AppSettings
	if _, err := absent.GetAppString(TextFromString("InstanceName")); !errors.Is(err, ErrAppSettingsPending) {
		t.Fatal("missing migration configuration became a fake empty source", err)
	}
	if _, err := NewAppSettings(map[string]*string{"InstanceName": &value, "instancename": &value}); err == nil {
		t.Fatal("ambiguous configuration keys accepted")
	}
}
