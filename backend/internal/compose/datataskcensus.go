// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"time"

	"github.com/margince/margince/backend/internal/platform/datatask"
)

// DataTasks is the catalog the worker runs, for the upgrade gates and the
// migrator to read. It is built with no pool, so a step whose writer holds one
// cannot run from it.
func DataTasks() []datatask.Task { return dataTaskCatalog(nil, time.Now) }
