package auth

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeAlbumMutationFixture struct {
	NativeAlbumMutationStore
	stages    []string
	book      *WAPAlbumBook
	reply     *WAPAlbumReply
	insertErr error
}

func (f *nativeAlbumMutationFixture) ReadAlbumPhoto(context.Context, NativeAlbumScope, int64) (*WAPAlbumBook, error) {
	f.stages = append(f.stages, "read-photo")
	return f.book, nil
}
func (f *nativeAlbumMutationFixture) IncrementAlbumCounter(context.Context, NativeAlbumScope, int64, bool) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "counter")
	return NativeAlbumReceipt{Stage: "counter", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumMutationFixture) InsertAlbumReply(_ context.Context, _ NativeAlbumScope, reply *WAPAlbumReply) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "reply-insert")
	f.reply = reply
	return NativeAlbumReceipt{Stage: "reply-insert", Attempted: true, Committed: f.insertErr == nil, ReadBackVerified: f.insertErr == nil}, f.insertErr
}

func TestNativeAlbumLatestNumericLongOnly(t *testing.T) {
	for _, item := range []struct {
		text string
		want bool
	}{{"", false}, {"-1", false}, {" -0 ", false}, {"1.0", false}, {"1e3", false}, {"9223372036854775808", false}, {"+001", true}, {"0", true}, {"9223372036854775807", true}} {
		got, e := NativeAlbumIsNumeric(legacy.TextFromString(item.text))
		if e != nil || got != item.want {
			t.Fatalf("%q got=%v err=%v", item.text, got, e)
		}
	}
}
func TestNativeAlbumOwnerIsActualActorNotTargetQuery(t *testing.T) {
	f := &nativeAlbumMutationFixture{book: &WAPAlbumBook{ID: 7, UserID: 1000, MakerID: 43}}
	out, e := MutateNativeAlbum(context.Background(), NativeAlbumMutation{Operation: "avatar", Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, ActorUserIDText: legacy.TextFromString("42"), ID: 7}, NativeAlbumMutationSteps{Store: f})
	if !errors.Is(e, ErrNativeMemberAlbumOwner) || len(out.Receipts) != 0 || !slices.Equal(f.stages, []string{"read-photo"}) {
		t.Fatalf("out=%+v stages=%v err=%v", out, f.stages, e)
	}
}
func TestNativeAlbumReplyCounterInsertSessionVisitOrder(t *testing.T) {
	f := &nativeAlbumMutationFixture{}
	now := time.Date(2026, 11, 18, 8, 1, 2, 0, legacy.Shanghai())
	var stored legacy.Text
	out, e := MutateNativeAlbum(context.Background(), NativeAlbumMutation{Operation: "reply", Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42, ClassID: 3}, ID: 7, Values: map[string]legacy.Text{"content": legacy.TextFromString("abcdefghijk")}, Review: 1}, NativeAlbumMutationSteps{Store: f, Clock: func() (time.Time, error) { f.stages = append(f.stages, "clock"); return now, nil }, Nickname: legacy.TextFromString("member"), SetContent: func(v legacy.Text) error {
		f.stages = append(f.stages, "session")
		stored = slices.Clone(v)
		return nil
	}, VisitReply: func(_ context.Context, v legacy.Text) error {
		f.stages = append(f.stages, "visit")
		if v.String() != "abcdefghij..." {
			t.Fatal(v.String())
		}
		return nil
	}})
	if e != nil || out.Info != "OK" || !out.RetryForbidden || f.reply.IsCheck != 1 || stored.String() != "abcdefghijk" || !slices.Equal(f.stages, []string{"counter", "clock", "reply-insert", "session", "visit"}) {
		t.Fatalf("out=%+v stages=%v err=%v", out, f.stages, e)
	}
}
func TestNativeAlbumReplyFailedInsertRetainsCommittedCounter(t *testing.T) {
	marker := errors.New("insert failed")
	f := &nativeAlbumMutationFixture{insertErr: marker}
	out, e := MutateNativeAlbum(context.Background(), NativeAlbumMutation{Operation: "reply", Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, ID: 7, Values: map[string]legacy.Text{"content": legacy.TextFromString("hello")}}, NativeAlbumMutationSteps{Store: f, Clock: func() (time.Time, error) { return time.Date(2026, 11, 18, 0, 0, 0, 0, legacy.Shanghai()), nil }, Nickname: legacy.TextFromString("member"), SetContent: func(legacy.Text) error { t.Fatal("session after failed insert"); return nil }, VisitReply: func(context.Context, legacy.Text) error { t.Fatal("visit after failed insert"); return nil }})
	if !errors.Is(e, marker) || out.Info != "" || len(out.Receipts) != 2 || !out.Receipts[0].Committed || out.Receipts[1].Committed || !out.RetryForbidden {
		t.Fatalf("out=%+v err=%v", out, e)
	}
}

