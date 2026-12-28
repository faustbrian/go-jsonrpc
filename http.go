package jsonrpc

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const defaultMaxRequestBytes int64 = 4 << 20

// HTTPHandlerOption configures an HTTPHandler during construction.
type HTTPHandlerOption func(*HTTPHandler)

// WithMaxRequestBytes changes the four-MiB body limit for positive values;
// non-positive values leave it unchanged. Dispatcher bounds are independent.
func WithMaxRequestBytes(limit int64) HTTPHandlerOption {
	return func(handler *HTTPHandler) {
		if limit > 0 {
			handler.maxRequestBytes = limit
		}
	}
}

// WithHTTPContentType replaces IsJSONContentType with a predicate on the
// raw Content-Type header. A nil predicate leaves the current policy in place.
func WithHTTPContentType(accept func(string) bool) HTTPHandlerOption {
	return func(h *HTTPHandler) {
		if accept != nil {
			h.configure().accept = accept
		}
	}
}

// WithHTTPBodyCloseCheck closes the bounded body before inspection or dispatch.
// A close failure then rejects the request with HTTP 400. Read failures take
// precedence. By default ServeHTTP defers Close and ignores its error.
func WithHTTPBodyCloseCheck() HTTPHandlerOption {
	return func(h *HTTPHandler) { h.configure().checkClose = true }
}

// WithHTTPInspector runs inspect once per parsed message before any dispatch
// hooks, middleware or methods. Return nil to admit the envelope or a handler
// that writes the refusal instead of dispatching it. Do not dispatch the
// envelope yourself. Use Envelope.Requests to check every valid member,
// including notifications. The last non-nil inspector replaces earlier ones.
func WithHTTPInspector(inspect func(context.Context, Envelope) http.HandlerFunc) HTTPHandlerOption {
	return func(h *HTTPHandler) {
		if inspect != nil {
			h.configure().inspect = inspect
		}
	}
}

// WithHTTPEnvelopeErrorWriter replaces the protocol reply and dispatcher
// hooks for ParseEnvelope failures. It does not intercept invalid individual
// batch members, transport failures or method errors. Do not expose the
// fault's private cause. A nil writer is ignored.
func WithHTTPEnvelopeErrorWriter(write func(http.ResponseWriter, *http.Request, *Error)) HTTPHandlerOption {
	return func(h *HTTPHandler) {
		if write != nil {
			h.configure().writeFault = write
		}
	}
}

// WithHTTPNotificationWriter replaces the empty 204 after dispatch produces
// no replies. It receives no method results. A nil writer is ignored.
func WithHTTPNotificationWriter(write http.HandlerFunc) HTTPHandlerOption {
	return func(h *HTTPHandler) {
		if write != nil {
			h.configure().writeNotification = write
		}
	}
}

// HTTPHandler adapts a Dispatcher to net/http with strict POST, content-type,
// and request-body handling. Construct it with NewHTTPHandler; the zero value
// is not usable. It borrows the dispatcher and owns no listener or server shutdown.
type HTTPHandler struct {
	dispatcher      *Dispatcher
	maxRequestBytes int64
	policy          *httpPolicy
}

// HTTPHandler values have always been comparable. Keep callbacks behind
// a pointer and copy the policy when configuring a copy of the handler.
type httpPolicy struct {
	accept            func(string) bool
	checkClose        bool
	inspect           func(context.Context, Envelope) http.HandlerFunc
	writeFault        func(http.ResponseWriter, *http.Request, *Error)
	writeNotification http.HandlerFunc
}

func (h *HTTPHandler) settings() httpPolicy {
	if h.policy != nil {
		return *h.policy
	}
	return httpPolicy{accept: IsJSONContentType}
}

func (h *HTTPHandler) configure() *httpPolicy {
	policy := h.settings()
	h.policy = &policy
	return h.policy
}

// NewHTTPHandler constructs an HTTP handler. A nil dispatcher is replaced by
// an empty dispatcher, and nil options are ignored.
func NewHTTPHandler(dispatcher *Dispatcher, options ...HTTPHandlerOption) *HTTPHandler {
	if dispatcher == nil {
		dispatcher = NewDispatcher(nil)
	}
	handler := &HTTPHandler{
		dispatcher:      dispatcher,
		maxRequestBytes: defaultMaxRequestBytes,
	}
	for _, option := range options {
		if option != nil {
			option(handler)
		}
	}
	return handler
}

// ServeHTTP admits POST with an accepted JSON content type, then closes its
// bounded request body on every read/dispatch path. Earlier method/media rejection
// leaves body ownership to net/http or a direct caller. JSON-RPC replies use 200;
// valid notification-only calls use empty 204. Method, media, size and read failures
// use 405, 415, 413 and 400 (JSONRPC-DEC-009/010). Authentication, server deadlines
// and callback concurrency remain caller-owned. Options may replace these
// defaults. Callbacks run synchronously, may overlap across HTTP requests and
// own their deadlines, error handling and output limits. Panics propagate to
// the HTTP server. Writers borrow the request with its body already consumed
// and must finish writing before returning. Write errors are not returned.
func (h *HTTPHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	policy := h.settings()
	if !policy.accept(request.Header.Get("Content-Type")) {
		http.Error(writer, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	bodyClosed := false
	defer func() {
		if !bodyClosed {
			_ = request.Body.Close()
		}
	}()
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, h.maxRequestBytes))
	if policy.checkClose {
		bodyClosed = true
		closeErr := request.Body.Close()
		if err == nil && closeErr != nil {
			http.Error(writer, "could not close request body", http.StatusBadRequest)
			return
		}
	}
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			http.Error(writer, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(writer, "could not read request body", http.StatusBadRequest)
		return
	}
	ctx := request.Context()
	envelope, fault := h.dispatcher.ParseEnvelope(body)
	if fault != nil {
		if policy.writeFault != nil {
			policy.writeFault(writer, request, fault)
			return
		}
		response, _ := h.dispatcher.failure(ctx, fault)
		writeHTTPReply(writer, response)
		return
	}
	if policy.inspect != nil {
		if refuse := policy.inspect(ctx, envelope); refuse != nil {
			refuse(writer, request)
			return
		}
		envelope = envelope.clone()
	}
	response, hasReply := h.dispatcher.dispatch(ctx, envelope)
	if !hasReply {
		if policy.writeNotification != nil {
			policy.writeNotification(writer, request)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	writeHTTPReply(writer, response)
}

func writeHTTPReply(writer http.ResponseWriter, response []byte) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(response)
}

// IsJSONContentType reports whether value is application/json,
// application/json-rpc, or any successfully parsed media type ending in +json.
// Parameters are accepted; the suffix branch does not restrict the top-level
// type to application. JSONRPC-DEC-010 records the current binding policy.
func IsJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	return mediaType == "application/json" ||
		mediaType == "application/json-rpc" ||
		strings.HasSuffix(mediaType, "+json")
}
