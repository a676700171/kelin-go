package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeGroupViewConstructorSettingUsesExactOriginalInstanceName(t *testing.T) {
	instance, other := " saved #_- ", "not-the-instance"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "Other": &other})
	if err != nil {
		t.Fatal(err)
	}
	service := NativeGroupViewPermissionService{Pages: NativeMemberPages{Settings: settings}}
	state, err := auth.NewWAPToGroupViewState(service.constructorSetting)
	if err != nil || state == nil || state.InstanceName.String() != instance || state.WAPLoadBodyState == nil || state.SIDReadState == nil {
		t.Fatal("constructor callback changed the setting key/value or skipped original initialization", state, err)
	}
}

func TestNativeGroupViewConstructorSettingPreservesMissingNullAndEmptyValues(t *testing.T) {
	empty := ""
	for name, entries := range map[string]map[string]*string{
		"missing": {}, "null": {"InstanceName": nil}, "empty": {"InstanceName": &empty},
	} {
		t.Run(name, func(t *testing.T) {
			settings, err := legacy.NewAppSettings(entries)
			if err != nil {
				t.Fatal(err)
			}
			service := NativeGroupViewPermissionService{Pages: NativeMemberPages{Settings: settings}}
			want, wantErr := service.Pages.setting("InstanceName")
			got, gotErr := service.constructorSetting(legacy.TextFromString("InstanceName"))
			if !reflect.DeepEqual(got, want) || gotErr != wantErr {
				t.Fatal("typed callback replaced the actual app-setting empty/error semantics", got, gotErr, want, wantErr)
			}
			state, err := auth.NewWAPToGroupViewState(service.constructorSetting)
			if err != wantErr || state == nil || !reflect.DeepEqual(state.InstanceName, want) {
				t.Fatal("constructor invented a fallback instance", state, err)
			}
		})
	}
}

func TestNativeGroupViewConstructorSettingPropagatesActualSettingError(t *testing.T) {
	service := NativeGroupViewPermissionService{}
	want, wantErr := service.Pages.setting("InstanceName")
	got, gotErr := service.constructorSetting(legacy.TextFromString("InstanceName"))
	if !errors.Is(wantErr, legacy.ErrAppSettingsPending) || gotErr != wantErr || !reflect.DeepEqual(got, want) {
		t.Fatal("typed callback swallowed or changed the actual settings error", got, gotErr, want, wantErr)
	}
	state, err := auth.NewWAPToGroupViewState(service.constructorSetting)
	if err != wantErr || state == nil || state.WAPLoadBodyState != nil {
		t.Fatal("constructor continued or fabricated a fallback after the real settings failure", state, err)
	}
}

func TestNativeGroupViewConstructorSettingDistinguishesNullFromEmptyKey(t *testing.T) {
	emptyKeyValue := "actual-empty-key-value"
	settings, err := legacy.NewAppSettings(map[string]*string{"": &emptyKeyValue})
	if err != nil {
		t.Fatal(err)
	}
	service := NativeGroupViewPermissionService{Pages: NativeMemberPages{Settings: settings}}
	want, wantErr := settings.GetAppString(nil)
	if value, err := service.constructorSetting(nil); !reflect.DeepEqual(value, want) || err != wantErr || value.String() == emptyKeyValue {
		t.Fatal("NULL constructor key became an actual empty-key lookup instead of preserving the nullable getter", value, err, want, wantErr)
	}
	value, err := service.constructorSetting(legacy.Text{})
	if err != nil || value.String() != emptyKeyValue {
		t.Fatal("nonnull empty key lost the actual string setting semantics", value, err)
	}
}
