# Compatibility policy

[Documentation index](README.md) · [Repository entry](../README.md)

The project follows [Semantic Versioning](https://semver.org/) for tagged
releases. Protocol behavior is compatibility-sensitive even where a Go type or
function signature does not change.

Resolved choices in the
[specification decision register](specification-decisions.md) are part of this
compatibility policy. Changing one requires protocol review and a changelog
entry even when exported Go signatures are unchanged.

## Stable v1 line

The active source remains `github.com/faustbrian/go-jsonrpc`. The exported
API includes the additive security hardening; there is no
unpublished `/v2` migration line or replacement requirement.

## Stable releases

Beginning with the `v1.0.0` release:

- patch releases fix defects without intentionally changing valid public
  behavior;
- minor releases add backward-compatible APIs and optional behavior;
- major releases may remove or change exported APIs or documented semantics.

The module declares and supports Go 1.27.0 or later. Its authoritative CI uses
the exact Go version in `.go-version` and currently runs on Ubuntu 24.04. The
source is pure Go and has no build tags, cgo, assembly, or OS-specific files;
macOS, Windows, other Linux distributions, and non-runner architectures are
expected to compile but are not part of the published tested-platform claim.
Raising the minimum Go version is documented in the changelog and normally
occurs in a minor release.

## Wire compatibility

The following are treated as public compatibility commitments:

- JSON-RPC version, request, response, notification, and batch semantics;
- standard error codes and messages;
- exact ID type preservation and echoing;
- whether a response is omitted;
- response result/error exclusivity;
- client validation of mismatched, missing, duplicate, or malformed responses;
- rejection of duplicate request, response, and error-envelope members;
- case-sensitive matching of reserved protocol member names;
- rejection of invalid UTF-8 without replacement;
- HTTP methods, accepted media types, status behavior, and default limits;
- dispatcher byte and batch-member limits and their whole-request error shape;
- transport-neutral client response limits and oversized-response errors;
- middleware order and request-context availability;
- exported sentinel identities recognized through `errors.Is`.

A change that causes a previously valid exchange to become invalid, changes an
error classification, or changes an observable wire value is breaking unless
it corrects a documented specification violation. Compliance fixes are called
out prominently and receive migration guidance even when released before a new
major version.

## Deprecation

An exported API is normally deprecated in at least one minor release before
removal in a major release. Deprecation comments name the replacement and
migration path. Security or correctness issues may require faster removal;
those exceptions are documented with their risk.

## Out of contract

Map key order, allocation counts, exact internal error causes and benchmark
timing are implementation details. The default dispatcher executes batches
sequentially. `WithBatchConcurrency` allows overlapping method execution
while preserving input order among replies. Other JSON-RPC implementations
may reply in any order, so clients must always use IDs for correlation.

Choose the next guide in the [documentation index](README.md)
or return to the [repository entry](../README.md) for installation and ownership.
