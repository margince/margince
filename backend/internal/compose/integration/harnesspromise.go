// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import "github.com/margince/margince/backend/internal/compose/integration/recordfixture"

// PromiseThread keeps the same thread identity across store and application tests.
type PromiseThread = recordfixture.PromiseThread
