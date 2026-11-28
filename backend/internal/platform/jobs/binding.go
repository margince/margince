// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"context"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// BindWorkspace admits one job: it refuses while the installation has no live
// company, and may return a context for the job to run under. It receives the
// job row so a kind that owes work to data an earlier company stored, where no
// company is live, can opt out.
type BindWorkspace func(ctx context.Context, job *rivertype.JobRow) (context.Context, error)

// WorkerBindingPlugin is the River worker middleware that runs the binding.
type WorkerBindingPlugin struct {
	river.MiddlewareDefaults
	bind BindWorkspace
}

// Work binds the job's context, or fails the job without running it.
func (w *WorkerBindingPlugin) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	bound, err := w.bind(ctx, job)
	if err != nil {
		return FaultContext(ctx, err)
	}
	return doInner(bound)
}

// WorkerBinding is the River plugin that runs the binding. A test that works a
// job through River's test worker installs it the same way.
func WorkerBinding(bind BindWorkspace) *WorkerBindingPlugin {
	return &WorkerBindingPlugin{bind: bind}
}
