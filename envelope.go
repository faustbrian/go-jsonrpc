package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"unicode/utf8"
)

// Envelope is a bounded, validated message prepared by one Dispatcher.
// Inspect it before admitting work. It retains decoded parameters, IDs and
// the originating dispatcher, not the caller's payload. The zero value is
// invalid. An envelope can be read concurrently; dispatching again repeats
// the operations, including notifications.
type Envelope struct {
	owner *Dispatcher
	batch bool
	items []envelopeItem
}

type envelopeItem struct {
	request Request
	fault   *Error
}

// IsBatch distinguishes an array, including a one-member array, from a call.
func (e Envelope) IsBatch() bool { return e.batch }

// Requests returns independent copies in input order. Invalid batch members
// occupy nil slots; dispatch replies to those slots with Invalid Request.
// A valid request need not name a registered method. No authorization or
// method-specific parameter decoding has taken place.
func (e Envelope) Requests() []*Request {
	requests := make([]*Request, len(e.items))
	for i, item := range e.items {
		if item.fault == nil {
			request := item.request.clone()
			requests[i] = &request
		}
	}
	return requests
}

func (r Request) clone() Request {
	r.Params = bytes.Clone(r.Params)
	r.ID.raw = bytes.Clone(r.ID.raw)
	return r
}

// ParseEnvelope applies the dispatcher's byte, depth and batch limits and
// validates every member without invoking hooks, middleware or methods.
// Invalid single requests, malformed input, empty batches and limit failures
// return a zero Envelope and the same protocol error as Dispatch. In a
// nonempty batch each member stands alone, including invalid members.
func (d *Dispatcher) ParseEnvelope(payload []byte) (Envelope, *Error) {
	trimmed, fault := d.validatePayload(payload)
	if fault != nil {
		return Envelope{}, fault
	}
	if trimmed[0] != '[' {
		item := parseItem(trimmed)
		if item.fault != nil {
			return Envelope{}, item.fault
		}
		return Envelope{owner: d, items: []envelopeItem{item}}, nil
	}
	if batchExceedsLimit(trimmed, d.maxBatchItems) {
		return Envelope{}, RequestLimitExceeded()
	}
	var raw []json.RawMessage
	_ = json.Unmarshal(trimmed, &raw)
	if len(raw) == 0 {
		return Envelope{}, InvalidRequest()
	}
	items := make([]envelopeItem, len(raw))
	for i, member := range raw {
		items[i] = parseItem(member)
	}
	return Envelope{owner: d, batch: true, items: items}, nil
}

func (d *Dispatcher) validatePayload(payload []byte) ([]byte, *Error) {
	if int64(len(payload)) > d.maxDispatchBytes {
		return nil, RequestLimitExceeded()
	}
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || !utf8.Valid(trimmed) {
		return nil, ParseError()
	}
	if exceedsNestingDepth(trimmed, d.maxNestingDepth) {
		return nil, RequestLimitExceeded()
	}
	if !json.Valid(trimmed) {
		return nil, ParseError()
	}
	return trimmed, nil
}

func parseItem(payload []byte) envelopeItem {
	if len(payload) == 0 || payload[0] != '{' {
		return envelopeItem{fault: InvalidRequest()}
	}
	var request Request
	if err := json.Unmarshal(payload, &request); err != nil {
		return envelopeItem{fault: InvalidRequest().WithCause(err)}
	}
	if fault := request.Validate(); fault != nil {
		return envelopeItem{fault: fault}
	}
	return envelopeItem{request: request}
}

// DispatchEnvelope executes a previously inspected message with Dispatch's
// reply, cancellation and hook semantics. The zero value and an envelope
// parsed by another dispatcher produce Invalid Request without executing
// any method. Method lookup still happens at dispatch time.
func (d *Dispatcher) DispatchEnvelope(ctx context.Context, envelope Envelope) ([]byte, bool) {
	if envelope.owner != d {
		return d.failure(ctx, InvalidRequest())
	}
	// Dispatch callbacks can retain or mutate their own parameter buffers.
	// Keep the admitted message independent of each execution.
	items := make([]envelopeItem, len(envelope.items))
	for i, item := range envelope.items {
		items[i] = envelopeItem{request: item.request.clone(), fault: item.fault}
	}
	envelope.items = items
	return d.dispatch(ctx, envelope)
}

func (d *Dispatcher) dispatch(ctx context.Context, envelope Envelope) ([]byte, bool) {
	if envelope.batch {
		return d.dispatchBatch(ctx, envelope.items)
	}
	response, reply := d.dispatchParsed(ctx, envelope.items[0])
	if !reply {
		return nil, false
	}
	return d.marshalResponse(response), true
}
