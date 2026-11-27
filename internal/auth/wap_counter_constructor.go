package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPCounterConstructorPending = errors.New("original counter constructor/wrapper dependency is pending")

// Statics belong to vcount_BLL alone, not user_BLL or the connection cache.
// The owner initializes Instance to non-null empty text, as the original cctor.
type WAPCounterBLLStatics struct{ Instance legacy.Text }

type WAPCounterDALReference struct {
	Instance   legacy.Text
	Connection legacy.Text
	Provider   any
}

type WAPCounterBLLReference struct{ DAL any }

type WAPCounterConstructorSteps struct {
	ResolveConnection func(legacy.Text) (legacy.Text, any, error)
	NewDAL            func(legacy.Text) (any, error)
	// Optional instrumentation; nil adds no required migration dependency.
	Observed func(stage string, receiver any) error
}

type WAPCounterBLLLookupSteps struct {
	Lookup   func(any, legacy.Text) (any, error)
	Observed func(stage string, receiver any) error
}

func wapCounterConstructorPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPCounterConstructorPending, name)
}

func wapCounterConstructorObserve(observe func(string, any) error, stage string, value any) error {
	if observe != nil {
		return observe(stage, value)
	}
	return nil
}

// The two field initializers precede Object::.ctor in the original 20 IL.
// Connection text is observation metadata; Provider is the saved opaque handle
// selected at resolution, not a later lookup using current BLL static state.
func NewWAPCounterDAL(instance legacy.Text, p WAPCounterConstructorSteps) (*WAPCounterDALReference, error) {
	dal := &WAPCounterDALReference{Instance: legacy.TextFromString("kelinkWAP_Check")}
	if err := wapCounterConstructorObserve(p.Observed, "dal:default-instance", dal); err != nil {
		return nil, err
	}
	dal.Connection = legacy.Text{}
	if err := wapCounterConstructorObserve(p.Observed, "dal:default-connection", dal); err != nil {
		return nil, err
	}
	if err := wapCounterConstructorObserve(p.Observed, "dal:object", dal); err != nil {
		return nil, err
	}
	dal.Instance = instance
	if err := wapCounterConstructorObserve(p.Observed, "dal:instance", dal); err != nil {
		return nil, err
	}
	if p.ResolveConnection == nil {
		return nil, wapCounterConstructorPending("PubConstant.GetConnectionString")
	}
	connection, provider, err := p.ResolveConnection(dal.Instance)
	if err != nil {
		return nil, err
	}
	dal.Connection, dal.Provider = connection, provider
	if err := wapCounterConstructorObserve(p.Observed, "dal:connection", dal); err != nil {
		return nil, err
	}
	return dal, nil
}

// A failed DAL/provider construction does not roll back vcount_BLL.Instance.
// The newly allocated BLL is not returned when the original constructor throws.
func NewWAPCounterBLL(statics *WAPCounterBLLStatics, instance legacy.Text, p WAPCounterConstructorSteps) (*WAPCounterBLLReference, error) {
	bll := &WAPCounterBLLReference{}
	if err := wapCounterConstructorObserve(p.Observed, "bll:object", bll); err != nil {
		return nil, err
	}
	if statics == nil {
		return nil, wapCounterConstructorPending("vcount_BLL static owner")
	}
	statics.Instance = instance
	if err := wapCounterConstructorObserve(p.Observed, "bll:static", bll); err != nil {
		return nil, err
	}
	if p.NewDAL == nil {
		return nil, wapCounterConstructorPending("new vcount_DAL")
	}
	dal, err := p.NewDAL(instance)
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(dal) {
		return nil, wapCounterConstructorPending("new vcount_DAL returned null")
	}
	if err := wapCounterConstructorObserve(p.Observed, "bll:new-dal-return", dal); err != nil {
		return nil, err
	}
	bll.DAL = dal
	if err := wapCounterConstructorObserve(p.Observed, "bll:dal", bll); err != nil {
		return nil, err
	}
	return bll, nil
}

// This is the complete original 9-IL BLL wrapper, not the 842-IL DAL mapper.
// Save the receiver's readonly DAL before any observed dependency can mutate
// statics or the exposed test reference. No constructor/provider is rerun.
func GetWAPCounterModel2FromBLL(bll *WAPCounterBLLReference, username legacy.Text, p WAPCounterBLLLookupSteps) (any, error) {
	if bll == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := bll.DAL
	if err := wapCounterConstructorObserve(p.Observed, "wrapper:dal", dal); err != nil {
		return nil, err
	}
	if wapNullModelReference(dal) {
		return nil, legacy.ErrCLRNullString
	}
	if p.Lookup == nil {
		return nil, wapCounterConstructorPending("vcount_DAL.GetModel2")
	}
	return p.Lookup(dal, username)
}
