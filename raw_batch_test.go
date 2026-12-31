package jsonrpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/faustbrian/go-jsonrpc"
)

func TestRawBatchRejectsBeforeEffects(t *testing.T) {
	t.Parallel()
	d := jsonrpc.NewDispatcher(nil, jsonrpc.WithMaxBatchItems(2), jsonrpc.WithMaxDispatchBytes(40), jsonrpc.WithMaxNestingDepth(2))
	for _, tc := range []struct {
		body string
		code int
	}{
		{"not json", jsonrpc.CodeParseError},
		{"[]", jsonrpc.CodeInvalidRequest},
		{"{}", jsonrpc.CodeInvalidRequest},
		{"[1,2,", jsonrpc.CodeParseError},
		{"[1,2] 3", jsonrpc.CodeParseError},
		{"[1,2,3]", jsonrpc.CodeRequestLimitExceeded},
		{"[1,[[1]]]", jsonrpc.CodeRequestLimitExceeded},
		{"[1,\"" + strings.Repeat("x", 40) + "\"]", jsonrpc.CodeRequestLimitExceeded},
		{"[1,\"\xff\"]", jsonrpc.CodeParseError},
	} {
		var effects atomic.Int32
		body, err := d.DispatchRawBatch(t.Context(), []byte(tc.body), func(context.Context, json.RawMessage) ([]byte, bool) {
			effects.Add(1)
			return nil, false
		})
		if err == nil || err.Code != tc.code || body != nil || effects.Load() != 0 {
			t.Fatalf("expected rejection before callbacks, code %d, got %v", tc.code, err)
		}
	}
}

func TestRawBatchPreservesBindingsAndJoins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		d := jsonrpc.NewDispatcher(nil, jsonrpc.WithBatchConcurrency(2))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const first = `{"id":9007199254740993,"id":null}`
		payload := []byte("[" + first + ",1,2,3]")
		entered := make(chan string, 4)
		unblock := make(chan struct{})
		completed := make(chan struct{})
		var body []byte
		var fault *jsonrpc.Error
		go func() {
			defer close(completed)
			body, fault = d.DispatchRawBatch(ctx, payload, func(child context.Context, member json.RawMessage) ([]byte, bool) {
				if child != ctx {
					t.Error("wrong context")
				}
				item := string(member)
				entered <- item
				if item == first || item == "1" {
					<-unblock
				}
				if item == "2" && child.Err() == nil {
					t.Error("queued call missed cancellation")
				}
				switch item {
				case first:
					return nil, false
				case "1":
					return []byte(`{"id":9007199254740993}`), true
				case "2":
					return []byte(`{"discovery":true}`), true
				default:
					return []byte("null"), true
				}
			})
		}()
		synctest.Wait()
		if len(entered) != 2 {
			t.Fatal("unexpected active count")
		}
		cancel()
		synctest.Wait()
		select {
		case <-completed:
			t.Fatal("returned before workers finished")
		default:
		}
		close(unblock)
		<-completed
		if fault != nil || len(entered) != 4 || string(body) != `[{"id":9007199254740993},{"discovery":true},null]` {
			t.Fatal("changed order, framing or lifetime")
		}
	})
}

func TestRawBatchFailureIsolation(t *testing.T) {
	t.Parallel()
	d := jsonrpc.NewDispatcher(nil, jsonrpc.WithBatchConcurrency(3))
	var calls atomic.Int32
	body, fault := d.DispatchRawBatch(t.Context(), []byte("[0,1,2,3]"), func(_ context.Context, b json.RawMessage) ([]byte, bool) {
		calls.Add(1)
		switch string(b) {
		case "0":
			panic("private")
		case "1":
			return []byte("1,2"), true
		case "2":
			return nil, false
		default:
			return []byte("3"), true
		}
	})
	if fault != nil || calls.Load() != 4 || !json.Valid(body) || bytes.Contains(body, []byte("private")) {
		t.Fatal("member escaped isolation")
	}
	var result []json.RawMessage
	if err := json.Unmarshal(body, &result); err != nil || len(result) != 3 || string(result[2]) != "3" {
		t.Fatal("wrong member order")
	}
	for _, raw := range result[:2] {
		var failure struct{ Error *jsonrpc.Error }
		if err := json.Unmarshal(raw, &failure); err != nil || failure.Error == nil || failure.Error.Code != jsonrpc.CodeInternalError {
			t.Fatal("not an internal failure")
		}
	}
}

