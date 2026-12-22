// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func coreSchemaOf(t *testing.T) json.RawMessage {
	t.Helper()
	raw, ok := CoreAnswerSchema(TaskCaptureClassify, "deal_topic")
	if !ok {
		t.Fatal("no core schema for capture_classify/deal_topic")
	}
	return raw
}

func TestMergeAnswerSchemaOnlyAddsFields(t *testing.T) {
	got, err := MergeAnswerSchema(coreSchemaOf(t), []byte(dealTopicPatch))
	if err != nil {
		t.Fatal(err)
	}
	var merged struct {
		Properties struct {
			Results struct {
				Items struct {
					Properties map[string]json.RawMessage `json:"properties"`
					Required   []string                   `json:"required"`
				} `json:"items"`
			} `json:"results"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(got, &merged); err != nil {
		t.Fatal(err)
	}
	item := merged.Properties.Results.Items
	for _, field := range []string{"deal_id", "verdict", "confidence", "why"} {
		if _, ok := item.Properties[field]; !ok {
			t.Errorf("merged schema lacks %s", field)
		}
	}
	if strings.Join(item.Required, ",") != "deal_id,verdict,confidence,why" {
		t.Errorf("required = %v", item.Required)
	}
}

func TestMergeAnswerSchemaNarrowsAnEnumButNeverWidensIt(t *testing.T) {
	narrow := `{"properties":{"results":{"items":{"properties":{"verdict":{"enum":["about","unsure"]}}}}}}`
	if _, err := MergeAnswerSchema(coreSchemaOf(t), []byte(narrow)); err != nil {
		t.Fatalf("narrowing refused: %v", err)
	}
	wide := `{"properties":{"results":{"items":{"properties":{"verdict":{"enum":["about","maybe"]}}}}}}`
	if _, err := MergeAnswerSchema(coreSchemaOf(t), []byte(wide)); err == nil {
		t.Fatal("widening accepted")
	}
}
