package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func counterBLLTextSame(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func counterBLLMockConnection(t *testing.T, label string) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	// Users.DB is intentionally absent: a counter lookup must use CommandDB.
	return &WAPBLLConnection{Identity: legacy.TextFromString(label), CommandDB: db}, mock
}

// These sqlmock rows only make the selected command pool observable. They are
// not original SQL Server/MySQL collation, coercion, or live-storage evidence.
func counterBLLMockRows(vid int64) *sqlmock.Rows {
	columns := make([]*sqlmock.Column, 25)
	for i, name := range wapCounterStorageColumns {
		kind := "BIGINT"
		var sample any = int64(0)
		switch i {
		case 5, 6, 23:
			kind, sample = "DATETIME", ""
		case 8, 9, 12, 15, 16, 17, 18, 19, 20, 21, 22:
			kind, sample = "VARCHAR", ""
		case 24:
			kind, sample = "INT", int32(0)
		}
		columns[i] = sqlmock.NewColumn(name).OfType(kind, sample).Nullable(i != 1)
	}
	values := make([]driver.Value, 25)
	values[1], values[16] = vid, "owner"
	return sqlmock.NewRowsWithColumnDefinition(columns...).AddRow(values...)
}

func counterBLLExpectRead(mock sqlmock.Sqlmock, vid int64) {
	mock.ExpectQuery(regexp.QuoteMeta(wapCounterReadSQL)).WithArgs("owner").WillReturnRows(counterBLLMockRows(vid))
}

func counterBLLReadVID(t *testing.T, bll *WAPCounterBLL) int64 {
	t.Helper()
	model, err := bll.GetModel2(legacy.TextFromString("owner"), auth.WAPCounterFormattingZhCN())
	if err != nil || model == nil {
		t.Fatal("saved counter command-pool lookup failed", err)
	}
	vid, err := auth.WAPCounterModelNumber(model, "vid")
	if err != nil {
		t.Fatal(err)
	}
	return vid
}

func counterBLLSavedDAL(t *testing.T, bll *WAPCounterBLL) *auth.WAPCounterDALReference {
	t.Helper()
	if bll == nil || bll.reference == nil {
		t.Fatal("missing constructed counter BLL")
	}
	dal, ok := bll.reference.DAL.(*auth.WAPCounterDALReference)
	if !ok || dal == nil {
		t.Fatal("missing saved counter DAL")
	}
	return dal
}

func TestWAPNativeCounterBLLSavedProviderAndClassStatics(t *testing.T) {
	text := legacy.TextFromString
	ctx := context.Background()
	providerA, mockA := counterBLLMockConnection(t, "metadata-A")
	providerB, mockB := counterBLLMockConnection(t, "metadata-B")
	userProvider := &WAPBLLConnection{Identity: text("metadata-user")}
	templateProvider := &WAPBLLConnection{Identity: text("metadata-template")}
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		switch name.String() {
		case "user":
			return userProvider, nil
		case "template":
			return templateProvider, nil
		case "counter-A":
			return providerA, nil
		case "counter-B":
			return providerB, nil
		default:
			return nil, errors.New("unexpected constructor instance")
		}
	}}
	for _, value := range []legacy.Text{runtime.LastInstance(), runtime.LastTemplateInstance(), runtime.LastCounterInstance()} {
		if !counterBLLTextSame(value, text("")) {
			t.Fatal("original class static must start as non-null empty text")
		}
	}
	user, err := runtime.NewUserBLL(text("user"))
	if err != nil {
		t.Fatal(err)
	}
	template, err := runtime.NewTemplateBLL(ctx, text("template"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := runtime.NewCounterBLL(ctx, text("counter-A"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := runtime.NewCounterBLL(ctx, text("counter-B"))
	if err != nil {
		t.Fatal(err)
	}
	dalA, dalB := counterBLLSavedDAL(t, a), counterBLLSavedDAL(t, b)
	if a == b || a.reference == b.reference || dalA == dalB || dalA.Provider != providerA || dalB.Provider != providerB ||
		!counterBLLTextSame(dalA.Instance, text("counter-A")) || !counterBLLTextSame(dalB.Instance, text("counter-B")) ||
		!counterBLLTextSame(dalA.Connection, providerA.Identity) || !counterBLLTextSame(dalB.Connection, providerB.Identity) {
		t.Fatal("counter construction shared a DAL or refreshed its resolved handle")
	}
	if !counterBLLTextSame(runtime.LastInstance(), text("user")) || !counterBLLTextSame(runtime.LastTemplateInstance(), text("template")) || !counterBLLTextSame(runtime.LastCounterInstance(), text("counter-B")) ||
		user.dal.connection != userProvider || template.dal.connection != templateProvider {
		t.Fatal("user/template/counter class statics or saved providers were coupled")
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("a saved counter lookup re-resolved current configuration")
		return nil, nil
	}
	counterBLLExpectRead(mockA, 101)
	counterBLLExpectRead(mockB, 202)
	if counterBLLReadVID(t, a) != 101 || counterBLLReadVID(t, b) != 202 {
		t.Fatal("counter wrapper did not use its own saved command pool")
	}
}

func TestWAPNativeCounterBLLFailureDoesNotRollbackStaticOrOldProvider(t *testing.T) {
	text := legacy.TextFromString
	ctx := context.Background()
	provider, mock := counterBLLMockConnection(t, "saved-metadata")
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return provider, nil }}
	user, template := text("separate-user"), text("separate-template")
	runtime.last.Store(&user)
	runtime.templateLast.Store(&template)
	old, err := runtime.NewCounterBLL(ctx, text("good"))
	if err != nil {
		t.Fatal(err)
	}
	saved := counterBLLSavedDAL(t, old)
	failure := errors.New("controlled counter provider failure")
	runtime.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !counterBLLTextSame(instance, text("failed")) || !counterBLLTextSame(runtime.LastCounterInstance(), instance) {
			t.Fatal("counter class static was not assigned before the provider callback")
		}
		return nil, failure
	}
	if fresh, err := runtime.NewCounterBLL(ctx, text("failed")); fresh != nil || !errors.Is(err, failure) {
		t.Fatalf("failed constructor returned an object or changed its error: %v", err)
	}
	if !counterBLLTextSame(runtime.LastCounterInstance(), text("failed")) || counterBLLSavedDAL(t, old) != saved || saved.Provider != provider ||
		!counterBLLTextSame(runtime.LastInstance(), user) || !counterBLLTextSame(runtime.LastTemplateInstance(), template) {
		t.Fatal("failed provider construction rolled back static or changed an old receiver")
	}
	counterBLLExpectRead(mock, 303)
	if counterBLLReadVID(t, old) != 303 {
		t.Fatal("old receiver lost its provider after another constructor failed")
	}
	runtime.Resolve = nil
	if fresh, err := runtime.NewCounterBLL(ctx, nil); fresh != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) || runtime.LastCounterInstance() != nil {
		t.Fatalf("missing resolver did not preserve nullable class-static assignment: %v", err)
	}
	if !counterBLLTextSame(runtime.LastInstance(), user) || !counterBLLTextSame(runtime.LastTemplateInstance(), template) || saved.Provider != provider {
		t.Fatal("missing counter resolver changed an unrelated static/provider")
	}
	counterBLLExpectRead(mock, 304)
	if counterBLLReadVID(t, old) != 304 {
		t.Fatal("lookup required a current resolver instead of saved provider")
	}
}

