package httpapp

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"

	"kelin-go/internal/legacy"
)

// Latest ZIP GetMobieleUAInfo key. The shared old legacy.CheckLicense key is
// different and remains untouched for its separately qualified route scopes.
const nativeAdminForumWebFeatureModulus = "mnZ0BxmtSuFrI2MRlZemg8/MnPuwPXitfJ0rQJ/3BrlEtipUmkH1fY2Khl+oGny1aeUJX8BvDRGnoL3CnQX7lXd0y1axHL0XywdrdLHWUlKj2gCkaysE8kjCw6tSaVO9DOMsWsC5E4cauTv2oF3bBZrN4dkQwnxfdAJdvIU3KcE="

var ErrNativeAdminForumWebFeatureDenied = errors.New("original WEB bbs function is unavailable (type=-1)")
var ErrNativeAdminForumWebFeatureRegistration = errors.New("original WEB page requires registration (type=-2)")

type NativeAdminForumWebFeatureDomainSource interface {
	NativeAdminForumWebFeatureDomain(context.Context) (legacy.Text, error)
}

type nativeAdminForumWebFeatureRuntime struct {
	mu                      sync.Mutex
	code                    string
	functions, registration string
	domain                  NativeAdminForumWebFeatureDomainSource
	key                     *rsa.PublicKey
}

func NewNativeAdminForumWebContentFeatureGate(settings *legacy.AppSettings, domain NativeAdminForumWebFeatureDomainSource) (NativeAdminForumWebContentFeatureGate, error) {
	if settings == nil || nativeMemberLoginMissing(domain) {
		return nil, ErrNativeAdminForumWebContentFeature
	}
	code, err := settings.GetAppString(legacy.TextFromString("KL_License"))
	if err != nil {
		return nil, err
	}
	modulus, err := base64.StdEncoding.DecodeString(nativeAdminForumWebFeatureModulus)
	if err != nil {
		return nil, ErrNativeAdminForumWebContentFeature
	}
	runtime := &nativeAdminForumWebFeatureRuntime{code: code.String(), domain: domain, key: &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: 65537}}
	return func(ctx context.Context, _ *http.Request, site int64, page int) error {
		if ctx == nil || site <= 0 || page < 1 {
			return ErrNativeAdminForumWebContentFeature
		}
		return runtime.check(ctx, page)
	}, nil
}

func nativeAdminForumWebFeatureDomain(raw legacy.Text) (legacy.Text, error) {
	if len(raw) == 0 {
		return legacy.TextFromString("kelink.com"), nil
	}
	lower, err := legacy.CLRLowerZhCN(raw.Trim())
	if err != nil {
		return nil, err
	}
	if lower.String() == "xfjz8.com" || lower.String() == "mrpej.com" {
		return legacy.TextFromString("wap.kelink.com"), nil
	}
	// Only the special comparison trims/lowercases. Return all other actual
	// nonempty values intact, including a whitespace-only database string.
	return append(legacy.Text{}, raw...), nil
}

func nativeAdminForumWebFeatureMachine(raw legacy.Text) (string, error) {
	domain, err := nativeAdminForumWebFeatureDomain(raw)
	if err != nil {
		return "", err
	}
	text := legacy.CLRUpperZhCN(domain.Trim().Replace(".", "0"))
	for range 5 {
		text = legacy.EncodeKLText(text)
	}
	return text.String(), nil
}

func nativeAdminForumWebFeatureVerify(machine, code string, key *rsa.PublicKey) bool {
	if key == nil || key.N == nil {
		return false
	}
	prefix := code[:strings.IndexByte(code, '=')+1]
	prefix = strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(prefix)
	signature, err := base64.StdEncoding.DecodeString(prefix)
	if err != nil {
		return false
	}
	units := legacy.TextFromString(machine)
	input := make([]byte, len(units))
	for i, c := range units {
		input[i] = '?'
		if c <= 127 {
			input[i] = byte(c)
		}
	}
	digest := sha1.Sum(input)
	return rsa.VerifyPKCS1v15(key, crypto.SHA1, digest[:], signature) == nil
}

func (r *nativeAdminForumWebFeatureRuntime) check(ctx context.Context, page int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	// Original KLFUN lazily caches only a nonempty successful lowercased result.
	if r.functions == "" {
		plain, err := legacy.DecodeLicenseFunctions(legacy.LicenseFunction(r.code))
		if err != nil {
			return err
		}
		lower, err := legacy.CLRLowerZhCN(legacy.TextFromString(plain))
		if err != nil {
			return err
		}
		r.functions = lower.String()
	}
	if !strings.Contains(r.functions, "bbs") {
		return ErrNativeAdminForumWebFeatureDenied
	}
	if page <= 2 {
		return ctx.Err()
	}
	parts := strings.Split(r.functions, "|")
	if len(parts) > 1 && parts[1] == "5" {
		r.registration = "1"
		return ctx.Err()
	}
	if r.registration == "" {
		raw, err := r.domain.NativeAdminForumWebFeatureDomain(ctx)
		if err != nil {
			return err
		}
		machine, err := nativeAdminForumWebFeatureMachine(raw)
		if err != nil {
			return err
		}
		r.registration = "0"
		if nativeAdminForumWebFeatureVerify(machine, r.code, r.key) {
			r.registration = "1"
		}
	}
	if r.registration == "0" {
		return ErrNativeAdminForumWebFeatureRegistration
	}
	return ctx.Err()
}
