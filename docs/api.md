# Public API reference

[Documentation index](README.md) · [Repository entry](../README.md)

This is the semantic reference for the active stable-v1 surface. Exact Go
signatures are available from this checkout through `go doc .`.

## Protocol

- `Version` is the required `"2.0"` protocol marker.
- `Request` contains `JSONRPC`, `Method`, raw `Params`, and an `ID`. Its custom
  JSON implementation preserves ID presence. `Validate` checks the envelope;
  `IsNotification` is true only when the ID member is absent. Duplicate
  envelope members and case variants of reserved members are rejected.
- `Response` contains raw `Result`, structured `Error`, and `ID`. `Validate`
  requires version 2.0, an ID, and exactly one of result or error. Duplicate
  response and error-object members and case variants of their reserved names
  are rejected.
- `ID` represents a string, JSON number, explicit null, or an internal missing
  state. Construct values with `StringID`, `NumberID`, and `NullID`; inspect with
  `Kind` and compare without coercion using `Equal`. Wire decoders reject
  invalid UTF-8 rather than replacing malformed bytes. Mathematically
  equivalent numeric spellings compare equal without expanding exponents;
  normalization work and storage stay proportional to input length.
  `StringID` applies Go's JSON replacement behavior to invalid UTF-8 in a Go
  string so the local correlation value exactly matches transmitted JSON.
- `IDKind` values are `IDMissing`, `IDString`, `IDNumber`, and `IDNull`.
- `NewRequest` and `NewNotification` validate method names and require params to
  encode as an object or array when present.
- `DecodeParams[T]` strictly decodes params and maps malformed, duplicate at
  any object depth, or unknown fields to `InvalidParams`.

### Errors

`Error` is both a JSON-RPC error object and a Go error. `Code`, `Message`, and
optional raw `Data` cross the wire. `WithCause` retains a local cause without
serializing it; `WithData` JSON-encodes safe public details.

`NewError` constructs application-defined errors. Application codes should be
outside the protocol-reserved `-32768` through `-32000` range; this package uses
`-32000` for bounded-dispatch rejection. `ParseError`,
`InvalidRequest`, `MethodNotFound`, `InvalidParams`, and `InternalError` build
the standard errors. `RequestLimitExceeded` builds the implementation-defined
server error used for whole-dispatch resource rejection. Their codes are also
exported as `CodeRequestLimitExceeded`, `CodeParseError`, `CodeInvalidRequest`,
`CodeMethodNotFound`, `CodeInvalidParams`, and `CodeInternalError`.

## Server

- `Handler` is `func(context.Context, json.RawMessage) (any, error)`.
- `Registry` has a usable, concurrency-safe zero value; `NewRegistry` is the
  explicit constructor. `Register` adds one unique application method,
  `RegisterSystem` adds an explicitly reserved `rpc.*` protocol method, and
  `Lookup` supports inspection. Do not copy a registry after first use. An
  empty string is a valid application method name because the protocol
  requires only a string; the `rpc.` prefix is reserved from applications.
- `Dispatcher` is created with `NewDispatcher`. `Dispatch` processes a single
  request or batch and returns bytes plus a boolean indicating whether a reply
  exists. `DispatchSingle` processes one non-batch message and returns the
  typed `Response` before wire encoding for compatible adapter-owned response
  envelopes. Direct payloads and encoded responses default to four MiB, and
  batches default to 1,024 members. `WithMaxDispatchBytes`,
  `WithMaxDispatchResponseBytes`, `WithMaxBatchItems`, and
  `WithMaxNestingDepth` can raise or lower these bounds. Response limits below
  the minimal bounded protocol-error array are clamped to that encoded size.
- `WithBatchConcurrency(n)` allows up to n members to run at once in
  each batch. The default is one. Non-positive values leave it unchanged.
  A worker owns one member through its hooks and serialization. Each batch
  joins its own workers and emits replies in input order without notifications.
  Side effects can occur in any order. Clients still correlate replies by ID.
  This is not a global admission limit. Budget for concurrent batches and
  nested dispatches in the application.