type nativeAlbumReadFixture struct {
	NativeAlbumReadStore
	where  legacy.Text
	query  WAPMyAlbumQuery
	counts int
}

func (f *nativeAlbumReadFixture) CountAlbumPhotos(_ context.Context, _ NativeAlbumScope, where legacy.Text, _ bool) (int64, error) {
	f.counts++
	f.where = slices.Clone(where)
	return 1, nil
}
func (f *nativeAlbumReadFixture) ListAlbumPhotos(_ context.Context, _ NativeAlbumScope, q WAPMyAlbumQuery, _ bool) ([]*WAPAlbumBook, error) {
	f.query = q
	return nil, nil
}
func TestNativeAlbumListRawOwnerTextAndGetTotalHint(t *testing.T) {
	f := &nativeAlbumReadFixture{}
	out, e := ReadNativeAlbumList(context.Background(), NativeAlbumListInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, ActorText: legacy.TextFromString("42"), TargetText: legacy.TextFromString("+042"), SmallTypeText: legacy.TextFromString("0"), TotalHint: legacy.TextFromString("6"), DefaultPageSize: 10}, f)
	if e != nil || out.TargetID != 42 || f.counts != 0 || !strings.Contains(f.query.Where.String(), "makerid=+042 and ishidden=0") || f.query.TotalCount != 6 {
		t.Fatalf("out=%+v query=%+v err=%v", out, f.query, e)
	}
}
func TestNativeAlbumContentUTF16MarkerAndLeave(t *testing.T) {
	x := legacy.TextFromString
	out, e := SliceNativeAlbumContent(NativeAlbumContentInput{Content: x("one[next]two\uff3ethree[next]"), PageSize: 2, CurrentPage: 2})
	if e != nil || out.TotalPage != 3 || out.Content.String() != "<!--listS-->two<!--listE--><span id=\"KL_show_next_list\"></span>" {
		t.Fatalf("out=%+v err=%v", out, e)
	}
	out, e = SliceNativeAlbumContent(NativeAlbumContentInput{Content: x("one[next]two[next]three"), PageSize: 2, CurrentPage: 1, Leave: x("1")})
	if e != nil || out.Content.String() != "<!--listS-->twothree<!--listE--><span id=\"KL_show_next_list\"></span>" {
		t.Fatalf("out=%+v err=%v", out, e)
	}
	units := legacy.Text{0xd83d, 0xde00, 'a'}
	out, e = SliceNativeAlbumContent(NativeAlbumContentInput{Content: units, PageSize: 1, CurrentPage: 1})
	if e != nil || len(out.Content) == 0 || out.Content[len(x("<!--listS-->"))] != 0xd83d {
		t.Fatalf("UTF16 slice=%v err=%v", out.Content, e)
	}
}

type nativeAlbumUploadFixture struct {
	NativeAlbumUploadStore
	stages []string
	space  []int64
	logs   []WAPAlbumUploadLog
	book   *WAPAlbumBook
}

