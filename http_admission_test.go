package jsonrpc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHTTPInspectWholeEnvelope(t *testing.T) {
	t.Parallel()
	var events []string
	registry := NewRegistry()
	for _, method := range []string{"write", "deny"} {
		if err := registry.Register(method, func(ctx context.Context, params json.RawMessage) (any, error) {
			events = append(events, method)
			return string(params), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	dispatcher := NewDispatcher(registry, WithHooks(Hooks{OnRequest: func(ctx context.Context, _ *Request) context.Context {
		events = append(events, "hook")
		return ctx
	}}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	handler := NewHTTPHandler(dispatcher, WithHTTPInspector(func(got context.Context, e Envelope) http.HandlerFunc {
		events = append(events, "inspect")
		items := e.Requests()
		if got != ctx || !e.IsBatch() || len(items) != 3 || items[0] == nil || items[1] != nil || items[2] == nil {
			t.Fatalf("members: %v", items)
		}
		if items[0].IsNotification() || !items[2].IsNotification() {
			t.Fatalf("inspection: %v", items)
		}
		items[0].Method = "deny"
		clear(items[0].Params)
		if items[2].Method == "deny" {
			return func(w http.ResponseWriter, r *http.Request) { http.Error(w, "forbidden", http.StatusForbidden) }
		}
		return nil
	}))
	const prefix = `[{"jsonrpc":"2.0","method":"write","params":[1],"id":null},0,{"jsonrpc":"2.0","method":"`
	for _, last := range []string{"deny", "write"} {
		events = nil
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/", strings.NewReader(prefix+last+`"}]`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if last == "deny" {
			if w.Code != http.StatusForbidden || w.Body.String() != "forbidden\n" || !slices.Equal(events, []string{"inspect"}) {
				t.Fatalf("refusal: %d %q %v", w.Code, w.Body, events)
			}
			continue
		}
		if w.Code != http.StatusOK || !slices.Equal(events, []string{"inspect", "hook", "write", "hook", "hook", "write"}) {
			t.Fatalf("admission: %d %s %v", w.Code, w.Body, events)
		}
		assertJSONEqual(t, w.Body.Bytes(), []byte(`[{"jsonrpc":"2.0","id":null,"result":"[1]"},{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}]`))
	}
}

type closeFailure struct{ *oneByteBody }

func (b closeFailure) Close() error {
	_ = b.oneByteBody.Close()
	return errors.New("private close failure")
}

func TestHTTPAdmissionBoundaries(t *testing.T) {
	t.Parallel()
	const call = `{"jsonrpc":"2.0","method":"save","id":1}`
	const note = `{"jsonrpc":"2.0","method":"save"}`
	const limit = 2*len(call) + 2
	for _, tc := range []struct {
		name, body                 string
		status, inspections, hooks int
	}{
		{"below", strings.Repeat(" ", limit-len(call)-1) + call, http.StatusOK, 1, 1},
		{"at", strings.Repeat(" ", limit-len(call)) + call, http.StatusOK, 1, 1},
		{"over", strings.Repeat(" ", limit-len(call)+1) + call, http.StatusRequestEntityTooLarge, 0, 0},
		{"media", call, http.StatusUnsupportedMediaType, 0, 0},
		{"close", call, http.StatusBadRequest, 0, 0},
		{"read", call, http.StatusBadRequest, 0, 0},
		{"malformed", "{", http.StatusBadRequest, 0, 0},
		{"scalar", "1", http.StatusBadRequest, 0, 0},
		{"empty", "[]", http.StatusBadRequest, 0, 0},
		{"batch", "[0,0,0]", http.StatusBadRequest, 0, 0},
		{"notification", "[" + note + "]", http.StatusAccepted, 1, 1},
		{"mixed", "[" + note + ",0]", http.StatusOK, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var inspections, hooks int
			d := NewDispatcher(nil, WithMaxBatchItems(2), WithHooks(Hooks{
				OnRequest: func(ctx context.Context, _ *Request) context.Context {
					hooks++
					return ctx
				},
			}))
			h := NewHTTPHandler(d,
				WithMaxRequestBytes(int64(limit)),
				WithHTTPContentType(func(v string) bool { return v == "application/json" }),
				WithHTTPInspector(func(context.Context, Envelope) http.HandlerFunc {
					inspections++
					return nil
				}),
				WithHTTPEnvelopeErrorWriter(func(w http.ResponseWriter, _ *http.Request, fault *Error) {
					if fault == nil {
						t.Fatal("missing fault")
					}
					http.Error(w, "invalid", http.StatusBadRequest)
				}),
				WithHTTPNotificationWriter(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }),
				WithHTTPBodyCloseCheck(),
			)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			r.Header.Set("Content-Type", "application/json")
			body := &oneByteBody{data: []byte(tc.body)}
			r.Body = body
			r.ContentLength = -1
			switch tc.name {
			case "media":
				r.Header.Set("Content-Type", "application/problem+json")
			case "close":
				r.Body = closeFailure{body}
			case "read":
				r.Body = errorReader{}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || inspections != tc.inspections || hooks != tc.hooks || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("status %d body %q, inspections %d hooks %d", w.Code, w.Body, inspections, hooks)
			}
			if (tc.name == "malformed" || tc.name == "scalar" || tc.name == "empty" || tc.name == "batch") && w.Body.String() != "invalid\n" {
				t.Errorf("wrong error writer: %q", w.Body)
			}
			if tc.name != "read" && body.closed != (tc.name != "media") {
				t.Errorf("closed=%t", body.closed)
			}
		})
	}
}

func TestHTTPDefaultParseFailure(t *testing.T) {
	t.Parallel()
	var hooks int
	d := NewDispatcher(nil, WithHooks(Hooks{OnRequest: func(ctx context.Context, r *Request) context.Context {
		hooks++
		if r != nil {
			t.Fatal("hook saw a method")
		}
		return ctx
	}}))
	h := NewHTTPHandler(d, WithHTTPInspector(nil), WithHTTPContentType(nil), WithHTTPNotificationWriter(nil), WithHTTPEnvelopeErrorWriter(nil))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("{"))
	r.Header.Set("Content-Type", "application/problem+json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if hooks != 1 || w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("default: %d %q hooks %d", w.Code, w.Body, hooks)
	}
	assertJSONEqual(t, w.Body.Bytes(), []byte(`{"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}`))
}

func TestHTTPHandlerPolicyCopy(t *testing.T) {
	t.Parallel()
	d := NewDispatcher(nil)
	if *NewHTTPHandler(d) != *NewHTTPHandler(d) {
		t.Fatal("different default handler values")
	}
	h := NewHTTPHandler(d, WithHTTPInspector(func(context.Context, Envelope) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }
	}))
	copyHandler := *h
	WithHTTPInspector(func(context.Context, Envelope) http.HandlerFunc { return nil })(&copyHandler)
	for handler, status := range map[HTTPHandler]int{*h: http.StatusForbidden, copyHandler: http.StatusOK} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(`{"jsonrpc":"2.0","method":"a","id":1}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("status %d, want %d", w.Code, status)
		}
	}
}

func TestHTTPInspectorRetainsSnapshot(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, wire string }{
		{"single", `{"jsonrpc":"2.0","method":"save","params":[42],"id":1}`},
		{"batch", `[{"jsonrpc":"2.0","method":"save","params":[42],"id":1},{"jsonrpc":"2.0","method":"save","params":[42]}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var admitted Envelope
			var calls atomic.Int32
			registry := NewRegistry()
			if err := registry.Register("save", func(_ context.Context, params json.RawMessage) (any, error) {
				calls.Add(1)
				// Compare storage during the call without writing to borrowed params.
				for _, item := range admitted.items {
					if len(params) > 0 && len(item.request.Params) > 0 && &params[0] == &item.request.Params[0] {
						t.Error("execution shares the inspector's parameter buffer")
					}
				}
				return true, nil
			}); err != nil {
				t.Fatal(err)
			}
			d := NewDispatcher(registry, WithBatchConcurrency(2))
			h := NewHTTPHandler(d, WithHTTPInspector(func(_ context.Context, e Envelope) http.HandlerFunc {
				admitted = e
				return nil
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.wire))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			items := admitted.Requests()
			if w.Code != http.StatusOK || len(items) == 0 || int(calls.Load()) != len(items) {
				t.Fatalf("status=%d, calls=%d, members=%d", w.Code, calls.Load(), len(items))
			}
			for i, item := range items {
				if item == nil || string(item.Params) != "[42]" {
					t.Fatalf("dispatch changed retained member %d: %v", i, item)
				}
			}
		})
	}
}
