package render

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkGIncrementResponse struct {
	stringWrite func(legacy.Text) error
	objectWrite func(*auth.WAPTextBuffer) error
	end         func() error
}

func (r *wapLinkGIncrementResponse) WriteString(v legacy.Text) error         { return r.stringWrite(v) }
func (r *wapLinkGIncrementResponse) WriteObject(v *auth.WAPTextBuffer) error { return r.objectWrite(v) }
func (r *wapLinkGIncrementResponse) End() error                              { return r.end() }

func wapLinkGIncrementFrame() *auth.WAPLinkGoState {
	x := legacy.TextFromString
	s := auth.NewWAPLinkGoState()
	s.Ver = x("2")
	s.URL = x("http://external/%26?q=a+b&amp;y=2\"<raw>")
	s.SID = x("must-not-append")
	s.Lang = x("2")
	s.Class = &auth.WAPClassModel{Position: x("left")}
	s.WML = &auth.WAPWMLContext{Timer: x("old"), URL: x("old-url"), Ver: s.Ver}
	return s
}

func TestWAPLinkGRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("original-wml-and-modern-object-body", func(t *testing.T) {
		for _, version := range []string{"1", "2", "3", ""} {
			t.Run("ver-"+version, func(t *testing.T) {
				s := wapLinkGIncrementFrame()
				s.Ver, s.WML.Ver = x(version), x(version)
				buffer, w := s.HTML, s.WML
				buffer.Text = x("seed:")
				var events []string
				var gotObject *auth.WAPTextBuffer
				response := &wapLinkGIncrementResponse{
					stringWrite: func(legacy.Text) error { t.Fatal("g writes objects, not strings"); return nil },
					objectWrite: func(v *auth.WAPTextBuffer) error {
						if v == buffer {
							events = append(events, "body-object")
							gotObject = v
						} else {
							events = append(events, "object:"+v.Text.String())
						}
						return nil
					},
					end: func() error { t.Fatal("g must not Response.End"); return nil },
				}
				p := WAPLinkGRenderSteps{
					Response: func() (auth.WAPMessageResponse, error) { events = append(events, "response"); return response, nil },
					Top: func(title legacy.Text, context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
						events = append(events, "top")
						if context != w || context.Timer.String() != "1" || !slices.Equal(context.URL, s.URL) || title.String() != "\u6b22\u8fce\u5149\u4e34" {
							t.Fatal("Top did not receive the same prepared WML and fixed Chinese title")
						}
						return &auth.WAPTextBuffer{Text: x("<TOP>")}, nil
					},
					Down: func(context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
						events = append(events, "down")
						if context != w {
							t.Fatal("Down replaced WML")
						}
						return &auth.WAPTextBuffer{Text: x("<DOWN>")}, nil
					},
				}
				ended, err := RenderWAPLinkG(s, p)
				if err != nil || ended {
					t.Fatalf("ended/error = %v/%v", ended, err)
				}
				want := "seed:<div class=\"title\">\u6b22\u8fce\u5149\u4e34</div><div class=\"content\">\u6b63\u5728\u8fdb\u5165\uff0c\u8bf7\u7a0d\u7b49... <a href=\"" + s.URL.String() + "\">\u7b49\u4e0d\u53ca\u4e86</a></div>"
				if version == "1" {
					want = "seed:<p align=\"left\">\u6b63\u5728\u8fdb\u5165\uff0c\u8bf7\u7a0d\u7b49... <a href=\"" + s.URL.String() + "\">\u7b49\u4e0d\u53ca\u4e86</a></p>"
				}
				if gotObject != buffer || s.HTML != buffer || !slices.Equal(buffer.Text, x(want)) {
					t.Fatalf("object identity/body = %p/%q", gotObject, buffer.Text.String())
				}
				wantEvents := []string{"response", "top", "object:<TOP>", "response", "body-object", "response", "down", "object:<DOWN>"}
				if !slices.Equal(events, wantEvents) {
					t.Fatalf("events = %v", events)
				}
			})
		}
	})
	t.Run("failure-stops-at-original-boundary", func(t *testing.T) {
		fault := errors.New("selected g render failure")
		for _, stage := range []string{"top-response", "top", "top-write", "append", "object-response", "object-write", "down-response", "down", "down-write", "null-top-response"} {
			t.Run(stage, func(t *testing.T) {
				s := wapLinkGIncrementFrame()
				var events []string
				responseCount := 0
				response := &wapLinkGIncrementResponse{
					stringWrite: func(legacy.Text) error { t.Fatal("unexpected WriteString"); return nil },
					objectWrite: func(v *auth.WAPTextBuffer) error {
						name := "object-write"
						if v.Text.String() == "TOP" {
							name = "top-write"
						}
						if v.Text.String() == "DOWN" {
							name = "down-write"
						}
						events = append(events, name)
						if stage == name {
							return fault
						}
						return nil
					},
					end: func() error { t.Fatal("unexpected End"); return nil },
				}
				p := WAPLinkGRenderSteps{
					Response: func() (auth.WAPMessageResponse, error) {
						name := []string{"top-response", "object-response", "down-response"}[responseCount]
						responseCount++
						events = append(events, name)
						if stage == name {
							return nil, fault
						}
						if stage == "null-top-response" && responseCount == 1 {
							return nil, nil
						}
						return response, nil
					},
					Top: func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
						events = append(events, "top")
						if stage == "top" {
							return nil, fault
						}
						return &auth.WAPTextBuffer{Text: x("TOP")}, nil
					},
					Down: func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
						events = append(events, "down")
						if stage == "down" {
							return nil, fault
						}
						return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
					},
					AfterAppend: func(*auth.WAPLinkGoState) error {
						if stage == "append" {
							events = append(events, "append")
							return fault
						}
						return nil
					},
				}
				ended, err := RenderWAPLinkG(s, p)
				if ended {
					t.Fatal("render failure reported successful End")
				}
				wantErr := fault
				if stage == "null-top-response" {
					var nullErr *WAPPersonalRenderError
					if !errors.As(err, &nullErr) || nullErr.CLRType() != "System.NullReferenceException" {
						t.Fatalf("error = %v", err)
					}
				} else if !errors.Is(err, wantErr) {
					t.Fatalf("error = %v", err)
				}
				all := []string{"top-response", "top", "top-write", "object-response", "object-write", "down-response", "down", "down-write"}
				stop := slices.Index(all, stage)
				want := all[:stop+1]
				if stage == "append" {
					want = []string{"top-response", "top", "top-write", "append"}
				}
				if stage == "null-top-response" {
					want = []string{"top-response", "top"}
				}
				if !slices.Equal(events, want) {
					t.Fatalf("events = %v, want %v", events, want)
				}
				if stage == "append" && s.HTML.Text.String() != "<div class=\"title\">\u6b22\u8fce\u5149\u4e34</div>" {
					t.Fatal("append failure lost the first committed buffer append")
				}
			})
		}
	})
	t.Run("object-loaded-after-response-and-utf16-retained", func(t *testing.T) {
		s := wapLinkGIncrementFrame()
		s.URL = legacy.Text{0xde00, '&', 'x'}
		s.Class = nil
		old := s.HTML
		calls := 0
		replacement := &auth.WAPTextBuffer{Text: x("replacement")}
		response := &wapLinkGIncrementResponse{
			stringWrite: func(legacy.Text) error { t.Fatal("unexpected WriteString"); return nil },
			objectWrite: func(v *auth.WAPTextBuffer) error {
				if calls == 2 && v != replacement {
					t.Fatal("object was loaded before Response")
				}
				return nil
			},
			end: func() error { t.Fatal("unexpected End"); return nil },
		}
		p := WAPLinkGRenderSteps{
			Response: func() (auth.WAPMessageResponse, error) {
				calls++
				if calls == 2 {
					s.HTML = replacement
				}
				return response, nil
			},
			Top:  func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil },
			Down: func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil },
		}
		if ended, err := RenderWAPLinkG(s, p); err != nil || ended {
			t.Fatalf("ended/error = %v/%v", ended, err)
		}
		want := bookReplyRenderConcat(x("<div class=\"title\">\u6b22\u8fce\u5149\u4e34</div><div class=\"content\">\u6b63\u5728\u8fdb\u5165\uff0c\u8bf7\u7a0d\u7b49... <a href=\""), s.URL, x("\">\u7b49\u4e0d\u53ca\u4e86</a></div>"))
		if !slices.Equal(old.Text, want) || !slices.Equal(s.WML.URL, s.URL) || calls != 3 {
			t.Fatal("UTF-16/object order changed")
		}
	})
}