- `Dispatcher.DispatchRawBatch` accepts a nonempty array for a custom codec.
  Each member reaches the callback as its own JSON bytes, including duplicate
  fields and the original numeric spelling. Return one valid UTF-8 JSON value
  with true, or false to suppress a reply. All notifications yield nil bytes
  and no fault. An invalid reply or a panic produces a null-ID internal error
  for that member. A response budget failure returns InternalError after all
  callbacks finish. Do not retry side effects on that basis.
- `Dispatcher.ParseEnvelope` checks the same payload and member limits as
  `Dispatch` without executing hooks or methods. `Envelope.IsBatch` records
  array shape. `Envelope.Requests` returns detached copies in input order,
  including notifications and a nil slot for each invalid batch member.
  Reject a disallowed batch before handing it to `DispatchEnvelope`.
  This is caller policy, not a transaction: after admission a later
  handler failure does not undo earlier effects.
- `Dispatcher.DispatchEnvelope` accepts only envelopes prepared by that
  dispatcher. A zero or foreign value returns Invalid Request. It preserves
  reply limits and notification suppression without rereading the input.
  Only parsing is cached: the registry is consulted on each execution.
- `Middleware` wraps a `Handler`. `WithMiddleware` installs middleware in the
  listed order, with the first item outermost.
- `ErrorMapper` converts ordinary application errors to safe RPC errors.
  `WithErrorMapper` replaces the default internal-error mapping.
- `Hooks` observes the complete dispatcher lifecycle. `WithHooks` installs
  callbacks that see parse errors, invalid requests, method lookup failures,
  notifications, handler results, mapped errors, and recovered panics.
- `RequestFromContext` retrieves the validated request during middleware or
  handler execution.
- Registration errors are detectable with `ErrInvalidMethodName`,
  `ErrMethodAlreadyRegistered`, and `ErrNilHandler`.

## Client

- `Transport` exchanges one complete JSON-RPC payload. `TransportFunc` adapts a
  function to that interface. Custom transports remain responsible for
  bounding acquisition before returning the reply bytes.
- `Client` is created with `NewClient`. `Call` decodes into a supplied pointer,
  `Notify` sends a notification, and `Batch` sends one or more `BatchCall`
  values. Reply parsing defaults to four MiB and can be changed with
  `WithMaxClientResponseBytes`. Client batch calls and reply inspection both
  default to 1,024 members and can be changed with
  `WithMaxClientBatchItems`.
- `Call[T]` is the typed result helper.
- `BatchCall` holds `Method`, `Params`, `Result`, and `Notification`. After a
  valid response, its `Error` holds any per-call RPC failure.
- `IDGenerator` supplies request IDs. `AtomicIDGenerator` increments
  numeric int64 IDs with wraparound, not an unlimited monotonic guarantee;
  `WithIDGenerator` installs a custom strategy.
- Client validation sentinels are `ErrTransport`, `ErrInvalidResponse`,
  `ErrMismatchedID`, `ErrUnexpectedResponse`, `ErrMissingResponse`,
  `ErrDuplicateResponse`, `ErrDuplicateRequestID`,
  `ErrClientBatchTooLarge`, `ErrClientResponseTooLarge`, and `ErrEmptyBatch`.

## HTTP

- `NewHTTPHandler` adapts a dispatcher to `http.Handler`.
  `WithMaxRequestBytes` changes its four-megabyte default request limit.
- Use `WithHTTPContentType` for a stricter media predicate and
  `WithHTTPBodyCloseCheck` to require a successful close before dispatch.
- `WithHTTPInspector` inspects the parsed `Envelope` once with the request
  context. Return nil to admit the whole message. Return an
  `http.HandlerFunc` to write the refusal instead. Check notifications
  too. An invalid batch member is a nil slot, not a method to authorize.
- `WithHTTPEnvelopeErrorWriter` handles a failure to parse or validate the
  whole message instead of invoking protocol hooks and sending a JSON-RPC
  error. It never replaces an individual batch error. Do not copy internal
  causes into HTTP errors. `WithHTTPNotificationWriter` controls the HTTP
  acknowledgement when dispatch has no reply; write no JSON-RPC response.
  These callbacks share the request deadline, run synchronously and must
  tolerate concurrent requests. The body is already consumed. The caller
  bounds custom output and owns its disclosure policy.
