// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"fmt"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/pkg/extension"
)

// RegisterExtensionAITaskOverrides adds the prompt and answer-schema overrides
// the composed units declare in api/ai-task-overrides.yaml to the router. The
// generated composition supplies them. Every role that routes model calls calls
// it once at boot, after RegisterExtensionAITasks and before any surface serves.
//
// A unit may override only a site core marks overridable. Nothing is registered
// when one declaration is refused.
func RegisterExtensionAITaskOverrides(decls []extension.AITaskOverride) error {
	for _, d := range decls {
		if _, err := d.Unit.Namespace(); err != nil {
			return fmt.Errorf("compose: AI override %s/%s: %w", d.Task, d.Site, err)
		}
	}
	return ai.RegisterSiteOverrides(decls)
}
