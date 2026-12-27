package jsonrpc

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestBatchConcurrencyBoundAndOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		option DispatcherOption
		width  int
	}{
		{"default", nil, 1},
		{"one", WithBatchConcurrency(1), 1},
		{"two", WithBatchConcurrency(2), 2},
		{"larger than batch", WithBatchConcurrency(math.MaxInt), 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var active, peak, calls atomic.Int32
				gates := make([]chan struct{}, 5)
				var requests []string
				for i := range gates {
					gates[i] = make(chan struct{})
					requests = append(requests, fmt.Sprintf(`{"jsonrpc":"2.0","method":"hold","params":[%d],"id":%d}`, i, i))
				}
				registry := NewRegistry()
				if err := registry.Register("hold", func(_ context.Context, p json.RawMessage) (any, error) {
					live := active.Add(1)
					defer active.Add(-1)
					for old := peak.Load(); live > old; old = peak.Load() {
						if peak.CompareAndSwap(old, live) {
							break
						}
					}
					calls.Add(1)
					var params [1]int
					if err := json.Unmarshal(p, &params); err != nil {
						return nil, err
					}
					<-gates[params[0]]
					return params[0], nil
				}); err != nil {
					t.Fatal(err)
				}
				d := NewDispatcher(registry, tc.option, WithBatchConcurrency(0), WithBatchConcurrency(-1))
				var result []byte
				var reply bool
				done := make(chan struct{})
				go func() {
					defer close(done)
					result, reply = d.Dispatch(t.Context(), []byte("["+strings.Join(requests, ",")+"]"))
				}()
				synctest.Wait()
				if int(active.Load()) != tc.width {
					t.Errorf("active=%d want %d", active.Load(), tc.width)
				}
				for i := len(gates) - 1; i >= 0; i-- {
					close(gates[i])
					synctest.Wait()
				}
				<-done
				if !reply || calls.Load() != 5 || active.Load() != 0 || int(peak.Load()) != tc.width {
					t.Fatalf("reply=%t, calls=%d active=%d max=%d", reply, calls.Load(), active.Load(), peak.Load())
				}
				var members []struct {
					ID     int
					Result int
				}
				if err := json.Unmarshal(result, &members); err != nil || len(members) != 5 {
					t.Fatalf("responses: %s (%v)", result, err)
				}
				for i, m := range members {
					if m.ID != i || m.Result != i {
						t.Fatalf("misordered replies: %s", result)
					}
				}
			})
		})
	}
}

func TestBatchConcurrencyJoinsCanceledNotifications(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var started, finished atomic.Int32
		release := make(chan struct{})
		registry := NewRegistry()
		if err := registry.Register("notify", func(got context.Context, _ json.RawMessage) (any, error) {
			started.Add(1)
			<-got.Done()
			<-release
			finished.Add(1)
			return nil, got.Err()
		}); err != nil {
			t.Fatal(err)
		}
		d := NewDispatcher(registry, WithBatchConcurrency(2))
		const n = `{"jsonrpc":"2.0","method":"notify"}`
		env, fault := d.ParseEnvelope([]byte("[" + n + "," + n + "," + n + "]"))
		if fault != nil {
			t.Fatal(fault)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			wire, reply := d.DispatchEnvelope(ctx, env)
			if reply || wire != nil {
				t.Errorf("notifications replied: %s", wire)
			}
			if finished.Load() != 3 {
				t.Errorf("returned after %d notifications", finished.Load())
			}
		}()
		synctest.Wait()
		if started.Load() != 2 {
			t.Errorf("started %d notifications", started.Load())
		}
		cancel()
		synctest.Wait()
		select {
		case <-done:
			t.Error("released lifetime before cleanup")
		default:
		}
		close(release)
		<-done
	})
}

func TestBatchConcurrencyIsolation(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	var calls atomic.Int32
	if err := registry.Register("echo", func(_ context.Context, params json.RawMessage) (any, error) {
		calls.Add(1)
		input := string(params)
		clear(params)
		if input == "[0]" {
			panic("private failure")
		}
		return input, nil
	}); err != nil {
		t.Fatal(err)
	}
	d := NewDispatcher(registry, WithBatchConcurrency(2))
	const mixed = `[{"jsonrpc":"2.0","method":"echo","params":[1],"id":"a"},false,{"jsonrpc":"2.0","method":"echo","params":[0],"id":null},{"jsonrpc":"2.0","method":"echo","params":[2]},{"jsonrpc":"2.0","method":"echo","params":[3],"id":"a"}]`
	env, fault := d.ParseEnvelope([]byte(mixed))
	if fault != nil {
		t.Fatal(fault)
	}
	var workers sync.WaitGroup
	replies := make(chan []byte, 4)
	for range 4 {
		workers.Go(func() {
			data, ok := d.DispatchEnvelope(t.Context(), env)
			if !ok {
				t.Error("missing response")
				return
			}
			replies <- data
		})
	}
	workers.Wait()
	close(replies)
	for data := range replies {
		assertJSONEqual(t, data, []byte(`[{"jsonrpc":"2.0","result":"[1]","id":"a"},{"jsonrpc":"2.0","error":{"code":-32600,"message":"Invalid Request"},"id":null},{"jsonrpc":"2.0","error":{"code":-32603,"message":"Internal error"},"id":null},{"jsonrpc":"2.0","result":"[3]","id":"a"}]`))
	}
	if calls.Load() != 16 || string(env.Requests()[0].Params) != "[1]" {
		t.Fatalf("calls=%d, first params=%s", calls.Load(), env.Requests()[0].Params)
	}
}

