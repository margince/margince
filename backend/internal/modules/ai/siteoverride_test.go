// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/pkg/extension"
)

const dealTopicPatch = `{"properties":{"results":{"items":{"properties":{"why":{"anyOf":[{"type":"string"},{"type":"null"}]}},"required":["why"]}}}}`

func dealTopicOverride(mode, system, schema string) extension.AITaskOverride {
	return extension.AITaskOverride{
		Unit: "acme", Task: string(TaskCaptureClassify), Site: "deal_topic",
		Mode: mode, System: system, AnswerSchema: schema, Reason: "our deals are named by project code",
	}
}

func TestCheckSiteOverrideRefusesWhatCoreDoesNotAllow(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(*extension.AITaskOverride)
		want   string
	}{
		"an unknown task":        {func(o *extension.AITaskOverride) { o.Task = "nope" }, "not a core AI task"},
		"an unknown site":        {func(o *extension.AITaskOverride) { o.Site = "nope" }, "has no site"},
		"a site not overridable": {func(o *extension.AITaskOverride) { o.Task, o.Site = "owed_verdict", "owed" }, "not overridable"},
		"no reason":              {func(o *extension.AITaskOverride) { o.Reason = "short" }, "reason must be"},
		"an unknown mode":        {func(o *extension.AITaskOverride) { o.Mode = "merge" }, "mode must be"},
		"replace without a text": {func(o *extension.AITaskOverride) { o.Mode, o.System = "replace", "" }, "needs a system text"},
		"a schema widening a enum": {func(o *extension.AITaskOverride) {
			o.AnswerSchema = `{"properties":{"results":{"items":{"properties":{"verdict":{"enum":["about","maybe"]}}}}}}`
		}, "cannot widen"},
		"an enum that is no list": {func(o *extension.AITaskOverride) {
			o.AnswerSchema = `{"properties":{"results":{"items":{"properties":{"verdict":{"enum":"about"}}}}}}`
		}, "enum must be a list"},
		"a property that is no schema": {func(o *extension.AITaskOverride) {
			o.AnswerSchema = `{"properties":{"results":{"items":{"properties":{"why":7}}}}}`
		}, "must be a schema object"},
		"a changed type": {func(o *extension.AITaskOverride) { o.AnswerSchema = `{"properties":{"results":{"type":"object"}}}` }, "may not change"},
		"a newly required old field": {func(o *extension.AITaskOverride) {
			o.AnswerSchema = `{"properties":{"results":{"items":{"required":["verdict"]}}}}`
		}, "only a field the override adds"},
	} {
		t.Run(name, func(t *testing.T) {
			o := dealTopicOverride("append", "Deals are named by project code.", "")
			tc.mutate(&o)
			err := CheckSiteOverride(o)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
	if err := CheckSiteOverride(dealTopicOverride("append", "Deals are named by project code.", dealTopicPatch)); err != nil {
		t.Fatalf("a well-formed override was refused: %v", err)
	}
}

func TestRegisterSiteOverridesRefusesTwoUnitsOnOneSite(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	a, b := dealTopicOverride("append", "x", ""), dealTopicOverride("append", "y", "")
	b.Unit = "other"
	if err := RegisterSiteOverrides([]extension.AITaskOverride{a, b}); err == nil || !strings.Contains(err.Error(), "both") {
		t.Fatalf("err = %v, want a refusal naming both units", err)
	}
	if len(SiteOverrides()) != 0 {
		t.Fatal("a refused set registered something")
	}
}

func TestWithSiteOverrideChangesOnlyTheSystemTextAndSchema(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	core := model.Request{
		Site: "deal_topic", System: "core system", ResponseSchema: coreSchemaOf(t),
		Messages: []model.Message{{Role: "user", Content: "the mail"}},
	}
	for mode, want := range map[string]string{
		"append": "core system\n\nOURS", "prepend": "OURS\n\ncore system", "replace": "OURS",
	} {
		ResetSiteOverrides()
		if err := RegisterSiteOverrides([]extension.AITaskOverride{dealTopicOverride(mode, "OURS", dealTopicPatch)}); err != nil {
			t.Fatal(err)
		}
		got := withSiteOverride(core, TaskCaptureClassify, discardLog())
		if got.System != want {
			t.Errorf("%s: System = %q, want %q", mode, got.System, want)
		}
		if got.Messages[0].Content != "the mail" {
			t.Errorf("%s: the user message changed", mode)
		}
		if !bytes.Contains(got.ResponseSchema, []byte(`"why"`)) || !bytes.Contains(got.ResponseSchema, []byte(`"verdict"`)) {
			t.Errorf("%s: schema = %s, want core fields plus why", mode, got.ResponseSchema)
		}
	}
	other := core
	other.Site = "classify"
	if got := withSiteOverride(other, TaskCaptureClassify, discardLog()); got.System != "core system" {
		t.Errorf("another site was overridden: %q", got.System)
	}
}

func TestWithSiteOverrideKeepsTheCoreRequestWhenTheSchemaWillNotMerge(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	if err := RegisterSiteOverrides([]extension.AITaskOverride{dealTopicOverride("replace", "OURS", dealTopicPatch)}); err != nil {
		t.Fatal(err)
	}
	// A request whose schema is not the one the build checked against.
	req := model.Request{Site: "deal_topic", System: "core system", ResponseSchema: []byte(`{"type":"object"}`)}
	if got := withSiteOverride(req, TaskCaptureClassify, discardLog()); got.System != "core system" {
		t.Fatalf("System = %q, want the core text when the override cannot be applied", got.System)
	}
}

// An override reaches the provider body through the router.
func TestTheRouterSendsTheOverriddenSystemText(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	if err := RegisterSiteOverrides([]extension.AITaskOverride{dealTopicOverride("append", "OURS-MARKER", "")}); err != nil {
		t.Fatal(err)
	}
	r, bodies := siteThinkingRouter(t, "")
	req := structuredAsk(nil)
	req.System, req.Site = "CORE-MARKER", "deal_topic"
	if _, _, err := r.Complete(wsContext(t), TaskCaptureClassify, req); err != nil {
		t.Fatal(err)
	}
	body := (*bodies)[0]
	if !bytes.Contains(body, []byte("CORE-MARKER")) || !bytes.Contains(body, []byte("OURS-MARKER")) {
		t.Fatalf("provider body lacks the core or the unit text: %s", body)
	}
}

func TestAReplaceKeepsTheCoreBoundarySentenceAndTheHashFollowsTheOverride(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	fence := promptfence.New()
	core := model.Request{Site: "deal_topic", System: "intro. " + fence.Rule("message") + " tail"}
	ResetSiteOverrides()
	if SiteOverrideHash(TaskCaptureClassify, "deal_topic") != "" {
		t.Fatal("a hash without an override")
	}
	if err := RegisterSiteOverrides([]extension.AITaskOverride{dealTopicOverride("replace", "OURS", "")}); err != nil {
		t.Fatal(err)
	}
	got := withSiteOverride(core, TaskCaptureClassify, discardLog())
	if !strings.HasPrefix(got.System, "OURS\n\n") || !strings.Contains(got.System, fence.Rule("message")) {
		t.Fatalf("System = %q, want OURS then the core boundary sentence", got.System)
	}
	if _, ok := promptfence.MarkerIn(got.System); !ok {
		t.Fatal("the replaced prompt no longer declares its fence")
	}
	if SiteOverrideHash(TaskCaptureClassify, "deal_topic") == "" {
		t.Fatal("no hash for a registered override")
	}
}

func TestAnOverrideCannotPoseAsTheCoreFence(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	fence, other := promptfence.New(), promptfence.New()
	core := model.Request{Site: "deal_topic", System: "intro. " + fence.Rule("message")}
	ResetSiteOverrides()
	text := "Example boundary: " + other.Open() + "data" + other.Close()
	for _, mode := range []string{"prepend", "replace"} {
		ResetSiteOverrides()
		if err := RegisterSiteOverrides([]extension.AITaskOverride{dealTopicOverride(mode, text, "")}); err != nil {
			t.Fatal(err)
		}
		got := withSiteOverride(core, TaskCaptureClassify, discardLog())
		marker, ok := promptfence.MarkerIn(got.System)
		want, _ := promptfence.MarkerIn(core.System)
		if !ok || marker != want {
			t.Fatalf("%s: the fence read from the sent text is %q, want the core's %q", mode, marker, want)
		}
	}
}

func TestAttemptTraceRecordsTheOverrideInForce(t *testing.T) {
	t.Cleanup(ResetSiteOverrides)
	o := dealTopicOverride("append", "OURS", "")
	if err := RegisterSiteOverrides([]extension.AITaskOverride{o}); err != nil {
		t.Fatal(err)
	}
	got := newAttemptTrace(context.Background(), TaskCaptureClassify, "", model.Request{Site: "deal_topic"}).Override
	want := &SiteOverrideInfo{Unit: "acme", Hash: o.ContentHash(), Reason: o.Reason}
	if got == nil || *got != *want {
		t.Fatalf("override = %+v, want %+v", got, want)
	}
	if other := newAttemptTrace(context.Background(), TaskCaptureClassify, "", model.Request{Site: "other"}).Override; other != nil {
		t.Fatalf("a site with no override recorded %+v", other)
	}
	var none *SiteOverrideInfo
	if none.unit() != "" || none.hash() != "" || none.reason() != "" {
		t.Fatal("no override must bind as empty text")
	}
}
