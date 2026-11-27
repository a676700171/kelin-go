package main

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAdminDomainMainOwnerUsesQualifiedPoolAndSharedApplication(t *testing.T) {
	_, pool, _ := nativePolicyExpiryAssemblyFixture(t)
	application := &auth.WAPApplicationState{}
	key := legacy.TextFromString("unrelated")
	if err := application.Set(key, "keep"); err != nil {
		t.Fatal(err)
	}
	owner, err := nativeAccountAdminDomain(pool, application)
	if err != nil || owner == nil || owner.Store() == nil || !owner.BoundTo(application) || owner.BoundTo(&auth.WAPApplicationState{}) {
		t.Fatal("main did not use the real shared owner", err)
	}
	if err := owner.ResetDefaultDomain(); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := application.Get(key); value != "keep" {
		t.Fatal("domain reset cleared unrelated application state")
	}
}

func TestNativeAdminDomainMainRejectsPartialDependencies(t *testing.T) {
	for _, scenario := range []string{"missing-read", "missing-command", "unqualified-command", "empty-binding", "missing-application"} {
		t.Run(scenario, func(t *testing.T) {
			_, pool, _ := nativePolicyExpiryAssemblyFixture(t)
			application := &auth.WAPApplicationState{}
			switch scenario {
			case "missing-read":
				pool.ReadDB = nil
			case "missing-command":
				pool.CommandDB = nil
			case "unqualified-command":
				pool.CommandDB = pool.ReadDB
			case "empty-binding":
				pool.Binding.Actor = ""
			case "missing-application":
				application = nil
			}
			if owner, err := nativeAccountAdminDomain(pool, application); owner != nil || err == nil {
				t.Fatal("partial domain dependencies became usable", scenario, err)
			}
		})
	}
}
