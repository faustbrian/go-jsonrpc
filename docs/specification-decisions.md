# JSON-RPC specification decisions

[Documentation index](README.md) · [Repository entry](../README.md)

This register records observable choices where JSON-RPC 2.0, its examples, or
its HTTP use leave more than one credible implementation. The
[JSON-RPC 2.0 specification](https://www.jsonrpc.org/specification) is the
normative source. [RFC 8259](https://www.rfc-editor.org/rfc/rfc8259) governs
the underlying JSON syntax. Defensive choices are identified as policy rather
than presented as JSON-RPC requirements.

Statuses are `resolved`, `unresolved`, or `superseded`. A resolved decision is
part of the compatibility contract. Changes require protocol review,
executable evidence, and a changelog entry.

## JSONRPC-DEC-001: Invalid notification-shaped objects

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Request Object](https://www.jsonrpc.org/specification#request_object), [Notification](https://www.jsonrpc.org/specification#notification), and [Batch](https://www.jsonrpc.org/specification#batch) |
| Classification | Ambiguity between the no-response notification rule and error responses for invalid batch members |
| Issue | An object without `id` resembles a notification, but it may fail the requirements for a Request Object. Calling every such object a notification suppresses validation errors; calling it invalid produces a response with `id: null`. |
| Credible interpretations | Suppress every response whenever `id` is absent; or classify notification status only after the object is a valid Request. The specification's mixed-batch example demonstrates the latter for an invalid object. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 harness returns Parse Error -32700 for an invalid id-less object with a non-string method, while this package returns Invalid Request -32600; both use id null. |
| Selected behavior | Validate the Request Object first. A valid request without `id` is a notification and produces no response. An invalid object without `id` produces `Invalid Request` with `id: null`, including as a batch member. This is a normative interpretation of Request-before-Notification semantics. |
| Security and resource consequences | Malformed input cannot silently bypass protocol diagnostics. Validation remains bounded by dispatcher payload, batch, member, and nesting limits before handler execution. |
| Compatibility and wire consequences | Invalid notification-shaped input yields a null-ID error on two-way transports, while valid notifications remain wire-silent. Peers that suppress every id-less error intentionally differ. |
| Executable evidence | `TestDispatcherProtocolErrors`, `TestDispatcherBatch`, `TestDispatcherBatchEdgeCases`, and the mixed-batch official fixture exercised by `TestSpecificationExamples` |
| Public surface | `Dispatcher.Dispatch`, `HTTPHandler.ServeHTTP` |
| Upstream record | No normative erratum is known; the specification's batch example is retained as interoperability evidence. |
| Reconsider when | A JSON-RPC erratum explicitly defines whether an invalid id-less object is a Notification. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-001","title":"Invalid notification-shaped objects","status":"resolved","owner":"`jsonrpc` maintainers","classification":"ambiguity","decision_scope":"normative","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Request Object](https://www.jsonrpc.org/specification#request_object), [Notification](https://www.jsonrpc.org/specification#notification), and [Batch](https://www.jsonrpc.org/specification#batch)","requirement_strength":"not specified","issue":"An object without `id` resembles a notification, but it may fail the requirements for a Request Object. Calling every such object a notification suppresses validation errors; calling it invalid produces a response with `id: null`.","interpretations":["Suppress every response whenever `id` is absent; or classify notification status only after the object is a valid Request. The specification's mixed-batch example demonstrates the latter for an invalid object."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness returns Parse Error -32700 for an invalid id-less object with a non-string method, while this package returns Invalid Request -32600; both use id null.","selected_behavior":"Validate the Request Object first. A valid request without `id` is a notification and produces no response. An invalid object without `id` produces `Invalid Request` with `id: null`, including as a batch member. This is a normative interpretation of Request-before-Notification semantics.","rationale":"Validate the Request Object first. A valid request without `id` is a notification and produces no response. An invalid object without `id` produces `Invalid Request` with `id: null`, including as a batch member. This is a normative interpretation of Request-before-Notification semantics.","security_consequences":"Malformed input cannot silently bypass protocol diagnostics. Validation remains bounded by dispatcher payload, batch, member, and nesting limits before handler execution.","resource_consequences":"Malformed input cannot silently bypass protocol diagnostics. Validation remains bounded by dispatcher payload, batch, member, and nesting limits before handler execution.","compatibility_consequences":"Invalid notification-shaped input yields a null-ID error on two-way transports, while valid notifications remain wire-silent. Peers that suppress every id-less error intentionally differ.","wire_consequences":"Invalid notification-shaped input yields a null-ID error on two-way transports, while valid notifications remain wire-silent. Peers that suppress every id-less error intentionally differ.","executable_evidence":["TestDispatcherProtocolErrors","TestDispatcherBatch","TestDispatcherBatchEdgeCases","TestSpecificationExamples"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`Dispatcher.Dispatch`, `HTTPHandler.ServeHTTP`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"No normative erratum is known; the specification's batch example is retained as interoperability evidence.","reconsider_when":"A JSON-RPC erratum explicitly defines whether an invalid id-less object is a Notification.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-002: Explicit null request IDs

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Request Object, note 1](https://www.jsonrpc.org/specification#request_object) and [Notification](https://www.jsonrpc.org/specification#notification) |
| Classification | Recommended behavior and interoperability policy |
| Issue | The grammar permits `id: null`, while the specification discourages it and notes that `null` is also used when an error cannot identify a request. |
| Credible interpretations | Treat explicit null as equivalent to an absent ID; reject it; or preserve the distinction while discouraging generation. |
| Known peer behavior | The pinned `creachadair/jrpc2` v1.3.5 harness treats explicit `id: null` as a notification and returns HTTP 204 without a response, while this package preserves it as a request and replies with `id: null`. |
| Selected behavior | Explicit `id: null` is a request, not a notification. It receives a response with `id: null`. The library accepts and preserves it but does not generate it by default. |
| Security and resource consequences | Null IDs consume the same bounded request resources as other calls but cannot provide unique correlation, so clients should not generate them. No additional trust is inferred from null. |
| Compatibility and wire consequences | The permitted `null` wire value round-trips and receives a null-ID response. It remains distinct from an absent ID even though both can look identical in error responses. |
| Executable evidence | `TestRequestDistinguishesNotificationFromNullID`, `TestIDRoundTripAndEquality` |
| Public surface | `ID`, `NullID`, `Request.IsNotification`, dispatcher response shaping |
| Upstream record | No separate erratum is known. |
| Reconsider when | The base specification removes null IDs or defines them as notifications. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-002","title":"Explicit null request IDs","status":"resolved","owner":"`jsonrpc` maintainers","classification":"interoperability policy","decision_scope":"recommended","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Request Object, note 1](https://www.jsonrpc.org/specification#request_object) and [Notification](https://www.jsonrpc.org/specification#notification)","requirement_strength":"not specified","issue":"The grammar permits `id: null`, while the specification discourages it and notes that `null` is also used when an error cannot identify a request.","interpretations":["Treat explicit null as equivalent to an absent ID; reject it; or preserve the distinction while discouraging generation."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness treats explicit id: null as a notification and returns HTTP 204 without a response, while this package preserves it as a request and replies with id: null.","selected_behavior":"Explicit `id: null` is a request, not a notification. It receives a response with `id: null`. The library accepts and preserves it but does not generate it by default.","rationale":"Explicit `id: null` is a request, not a notification. It receives a response with `id: null`. The library accepts and preserves it but does not generate it by default.","security_consequences":"Null IDs consume the same bounded request resources as other calls but cannot provide unique correlation, so clients should not generate them. No additional trust is inferred from null.","resource_consequences":"Null IDs consume the same bounded request resources as other calls but cannot provide unique correlation, so clients should not generate them. No additional trust is inferred from null.","compatibility_consequences":"The permitted `null` wire value round-trips and receives a null-ID response. It remains distinct from an absent ID even though both can look identical in error responses.","wire_consequences":"The permitted `null` wire value round-trips and receives a null-ID response. It remains distinct from an absent ID even though both can look identical in error responses.","executable_evidence":["TestRequestDistinguishesNotificationFromNullID","TestIDRoundTripAndEquality"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzIDRoundTrip"],"public_apis":["`ID`, `NullID`, `Request.IsNotification`, dispatcher response shaping"],"documentation":["docs/specification-decisions.md"],"upstream_status":"No separate erratum is known.","reconsider_when":"The base specification removes null IDs or defines them as notifications.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-003: Numeric ID precision and equivalence

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Request Object, note 2](https://www.jsonrpc.org/specification#request_object); RFC 8259 [Numbers](https://www.rfc-editor.org/rfc/rfc8259#section-6) |
| Classification | Omission and defensive interoperability policy |
| Issue | JSON-RPC permits Number IDs but does not define precision, lexical equality, exponent handling, or a maximum representation. |
| Credible interpretations | Compare lexical JSON bytes; decode through binary floating point; or compare exact mathematical values while preserving the original wire token. |
| Known peer behavior | The pinned `creachadair/jrpc2` v1.3.5 harness and this package both preserve `9007199254740993` without binary floating-point loss. The peer exposes `1`, `1.0`, and `1e0` as distinct lexical IDs; this package compares those forms by exact mathematical value while preserving the original wire token. |
| Selected behavior | Preserve the original valid JSON number for echoing and compare numeric IDs by exact decimal value without binary floating-point conversion. Equivalent forms such as `1`, `1.0`, and `1e0` correlate. Canonicalization is bounded and does not expand large exponents. |
| Security and resource consequences | Exact comparison avoids precision-based response substitution. Canonicalization and equality remain bounded without expanding hostile exponents or allocating in proportion to exponent value. |
| Compatibility and wire consequences | Large integers and exponent forms echo without precision loss. Mathematically equal Number IDs correlate despite lexical differences; String IDs remain a distinct wire type. |
| Executable evidence | `TestIDRoundTripAndEquality`, `TestIDNumberCanonicalizationIsBounded`, `TestIDCanonicalizationAllocationsDoNotScaleWithExponentDigits`, `TestClientMatchesEquivalentNumericID` |
| Public surface | `ID.UnmarshalJSON`, `ID.MarshalJSON`, `ID.Equal`, client correlation |
| Upstream record | No precision profile is defined by JSON-RPC 2.0. |
| Reconsider when | A successor specification defines lexical ID equality or numeric bounds. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-003","title":"Numeric ID precision and equivalence","status":"resolved","owner":"`jsonrpc` maintainers","classification":"omission","decision_scope":"defensive","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Request Object, note 2](https://www.jsonrpc.org/specification#request_object); RFC 8259 [Numbers](https://www.rfc-editor.org/rfc/rfc8259#section-6)","requirement_strength":"not specified","issue":"JSON-RPC permits Number IDs but does not define precision, lexical equality, exponent handling, or a maximum representation.","interpretations":["Compare lexical JSON bytes; decode through binary floating point; or compare exact mathematical values while preserving the original wire token."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness and this package both preserve 9007199254740993 without binary floating-point loss. The peer exposes 1, 1.0, and 1e0 as distinct lexical IDs; this package compares those forms by exact mathematical value while preserving the original wire token.","selected_behavior":"Preserve the original valid JSON number for echoing and compare numeric IDs by exact decimal value without binary floating-point conversion. Equivalent forms such as `1`, `1.0`, and `1e0` correlate. Canonicalization is bounded and does not expand large exponents.","rationale":"Preserve the original valid JSON number for echoing and compare numeric IDs by exact decimal value without binary floating-point conversion. Equivalent forms such as `1`, `1.0`, and `1e0` correlate. Canonicalization is bounded and does not expand large exponents.","security_consequences":"Exact comparison avoids precision-based response substitution. Canonicalization and equality remain bounded without expanding hostile exponents or allocating in proportion to exponent value.","resource_consequences":"Exact comparison avoids precision-based response substitution. Canonicalization and equality remain bounded without expanding hostile exponents or allocating in proportion to exponent value.","compatibility_consequences":"Large integers and exponent forms echo without precision loss. Mathematically equal Number IDs correlate despite lexical differences; String IDs remain a distinct wire type.","wire_consequences":"Large integers and exponent forms echo without precision loss. Mathematically equal Number IDs correlate despite lexical differences; String IDs remain a distinct wire type.","executable_evidence":["TestIDRoundTripAndEquality","TestIDNumberCanonicalizationIsBounded","TestIDCanonicalizationAllocationsDoNotScaleWithExponentDigits","TestClientMatchesEquivalentNumericID"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzClientCorrelation"],"public_apis":["`ID.UnmarshalJSON`, `ID.MarshalJSON`, `ID.Equal`, client correlation"],"documentation":["docs/specification-decisions.md"],"upstream_status":"No precision profile is defined by JSON-RPC 2.0.","reconsider_when":"A successor specification defines lexical ID equality or numeric bounds.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

Additional authoritative source: `{"id":"rfc8259-source","version":"RFC 8259","url":"https://www.rfc-editor.org/rfc/rfc8259.txt","specifications":["RFC 8259 JSON","JSON-RPC 2.0"]}`.

</details>

## JSONRPC-DEC-004: Empty batches

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch) |
| Classification | Normative requirement |
| Issue | An empty Array is syntactically valid JSON but not a valid batch and therefore must not be classified as a parse error or an empty response Array. |
| Credible interpretations | Return one `Invalid Request` object; return an array containing that object; or reject it at the transport layer. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 HTTP bridge returns 204 with no body for an empty batch, while this package returns one Invalid Request -32600 response with id null. |
| Selected behavior | Return one `Invalid Request` Response Object with `id: null`, not an Array. |
| Security and resource consequences | Empty input cannot trigger handlers or unbounded batch machinery; it incurs one bounded protocol error. |
| Compatibility and wire consequences | The wire response is one `Invalid Request` object, not an Array. This intentionally differs from peers returning `-32700` or an array-wrapped error. |
| Executable evidence | `TestDispatcherBatchEdgeCases`, `TestSpecificationExamples` |
| Public surface | `Dispatcher.Dispatch`, `HTTPHandler.ServeHTTP` |
| Upstream record | The behavior is explicitly shown in the specification examples. |
| Reconsider when | A successor specification changes the required empty-batch response shape. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-004","title":"Empty batches","status":"resolved","owner":"`jsonrpc` maintainers","classification":"ambiguity","decision_scope":"normative","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch)","requirement_strength":"MUST","issue":"An empty Array is syntactically valid JSON but not a valid batch and therefore must not be classified as a parse error or an empty response Array.","interpretations":["Return one `Invalid Request` object; return an array containing that object; or reject it at the transport layer."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 HTTP bridge returns 204 with no body for an empty batch, while this package returns one Invalid Request -32600 response with id null.","selected_behavior":"Return one `Invalid Request` Response Object with `id: null`, not an Array.","rationale":"Return one `Invalid Request` Response Object with `id: null`, not an Array.","security_consequences":"Empty input cannot trigger handlers or unbounded batch machinery; it incurs one bounded protocol error.","resource_consequences":"Empty input cannot trigger handlers or unbounded batch machinery; it incurs one bounded protocol error.","compatibility_consequences":"The wire response is one `Invalid Request` object, not an Array. This intentionally differs from peers returning `-32700` or an array-wrapped error.","wire_consequences":"The wire response is one `Invalid Request` object, not an Array. This intentionally differs from peers returning `-32700` or an array-wrapped error.","executable_evidence":["TestDispatcherBatchEdgeCases","TestSpecificationExamples"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`Dispatcher.Dispatch`, `HTTPHandler.ServeHTTP`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"The behavior is explicitly shown in the specification examples.","reconsider_when":"A successor specification changes the required empty-batch response shape.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-005: Invalid members inside nonempty batches

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch) and [Examples](https://www.jsonrpc.org/specification#examples) |
| Classification | Normative interpretation |
| Issue | Batch text says a response corresponds to each Request except notifications, while examples also return errors for members that are not Request Objects. |
| Credible interpretations | Omit invalid members because they are not Requests; abort the whole batch; or include one `Invalid Request` response for each invalid member. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 harness returns both the valid result and an error for an invalid member, but emits the -32700 error before the result; this package preserves input order and uses -32600 for the invalid member. |
| Selected behavior | Process each nonempty batch member independently. Every invalid member contributes an `Invalid Request` response with `id: null`; valid notifications contribute no response. |
| Security and resource consequences | Each member is independently bounded and malformed members cannot suppress validation of siblings. Batch limits prevent error amplification. |
| Compatibility and wire consequences | Every invalid member emits a null-ID error while notifications emit nothing. Duplicate null IDs are wire-valid diagnostics but cannot be correlated by ID. |
| Executable evidence | `TestDispatcherBatch`, `TestSpecificationExamples` |
| Public surface | `Dispatcher.Dispatch` |
| Upstream record | The mixed-batch specification example is the governing interoperability fixture. |
| Reconsider when | An erratum defines whole-batch failure or different invalid-member semantics. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-005","title":"Invalid members inside nonempty batches","status":"resolved","owner":"`jsonrpc` maintainers","classification":"ambiguity","decision_scope":"normative","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch) and [Examples](https://www.jsonrpc.org/specification#examples)","requirement_strength":"not specified","issue":"Batch text says a response corresponds to each Request except notifications, while examples also return errors for members that are not Request Objects.","interpretations":["Omit invalid members because they are not Requests; abort the whole batch; or include one `Invalid Request` response for each invalid member."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness returns both the valid result and an error for an invalid member, but emits the -32700 error before the result; this package preserves input order and uses -32600 for the invalid member.","selected_behavior":"Process each nonempty batch member independently. Every invalid member contributes an `Invalid Request` response with `id: null`; valid notifications contribute no response.","rationale":"Process each nonempty batch member independently. Every invalid member contributes an `Invalid Request` response with `id: null`; valid notifications contribute no response.","security_consequences":"Each member is independently bounded and malformed members cannot suppress validation of siblings. Batch limits prevent error amplification.","resource_consequences":"Each member is independently bounded and malformed members cannot suppress validation of siblings. Batch limits prevent error amplification.","compatibility_consequences":"Every invalid member emits a null-ID error while notifications emit nothing. Duplicate null IDs are wire-valid diagnostics but cannot be correlated by ID.","wire_consequences":"Every invalid member emits a null-ID error while notifications emit nothing. Duplicate null IDs are wire-valid diagnostics but cannot be correlated by ID.","executable_evidence":["TestDispatcherBatch","TestSpecificationExamples"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`Dispatcher.Dispatch`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"The mixed-batch specification example is the governing interoperability fixture.","reconsider_when":"An erratum defines whole-batch failure or different invalid-member semantics.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-006: Batch execution and response order

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch) |
| Classification | Optional behavior and compatibility policy |
| Issue | Servers may process members concurrently and return responses in any order. Whether an implementation preserves input order is therefore observable but not portable. |
| Credible interpretations | Concurrent unordered execution; sequential input-order execution; or configurable scheduling. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 harness and this package both emit responses in input order for the observed two-call batch. The specification still permits any response order, so clients cannot rely on this agreement. |
| Selected behavior | The default runs members sequentially. WithBatchConcurrency opts into bounded parallel execution within a batch. Both paths emit replies in input order after omitting notifications. Clients still correlate by ID, never by position. |
| Security and resource consequences | The dispatcher joins at most the configured number of workers per admitted batch. Aggregate reply storage is bounded separately from per-worker encoding. Callbacks own their side effects, synchronization and cancellation behavior. |
| Compatibility and wire consequences | Responses currently appear in input order after notifications are omitted, but order is not a wire guarantee. Clients correlate exclusively by ID and accept any legal order. |
| Executable evidence | `TestDispatcherBatch`, `TestClientBatch`, `TestClientBatchValidation`, `TestBatchConcurrencyBoundAndOrder`, `TestBatchConcurrencyJoinsCanceledNotifications`, `TestBatchConcurrencyResponseBudget` |
| Public surface | `Dispatcher.Dispatch`, `Client.Batch`, `WithBatchConcurrency` |
| Upstream record | The base specification explicitly permits any processing and response order. |
| Reconsider when | A new scheduling policy changes reply order or a successor specification constrains ordering. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-006","title":"Batch execution and response order","status":"resolved","owner":"`jsonrpc` maintainers","classification":"optional behavior","decision_scope":"application-policy","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Batch](https://www.jsonrpc.org/specification#batch)","requirement_strength":"MAY","issue":"Servers may process members concurrently and return responses in any order. Whether an implementation preserves input order is therefore observable but not portable.","interpretations":["Concurrent unordered execution; sequential input-order execution; or configurable scheduling."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness and this package both emit responses in input order for the observed two-call batch. The specification still permits any response order, so clients cannot rely on this agreement.","selected_behavior":"The default runs members sequentially. WithBatchConcurrency opts into bounded parallel execution within a batch. Both paths emit replies in input order after omitting notifications. Clients still correlate by ID, never by position.","rationale":"The default runs members sequentially. WithBatchConcurrency opts into bounded parallel execution within a batch. Both paths emit replies in input order after omitting notifications. Clients still correlate by ID, never by position.","security_consequences":"The dispatcher joins at most the configured number of workers per admitted batch. Aggregate reply storage is bounded separately from per-worker encoding. Callbacks own their side effects, synchronization and cancellation behavior.","resource_consequences":"The dispatcher joins at most the configured number of workers per admitted batch. Aggregate reply storage is bounded separately from per-worker encoding. Callbacks own their side effects, synchronization and cancellation behavior.","compatibility_consequences":"Responses currently appear in input order after notifications are omitted, but order is not a wire guarantee. Clients correlate exclusively by ID and accept any legal order.","wire_consequences":"Responses currently appear in input order after notifications are omitted, but order is not a wire guarantee. Clients correlate exclusively by ID and accept any legal order.","executable_evidence":["TestDispatcherBatch","TestClientBatch","TestClientBatchValidation","TestBatchConcurrencyBoundAndOrder","TestBatchConcurrencyJoinsCanceledNotifications","TestBatchConcurrencyResponseBudget"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzClientBatchCorrelation"],"public_apis":["`Dispatcher.Dispatch`, `Client.Batch`, `WithBatchConcurrency`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"The base specification explicitly permits any processing and response order.","reconsider_when":"A new scheduling policy changes reply order or a successor specification constrains ordering.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-007: Parse error versus invalid request

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Error Object](https://www.jsonrpc.org/specification#error_object), [Request Object](https://www.jsonrpc.org/specification#request_object), and [Batch](https://www.jsonrpc.org/specification#batch) |
| Classification | Normative interpretation |
| Issue | The specification distinguishes invalid JSON from a valid JSON value that is not a valid Request, but does not enumerate every decoder failure. |
| Credible interpretations | Map every decoding failure to Parse Error; or reserve Parse Error for malformed JSON and map envelope/type violations to Invalid Request. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 HTTP bridge returns a non-JSON HTTP 500 for malformed JSON and Parse Error -32700 for a valid scalar. This package returns JSON-RPC Parse Error -32700 and Invalid Request -32600 respectively, both over HTTP 200. |
| Selected behavior | Empty, syntactically malformed, invalid-UTF-8, or trailing JSON is `Parse Error`. A syntactically valid scalar, array member, or object with an invalid JSON-RPC envelope is `Invalid Request`. Parameter decoding after a valid envelope is `Invalid params`. |
| Security and resource consequences | Invalid UTF-8 and malformed syntax are rejected before dispatch, preventing replacement-character and parser differential attacks under bounded scanning. |
| Compatibility and wire consequences | Parse, envelope, and parameter failures have deterministic wire codes: `-32700`, `-32600`, and `-32602`. Peers that collapse decoder failures may differ. |
| Executable evidence | `TestDispatcherProtocolErrors`, `TestProtocolRejectsInvalidUTF8`, `TestDispatcherClassifiesNestedParameterDuplicatesAsInvalidParams`, `FuzzDispatcher` |
| Public surface | `Dispatcher.Dispatch`, `DecodeParams` |
| Upstream record | No exhaustive error-classification table is published beyond the standard error definitions and examples. |
| Reconsider when | An erratum classifies an input currently covered by this policy differently. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-007","title":"Parse error versus invalid request","status":"resolved","owner":"`jsonrpc` maintainers","classification":"ambiguity","decision_scope":"normative","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Error Object](https://www.jsonrpc.org/specification#error_object), [Request Object](https://www.jsonrpc.org/specification#request_object), and [Batch](https://www.jsonrpc.org/specification#batch)","requirement_strength":"not specified","issue":"The specification distinguishes invalid JSON from a valid JSON value that is not a valid Request, but does not enumerate every decoder failure.","interpretations":["Map every decoding failure to Parse Error; or reserve Parse Error for malformed JSON and map envelope/type violations to Invalid Request."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 HTTP bridge returns a non-JSON HTTP 500 for malformed JSON and Parse Error -32700 for a valid scalar. This package returns JSON-RPC Parse Error -32700 and Invalid Request -32600 respectively, both over HTTP 200.","selected_behavior":"Empty, syntactically malformed, invalid-UTF-8, or trailing JSON is `Parse Error`. A syntactically valid scalar, array member, or object with an invalid JSON-RPC envelope is `Invalid Request`. Parameter decoding after a valid envelope is `Invalid params`.","rationale":"Empty, syntactically malformed, invalid-UTF-8, or trailing JSON is `Parse Error`. A syntactically valid scalar, array member, or object with an invalid JSON-RPC envelope is `Invalid Request`. Parameter decoding after a valid envelope is `Invalid params`.","security_consequences":"Invalid UTF-8 and malformed syntax are rejected before dispatch, preventing replacement-character and parser differential attacks under bounded scanning.","resource_consequences":"Invalid UTF-8 and malformed syntax are rejected before dispatch, preventing replacement-character and parser differential attacks under bounded scanning.","compatibility_consequences":"Parse, envelope, and parameter failures have deterministic wire codes: `-32700`, `-32600`, and `-32602`. Peers that collapse decoder failures may differ.","wire_consequences":"Parse, envelope, and parameter failures have deterministic wire codes: `-32700`, `-32600`, and `-32602`. Peers that collapse decoder failures may differ.","executable_evidence":["TestDispatcherProtocolErrors","TestProtocolRejectsInvalidUTF8","TestDispatcherClassifiesNestedParameterDuplicatesAsInvalidParams","FuzzDispatcher"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`Dispatcher.Dispatch`, `DecodeParams`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"No exhaustive error-classification table is published beyond the standard error definitions and examples.","reconsider_when":"An erratum classifies an input currently covered by this policy differently.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## JSONRPC-DEC-008: Duplicate JSON object members

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | RFC 8259 [Objects](https://www.rfc-editor.org/rfc/rfc8259#section-4); JSON-RPC 2.0 request and response object definitions |
| Classification | Defensive interoperability policy |
| Issue | RFC 8259 says object member names SHOULD be unique and documents unpredictable peer behavior, while JSON-RPC does not define duplicate handling. |
| Credible interpretations | First value wins, last value wins, collect duplicates, or reject the ambiguous object. |
| Known peer behavior | The pinned creachadair/jrpc2 v1.3.5 harness accepts a request with duplicate id members and uses the last value, while this package rejects the ambiguous envelope with Invalid Request -32600 and id null. |
| Selected behavior | Reject duplicate members in protocol envelopes and named parameter objects. A duplicate request-envelope member produces `Invalid Request`; nested duplicate named parameters produce `Invalid params`; malformed responses are rejected by the client. |
| Security and resource consequences | Rejecting duplicates prevents member-smuggling and parser differential attacks. Detection is bounded by existing object member and nesting limits. |
| Compatibility and wire consequences | Ambiguous objects never reach last-value-wins decoding. Envelope duplicates map to `Invalid Request`, nested named-parameter duplicates to `Invalid params`, and malformed responses fail client validation. |
| Executable evidence | `TestProtocolDecodersRejectDuplicateMembers`, `TestDispatcherClassifiesNestedParameterDuplicatesAsInvalidParams`, client malformed-response tests |
| Public surface | JSON unmarshaling for `Request`, `Response`, and `Error`; `DecodeParams`; client validation |
| Upstream record | RFC 8259 records the interoperability risk; JSON-RPC has no duplicate-member rule. |
| Reconsider when | A JSON-RPC revision defines duplicate-member behavior or an interoperability profile requires another deterministic policy. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-008","title":"Duplicate JSON object members","status":"resolved","owner":"`jsonrpc` maintainers","classification":"interoperability policy","decision_scope":"defensive","specification":"RFC 8259 JSON","version":"RFC 8259","source_authority":"rfc8259-source","section":"RFC 8259 [Objects](https://www.rfc-editor.org/rfc/rfc8259#section-4); JSON-RPC 2.0 request and response object definitions","requirement_strength":"SHOULD","issue":"RFC 8259 says object member names SHOULD be unique and documents unpredictable peer behavior, while JSON-RPC does not define duplicate handling.","interpretations":["First value wins, last value wins, collect duplicates, or reject the ambiguous object."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 harness accepts a request with duplicate id members and uses the last value, while this package rejects the ambiguous envelope with Invalid Request -32600 and id null.","selected_behavior":"Reject duplicate members in protocol envelopes and named parameter objects. A duplicate request-envelope member produces `Invalid Request`; nested duplicate named parameters produce `Invalid params`; malformed responses are rejected by the client.","rationale":"Reject duplicate members in protocol envelopes and named parameter objects. A duplicate request-envelope member produces `Invalid Request`; nested duplicate named parameters produce `Invalid params`; malformed responses are rejected by the client.","security_consequences":"Rejecting duplicates prevents member-smuggling and parser differential attacks. Detection is bounded by existing object member and nesting limits.","resource_consequences":"Rejecting duplicates prevents member-smuggling and parser differential attacks. Detection is bounded by existing object member and nesting limits.","compatibility_consequences":"Ambiguous objects never reach last-value-wins decoding. Envelope duplicates map to `Invalid Request`, nested named-parameter duplicates to `Invalid params`, and malformed responses fail client validation.","wire_consequences":"Ambiguous objects never reach last-value-wins decoding. Envelope duplicates map to `Invalid Request`, nested named-parameter duplicates to `Invalid params`, and malformed responses fail client validation.","executable_evidence":["TestProtocolDecodersRejectDuplicateMembers","TestDispatcherClassifiesNestedParameterDuplicatesAsInvalidParams"],"fixture_evidence":["testdata/conformance/jsonrpc-2.0-specification.json"],"fuzz_evidence":["FuzzRequestUnmarshal"],"public_apis":["JSON unmarshaling for `Request`, `Response`, and `Error`; `DecodeParams`; client validation"],"documentation":["docs/specification-decisions.md"],"upstream_status":"RFC 8259 records the interoperability risk; JSON-RPC has no duplicate-member rule.","reconsider_when":"A JSON-RPC revision defines duplicate-member behavior or an interoperability profile requires another deterministic policy.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.rfc-editor.org/rfc/rfc8259.txt

Additional authoritative source: `{"id":"jsonrpc-2.0-source","version":"JSON-RPC 2.0","url":"https://www.jsonrpc.org/specification","specifications":["JSON-RPC 2.0","RFC 8259 JSON"]}`.

</details>

## JSONRPC-DEC-009: Notification-only HTTP responses

This is the default binding. `WithHTTPNotificationWriter` can acknowledge
completion with a different HTTP status, not a JSON-RPC response.

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Notification](https://www.jsonrpc.org/specification#notification); HTTP Semantics [204 No Content](https://www.rfc-editor.org/rfc/rfc9110#name-204-no-content) |
| Classification | Transport-specific policy |
| Issue | JSON-RPC requires no Response Object for a notification but does not standardize an HTTP status code or whether an empty HTTP response is sent. |
| Credible interpretations | HTTP 200 with an empty body, HTTP 202, or HTTP 204. |
| Known peer behavior | The pinned `creachadair/jrpc2` v1.3.5 HTTP bridge also returns HTTP 204 with an empty body for notification-only requests. |
| Selected behavior | Return HTTP 204 with an empty body for a valid single notification or notification-only batch. `HTTPTransport` exposes any 204 as a nil payload; higher-level call validation rejects a missing response when a response was required. |
| Security and resource consequences | The handler emits no attacker-controlled response body for notifications and closes the bounded request normally. The client does not misclassify required empty responses as success. |
| Compatibility and wire consequences | Notification-only success uses HTTP 204 with no JSON token such as `null` or `[]`. This transport policy differs from peers using empty HTTP 200 or 202. |
| Executable evidence | `TestHTTPHandlerRequestAndNotification`, `TestHTTPTransportNoContent`, `TestDispatcherBatchEdgeCases` |
| Public surface | `HTTPHandler.ServeHTTP`, `HTTPTransport.RoundTrip` |
| Upstream record | JSON-RPC 2.0 defines no official HTTP binding. |
| Reconsider when | An adopted JSON-RPC HTTP binding standardizes a different notification response. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-009","title":"Notification-only HTTP responses","status":"resolved","owner":"`jsonrpc` maintainers","classification":"omission","decision_scope":"transport-specific","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Notification](https://www.jsonrpc.org/specification#notification); HTTP Semantics [204 No Content](https://www.rfc-editor.org/rfc/rfc9110#name-204-no-content)","requirement_strength":"not specified","issue":"JSON-RPC requires no Response Object for a notification but does not standardize an HTTP status code or whether an empty HTTP response is sent.","interpretations":["HTTP 200 with an empty body, HTTP 202, or HTTP 204."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 HTTP bridge also returns HTTP 204 with an empty body for notification-only requests.","selected_behavior":"Return HTTP 204 with an empty body for a valid single notification or notification-only batch. `HTTPTransport` exposes any 204 as a nil payload; higher-level call validation rejects a missing response when a response was required.","rationale":"Return HTTP 204 with an empty body for a valid single notification or notification-only batch. `HTTPTransport` exposes any 204 as a nil payload; higher-level call validation rejects a missing response when a response was required.","security_consequences":"The handler emits no attacker-controlled response body for notifications and closes the bounded request normally. The client does not misclassify required empty responses as success.","resource_consequences":"The handler emits no attacker-controlled response body for notifications and closes the bounded request normally. The client does not misclassify required empty responses as success.","compatibility_consequences":"Notification-only success uses HTTP 204 with no JSON token such as `null` or `[]`. This transport policy differs from peers using empty HTTP 200 or 202.","wire_consequences":"Notification-only success uses HTTP 204 with no JSON token such as `null` or `[]`. This transport policy differs from peers using empty HTTP 200 or 202.","executable_evidence":["TestHTTPHandlerRequestAndNotification","TestHTTPTransportNoContent","TestDispatcherBatchEdgeCases","TestHTTPAdmissionBoundaries"],"fixture_evidence":["http_test.go","http_admission_test.go"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`HTTPHandler.ServeHTTP`, `HTTPTransport.RoundTrip`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"JSON-RPC 2.0 defines no official HTTP binding.","reconsider_when":"An adopted JSON-RPC HTTP binding standardizes a different notification response.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

Additional authoritative source: `{"id":"rfc9110-source","version":"RFC 9110","url":"https://www.rfc-editor.org/rfc/rfc9110.txt","specifications":["RFC 9110 HTTP Semantics","JSON-RPC 2.0"]}`.

</details>

## JSONRPC-DEC-010: HTTP methods, media types, and status mapping

These defaults apply unless the caller overrides media admission, checks
body closure or supplies a refusal or envelope error writer. An inspector
refusal is an HTTP decision before RPC execution, not a method error. These
options do not change the wire format of dispatched replies.

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0; RFC 9110 [Methods](https://www.rfc-editor.org/rfc/rfc9110#name-methods); RFC 6839 [Structured Syntax Suffixes](https://www.rfc-editor.org/rfc/rfc6839) |
| Classification | Transport-specific and defensive policy |
| Issue | JSON-RPC 2.0 is transport agnostic and does not define HTTP methods, accepted media types, or status codes for protocol errors. |
| Credible interpretations | POST-only or GET/POST; `application/json` only or legacy/vendor JSON types; map JSON-RPC errors to HTTP errors or keep protocol replies at HTTP 200. |
| Known peer behavior | The pinned `creachadair/jrpc2` v1.3.5 HTTP bridge also requires POST and returns HTTP 200 for JSON-RPC errors. It accepts only `application/json`, while this package additionally accepts `application/json-rpc` and any parsed media type ending in `+json`. |
| Selected behavior | Accept POST only. Accept `application/json`, `application/json-rpc`, and any successfully parsed media type ending in `+json`, including parameters. The suffix branch does not restrict the top-level type to `application`. Validly transported JSON-RPC responses, including JSON-RPC errors, use HTTP 200. Notification-only success uses 204. Method, media-type, body-size, and body-read failures use HTTP 405, 415, 413, and 400 respectively. |
| Security and resource consequences | POST-only handling prevents GET-triggered side effects; the media predicate and body bounds reject unsupported media types and oversized input before dispatch. The +json suffix predicate alone does not enforce an application-type allowlist. Transport failures remain distinct from application-controlled error data. |
| Compatibility and wire consequences | JSON-RPC responses, including protocol errors, use HTTP 200; notification-only success uses 204. Vendor `+json` types interoperate, while method, media, size, and read failures use 405, 415, 413, and 400. |
| Executable evidence | `TestHTTPHandlerTransportErrors`, `TestJSONContentTypes`, `TestHTTPHandlerRequestAndNotification`, `TestHTTPTransportRoundTrip` |
| Public surface | `HTTPHandler`, `HTTPTransport`, `IsJSONContentType` |
| Upstream record | JSON-RPC 2.0 publishes no normative HTTP binding. |
| Reconsider when | The project adopts a normative HTTP binding or a security review narrows accepted structured-suffix media types. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-010","title":"HTTP methods, media types, and status mapping","status":"resolved","owner":"`jsonrpc` maintainers","classification":"omission","decision_scope":"transport-specific","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0; RFC 9110 [Methods](https://www.rfc-editor.org/rfc/rfc9110#name-methods); RFC 6839 [Structured Syntax Suffixes](https://www.rfc-editor.org/rfc/rfc6839)","requirement_strength":"not specified","issue":"JSON-RPC 2.0 is transport agnostic and does not define HTTP methods, accepted media types, or status codes for protocol errors.","interpretations":["POST-only or GET/POST; `application/json` only or legacy/vendor JSON types; map JSON-RPC errors to HTTP errors or keep protocol replies at HTTP 200."],"peer_behavior":"The pinned creachadair/jrpc2 v1.3.5 HTTP bridge also requires POST and returns HTTP 200 for JSON-RPC errors. It accepts only application/json, while this package additionally accepts application/json-rpc and any parsed media type ending in +json.","selected_behavior":"Accept POST only. Accept `application/json`, `application/json-rpc`, and any successfully parsed media type ending in `+json`, including parameters. The suffix branch does not restrict the top-level type to `application`. Validly transported JSON-RPC responses, including JSON-RPC errors, use HTTP 200. Notification-only success uses 204. Method, media-type, body-size, and body-read failures use HTTP 405, 415, 413, and 400 respectively.","rationale":"Accept POST only. Accept `application/json`, `application/json-rpc`, and any successfully parsed media type ending in `+json`, including parameters. The suffix branch does not restrict the top-level type to `application`. Validly transported JSON-RPC responses, including JSON-RPC errors, use HTTP 200. Notification-only success uses 204. Method, media-type, body-size, and body-read failures use HTTP 405, 415, 413, and 400 respectively.","security_consequences":"POST-only handling prevents GET-triggered side effects; the media predicate and body bounds reject unsupported media types and oversized input before dispatch. The +json suffix predicate alone does not enforce an application-type allowlist. Transport failures remain distinct from application-controlled error data.","resource_consequences":"POST-only handling prevents GET-triggered side effects; the media predicate and body bounds reject unsupported media types and oversized input before dispatch. The +json suffix predicate alone does not enforce an application-type allowlist. Transport failures remain distinct from application-controlled error data.","compatibility_consequences":"JSON-RPC responses, including protocol errors, use HTTP 200; notification-only success uses 204. Vendor `+json` types interoperate, while method, media, size, and read failures use 405, 415, 413, and 400.","wire_consequences":"JSON-RPC responses, including protocol errors, use HTTP 200; notification-only success uses 204. Vendor `+json` types interoperate, while method, media, size, and read failures use 405, 415, 413, and 400.","executable_evidence":["TestHTTPHandlerTransportErrors","TestJSONContentTypes","TestHTTPHandlerRequestAndNotification","TestHTTPTransportRoundTrip","TestHTTPAdmissionBoundaries","TestHTTPInspectWholeEnvelope","TestHTTPDefaultParseFailure"],"fixture_evidence":["http_test.go","http_admission_test.go"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`HTTPHandler`, `HTTPTransport`, `IsJSONContentType`"],"documentation":["docs/specification-decisions.md"],"upstream_status":"JSON-RPC 2.0 publishes no normative HTTP binding.","reconsider_when":"The project adopts a normative HTTP binding or a security review narrows accepted structured-suffix media types.","differential_evidence":["specification/interoperability.tsv"]}
```

Authority URL: https://www.jsonrpc.org/specification

Additional authoritative source: `{"id":"rfc9110-source","version":"RFC 9110","url":"https://www.rfc-editor.org/rfc/rfc9110.txt","specifications":["RFC 9110 HTTP Semantics","JSON-RPC 2.0"]}`.

Additional authoritative source: `{"id":"rfc6839-source","version":"RFC 6839","url":"https://www.rfc-editor.org/rfc/rfc6839.txt","specifications":["RFC 6839 Structured Syntax Suffixes","JSON-RPC 2.0"]}`.

</details>

## JSONRPC-DEC-011: Bounded response overflow

| Field | Decision |
| --- | --- |
| Status and owner | `resolved`; `jsonrpc` maintainers |
| Source | JSON-RPC 2.0 [Response Object](https://www.jsonrpc.org/specification#response_object) and [Batch](https://www.jsonrpc.org/specification#batch) |
| Classification | Defensive implementation policy |
| Issue | JSON-RPC does not define a response-size limit or the wire result when a complete valid response would exceed a server implementation's limit. |
| Credible interpretations | Allocate the complete response regardless of size; abort the transport; emit a single bounded error object; or preserve batch framing and emit one bounded error member. |
| Known peer behavior | No peer comparison is claimed because the pinned interoperability peer does not expose the same response-limit contract. |
| Selected behavior | A single oversized response becomes `Internal error` with the request ID when that bounded error fits. Aggregate batch overflow becomes a response Array containing one `Internal error` with `id: null`. The dispatcher completes all members even after the aggregate budget is exhausted. |
| Security and resource consequences | The aggregate reply and each member have separate size checks. Each active worker can hold its own encoding. An overflow does not undo side effects. |
| Compatibility and wire consequences | Overflow responses are valid JSON-RPC response shapes, but a null-ID batch error cannot correlate individual results. Clients must treat that outcome as ambiguous and retry only idempotent operations. |
| Executable evidence | `TestDispatcherBoundsEncodedHandlerResults`, `TestDispatcherBoundsBatchResponseBeforeReturningBytes`, `TestBatchConcurrencyDrainsAfterOverflow` |
| Public surface | `Dispatcher.Dispatch`, `Dispatcher.DispatchSingle`, `WithMaxDispatchResponseBytes` |
| Upstream record | JSON-RPC 2.0 defines response and batch shapes but no resource-limit error or maximum encoded size. |
| Reconsider when | A successor specification defines resource-limit errors, or the dispatcher gains a streaming response contract. |

<details>
<summary>Machine-auditable bindings</summary>

```json
{"id":"JSONRPC-DEC-011","title":"Bounded response overflow","status":"resolved","owner":"`jsonrpc` maintainers","classification":"omission","decision_scope":"defensive","specification":"JSON-RPC 2.0","version":"JSON-RPC 2.0","source_authority":"jsonrpc-2.0-source","section":"JSON-RPC 2.0 [Response Object](https://www.jsonrpc.org/specification#response_object) and [Batch](https://www.jsonrpc.org/specification#batch)","requirement_strength":"not specified","issue":"JSON-RPC does not define a response-size limit or the wire result when a complete valid response would exceed a server implementation's limit.","interpretations":["Allocate the complete response regardless of size; abort the transport; emit a single bounded error object; or preserve batch framing and emit one bounded error member."],"peer_behavior":"No peer comparison is claimed because the pinned interoperability peer does not expose the same response-limit contract.","selected_behavior":"A single oversized response becomes Internal error with the request ID when that bounded error fits. Aggregate batch overflow becomes a response Array containing one Internal error with id null. The dispatcher completes all members even after the aggregate budget is exhausted.","rationale":"Preserve valid JSON-RPC response framing while bounding dispatcher-retained and adapter-written bytes.","security_consequences":"The aggregate reply and each member have separate size checks. Each active worker can hold its own encoding. An overflow does not undo side effects.","resource_consequences":"Aggregate reply storage is bounded separately from per-worker encoding. Handler-returned object graphs and custom marshalers remain caller-bounded.","compatibility_consequences":"Overflow responses are valid JSON-RPC response shapes, but a null-ID batch error cannot correlate individual results. Clients must treat that outcome as ambiguous and retry only idempotent operations.","wire_consequences":"Single overflow returns one Response Object; aggregate batch overflow returns a Response Array with one null-ID error member.","executable_evidence":["TestDispatcherBoundsEncodedHandlerResults","TestDispatcherBoundsBatchResponseBeforeReturningBytes","TestBatchConcurrencyDrainsAfterOverflow"],"fixture_evidence":["server_test.go"],"fuzz_evidence":["FuzzDispatcher"],"public_apis":["`Dispatcher.Dispatch`, `Dispatcher.DispatchSingle`, `WithMaxDispatchResponseBytes`"],"documentation":["docs/specification-decisions.md","docs/security.md","docs/threat-model.md"],"upstream_status":"JSON-RPC 2.0 defines response and batch shapes but no resource-limit error or maximum encoded size.","reconsider_when":"A successor specification defines resource-limit errors, or the dispatcher gains a streaming response contract.","differential_evidence":[]}
```

Authority URL: https://www.jsonrpc.org/specification

</details>

## Authority review history

| Reviewed | Authority | Disposition | Decision impact |
| --- | --- | --- | --- |
| 2026-09-03 | RFC 9110 Erratum 9162 | Behavior-neutral. The proposed comma-space spelling concerns combining repeated HTTP field lines. The HTTP handler emits exactly one method through one `Allow` field value, while `Content-Type` is a singleton field; neither path combines repeated list-valued field lines. | `JSONRPC-DEC-009` and `JSONRPC-DEC-010` remain unchanged, including their conformance bindings and HTTP status, method, and media-type policies. The prior monitor digest was `38bd006c96f8963d58573f704c5313a5f81968b90738c03ade0b036ec7bbdf4b`; the reviewed response is now bound by `specification/monitoring.json`. |

## Unresolved decisions

No known material JSON-RPC 2.0 interpretation is unresolved at this revision.
New ambiguities remain unresolved until they receive a stable identifier,
normative analysis, executable evidence, and maintainer disposition here.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
