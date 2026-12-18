package middleware

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"go.uber.org/zap"
)

const (
	maxMultiGroupFailoverAttempts = 8
	maxBufferedFailoverErrorBytes = 64 * 1024
	statusUpstreamOverloaded      = 529
)

// MultiGroupFailoverHandler wraps a gateway http.Handler to provide seamless
// in-request cross-group failover when an API key has multiple configured groups.
//
// Single-group keys, non-POST requests, WebSockets, multipart uploads, non-idempotent
// creation endpoints, and any 2xx/streaming responses pass straight through with zero
// buffering. Only when an eligible multi-group request fails with a retryable
// group/upstream/capacity error before response headers are committed does this
// wrapper replay the request on the next configured group in user order.
func MultiGroupFailoverHandler(next http.Handler) http.Handler {
	if next == nil {
		return http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !eligibleForMultiGroupFailover(r) {
			next.ServeHTTP(w, r)
			return
		}

		state := &service.GroupFailoverState{}
		baseCtx := service.WithGroupFailoverState(r.Context(), state)
		origHeaders := r.Header.Clone()

		attemptReq := r.WithContext(baseCtx)
		var prevFailed *failoverResponseWriter
		for attempt := 0; attempt < maxMultiGroupFailoverAttempts; attempt++ {
			isLastAttempt := attempt == maxMultiGroupFailoverAttempts-1
			aw := newFailoverResponseWriter(w, state, isLastAttempt, prevFailed != nil)
			next.ServeHTTP(aw, attemptReq)

			if aw.committed {
				return
			}
			// If a retry attempt could not even select a next group (e.g. backup
			// group has no available accounts -> 503 NO_AVAILABLE_API_KEY_GROUP),
			// preserve the previous group's real upstream error and Retry-After.
			if prevFailed != nil && state.SelectedGroupID == 0 {
				prevFailed.flushBuffered()
				return
			}
			if !aw.buffered {
				if prevFailed != nil {
					prevFailed.flushBuffered()
				}
				return
			}

			canRetry := !isLastAttempt &&
				r.Context().Err() == nil &&
				state.RetryableFailure &&
				!state.UsageRecorded() &&
				state.SelectedGroupID > 0 &&
				state.HasMoreGroups &&
				(len(state.Body) > 0 || r.ContentLength == 0)

			if !canRetry {
				aw.flushBuffered()
				return
			}

			failedGroupID := state.SelectedGroupID
			failedModel := state.SelectedModel
			prevFailed = aw
			state.Exclude(failedGroupID)
			state.ResetAttempt()

			logger.FromContext(baseCtx).Warn("gateway.multi_group_failover_retry",
				zap.Int64("failed_group_id", failedGroupID),
				zap.String("model", failedModel),
				zap.Int("failed_status", aw.status),
				zap.Int("attempt", attempt+2),
			)

			// Rebuild a fresh request with pristine client headers and the cached decoded body.
			retryReq := r.Clone(baseCtx)
			retryReq.Header = origHeaders.Clone()
			retryReq.Header.Del("Content-Encoding")
			requestmodel.ResetRequestBody(retryReq, state.Body)
			attemptReq = retryReq
		}
	})
}

func eligibleForMultiGroupFailover(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	if r.Method != http.MethodPost {
		return false
	}
	if strings.TrimSpace(r.Header.Get("Upgrade")) != "" {
		return false
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/") {
		return false
	}
	path := r.URL.Path
	for _, prefix := range []string{
		"/api/v1/",
		"/internal/",
		"/setup",
		"/health",
		"/v1/files",
		"/files",
		"/v1/videos",
		"/videos",
		"/v1/images/batches",
		"/images/batches",
		"/v1/live",
		"/backend-api/codex/realtime",
		"/v1beta/cachedContents",
		"/antigravity/v1beta/cachedContents",
		"/contents/generations/tasks",
		"/v1/contents/generations/tasks",
		"/v3/contents/generations/tasks",
		"/api/v3/contents/generations/tasks",
		"/custom-voices",
		"/v1/custom-voices",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") || (strings.HasSuffix(prefix, "/") && strings.HasPrefix(path, prefix)) {
			return false
		}
	}
	if strings.HasSuffix(path, "/async") {
		return false
	}
	return true
}

func isRetryableGroupFailoverStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		statusUpstreamOverloaded:
		return true
	default:
		return false
	}
}

type failoverResponseWriter struct {
	dst             http.ResponseWriter
	state           *service.GroupFailoverState
	disableBuffer   bool
	hasPrevFallback bool
	header          http.Header
	status          int
	buf             bytes.Buffer
	committed       bool
	buffered        bool
}

func newFailoverResponseWriter(dst http.ResponseWriter, state *service.GroupFailoverState, disableBuffer, hasPrevFallback bool) *failoverResponseWriter {
	return &failoverResponseWriter{
		dst:             dst,
		state:           state,
		disableBuffer:   disableBuffer,
		hasPrevFallback: hasPrevFallback,
		header:          make(http.Header),
	}
}

func (w *failoverResponseWriter) Header() http.Header {
	if w.committed {
		return w.dst.Header()
	}
	return w.header
}

func (w *failoverResponseWriter) WriteHeader(code int) {
	if w.committed || w.buffered {
		return
	}
	bufferForRetry := !w.disableBuffer && w.state.ShouldBufferError() && isRetryableGroupFailoverStatus(code)
	// When retrying after an earlier failed group, also hold an early 503
	// before a new group is selected so we can restore the first group's real
	// upstream error/Retry-After if the backup group is unavailable at ingress.
	bufferForSelectionFallback := w.hasPrevFallback && w.state != nil && w.state.SelectedGroupID == 0 && code == http.StatusServiceUnavailable
	if bufferForRetry || bufferForSelectionFallback {
		w.status = code
		w.buffered = true
		return
	}
	w.commit(code)
}

func (w *failoverResponseWriter) Write(p []byte) (int, error) {
	if !w.committed && !w.buffered {
		w.WriteHeader(http.StatusOK)
	}
	if w.committed {
		return w.dst.Write(p)
	}
	if w.buf.Len()+len(p) > maxBufferedFailoverErrorBytes {
		w.flushBuffered()
		return w.dst.Write(p)
	}
	return w.buf.Write(p)
}

// FlushError preserves transport flush errors for FlushGatewayResponse and
// http.ResponseController while keeping buffered retryable errors suppressed
// until failover resolves.
func (w *failoverResponseWriter) FlushError() error {
	if w.buffered && !w.committed {
		return nil
	}
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.dst).Flush()
}

func (w *failoverResponseWriter) Flush() {
	_ = w.FlushError()
}

// Unwrap exposes the underlying ResponseWriter for http.ResponseController
// features such as SetReadDeadline / SetWriteDeadline / EnableFullDuplex.
// ResponseController.Flush checks FlushError() before Unwrap(), so buffered
// error responses are never flushed prematurely.
func (w *failoverResponseWriter) Unwrap() http.ResponseWriter {
	return w.dst
}

func (w *failoverResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.dst.(http.Hijacker); ok {
		w.committed = true
		return h.Hijack()
	}
	return nil, nil, errors.New("http.Hijacker not supported")
}

func (w *failoverResponseWriter) commit(code int) {
	copyResponseHeaders(w.dst.Header(), w.header)
	w.committed = true
	w.status = code
	if w.state != nil {
		// Release retained request payload once streaming/final response commits.
		w.state.Body = nil
	}
	w.dst.WriteHeader(code)
}

func (w *failoverResponseWriter) flushBuffered() {
	if w.committed || !w.buffered {
		return
	}
	copyResponseHeaders(w.dst.Header(), w.header)
	w.committed = true
	if w.state != nil {
		w.state.Body = nil
	}
	w.dst.WriteHeader(w.status)
	if w.buf.Len() > 0 {
		_, _ = w.dst.Write(w.buf.Bytes())
	}
}

func copyResponseHeaders(dst, src http.Header) {
	for k, vals := range src {
		cp := make([]string, len(vals))
		copy(cp, vals)
		dst[k] = cp
	}
}
