package jsonrpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"

	rpc "github.com/faustbrian/go-jsonrpc"
)

func TestInspectBeforeDispatch(t *testing.T) {
	t.Parallel()
	var events []string
	registry := rpc.NewRegistry()
	for _, name := range []string{"write", "blocked"} {
		err := registry.Register(name, func(_ context.Context, params json.RawMessage) (any, error) {
			events = append(events, name)
			return len(params), nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	d := rpc.NewDispatcher(registry, rpc.WithHooks(rpc.Hooks{
		OnRequest: func(ctx context.Context, _ *rpc.Request) context.Context {
			events = append(events, "hook")
			return ctx
		},
	}))
	wire := []byte(`[{"jsonrpc":"2.0","method":"write","params":[1],"id":1.0},{"jsonrpc":"2.0","method":"blocked"}]`)
	envelope, fault := d.ParseEnvelope(wire)
	if fault != nil {
		t.Fatal(fault)
	}
	clear(wire)
	items := envelope.Requests()
	if !envelope.IsBatch() || len(items) != 2 || items[0] == nil || items[1] == nil ||
		items[0].Method != "write" || !items[1].IsNotification() || items[1].Method != "blocked" {
		t.Fatalf("unexpected inspected members: %#v", items)
	}
	if len(events) != 0 {
		t.Fatalf("effects during inspection: %v", events)
	}
	items[0].Params[1] = '9'
	items[1].Method = "write"
	if err := json.Unmarshal([]byte("456"), &items[0].ID); err != nil {
		t.Fatal(err)
	}
	next := envelope.Requests()
	if string(next[0].Params) != "[1]" || next[1].Method != "blocked" {
		t.Fatalf("inspection changed the admitted requests: %#v", next)
	}
	result, ok := d.DispatchEnvelope(t.Context(), envelope)
	if !ok || string(result) != `[{"id":1.0,"jsonrpc":"2.0","result":3}]` {
		t.Fatalf("response = %s, reply = %t", result, ok)
	}
	if !slices.Equal(events, []string{"hook", "write", "hook", "blocked"}) {
		t.Fatalf("dispatch effects = %v", events)
	}
}

func TestInspectEnvelopeBounds(t *testing.T) {
	t.Parallel()
	const call = `{"jsonrpc":"2.0","method":"x","id":null}`
	tests := []struct {
		name    string
		payload string
		code    int
	}{
		{"empty", "", rpc.CodeParseError},
		{"malformed batch", "[" + call + ",", rpc.CodeParseError},
		{"trailing", call + "{}", rpc.CodeParseError},
		{"invalid encoding", "\xff", rpc.CodeParseError},
		{"scalar", "null", rpc.CodeInvalidRequest},
		{"empty array", "[]", rpc.CodeInvalidRequest},
		{"invalid single", `{"jsonrpc":"2.0","method":"x","params":null}`, rpc.CodeInvalidRequest},
		{"duplicate", `{"jsonrpc":"2.0","method":"x","id":3,"id":4}`, rpc.CodeInvalidRequest},
		{"too many", "[" + call + "," + call + "," + call + "]", rpc.CodeRequestLimitExceeded},
		{"too deep", `[{"method":"[[[","params":[1]}]`, rpc.CodeRequestLimitExceeded},
		{"over bytes", string(bytes.Repeat([]byte(" "), 140)), rpc.CodeRequestLimitExceeded},
	}
	d := rpc.NewDispatcher(nil, rpc.WithMaxBatchItems(2),
		rpc.WithMaxNestingDepth(2), rpc.WithMaxDispatchBytes(139))
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env, fault := d.ParseEnvelope([]byte(tc.payload))
			if fault == nil || fault.Code != tc.code || len(env.Requests()) != 0 {
				t.Fatalf("members = %v, fault = %v, want %d", env.Requests(), fault, tc.code)
			}
		})
	}
}

func TestDispatchInspectedMixedBatch(t *testing.T) {
	t.Parallel()
	d := rpc.NewDispatcher(nil)
	envelope, fault := d.ParseEnvelope([]byte(`[{"jsonrpc":"2.0","method":"x","id":null},1,{"jsonrpc":"2.0","method":"x"},{"jsonrpc":"2.0","method":"x","id":null}]`))
	if fault != nil {
		t.Fatal(fault)
	}
	items := envelope.Requests()
	if len(items) != 4 || items[0] == nil || items[0].IsNotification() || items[1] != nil ||
		items[2] == nil || !items[2].IsNotification() || items[3] == nil || items[3].IsNotification() {
		t.Fatalf("members = %#v", items)
	}
	result, ok := d.DispatchEnvelope(t.Context(), envelope)
	const missing = `{"error":{"code":-32601,"message":"Method not found"},"id":null,"jsonrpc":"2.0"}`
	const invalid = `{"error":{"code":-32600,"message":"Invalid Request"},"id":null,"jsonrpc":"2.0"}`
	if !ok || string(result) != "["+missing+","+invalid+","+missing+"]" {
		t.Fatalf("mixed batch = %s / %v", result, ok)
	}
}

