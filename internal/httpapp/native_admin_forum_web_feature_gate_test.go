package httpapp

import (
	"context"
	"crypto"
	"crypto/cipher"
	"crypto/des"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeAdminForumWebFeatureDomainFixture struct {
	raw   legacy.Text
	err   error
	reads int
}

func (f *nativeAdminForumWebFeatureDomainFixture) NativeAdminForumWebFeatureDomain(context.Context) (legacy.Text, error) {
	f.reads++
	return f.raw, f.err
}

func nativeAdminForumWebFeatureEncodeFixture(t *testing.T, plain string) string {
	t.Helper()
	data := []byte(plain)
	padding := des.BlockSize - len(data)%des.BlockSize
	for range padding {
		data = append(data, byte(padding))
	}
	block, err := des.NewCipher([]byte("KL****KL"))
	if err != nil {
		t.Fatal(err)
	}
	cipher.NewCBCEncrypter(block, []byte("KL****KL")).CryptBlocks(data, data)
	return base64.StdEncoding.EncodeToString(data)
}

func nativeAdminForumWebFeatureGateFixture(t *testing.T, functions string, domain *nativeAdminForumWebFeatureDomainFixture) NativeAdminForumWebContentFeatureGate {
	t.Helper()
	code := "=" + nativeAdminForumWebFeatureEncodeFixture(t, functions)
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_License": &code})
	if err != nil {
		t.Fatal(err)
	}
	gate, err := NewNativeAdminForumWebContentFeatureGate(settings, domain)
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func TestNativeAdminForumWebFeatureLatestSubstringLowerAndFirstTwoPagesNoRSAOrDomain(t *testing.T) {
	domain := &nativeAdminForumWebFeatureDomainFixture{err: errors.New("must not read domain")}
	gate := nativeAdminForumWebFeatureGateFixture(t, "prefix|0|xXXBBSXXx", domain)
	for _, page := range []int{1, 2} {
		if err := gate(context.Background(), &http.Request{Host: "not-the-domain.test"}, 7, page); err != nil {
			t.Fatal(err)
		}
	}
	if domain.reads != 0 {
		t.Fatal(domain.reads)
	}
}

func TestNativeAdminForumWebFeatureMissingBBSReturnsTypeMinusOneBeforeRegistration(t *testing.T) {
	domain := &nativeAdminForumWebFeatureDomainFixture{}
	gate := nativeAdminForumWebFeatureGateFixture(t, "x|5|album", domain)
	if err := gate(context.Background(), nil, 7, 3); !errors.Is(err, ErrNativeAdminForumWebFeatureDenied) || domain.reads != 0 {
		t.Fatal(err, domain.reads)
	}
}

func TestNativeAdminForumWebFeatureVersionFiveSkipsDomainAndInvalidSignature(t *testing.T) {
	domain := &nativeAdminForumWebFeatureDomainFixture{err: errors.New("unavailable")}
	gate := nativeAdminForumWebFeatureGateFixture(t, "site|5|bbs", domain)
	if err := gate(context.Background(), nil, 7, 99); err != nil || domain.reads != 0 {
		t.Fatal(err, domain.reads)
	}
}

func TestNativeAdminForumWebFeatureNonFiveInvalidSignatureCachesZeroAtPageThree(t *testing.T) {
	domain := &nativeAdminForumWebFeatureDomainFixture{raw: legacy.TextFromString("actual.test")}
	gate := nativeAdminForumWebFeatureGateFixture(t, "site|05|bbs", domain)
	for _, site := range []int64{7, 1000} {
		if err := gate(context.Background(), nil, site, 3); !errors.Is(err, ErrNativeAdminForumWebFeatureRegistration) {
			t.Fatal(err)
		}
	}
	if domain.reads != 1 {
		t.Fatal("registration did not keep the original shared callback cache", domain.reads)
	}
}

func TestNativeAdminForumWebFeatureDomainFailureIsNotUnregisteredFallback(t *testing.T) {
	failure := errors.New("actual global domain read failed")
	domain := &nativeAdminForumWebFeatureDomainFixture{err: failure}
	gate := nativeAdminForumWebFeatureGateFixture(t, "x|0|bbs", domain)
	for range 2 {
		if err := gate(context.Background(), nil, 7, 3); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if domain.reads != 2 {
		t.Fatal("failed argument evaluation was cached as registration0", domain.reads)
	}
}

func TestNativeAdminForumWebFeatureOriginalGlobalDomainFallbackSpecialMappingsAndWhitespace(t *testing.T) {
	for _, test := range []struct{ raw, want string }{{"", "kelink.com"}, {"  XFJZ8.COM ", "wap.kelink.com"}, {"mrpej.com", "wap.kelink.com"}, {"  Actual.Test  ", "  Actual.Test  "}, {"   ", "   "}} {
		got, err := nativeAdminForumWebFeatureDomain(legacy.TextFromString(test.raw))
		if err != nil || got.String() != test.want {
			t.Fatal(test, got, err)
		}
	}
	white, err := nativeAdminForumWebFeatureMachine(legacy.TextFromString("   "))
	if err != nil {
		t.Fatal(err)
	}
	empty, err := nativeAdminForumWebFeatureMachine(nil)
	if err != nil || white == empty {
		t.Fatal("whitespace was incorrectly refallbacked", white, empty, err)
	}
	got, err := nativeAdminForumWebFeatureMachine(legacy.TextFromString("  Actual.Test  "))
	if err != nil || got != legacy.LicenseMachineCode("Actual.Test") {
		t.Fatal(got, err)
	}
}

func TestNativeAdminForumWebFeatureSHA1ASCIIPrefixAndSyntheticPositiveVerification(t *testing.T) {
	// A generated unit-test key exercises the transform, not the vendor key.
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	machine := "A\U0001f600\u4e2d"
	// Encoding.ASCII replaces each non-ASCII UTF16 unit, so emoji is two '?'.
	digest := sha1.Sum([]byte("A???"))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	code := base64.StdEncoding.EncodeToString(signature) + nativeAdminForumWebFeatureEncodeFixture(t, "x|0|bbs")
	if !nativeAdminForumWebFeatureVerify(machine, code, &key.PublicKey) {
		t.Fatal("actual SHA1/ASCII/signature-prefix verification failed")
	}
	if nativeAdminForumWebFeatureVerify("wrong", code, &key.PublicKey) || nativeAdminForumWebFeatureVerify(machine, "missing-separator", &key.PublicKey) || nativeAdminForumWebFeatureVerify(machine, code, nil) {
		t.Fatal("invalid signature accepted")
	}
}

func TestNativeAdminForumWebFeatureRuntimeValidSignatureDoesNotUseOldRegisteredBoolean(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	domain := &nativeAdminForumWebFeatureDomainFixture{raw: legacy.TextFromString("actual.test")}
	machine, err := nativeAdminForumWebFeatureMachine(domain.raw)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha1.Sum([]byte(machine))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	r := &nativeAdminForumWebFeatureRuntime{code: base64.StdEncoding.EncodeToString(signature) + nativeAdminForumWebFeatureEncodeFixture(t, "x|0|bbs"), domain: domain, key: &key.PublicKey}
	if err := r.check(context.Background(), 3); err != nil || r.registration != "1" || domain.reads != 1 {
		t.Fatal(err, r.registration, domain.reads)
	}
}

func TestNativeAdminForumWebFeatureFactoryRefusesMissingOwnerBadPayloadAndCancelledContext(t *testing.T) {
	if _, err := NewNativeAdminForumWebContentFeatureGate(nil, &nativeAdminForumWebFeatureDomainFixture{}); !errors.Is(err, ErrNativeAdminForumWebContentFeature) {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	var missing *nativeAdminForumWebFeatureDomainFixture
	if _, err := NewNativeAdminForumWebContentFeatureGate(settings, missing); !errors.Is(err, ErrNativeAdminForumWebContentFeature) {
		t.Fatal(err)
	}
	gate, err := NewNativeAdminForumWebContentFeatureGate(settings, &nativeAdminForumWebFeatureDomainFixture{})
	if err != nil {
		t.Fatal(err)
	}
	if err := gate(context.Background(), nil, 7, 1); !errors.Is(err, legacy.ErrLicensePayload) {
		t.Fatal("bad KLFUN silently became allowed", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := gate(ctx, nil, 7, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNativeAdminForumWebFeatureLatestPublicKeyIsDistinctAnd1024Bits(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(nativeAdminForumWebFeatureModulus)
	if err != nil || len(data) != 128 || !strings.HasPrefix(nativeAdminForumWebFeatureModulus, "mnZ0BxmtSuFrI2MRlZem") || strings.HasPrefix(nativeAdminForumWebFeatureModulus, "uh9F4L86") {
		t.Fatal("latest WEB key changed", err, len(data))
	}
}

func TestNativeAdminForumWebFeatureRoutesTypedDenialsTransferAtSameBrowserURL(t *testing.T) {
	for _, test := range []struct {
		failure error
		code    int
	}{{ErrNativeAdminForumWebFeatureDenied, -1}, {ErrNativeAdminForumWebFeatureRegistration, -2}, {legacy.ErrLicensePayload, 0}} {
		s, _, session, _ := nativeAdminForumWebContentFixtureService(t, "00")
		s.feature = func(context.Context, *http.Request, int64, int) error { return test.failure }
		presented := 0
		routes, err := NewNativeAdminForumWebContentFeatureRoutes(s, func(p NativeAdminForumWebFeatureTimeoutPresentation) (string, error) {
			presented++
			if p.Type != test.code || p.OriginalPath != NativeAdminGlobalForumWebContentPath {
				t.Fatal(p)
			}
			return "qualified original timeout", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		response, err := routes.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, NativeAdminGlobalForumWebContentPath, session.ID(), nil))
		if test.code == 0 {
			if !errors.Is(err, test.failure) || presented != 0 {
				t.Fatal(err, presented)
			}
		} else if err != nil || response.Status != 200 || response.Header.Get("Location") != "" || string(response.Body) != "qualified original timeout" || presented != 1 {
			t.Fatal(response, err, presented)
		}
	}
}