func TestRawBatchResponseBudget(t *testing.T) {
	t.Parallel()
	for _, size := range []int{120, 121} {
		d := jsonrpc.NewDispatcher(nil, jsonrpc.WithMaxDispatchResponseBytes(121), jsonrpc.WithBatchConcurrency(2))
		var calls atomic.Int32
		result := []byte(`"` + strings.Repeat("a", size-3) + `"`)
		got, err := d.DispatchRawBatch(t.Context(), []byte("[1,2,3]"), func(_ context.Context, m json.RawMessage) ([]byte, bool) {
			calls.Add(1)
			return result, string(m) == "1"
		})
		if calls.Load() != 3 {
			t.Fatal("lost effects after overflow")
		}
		if size == 121 {
			if got != nil || err == nil || err.Code != jsonrpc.CodeInternalError {
				t.Fatal("overflow not reported")
			}
		} else if err != nil || string(got) != "["+string(result)+"]" {
			t.Fatal("exact budget rejected")
		}
	}
}

func TestRawBatchNotificationOnly(t *testing.T) {
	t.Parallel()
	d := jsonrpc.NewDispatcher(nil)
	if body, fault := d.DispatchRawBatch(t.Context(), []byte("[null]"), nil); body != nil || fault == nil || fault.Code != jsonrpc.CodeInternalError {
		t.Fatal("missing callback admitted")
	}
	var count int
	body, fault := d.DispatchRawBatch(t.Context(), []byte("[false,null]"), func(_ context.Context, m json.RawMessage) ([]byte, bool) {
		count++
		return []byte("not a reply"), false
	})
	if body != nil || fault != nil || count != 2 {
		t.Fatal("notifications must complete without output")
	}
}

func TestRawBatchCallerControlsResponseLimit(t *testing.T) {
	t.Parallel()
	const size = 4 << 20
	member := []byte(`"` + strings.Repeat("x", size) + `"`)
	d := jsonrpc.NewDispatcher(nil, jsonrpc.WithMaxDispatchResponseBytes(size+4))
	payload := []byte(`[{"method":"discover"}]`)
	out, err := d.DispatchRawBatch(t.Context(), payload, func(_ context.Context, request json.RawMessage) ([]byte, bool) {
		clear(request)
		return member, true
	})
	clear(member)
	if err != nil || len(out) != size+4 || out[2] != 'x' || string(payload) != `[{"method":"discover"}]` {
		t.Fatal("large record or ownership changed")
	}
}

func FuzzRawBatch(f *testing.F) {
	for _, seed := range []string{`[ { "tag" : 9007199254740993, "tag" : null }, [   ], 1e1 ]`, "[]", "[1,", "[1,2,3,4,5]", `[{"id":null,"id":2},3,false]`, `["x",["y"]]`} {
		f.Add([]byte(seed))
	}
	d := jsonrpc.NewDispatcher(nil, jsonrpc.WithMaxDispatchBytes(512), jsonrpc.WithMaxNestingDepth(8), jsonrpc.WithMaxBatchItems(4))
	f.Fuzz(func(t *testing.T, b []byte) {
		var count int
		out, fault := d.DispatchRawBatch(t.Context(), b, func(_ context.Context, value json.RawMessage) ([]byte, bool) {
			count++
			return value, true
		})
		if fault != nil {
			if count != 0 || out != nil {
				t.Fatal("effects before admission")
			}
			return
		}
		// Remove only the array's separators. Whitespace, duplicate fields and
		// numeric spelling inside each raw value belong to the caller.
		var values []json.RawMessage
		if err := json.Unmarshal(bytes.TrimSpace(b), &values); err != nil || count != len(values) || count < 1 || count > 4 {
			t.Fatal("unexpected admission or callback count")
		}
		var expected bytes.Buffer
		expected.WriteByte('[')
		for index, member := range values {
			if index != 0 {
				expected.WriteByte(',')
			}
			expected.Write(member)
		}
		expected.WriteByte(']')
		if !bytes.Equal(expected.Bytes(), out) {
			t.Fatal("batch did not retain member identity")
		}
	})
}

func TestRawBatchSerialOverflowStillDispatches(t *testing.T) {
	t.Parallel()
	d := jsonrpc.NewDispatcher(nil, jsonrpc.WithMaxDispatchResponseBytes(96))
	var seen []string
	got, fault := d.DispatchRawBatch(t.Context(), []byte("[false,null,1]"), func(_ context.Context, m json.RawMessage) ([]byte, bool) {
		seen = append(seen, string(m))
		return bytes.Repeat([]byte("1"), 95), string(m) != "null"
	})
	if got != nil || fault == nil || fault.Code != jsonrpc.CodeInternalError || strings.Join(seen, ",") != "false,null,1" {
		t.Fatal("overflow skipped work or emitted a partial reply")
	}
}
