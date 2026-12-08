// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/homecache"
	"github.com/margince/margince/backend/internal/compose/sendmetrics"
)

// WithAIMetrics sets this role's /metrics AI renderer.
//
// The renderer is ai.WriteProcessMetrics in both binaries, and both wire it
// UNCONDITIONALLY: the counters belong to the process, not to a router, so a
// role that resolved no model path still publishes the (empty) families rather
// than leaving an operator unable to tell "made no calls" from "renders no
// counters". Registering twice is harmless for the same reason — both
// registrations name one process-wide collector.
func WithAIMetrics(write func(io.Writer)) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.aiMetrics = write
	}
}

// writeAIMetrics renders this process's AI counters exactly once.
//
// The nil branch survives for the tests that build a Server without the option;
// no binary leaves it unset, so it is not the "AI-less role" posture the
// fleet-wide sections take.
func (s Server) writeAIMetrics(w io.Writer) {
	if s.aiMetrics != nil {
		s.aiMetrics(w)
	}
}

// writeMetricsSections renders every counter family this role wired, in one
// call, because httpserver.Metrics takes ONE extra renderer and its own comment
// says the parameter list has reached the point where a further section should
// not become another argument.
func (s Server) writeMetricsSections(w io.Writer) {
	s.httpMetrics.Write(w)
	s.writeAIMetrics(w)
	s.writeMCPAppMetrics(w)
	s.writeLicenseMetrics(w)
	s.writeCaptureSection(w)
	s.writeAuthzSection(w)
	s.writeAgentVolumeSection(w)
	s.writeWorklistStageSection(w)
	homecache.WriteMetrics(w)
	s.sendCounts().WriteMetrics(w)
}

// WithOwnSendCounts gives this server its own send families instead of the
// process ones, bound to every request it serves. Two servers in one process,
// as in the integration tests, then count only their own sends.
func WithOwnSendCounts() Option {
	return func(s *Server, _ *pgxpool.Pool) {
		s.ownSendCounts = sendmetrics.NewCollector()
	}
}

// sendCounts is the Collector this server renders on /metrics.
func (s Server) sendCounts() *sendmetrics.Collector {
	if s.ownSendCounts != nil {
		return s.ownSendCounts
	}
	return sendmetrics.For(context.Background())
}

// countingOwnSends binds the server's own send families to each request.
func countingOwnSends(own *sendmetrics.Collector, next http.Handler) http.Handler {
	if own == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(sendmetrics.Bind(r.Context(), own)))
	})
}