func TestWAPNativeCounterBLLInterleavedConstructorsKeepIndependentProviders(t *testing.T) {
	text := legacy.TextFromString
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	providerA, mockA := counterBLLMockConnection(t, "opaque-A")
	providerB, mockB := counterBLLMockConnection(t, "opaque-B")
	enteredA, releaseA := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseA) }) }
	defer release()
	runtime := &WAPBLLRuntime{}
	user, template := text("user-static"), text("template-static")
	runtime.last.Store(&user)
	runtime.templateLast.Store(&template)
	runtime.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
		switch instance.String() {
		case "A":
			correct := counterBLLTextSame(runtime.LastCounterInstance(), instance)
			close(enteredA)
			if !correct {
				return nil, errors.New("A provider reached before its class-static assignment")
			}
			select {
			case <-releaseA:
				return providerA, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case "B":
			if !counterBLLTextSame(runtime.LastCounterInstance(), instance) {
				return nil, errors.New("B provider reached before its class-static assignment")
			}
			return providerB, nil
		default:
			return nil, errors.New("unexpected interleaving instance")
		}
	}
	type constructed struct {
		bll *WAPCounterBLL
		err error
	}
	doneA, doneB := make(chan constructed, 1), make(chan constructed, 1)
	go func() { b, err := runtime.NewCounterBLL(ctx, text("A")); doneA <- constructed{b, err} }()
	select {
	case <-enteredA:
	case <-ctx.Done():
		t.Fatal("A did not reach its provider", ctx.Err())
	}
	if !counterBLLTextSame(runtime.LastCounterInstance(), text("A")) {
		t.Fatal("blocked A did not leave its class static visible")
	}
	go func() { b, err := runtime.NewCounterBLL(ctx, text("B")); doneB <- constructed{b, err} }()
	var b constructed
	select {
	case b = <-doneB:
	case <-ctx.Done():
		t.Fatal("B was incorrectly serialized behind A's blocked provider", ctx.Err())
	}
	if b.err != nil || b.bll == nil || !counterBLLTextSame(runtime.LastCounterInstance(), text("B")) || counterBLLSavedDAL(t, b.bll).Provider != providerB {
		t.Fatal("B did not finish with its own provider/static", b.err)
	}
	release()
	var a constructed
	select {
	case a = <-doneA:
	case <-ctx.Done():
		t.Fatal("A did not resume", ctx.Err())
	}
	if a.err != nil || a.bll == nil || !counterBLLTextSame(runtime.LastCounterInstance(), text("B")) || counterBLLSavedDAL(t, a.bll).Provider != providerA ||
		counterBLLSavedDAL(t, a.bll) == counterBLLSavedDAL(t, b.bll) || !counterBLLTextSame(runtime.LastInstance(), user) || !counterBLLTextSame(runtime.LastTemplateInstance(), template) {
		t.Fatal("resumed A overwrote B static or reused another receiver/provider", a.err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("post-interleaving lookup re-resolved a provider")
		return nil, nil
	}
	counterBLLExpectRead(mockA, 401)
	counterBLLExpectRead(mockB, 402)
	if counterBLLReadVID(t, a.bll) != 401 || counterBLLReadVID(t, b.bll) != 402 {
		t.Fatal("interleaved constructors lost their independent saved command pools")
	}
}
