package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"unicode/utf8"
)

// DispatchRawBatch admits one complete JSON array for a compatibility codec.
// It enforces the dispatcher's input, depth, member, concurrency and aggregate
// response limits. Malformed, empty, non-array or over-limit input invokes no
// callbacks. RequestLimitExceeded distinguishes admission limits from syntax.
//
// The callback owns member semantics, including dispatch, authorization,
// panic reporting and response encoding. This entry point does not call the
// registry, hooks, middleware or error mapper. Prefer Dispatch for standard
// JSON-RPC. A nil callback is a configuration error reported as InternalError.
//
// Each callback receives independent bytes, borrows ctx and returns one owned
// JSON value or false to omit a reply. Invalid replies and callback panics
// become internal-error members. WithBatchConcurrency requires a safe callback.
// Cancellation is cooperative: all admitted members run once, even after
// overflow, and are joined before return. It is the caller's responsibility
// to bound work and allocations inside the callback.
//
// Replies are in input order. No replies means (nil, nil). Aggregate overflow
// returns (nil, InternalError()) after execution; never retry the batch solely
// because its response did not fit.
func (d *Dispatcher) DispatchRawBatch(ctx context.Context, payload []byte, handle func(context.Context, json.RawMessage) ([]byte, bool)) ([]byte, *Error) {
	if handle == nil {
		return nil, InternalError()
	}
	trimmed, fault := d.validatePayload(payload)
	if fault != nil {
		return nil, fault
	}
	members, fault := d.decodeBatch(trimmed)
	if fault != nil {
		return nil, fault
	}
	return d.runBatch(len(members), func(index int) []byte {
		return handleRawMember(ctx, members[index], handle)
	})
}

// decodeBatch only receives syntax-checked, trimmed JSON. Count before
// allocating per-member storage. Keep the original JSON tokens, not float64s.
func (d *Dispatcher) decodeBatch(payload []byte) ([]json.RawMessage, *Error) {
	if payload[0] != '[' {
		return nil, InvalidRequest()
	}
	if batchExceedsLimit(payload, d.maxBatchItems) {
		return nil, RequestLimitExceeded()
	}
	var members []json.RawMessage
	if err := json.Unmarshal(payload, &members); err != nil || len(members) == 0 {
		return nil, InvalidRequest()
	}
	return members, nil
}

func handleRawMember(ctx context.Context, member json.RawMessage, handle func(context.Context, json.RawMessage) ([]byte, bool)) (reply []byte) {
	defer func() {
		if recover() != nil {
			reply = []byte(internalErrorResponse)
		}
	}()
	value, ok := handle(ctx, member)
	if !ok {
		return nil
	}
	if !utf8.Valid(value) || !json.Valid(value) {
		return []byte(internalErrorResponse)
	}
	return value
}

// runBatch alone sends indices and closes jobs. Workers own one slot per
// member. Only charging the aggregate allowance requires synchronization.
// Each retained reply pays for its separator, with the last paying for ']'.
func (d *Dispatcher) runBatch(count int, execute func(int) []byte) ([]byte, *Error) {
	if d.batchConcurrency == 1 || count == 1 {
		return d.runSerialBatch(count, execute)
	}
	replies := make([][]byte, count)
	remaining := d.maxResponseBytes - 1 // opening bracket
	var budget sync.Mutex
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(d.batchConcurrency, count) {
		workers.Go(func() {
			for index := range jobs {
				member := execute(index)
				if member == nil {
					continue
				}
				cost := int64(len(member)) + 1
				budget.Lock()
				if cost > remaining {
					remaining = -1
				} else {
					remaining -= cost
					replies[index] = member
				}
				budget.Unlock()
			}
		})
	}
	for i := range count {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	if remaining < 0 {
		return nil, InternalError()
	}
	if remaining == d.maxResponseBytes-1 {
		return nil, nil
	}
	var encoded bytes.Buffer
	encoded.WriteByte('[')
	for _, member := range replies {
		if member == nil {
			continue
		}
		if encoded.Len() > 1 {
			encoded.WriteByte(',')
		}
		encoded.Write(member)
	}
	encoded.WriteByte(']')
	return encoded.Bytes(), nil
}

// Keep the default path on the calling goroutine, retaining only the encoded
// prefix. An over-limit batch still owns its remaining notifications.
func (d *Dispatcher) runSerialBatch(count int, execute func(int) []byte) ([]byte, *Error) {
	var encoded bytes.Buffer
	encoded.WriteByte('[')
	overflow := false
	for index := range count {
		member := execute(index)
		if member == nil || overflow {
			continue
		}
		required := int64(encoded.Len()) + 1
		if encoded.Len() > 1 {
			required++
		}
		if int64(len(member)) > d.maxResponseBytes-required {
			overflow = true
			continue
		}
		if encoded.Len() > 1 {
			encoded.WriteByte(',')
		}
		encoded.Write(member)
	}
	if overflow {
		return nil, InternalError()
	}
	if encoded.Len() == 1 {
		return nil, nil
	}
	encoded.WriteByte(']')
	return encoded.Bytes(), nil
}
