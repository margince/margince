// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/pkg/extension"
)

// The build checks a unit's answer-schema patch against the stored core shape of
// the site. This holds that shape equal to the schema the site really sends.
func TestTheDealTopicCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	stored, ok := ai.CoreAnswerSchema(ai.TaskCaptureClassify, dealTopicSite)
	if !ok {
		t.Fatal("no stored core schema for the deal topic site")
	}
	var want, got any
	// No requested ids leaves deal_id an open string, which is how the snapshot holds it.
	if err := json.Unmarshal(dealTopicSchema(nil), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(stored, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("siteschemas/capture_classify.deal_topic.json is out of date:\nsent   %s\nstored %s", dealTopicSchema(nil), stored)
	}
}

// A memo recorded under the core prompt must ask again once an override is in force.
func TestTheDealTopicDigestFollowsTheOverrideInForce(t *testing.T) {
	t.Cleanup(ai.ResetSiteOverrides)
	ai.ResetSiteOverrides()
	core, err := dealTopicDigest(dealTopicInput{})
	if err != nil {
		t.Fatal(err)
	}
	err = ai.RegisterSiteOverrides([]extension.AITaskOverride{{
		Unit: "acme", Task: "capture_classify", Site: dealTopicSite,
		Mode: extension.OverrideModeAppend, System: "Deals carry a project code.", Reason: "our deals carry a project code",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if with, _ := dealTopicDigest(dealTopicInput{}); with == core {
		t.Fatal("the digest ignores the override, so mails checked before it would not ask again")
	}
}