func (f *nativeAlbumUploadFixture) UpdateAlbumSpace(_ context.Context, _ NativeAlbumScope, space int64) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "quota")
	f.space = append(f.space, space)
	return NativeAlbumReceipt{Stage: "quota", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumUploadFixture) InsertAlbumUploadLog(_ context.Context, _ NativeAlbumScope, log WAPAlbumUploadLog) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "log")
	f.logs = append(f.logs, log)
	return NativeAlbumReceipt{Stage: "log", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumUploadFixture) AlbumUploadLock(context.Context, NativeAlbumScope) (int64, error) {
	f.stages = append(f.stages, "lock")
	return -1, nil
}
func (f *nativeAlbumUploadFixture) InsertAlbumPhoto(_ context.Context, _ NativeAlbumScope, book *WAPAlbumBook) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "photo-insert")
	f.book = book
	return NativeAlbumReceipt{Stage: "album-photo-insert", ID: 7, Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func nativeAlbumUploadTest(t *testing.T, title string) (NativeAlbumUploadInput, NativeAlbumUploadSteps, *nativeAlbumUploadFixture) {
	t.Helper()
	x := legacy.TextFromString
	f := &nativeAlbumUploadFixture{}
	version := make([]string, 39)
	version[8] = "130"
	version[9] = "0"
	in := NativeAlbumUploadInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42, ClassID: 3}, Site: &SiteInfo{UserID: 1000, MySpace: 10, SiteSpace: 10, MaxFileSize: 100, UpFileType: "txt", Version: strings.Join(version, "|")}, Nickname: x("member"), Title: x(title), Content: x("body"), ClassText: x("3"), SmallTypeText: x("0"), HiddenText: x("0"), DeniedExtensions: x("exe"), Files: []NativeAlbumUploadFile{{Name: x("first.txt"), Data: make([]byte, 1024)}, {Name: x("second.txt"), Data: make([]byte, 2048)}}}
	clock := func() (time.Time, error) { return time.Date(2026, 11, 18, 8, 1, 2, 0, legacy.Shanghai()), nil }
	steps := NativeAlbumUploadSteps{Store: f, Clock: clock, DatePath: func() (legacy.Text, error) { return x("2026/11/18/"), nil }, Extension: func(legacy.Text) (legacy.Text, error) { return x(".txt"), nil }, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, EnsureDirectory: func(context.Context, legacy.Text) error { f.stages = append(f.stages, "directory"); return nil }, SaveAs: func(_ context.Context, _ legacy.Text, data []byte) (NativeAlbumReceipt, error) {
		f.stages = append(f.stages, "save")
		return NativeAlbumReceipt{Stage: "save", Bytes: int64(len(data)), Attempted: true, Committed: true, ReadBackVerified: true}, nil
	}, Thumbnail: func(context.Context, legacy.Text, legacy.Text, int32, int32, string) (NativeAlbumReceipt, error) {
		f.stages = append(f.stages, "thumbnail")
		return NativeAlbumReceipt{Stage: "thumbnail", Attempted: true, Committed: true, ReadBackVerified: true}, nil
	}, Watermark: func(context.Context, legacy.Text, string, legacy.Text, int64, legacy.Text) (NativeAlbumReceipt, error) {
		t.Fatal("non-image watermark")
		return NativeAlbumReceipt{}, nil
	}, Action8: func(context.Context) ([]NativeAlbumReceipt, string, error) {
		f.stages = append(f.stages, "action8")
		return nil, "", nil
	}}
	return in, steps, f
}
func TestNativeAlbumUploadInitialSpaceAndLatestAutocommitOrder(t *testing.T) {
	in, steps, f := nativeAlbumUploadTest(t, "title")
	out, e := SubmitNativeAlbumUpload(context.Background(), in, steps)
	if e != nil || out.Info != "OK" || !out.RetryForbidden || f.book.Size.String() != "3" || !slices.Equal(f.space, []int64{11, 12}) || len(f.logs) != 3 || !slices.Equal(f.stages, []string{"directory", "quota", "log", "save", "thumbnail", "log", "quota", "log", "save", "lock", "photo-insert", "action8"}) {
		t.Fatalf("out=%+v stages=%v spaces=%v err=%v", out, f.stages, f.space, e)
	}
}
func TestNativeAlbumUploadLateTitleFailureDoesNotUndoFilesOrQuota(t *testing.T) {
	in, steps, f := nativeAlbumUploadTest(t, "x")
	out, e := SubmitNativeAlbumUpload(context.Background(), in, steps)
	if e != nil || out.Info != "NULL" || !out.RetryForbidden || f.book != nil || len(out.Files) != 2 || !slices.Equal(f.stages, []string{"directory", "quota", "log", "save", "thumbnail", "log", "quota", "log", "save"}) {
		t.Fatalf("out=%+v stages=%v err=%v", out, f.stages, e)
	}
}
func TestNativeAlbumUploadThumbnailCatchIsDiagnosticNotFakeReceipt(t *testing.T) {
	in, steps, f := nativeAlbumUploadTest(t, "title")
	marker := errors.New("codec failed")
	steps.Thumbnail = func(context.Context, legacy.Text, legacy.Text, int32, int32, string) (NativeAlbumReceipt, error) {
		return NativeAlbumReceipt{Stage: "thumbnail"}, marker
	}
	out, e := SubmitNativeAlbumUpload(context.Background(), in, steps)
	if e != nil || out.Info != "OK" || len(out.SwallowedImageErrors) != 1 || !errors.Is(out.SwallowedImageErrors[0], marker) || f.book == nil {
		t.Fatalf("out=%+v err=%v", out, e)
	}
	for _, receipt := range out.Receipts {
		if receipt.Stage == "thumbnail" && (receipt.Committed || receipt.ReadBackVerified) {
			t.Fatal("fabricated thumbnail receipt")
		}
	}
}
func TestNativeAlbumUploadStreamErrorSurvivesSaveStage(t *testing.T) {
	in, steps, _ := nativeAlbumUploadTest(t, "title")
	marker := errors.New("stream write failed")
	in.Files = []NativeAlbumUploadFile{{Name: legacy.TextFromString("large.txt"), Length: 1024, Reader: func() (io.Reader, error) { return strings.NewReader("body"), nil }}}
	steps.SaveStream = func(context.Context, legacy.Text, io.Reader, int64) (NativeAlbumReceipt, error) {
		return NativeAlbumReceipt{Stage: "save", Attempted: true}, marker
	}
	out, e := SubmitNativeAlbumUpload(context.Background(), in, steps)
	if !errors.Is(e, marker) || !out.RetryForbidden || out.Info != "" {
		t.Fatalf("out=%+v err=%v", out, e)
	}
}
func TestNativeAlbumUploadEmptyFilenameBreakStillCommitsEmptyPhoto(t *testing.T) {
	in, steps, f := nativeAlbumUploadTest(t, "title")
	in.Files[0].Name = legacy.Text{}
	out, e := SubmitNativeAlbumUpload(context.Background(), in, steps)
	if e != nil || out.Info != "OK" || out.Book == nil || out.Book.ID != 7 || out.Book.Image.String() != "" || out.Book.File.String() != "" || out.Book.Size.String() != "0" || len(out.Files) != 0 || !out.RetryForbidden || !slices.Equal(f.stages, []string{"directory", "lock", "photo-insert", "action8"}) {
		t.Fatalf("out=%+v stages=%v err=%v", out, f.stages, e)
	}
	if len(out.Receipts) != 1 || out.Receipts[0].Stage != "album-photo-insert" || !out.Receipts[0].Committed || !out.Receipts[0].ReadBackVerified {
		t.Fatal(out.Receipts)
	}
}
