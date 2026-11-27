package httpapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const (
	nativeAdminLoginGenerationKey = "NativeAdmin:LoginGeneration"
	nativeAdminLoginProofKey      = "NativeAdmin:LoginComplete"
)

var errNativeAdminLoginProof = errors.New("native admin completed login proof is unavailable")

// Process-wide uniqueness also rejects stale finalization if an expired
// Session ID was replaced with a new store entry during an in-flight login.
var nativeAdminLoginGeneration atomic.Uint64

var nativeAdminLoginTupleKeys = [...]string{
	"Cache:SiteId", "Cache:UserID", "Cache:ManagerLvl", "Cache:SID",
	"Cache:UserName", "Cache:NickName", "Cache:SiteSpace", "Cache:MySpace",
	"Cache:IsCheck", "Cache:IsCheckSite", "Cache:siteVIP", "Cache:siteVersion",
	"Cache:MaxFileSize", "Cache:UpFileType",
}

// These helpers require the caller's Session request lock. The store lock
// protects one coherent snapshot; none of them reacquires the request lock.
func nativeAdminBeginLoginAttempt(session *ASPNETSession) (string, error) {
	if session == nil || session.store == nil {
		return "", errNativeAdminLoginProof
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry || entry.values == nil {
		return "", errNativeAdminLoginProof
	}
	delete(entry.values, aspnetSessionASCIIKey(nativeAdminLoginProofKey))
	key := aspnetSessionASCIIKey(nativeAdminLoginGenerationKey)
	var next uint64
	for {
		previous := nativeAdminLoginGeneration.Load()
		if previous == ^uint64(0) {
			return "", errNativeAdminLoginProof
		}
		if nativeAdminLoginGeneration.CompareAndSwap(previous, previous+1) {
			next = previous + 1
			break
		}
	}
	generation := strconv.FormatUint(next, 10)
	entry.values[key] = legacy.TextFromString(generation)
	return generation, nil
}

func nativeAdminClearLoginProof(session *ASPNETSession) {
	if session == nil || session.store == nil {
		return
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	if entry := session.store.entries[session.id]; entry != nil && entry == session.entry {
		delete(entry.values, aspnetSessionASCIIKey(nativeAdminLoginProofKey))
	}
}

func nativeAdminPublishLoginProof(session *ASPNETSession, generation string, siteID, userID int64, level, sid string) error {
	if session == nil || session.store == nil || siteID <= 0 || userID <= 0 || generation == "" || level == "" || sid == "" {
		return errNativeAdminLoginProof
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry || entry.values[aspnetSessionASCIIKey(nativeAdminLoginGenerationKey)].String() != generation {
		return errNativeAdminLoginProof
	}
	if entry.values[aspnetSessionASCIIKey("Cache:SiteId")].String() != strconv.FormatInt(siteID, 10) ||
		entry.values[aspnetSessionASCIIKey("Cache:UserID")].String() != strconv.FormatInt(userID, 10) ||
		entry.values[aspnetSessionASCIIKey("Cache:ManagerLvl")].String() != level ||
		entry.values[aspnetSessionASCIIKey("Cache:SID")].String() != sid {
		return errNativeAdminLoginProof
	}
	digest, ok := nativeAdminLoginTupleDigest(entry)
	if !ok {
		return errNativeAdminLoginProof
	}
	entry.values[aspnetSessionASCIIKey(nativeAdminLoginProofKey)] = legacy.TextFromString(
		generation + "|" + strconv.FormatInt(siteID, 10) + "|" + strconv.FormatInt(userID, 10) + "|" + digest)
	return nil
}

func nativeAdminLoginIdentity(session *ASPNETSession) (siteID, userID int64, ok bool) {
	if session == nil || session.store == nil {
		return 0, 0, false
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry {
		return 0, 0, false
	}
	parts := strings.Split(entry.values[aspnetSessionASCIIKey(nativeAdminLoginProofKey)].String(), "|")
	if len(parts) != 4 || parts[0] == "" || parts[0] != entry.values[aspnetSessionASCIIKey(nativeAdminLoginGenerationKey)].String() {
		return 0, 0, false
	}
	generation, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || generation == 0 || strconv.FormatUint(generation, 10) != parts[0] {
		return 0, 0, false
	}
	siteID, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || siteID <= 0 || strconv.FormatInt(siteID, 10) != parts[1] {
		return 0, 0, false
	}
	userID, err = strconv.ParseInt(parts[2], 10, 64)
	if err != nil || userID <= 0 || strconv.FormatInt(userID, 10) != parts[2] ||
		parts[1] != entry.values[aspnetSessionASCIIKey("Cache:SiteId")].String() ||
		parts[2] != entry.values[aspnetSessionASCIIKey("Cache:UserID")].String() ||
		entry.values[aspnetSessionASCIIKey("Cache:ManagerLvl")].String() == "" ||
		entry.values[aspnetSessionASCIIKey("Cache:SID")].String() == "" {
		return 0, 0, false
	}
	digest, valid := nativeAdminLoginTupleDigest(entry)
	if !valid || digest != parts[3] {
		return 0, 0, false
	}
	return siteID, userID, true
}

func nativeAdminLoginTupleDigest(entry *aspnetSessionEntry) (string, bool) {
	var tuple struct {
		Values [len(nativeAdminLoginTupleKeys)]legacy.Text
		Menu   *auth.NativeAdminMenu
	}
	for i, key := range nativeAdminLoginTupleKeys {
		value, exists := entry.values[aspnetSessionASCIIKey(key)]
		if !exists {
			return "", false
		}
		tuple.Values[i] = value
	}
	tuple.Menu = entry.adminMenu
	encoded, err := json.Marshal(tuple)
	if err != nil {
		return "", false
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), true
}