- `IsJSONContentType` recognizes `application/json`,
  `application/json-rpc`, and any valid media type ending in `+json`, including
  parameters. The suffix predicate does not restrict the top-level media type.
- `NewHTTPTransport` validates an HTTP(S) endpoint without URL user information
  and returns a client transport. `WithHTTPClient`, `WithHTTPHeader`, and
  `WithMaxResponseBytes` configure it. `WithHTTPDiagnosticPreviewBytes`
  explicitly opts into a control-sanitized non-success body preview capped at
  four KiB. Direct `RoundTrip` calls return request-construction errors,
  including a nil context, before network I/O.
  The default client has a 30-second timeout, does not follow redirects, and
  does not consult process proxy variables, preventing configured headers from
  crossing implicit intermediaries or origins. `WithHTTPClient` explicitly
  opts into that client's timeout, redirect, proxy, DNS, and dial policies.
- `HTTPStatusError` exposes `StatusCode`. Its `Body` is empty by default and
  contains a sanitized bounded preview only after explicit opt-in; its `Error`
  string always omits the body.
  `errors.Is` recognizes `ErrHTTPStatus`.
- Other transport sentinels are `ErrHTTPContentType` and
  `ErrResponseTooLarge`.

## Options and ownership

All option functions run synchronously, in caller-supplied order, during
construction, and nil option functions are ignored. Repeated positive limits,
non-nil ID generators, and non-nil HTTP clients use the last supplied value;
non-positive limits and nil values for those two collaborators leave the
current value unchanged. Repeated `WithHooks` and `WithErrorMapper` options
replace the previous value. A zero `Hooks` value disables both callbacks; a nil
error mapper is panic-contained as an internal error when invoked. Repeated
header names use the last value, and repeated `WithMiddleware` options append
middleware in order; nil middleware entries remain in that order but are
skipped during execution. Constructors copy the middleware function values,
hook set, and HTTP header strings that they retain.

`Dispatcher` retains the supplied `Registry`. `Client` retains its `Transport`
and `IDGenerator`, and `HTTPTransport` retains a supplied `*http.Client`; these
collaborators remain caller-owned and must satisfy their own concurrency and
lifecycle contracts. The package does not close a supplied HTTP client or its
idle connections. `HTTPHandler` closes a request body after the method and
content type pass admission; a body rejected before that point remains owned
by the HTTP server or direct caller. `HTTPTransport` closes every received
response body. Request payloads and transport reply buffers are used only for
the owning synchronous call.

Handlers, middleware constructors and handlers, error mappers, and hooks
run synchronously in the caller by default. With batch concurrency enabled,
they may also run on different workers within a single batch. Concurrent
dispatches can always overlap. Callbacks own synchronization, must honor
the caller context and must not wait for another member to run. The
dispatcher sets no callback timeout. Cancellation does not drop queued
operations or let dispatch return before all callbacks finish. Middleware
constructors are applied for each method execution. Hook panics are contained.
`OnRequest` may return a derived context; nil falls back to the original
context. `OnRequest` gets copied request buffers and `OnResponse` gets copied
response buffers, but the latter's request and local cause remain borrowed.
Treat borrowed data as read-only and copy before retention; mutating/re-decoding
a request ID can alter shared response ID bytes. Returning an unrelated context
from `OnRequest` can drop caller cancellation because it is not constrained.

While building a batch, `Batch` resets each visited call's `Error` and assigns
internal correlation state on non-notifications, and may decode into the value referenced by `Result`.
Callers must not share a `BatchCall` or its result target across concurrent
calls.

## Compatibility notes

Wire behavior, standard error codes, ID semantics, middleware ordering, and
exported error identities are compatibility-sensitive. The released v1 line
follows the stable-release guarantees in the compatibility policy; this source
tree is the maintained stable v1 line.
All package constructors ignore nil functional options. The public module is
pure Go, has no build tags or cgo, and requires Go 1.27.0 or later. Repository
CI verifies exactly Go 1.27.2 on Ubuntu 24.04; other operating systems and
architectures are source-portability expectations, not published tested
platform claims.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