func TestBatchConcurrencyResponseBudget(t *testing.T) {
	t.Parallel()
	registry := NewRegistry()
	var calls atomic.Int32
	if err := registry.Register("echo", func(context.Context, json.RawMessage) (any, error) {
		calls.Add(1)
		return strings.Repeat("x", 24), nil
	}); err != nil {
		t.Fatal(err)
	}
	const member = `{"jsonrpc":"2.0","method":"echo","id":1}`
	const note = `{"jsonrpc":"2.0","method":"echo"}`
	const reply = `{"jsonrpc":"2.0","result":"xxxxxxxxxxxxxxxxxxxxxxxx","id":1}`
	const exact = "[" + reply + "," + reply + "]"
	const wire = "[" + member + "," + note + "," + member + "]"
	for _, limit := range []int64{int64(len(exact)), int64(len(exact) - 1)} {
		d := NewDispatcher(registry, WithBatchConcurrency(2), WithMaxDispatchResponseBytes(limit))
		data, ok := d.Dispatch(t.Context(), []byte(wire))
		if !ok || int64(len(data)) > limit {
			t.Fatalf("limit %d: %s (%t)", limit, data, ok)
		}
		if limit == int64(len(exact)) {
			assertJSONEqual(t, data, []byte(exact))
		} else {
			assertJSONEqual(t, data, []byte(internalErrorBatchResponse))
		}
	}
	if calls.Load() != 6 {
		t.Fatalf("executed %d want 6", calls.Load())
	}
	d := NewDispatcher(registry, WithBatchConcurrency(2), WithMaxBatchItems(2))
	if _, ok := d.Dispatch(t.Context(), []byte(wire)); !ok || calls.Load() != 6 {
		t.Fatal("oversized batch ran methods or omitted its error")
	}
}

func TestBatchConcurrencyDrainsAfterOverflow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var completed [6]atomic.Int32
		release := make(chan struct{})
		registry := NewRegistry()
		if err := registry.Register("save", func(ctx context.Context, p json.RawMessage) (any, error) {
			if ctx.Err() != context.Canceled {
				t.Error("cancellation lost")
			}
			var args [1]int
			if err := json.Unmarshal(p, &args); err != nil {
				return nil, err
			}
			if args[0] >= 2 {
				<-release
			}
			completed[args[0]].Add(1)
			return strings.Repeat("x", 24), nil
		}); err != nil {
			t.Fatal(err)
		}
		const batch = `[
 {"jsonrpc":"2.0","method":"save","params":[0],"id":1},
 {"jsonrpc":"2.0","method":"save","params":[1],"id":2},
 {"jsonrpc":"2.0","method":"save","params":[2],"id":3},
 {"jsonrpc":"2.0","method":"save","params":[3],"id":4},
 {"jsonrpc":"2.0","method":"save","params":[4],"id":5},
 {"jsonrpc":"2.0","method":"save","params":[5]}
 ]`
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		d := NewDispatcher(registry, WithBatchConcurrency(2), WithMaxDispatchResponseBytes(80))
		done := make(chan struct{})
		var result []byte
		var reply bool
		go func() {
			defer close(done)
			result, reply = d.Dispatch(ctx, []byte(batch))
		}()
		synctest.Wait()
		// Both workers reached later calls, so the first two replies have
		// exhausted the budget while the final notification is still queued.
		if completed[0].Load() != 1 || completed[1].Load() != 1 {
			t.Error("first wave did not finish")
		}
		select {
		case <-done:
			t.Error("overflow returned before pending writes")
		default:
		}
		close(release)
		<-done
		if !reply || string(result) != internalErrorBatchResponse {
			t.Errorf("reply=%t, result=%s", reply, result)
		}
		for i := range completed {
			if count := completed[i].Load(); count != 1 {
				t.Errorf("member %d completed %d times", i, count)
			}
		}
	})
}

func BenchmarkConcurrentDispatchBatch(b *testing.B) {
	registry := NewRegistry()
	if err := registry.Register("echo", func(_ context.Context, p json.RawMessage) (any, error) { return p, nil }); err != nil {
		b.Fatal(err)
	}
	const member = `{"jsonrpc":"2.0","method":"echo","params":[1],"id":1}`
	wire := []byte("[" + strings.Repeat(member+",", 9) + member + "]")
	for _, limit := range []int{1, 8} {
		b.Run(fmt.Sprintf("workers=%d", limit), func(b *testing.B) {
			d := NewDispatcher(registry, WithBatchConcurrency(limit))
			b.ReportAllocs()
			for b.Loop() {
				d.Dispatch(b.Context(), wire)
			}
		})
	}
}
