// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"context"
	"fmt"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// routedCompleter hands a prepared case the one model call it may make,
// bound to the task under certification. A case names no task and no router:
// it knows the request its site sends, and the harness decides which candidate
// binding answers it.
type routedCompleter struct {
	router *ai.Router
	task   ai.Task
}

// AttachmentMIMEs is what the candidate binding carries for the task, the same
// answer the production lane gives its site.
func (c routedCompleter) AttachmentMIMEs() []string { return c.router.AttachmentMIMEs(c.task) }

func (c routedCompleter) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	resp, _, err := c.router.Complete(ctx, c.task, req)
	if err != nil {
		return model.Response{}, fmt.Errorf("aicert: %s: %w", c.task, err)
	}
	return resp, nil
}
