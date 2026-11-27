package frontend

import (
	"context"
	"net/http"
)

const (
	NativeSelBankWAPPath           = "/chinabank_wap/selbank_wap.html"
	NativeSelBankWAPStylesheetPath = "/Template/unified/kelin-selbank-wap.css"
	NativeSelBankWAPVersion        = "20261119-original-selector-v1"
)

type NativeSelBankWAPPendingReason string

const NativeSelBankWAPChildNotRegistered NativeSelBankWAPPendingReason = "CHILD_NOT_REGISTERED"

// Available means this exact child path has a real mounted native owner.
// It does not attest that payments are open, configured, or successful.
type NativeSelBankWAPTarget struct {
	Key           string
	URL           string
	Available     bool
	PendingReason NativeSelBankWAPPendingReason
}

type NativeSelBankWAPView struct {
	PageContext
	Ver                      string
	OriginalDisplayConfirmed bool
	RMB, MoneyName           string
	ERROR                    *HomepageContent
	CustomLayout             *NativePageLayout
	// Exact source order: alipay-web, alipay-wap, yeepay, selfpay.
	Targets   [4]NativeSelBankWAPTarget
	ReturnURL string
	// Compact GetVS: nil with true is actual empty output, not an invented link.
	VersionSwitch          *HomepageContent
	VersionSwitchConfirmed bool
}

type NativeSelBankWAPResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	View        NativeSelBankWAPView
}

// Both GET and POST call this once with the unchanged request. The provider
// owns common admission/parser precedence. This page performs no payment,
// deletion, merchant selection or mutation, including action=godel.
type NativeSelBankWAPPageService interface {
	ResolveNativeSelBankWAP(context.Context, *http.Request) (NativeSelBankWAPResult, error)
}
