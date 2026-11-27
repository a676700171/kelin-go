package frontend

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// Authored ordinary tests, NOTRUN. Fixture receipt flags are display test
// data, never an executed payment, account operation or real success receipt.
func TestGroupBuySource3KeepsExactModernFormsAndVersion(t *testing.T) {
	v2 := groupBuyFixture()
	body2 := groupBuyHTML(t, v2)
	v3 := v2
	v3.SourceVersion = "3"
	body3 := groupBuyHTML(t, v3)
	if !strings.Contains(body3, `data-group-buy-version="3"`) || strings.Contains(body3, `data-group-buy-version="2"`) {
		t.Fatal("actual purchase source3 was normalized or lost")
	}
	if strings.Replace(body3, `data-group-buy-version="3"`, `data-group-buy-version="2"`, 1) != body2 {
		t.Fatal("source3 changed original modern preview/payment markup")
	}
	if v2.SourceVersion != "2" || v3.SourceVersion != "3" || v3.Purchase.Num != "2" || v3.Purchase.CurrentRMBF2 != "123.45" {
		t.Fatal("source3 rendering changed actual display data")
	}
}

func TestGroupBuySource3DoesNotRelaxAdmissionPaymentOrReceiptChecks(t *testing.T) {
	cases := []func(*GroupBuyView){
		func(v *GroupBuyView) { v.AdmissionConfirmed = false },
		func(v *GroupBuyView) { v.DisplayConfirmed = false },
		func(v *GroupBuyView) { v.InfoConfirmed = false },
		func(v *GroupBuyView) { v.Navigation = nil },
		func(v *GroupBuyView) { v.ActorUserID = "0" },
		func(v *GroupBuyView) { v.Purchase.FormattingConfirmed = false },
		func(v *GroupBuyView) { v.Info = "OK"; v.Purchase = nil; groupBuyFixtureLinks(v) },
		func(v *GroupBuyView) { v.PurchaseCommitted = true },
		func(v *GroupBuyView) { v.Purchase.Payment.URL = "/bbs/togroupview.html" },
		func(v *GroupBuyView) { v.Purchase.BackURL = "https://example.invalid/return.html" },
	}
	for _, mutate := range cases {
		v := groupBuyFixture()
		v.SourceVersion = "3"
		mutate(&v)
		var out bytes.Buffer
		if err := RenderGroupBuyPage(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("source3 bypassed confirmation, member, formatter, payment, partial-write or actual-success gate")
		}
	}
}

func TestGroupBuySource3SuccessStillRequiresBothWritesVisitAndNoRetry(t *testing.T) {
	makeView := func() GroupBuyView {
		v := groupBuyFixture()
		v.SourceVersion = "3"
		v.Info = "OK"
		v.Purchase = nil
		v.PurchaseCommitted, v.VisitReached, v.RetryForbidden = true, true, true
		groupBuyFixtureLinks(&v)
		return v
	}
	v := makeView()
	body3 := groupBuyHTML(t, v)
	v2 := v
	v2.SourceVersion = "2"
	body2 := groupBuyHTML(t, v2)
	if strings.Replace(body3, `data-group-buy-version="3"`, `data-group-buy-version="2"`, 1) != body2 || strings.Contains(body3, `<form name="f"`) {
		t.Fatal("confirmed fixture success gained retry/payment markup or normalized source version")
	}
	for _, mutate := range []func(*GroupBuyView){func(v *GroupBuyView) { v.PurchaseCommitted = false }, func(v *GroupBuyView) { v.VisitReached = false }, func(v *GroupBuyView) { v.RetryForbidden = false }} {
		bad := makeView()
		mutate(&bad)
		if body, err := RenderGroupBuyHTML(context.Background(), bad); err == nil || body != nil {
			t.Fatal("source3 INFO=OK replaced a required actual receipt boundary")
		}
	}
}

func TestGroupBuySource3DenialHasNoPaymentAndKeepsActualOutcome(t *testing.T) {
	v := groupBuyFixture()
	v.SourceVersion = "3"
	v.Outcome = GroupBuyDenied
	v.Purchase = nil
	v.Error = &HomepageContent{Template: `<span>{{index .Values "message"}}</span>`, Values: map[string]string{"message": "actual-source3-public-denial<&>"}}
	groupBuyFixtureLinks(&v)
	body := groupBuyHTML(t, v)
	if !strings.Contains(body, "actual-source3-public-denial&lt;&amp;&gt;") || !strings.Contains(body, `data-group-buy-version="3"`) || strings.Contains(body, `<form name="f"`) {
		t.Fatal("source3 denial became a purchase form or lost actual marker/message")
	}
	v.Purchase = groupBuyFixture().Purchase
	if body, err := RenderGroupBuyHTML(context.Background(), v); err == nil || body != nil {
		t.Fatal("source3 denied display leaked private purchase data")
	}
}

func TestGroupBuySource3DoesNotClaimTEXTOrUnknownVersions(t *testing.T) {
	for _, version := range []string{"", "1", "4", "11", " 3", "3 "} {
		v := groupBuyFixture()
		v.SourceVersion = version
		if body, err := RenderGroupBuyHTML(context.Background(), v); err == nil || body != nil {
			t.Fatal("unsupported purchase TEXT/unknown version accepted")
		}
	}
}
