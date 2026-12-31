# Architecture

[Documentation index](README.md) · [Repository entry](../README.md)

The package separates the protocol from every delivery mechanism. The normal
server flow is:

```text
Transport -> Protocol parsing -> Dispatch -> Middleware -> Execution
          <- Response shaping  <-          <-            <-
```

## Transport

`Dispatcher.Dispatch` accepts a context and JSON bytes. It does not know about
HTTP status codes, headers, connections, or routers. `HTTPHandler` is a small
adapter that enforces POST, JSON media types, request-size limits, and `204 No
Content` for requests that contain only notifications.

On the client, `Transport` has one `RoundTrip` method. `HTTPTransport` supplies
the standard HTTP implementation; callers can replace it without changing
request construction or response validation.

## Protocol

`Request`, `Response`, `ID`, and `Error` own wire semantics. Custom JSON
decoding preserves whether an ID was omitted and ensures that ID strings,
numbers, and explicit `null` are not conflated. Envelope validation happens
before dispatch or result decoding.

Malformed JSON becomes a parse error. Valid JSON with an invalid JSON-RPC
shape becomes an invalid-request error. Invalid batch members are handled
independently, while an empty batch produces a single invalid-request object.
Protocol envelopes with duplicate object names are rejected rather than using
the last value. This is a defensive interoperability policy based on
[RFC 8259 section 4](https://www.rfc-editor.org/rfc/rfc8259#section-4), not an
additional JSON-RPC 2.0 normative rule. Nested application-owned params,
results, and error data retain `encoding/json` behavior.

Reserved protocol member names are matched case-sensitively as required by the
[JSON-RPC conventions](https://www.jsonrpc.org/specification#conventions).
Case-insensitive matching by Go struct decoders is not allowed to reinterpret
names such as `Method` as `method`; unrelated extension members remain allowed.

All protocol input must be valid UTF-8 as required by
[RFC 8259 section 8.1](https://www.rfc-editor.org/rfc/rfc8259#section-8.1).
The dispatcher classifies invalid UTF-8 as a parse error, and standalone
request, response, error, and ID decoders return an error without replacement.

## Dispatch

`Registry` is concurrency-safe and rejects duplicates and the
specification-reserved `rpc.` prefix. A dispatcher looks up a method only after
the request envelope validates. It echoes an ID only for a valid request;
invalid requests use `null`.

By default the caller runs batch members one at a time in input order.
`WithBatchConcurrency` opts into a worker pool local to a single batch.
The dispatcher caps the worker count at the number of admitted members
and joins every worker before returning. No callback runs under the
response budget lock. Completion order cannot change reply positions.
JSON-RPC clients still correlate responses by ID, not array index.

The concurrent path reserves space for the opening bracket and charges
each reply for its bytes plus one delimiter. The final delimiter pays
for the closing bracket. Notifications cost nothing. Only replies that
fit the aggregate budget are retained. Individual workers can each hold
an additional response during encoding; choose the concurrency limit
with that memory cost and the number of concurrent requests in mind.

The transport-neutral dispatcher enforces four-MiB payload and encoded-response
limits plus a 1,024-member batch default. It validates the request byte limit
before parsing and pre-counts batch members before invoking any handler.
`WithMaxDispatchResponseBytes` bounds each encoded result and incrementally
assembled batch output before bytes reach an adapter. Aggregate response
overflow returns one bounded internal-error member in a response array. A
request-side violation returns one
`RequestLimitExceeded` response with a null ID because individual members were
not dispatched. This is an implementation-defined server policy, not a
JSON-RPC standard error. Raising an HTTP request limit may also require raising
the dispatcher limit explicitly.

## Compatibility codecs

A service that already owns a different member codec can use
`Dispatcher.DispatchRawBatch` to reuse admission, scheduling and framing.
Both paths check the complete payload before running any member. The raw
path does not interpret calls or validate their IDs, and does not change the
standard dispatcher or HTTP binding. The adapter receives each JSON value
without array separators and must enforce its own method permissions.

## Inspecting a batch before execution

Middleware runs per call. By the time it sees the last method, an earlier
method may already have written data. Call `ParseEnvelope` instead when
admission depends on the complete batch. Check every member, then either
refuse the operation in the adapter or pass the unchanged envelope to the
same dispatcher's `DispatchEnvelope`. Invalid members have no callable
method. The application still decides whether to refuse the entire batch
or leave those members to the protocol's normal error handling.

For HTTP, install `WithHTTPInspector` on the handler instead of reading
and replaying the body in outer middleware. The handler parses once,
asks the inspector for a refusal and dispatches the same message only
if admitted. A refusal skips all dispatcher hooks, including those for
invalid members. Keep authentication outside this adapter and method
authorization in the inspector. Inspection is not a transaction: it
cannot roll back a method that fails after admission.

The dispatcher owns decoding so admission and execution cannot disagree
about duplicate names, missing IDs or batch bounds. The parsed envelope
owns a snapshot of the requests. Inspection and each subsequent execution
receive independent buffers. Retain the envelope only as long as needed:
it keeps request data and the dispatcher alive.

## Execution

Handlers receive `context.Context` and `json.RawMessage`. `DecodeParams[T]` is
an optional strict decoder; handlers may perform their own decoding. Handler
panics and ordinary Go errors are contained as internal errors. An `*Error`
returned by a handler is sent as the protocol error. `WithErrorMapper` provides
one auditable place to map application errors without exposing internal text.

Middleware wraps handlers in registration-independent chains. The current
`Request` is placed in context before middleware and execution, so logging,
tracing, metrics, correlation, and authorization can inspect the method and ID.
Dispatcher `Hooks` surround the wider protocol lifecycle, including failures
that occur before a handler or middleware exists. Hook panics are contained so
observability cannot corrupt a protocol response.

## Client validation

The client owns ID generation and validates version, result/error exclusivity,
ID equality, batch completeness, duplicate responses, unexpected responses,
duplicate generated batch request IDs, and typed result decoding. Batch
response order is irrelevant. Transport errors wrap `ErrTransport`; valid
JSON-RPC error objects remain `*Error` values.

Client reply parsing has an independent four-MiB default, including for custom
transports. Client batch calls are rejected above 1,024 members before request
construction, and responses are pre-counted to the same bound without
materializing a response slice. These limits bound
package-owned protocol work after `RoundTrip` returns. A
custom transport must also bound network or stream acquisition before building
the returned byte slice; the client cannot retroactively prevent that
transport-owned allocation.

## Performance model

Envelopes retain raw params and results until an application type is actually
needed. Handlers are stored as compiled functions rather than reflected method
descriptors. Batch storage is proportional to the number of members. Benchmarks
track single, mixed, maximum, and rejected-batch allocations in CI artifacts.
Numeric ID exponents are normalized with decimal-string addition and
subtraction, avoiding arbitrary-precision integer parsing whose allocation
count grew with attacker-controlled exponent digits.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
