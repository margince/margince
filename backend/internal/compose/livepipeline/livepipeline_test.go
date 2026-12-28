// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package livepipeline

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestStagesPreferTheChosenPipelineThenTheOnlyLiveOne(t *testing.T) {
	chosen, only := openapi_types.UUID(ids.NewV7()), openapi_types.UUID(ids.NewV7())
	for _, tc := range []struct {
		name  string
		frame commonapi.ReportingContext
		want  *openapi_types.UUID
	}{
		{"chosen wins", commonapi.ReportingContext{PipelineId: &chosen, OnlyLivePipeline: &only}, &chosen},
		{"every pipeline reads the only live one", commonapi.ReportingContext{OnlyLivePipeline: &only}, &only},
		{"several live pipelines need a choice", commonapi.ReportingContext{}, nil},
	} {
		got := Stages(tc.frame)
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
