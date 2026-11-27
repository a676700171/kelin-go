package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPLinkImageEditorScope = errors.New("friend-link image editor record scope mismatch")

// These values come from the admitted page/session and selected record, never
// from an unverified upload form. This type alone does not grant permission.
type WAPLinkImageEditorScope struct {
	SiteID, ClassID, ActorID, LinkID int64
}

func ValidateWAPLinkImageEditorScope(scope WAPLinkImageEditorScope) error {
	if scope.SiteID <= 0 || scope.ClassID <= 0 || scope.ActorID < 0 || scope.LinkID <= 0 {
		return ErrWAPLinkImageEditorScope
	}
	return nil
}

func ValidateWAPLinkImageEditorModel(scope WAPLinkImageEditorScope, model *WAPLinkModel) error {
	if ValidateWAPLinkImageEditorScope(scope) != nil || model == nil || model.ID != scope.LinkID ||
		model.UserID != scope.SiteID || model.ClassID != scope.ClassID || model.Image == nil || model.File == nil || model.RedirectURL == nil {
		return ErrWAPLinkImageEditorScope
	}
	return nil
}

type WAPLinkImageEditorEffect struct {
	Stage string
	// Returned means the call returned nil, not that a durable write/readback
	// was proved. An attempted call may already have effects even on error.
	Attempted, Returned bool
}

type WAPLinkImageEditorResult struct {
	Model   *WAPLinkModel
	INFO    legacy.Text
	Effects []WAPLinkImageEditorEffect
}

type WAPLinkImageEditorModelSteps struct {
	WriteFiles func(WAPLinkImageEditorScope, legacy.Text) error
	Update     func(WAPLinkImageEditorScope, *WAPLinkModel) error
	DeleteFile func(legacy.Text) error
	Lock       func(WAPLinkImageEditorScope) (int64, error)
}

// Request-local model stage. Each instance accepts one mutation, preventing an
// automatic replay of a failed operation against the same stale snapshot.
type WAPLinkImageEditorModel struct {
	scope    WAPLinkImageEditorScope
	book     *WAPLinkModel
	consumed bool
}

func LoadWAPLinkImageEditorModel(scope WAPLinkImageEditorScope, read func(int64) (*WAPLinkModel, error)) (*WAPLinkImageEditorModel, error) {
	if err := ValidateWAPLinkImageEditorScope(scope); err != nil {
		return nil, err
	}
	if read == nil {
		return nil, ErrWAPLinkPending
	}
	book, err := read(scope.LinkID)
	if err != nil {
		return nil, err
	}
	if err := ValidateWAPLinkImageEditorModel(scope, book); err != nil {
		return nil, err
	}
	return &WAPLinkImageEditorModel{scope: scope, book: cloneWAPLinkModifyLatestModel(book)}, nil
}

func (m *WAPLinkImageEditorModel) begin() (WAPLinkImageEditorResult, error) {
	if m == nil || m.consumed || ValidateWAPLinkImageEditorModel(m.scope, m.book) != nil {
		return WAPLinkImageEditorResult{}, ErrWAPLinkImageEditorScope
	}
	m.consumed = true
	return WAPLinkImageEditorResult{Model: cloneWAPLinkModifyLatestModel(m.book), INFO: legacy.Text{}}, nil
}

func (r *WAPLinkImageEditorResult) call(stage string, fn func() error) error {
	r.Effects = append(r.Effects, WAPLinkImageEditorEffect{Stage: stage, Attempted: true})
	index := len(r.Effects) - 1
	if err := fn(); err != nil {
		return err
	}
	r.Effects[index].Returned = true
	return nil
}

// Delete uses ordinal UTF16 substring Replace, not split-item deletion. SQL
// runs before DeleteFile; a later file failure never compensates the SQL call.
func (m *WAPLinkImageEditorModel) DeletePath(value legacy.Text, p WAPLinkImageEditorModelSteps) (WAPLinkImageEditorResult, error) {
	if value == nil {
		return WAPLinkImageEditorResult{}, legacy.ErrCLRNullString
	}
	if len(value) == 0 {
		return WAPLinkImageEditorResult{}, ErrWAPLinkPending
	}
	if p.WriteFiles == nil || p.DeleteFile == nil {
		return WAPLinkImageEditorResult{}, ErrWAPLinkPending
	}
	r, err := m.begin()
	if err != nil {
		return r, err
	}
	files := make(legacy.Text, 0, len(r.Model.File))
	for i := 0; i < len(r.Model.File); {
		if len(value) <= len(r.Model.File)-i && slices.Equal(r.Model.File[i:i+len(value)], value) {
			i += len(value)
		} else {
			files = append(files, r.Model.File[i])
			i++
		}
	}
	r.Model.File = files
	if err := r.call("write-files", func() error { return p.WriteFiles(m.scope, slices.Clone(files)) }); err != nil {
		return r, err
	}
	err = r.call("delete-file", func() error { return p.DeleteFile(slices.Clone(value)) })
	return r, err
}

// FinishUpload starts after the original upload loop. The caller retains all
// earlier quota/log/file/thumbnail effects, including when INFO is nonempty.
// No multipart processing or upload admission is implemented by this method.
func (m *WAPLinkImageEditorModel) FinishUpload(types, uploaded, info legacy.Text, p WAPLinkImageEditorModelSteps) (WAPLinkImageEditorResult, error) {
	if uploaded == nil || info == nil {
		return WAPLinkImageEditorResult{}, legacy.ErrCLRNullString
	}
	r, err := m.begin()
	if err != nil {
		return r, err
	}
	r.INFO = slices.Clone(info)
	if len(info) != 0 {
		return r, nil
	}
	if p.Lock == nil || p.Update == nil || textEqual(types, "1") && p.DeleteFile == nil {
		return r, ErrWAPLinkPending
	}
	var locked int64
	if err := r.call("lock", func() error { var err error; locked, err = p.Lock(m.scope); return err }); err != nil {
		return r, err
	}
	if locked > -1 {
		r.INFO = legacy.TextFromString("LOCK")
		return r, nil
	}
	if textEqual(types, "1") {
		if err := r.call("delete-old-image", func() error { return p.DeleteFile(slices.Clone(r.Model.Image)) }); err != nil {
			return r, err
		}
		r.Model.Image = slices.Clone(uploaded)
	} else {
		r.Model.File = concatWAPGateText(r.Model.File, legacy.TextFromString("|"), uploaded)
	}
	r.Model.MakerID = m.scope.ActorID
	if err := r.call("update-latest", func() error { return p.Update(m.scope, cloneWAPLinkModifyLatestModel(r.Model)) }); err != nil {
		return r, err
	}
	r.INFO = legacy.TextFromString("OK")
	return r, nil
}