func TestDispatchInspectedEnvelopeIsBoundToParser(t *testing.T) {
	t.Parallel()
	var calls int
	registry := rpc.NewRegistry()
	if err := registry.Register("charge", func(context.Context, json.RawMessage) (any, error) {
		calls++
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	d := rpc.NewDispatcher(registry)
	strict := rpc.NewDispatcher(registry, rpc.WithMaxBatchItems(1))
	const request = `{"jsonrpc":"2.0","method":"charge","id":4}`
	input := []byte("[" + request + "," + request + "]")
	batch, fault := d.ParseEnvelope(input)
	if fault != nil {
		t.Fatal(fault)
	}
	for _, invalid := range []rpc.Envelope{{}, batch} {
		result, reply := strict.DispatchEnvelope(t.Context(), invalid)
		if !reply || string(result) != `{"error":{"code":-32600,"message":"Invalid Request"},"id":null,"jsonrpc":"2.0"}` || calls != 0 {
			t.Fatalf("invalid admission invoked %d calls, result %s / %v", calls, result, reply)
		}
	}
	one, fault := d.ParseEnvelope([]byte(request))
	if fault != nil || one.IsBatch() || len(one.Requests()) != 1 {
		t.Fatalf("single=%v, fault=%v", one, fault)
	}
	result, reply := d.DispatchEnvelope(t.Context(), one)
	if !reply || string(result) != `{"id":4,"jsonrpc":"2.0","result":true}` || calls != 1 {
		t.Fatalf("single = %s / %v for %d calls", result, reply, calls)
	}
}

func TestDispatchEnvelopeOwnsCallbackBuffers(t *testing.T) {
	t.Parallel()
	registry := rpc.NewRegistry()
	if err := registry.Register("echo", func(_ context.Context, params json.RawMessage) (any, error) {
		value := string(params)
		clear(params)
		return value, nil
	}); err != nil {
		t.Fatal(err)
	}
	d := rpc.NewDispatcher(registry)
	env, fault := d.ParseEnvelope([]byte(`{"jsonrpc":"2.0","method":"echo","params":[42],"id":"id"}`))
	if fault != nil {
		t.Fatal(fault)
	}
	for range 4 {
		t.Run("reader", func(t *testing.T) {
			t.Parallel()
			requests := env.Requests()
			clear(requests[0].Params)
			response, ok := d.DispatchEnvelope(t.Context(), env)
			if !ok || string(response) != `{"id":"id","jsonrpc":"2.0","result":"[42]"}` {
				t.Errorf("shared callback data: %s / %v", response, ok)
			}
		})
	}
}

func TestDispatchEnvelopePreservesResponseLimitAndCancellation(t *testing.T) {
	t.Parallel()
	registry := rpc.NewRegistry()
	seen := 0
	if err := registry.Register("job", func(ctx context.Context, _ json.RawMessage) (any, error) {
		seen++
		if ctx.Err() != context.Canceled {
			t.Errorf("job did not receive caller cancellation: %v", ctx.Err())
		}
		return "a-sizeable-response-for-each-member", nil
	}); err != nil {
		t.Fatal(err)
	}
	d := rpc.NewDispatcher(registry, rpc.WithMaxDispatchResponseBytes(97))
	const call = `{"jsonrpc":"2.0","method":"job","id":0}`
	const notice = `{"jsonrpc":"2.0","method":"job"}`
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		payload string
		reply   bool
		want    string
	}{
		{notice, false, ""},
		{"[" + notice + "]", false, ""},
		{"[" + call + "," + call + "," + notice + "]", true, `[{"jsonrpc":"2.0","error":{"code":-32603,"message":"Internal error"},"id":null}]`},
	} {
		env, fault := d.ParseEnvelope([]byte(tc.payload))
		if fault != nil {
			t.Fatal(fault)
		}
		wire, reply := d.DispatchEnvelope(ctx, env)
		if reply != tc.reply || string(wire) != tc.want {
			t.Fatalf("payload %s gave %s / %v", tc.payload, wire, reply)
		}
	}
	if seen != 5 {
		t.Fatalf("cancellation or overflow dropped an operation: %d dispatches", seen)
	}
}
