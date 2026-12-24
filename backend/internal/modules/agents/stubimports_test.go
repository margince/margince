// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"

	importapi "github.com/margince/margince/backend/internal/contracts/import"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// stubImports satisfies the Imports seam for the whole-surface walks. It
// answers a run in the one state a commit accepts, so the conformance walk
// reaches Handle rather than stopping at the state refusal.
type stubImports struct{}

func (stubImports) ProfileSource(context.Context, string, string) (importapi.ImportSourceProfile, error) {
	return importapi.ImportSourceProfile{}, nil
}

func (stubImports) DiscardSource(context.Context, string) error { return nil }

func (stubImports) StageRun(context.Context, importapi.CreateImportRunRequest) (importapi.ImportRun, error) {
	return importapi.ImportRun{Status: awaitingApproval}, nil
}

func (stubImports) ReadRun(context.Context, ids.UUID) (importapi.ImportRun, error) {
	return importapi.ImportRun{Status: awaitingApproval}, nil
}

func (stubImports) ReadReport(context.Context, ids.UUID) (importapi.ImportRun, *importapi.ImportRunReport, error) {
	return importapi.ImportRun{Status: awaitingApproval}, &importapi.ImportRunReport{}, nil
}

func (stubImports) DescribeFormat(context.Context, string) (importapi.ImportFormat, error) {
	return importapi.ImportFormat{}, nil
}

func (stubImports) ProfileFiles(context.Context, []ImportFile) (importapi.ImportSourceProfile, error) {
	return importapi.ImportSourceProfile{}, nil
}

func (stubImports) Commit(context.Context, ids.UUID) (importapi.ImportRun, error) {
	return importapi.ImportRun{Status: "running"}, nil
}
