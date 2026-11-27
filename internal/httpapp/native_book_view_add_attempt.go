package httpapp

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeBookViewAddAttemptState struct {
	session                 *ASPNETSession
	token, nextToken, title string
	bankLogs                int
}

// Reserve and rotate atomically against the actual InProc incarnation. The
// request lock is already held by page; the store lock also protects this CAS.
func nativeBookViewAddReserveAttempt(session *ASPNETSession, token, title string, bounty bool) (*nativeBookViewAddAttemptState, error) {
	if session == nil || session.store == nil || session.entry == nil || len(token) != 64 {
		return nil, auth.ErrNativeBookViewAddPending
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return nil, err
	}
	next := hex.EncodeToString(bytes[:])
	if next == token {
		return nil, auth.ErrNativeBookViewAddPending
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry ||
		entry.values[aspnetSessionASCIIKey(nativeBookViewAddCSRF)].String() != token ||
		entry.values[aspnetSessionASCIIKey(nativeBookViewAddAttempt)].String() != "" {
		return nil, auth.ErrNativeBookViewAddPending
	}
	entry.values[aspnetSessionASCIIKey(nativeBookViewAddAttempt)] = legacy.TextFromString(token)
	entry.values[aspnetSessionASCIIKey(nativeBookViewAddCSRF)] = legacy.TextFromString(next)
	logs := 1
	if bounty {
		logs++
	}
	return &nativeBookViewAddAttemptState{session: session, token: token, nextToken: next, title: title, bankLogs: logs}, nil
}

// Called only after the full chain, command Close and native presentation have
// returned. Never dispose an error prefix, clear content, or accept a new
// same-ID incarnation as authority for the original attempt.
func nativeBookViewAddConfirmAttempt(attempt *nativeBookViewAddAttemptState, progress repository.NativeBookViewAddWriteProgress, result frontend.BookViewAddResult) error {
	if attempt == nil || attempt.session == nil || attempt.session.store == nil || attempt.session.entry == nil ||
		!progress.Attempted || !progress.MainConfirmed || !progress.RewardConfirmed || progress.PostID <= 0 ||
		progress.AttachmentsConfirmed != 0 || progress.BankLogsConfirmed != attempt.bankLogs ||
		result.Status != 200 || result.RedirectURL != "" || result.View.Outcome != frontend.BookViewAddCreated ||
		result.View.Form != nil || result.View.Receipt == nil || result.View.Receipt.PostID != strconv.FormatInt(progress.PostID, 10) {
		return auth.ErrNativeBookViewAddPending
	}
	session := attempt.session
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	if entry == nil || entry != session.entry ||
		entry.values[aspnetSessionASCIIKey(nativeBookViewAddAttempt)].String() != attempt.token ||
		entry.values[aspnetSessionASCIIKey(nativeBookViewAddCSRF)].String() != attempt.nextToken ||
		entry.values[aspnetSessionASCIIKey("content")].String() != attempt.title {
		return auth.ErrNativeBookViewAddPending
	}
	delete(entry.values, aspnetSessionASCIIKey(nativeBookViewAddAttempt))
	return nil
}
