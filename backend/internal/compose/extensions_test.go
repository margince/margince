// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/compliancedocs"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
	"github.com/margince/margince/backend/internal/shared/ports/messagingrules"
	"github.com/margince/margince/backend/internal/shared/ports/subjectrightsrules"
	"github.com/margince/margince/backend/pkg/extension"
	"github.com/margince/margince/backend/pkg/extension/privacy"
)

// The registries a unit applies to are process-wide and keep a code for the
// test binary's lifetime. A test whose unit applies takes unheldCode. A test
// whose unit is refused keeps a fixed z* code and finds it unregistered.
type fakePack struct {
	code    jurisdiction.Code
	classes []jurisdiction.RetentionClass
}

func (p fakePack) Code() jurisdiction.Code { return p.code }

func (p fakePack) Retention() jurisdiction.Retention {
	if p.classes == nil {
		return nil
	}
	return fakeRetention{classes: p.classes}
}

type fakeRetention struct{ classes []jurisdiction.RetentionClass }

func (r fakeRetention) Classes() []jurisdiction.RetentionClass { return r.classes }

// composable fills the fields the boot requires of EVERY unit but which most
// tests here are not about — a name is the subject of one test, a description
// of none. It leaves whatever the caller set: a fixture testing the refusal of
// an empty name or version passes its own and gets it back unchanged.
//
// Without it each of these tests would restate a sentence it does not care
// about, and the next required field would mean editing all of them again.
func composable(e extension.Extension) extension.Extension {
	if e.Version == "" {
		e.Version = "0.0.1"
	}
	if e.Description == "" {
		e.Description = "A unit composed by a test."
	}
	return e
}

// composableAll applies composable to a whole composed set.
func composableAll(exts []extension.Extension) []extension.Extension {
	out := make([]extension.Extension, 0, len(exts))
	for _, e := range exts {
		out = append(out, composable(e))
	}
	return out
}

// unheldCode answers a jurisdiction code that no registry in this process holds.
// The registries have no deregister, and preflight refuses a code one holds. So
// a test that applies a unit takes a new code on every run (-count).
func unheldCode(t *testing.T) jurisdiction.Code {
	t.Helper()
	for first := byte('a'); first <= 'z'; first++ {
		for second := byte('a'); second <= 'z'; second++ {
			code := jurisdiction.Code([]byte{first, second})
			_, pack := jurisdiction.For(code)
			_, messages := messagingrules.For(code)
			_, rights := subjectrightsrules.For(code)
			if !pack && !messages && !rights && len(compliancedocs.For(code)) == 0 {
				return code
			}
		}
	}
	t.Fatal("every two-letter jurisdiction code is already registered in this process")
	return ""
}

func TestRegisterExtensionsAppliesDeclaredCapabilities(t *testing.T) {
	code := unheldCode(t)
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:          "reg-ok",
		Version:       "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{code: code}},
	}}), nil, nil)
	if err != nil {
		t.Fatalf("RegisterExtensions: %v", err)
	}
	if _, ok := jurisdiction.For(code); !ok {
		t.Fatal("the declared pack did not reach the jurisdiction registry")
	}
}

// TestRegisterExtensionsAppliesDeclaredMessagingRules is the messaging half of
// the test above, and it was missing.
//
// The capability census holds that some live unit DECLARES Messaging. Nothing
// held that a declared rule set reaches the registry the authorization engine
// asks. Those are different failures and only the second one is silent: with
// the wiring gone the unit is still reported as composed while its policy is
// absent, and every consent test goes on passing because each registers rules
// of its own.
//
// This holds the MECHANISM on a synthetic unit. That the SHIPPED packs reach it
// is a different question and a different corpus, held by
// TestEveryDeclaredMessagingRuleSetIsRegistered (backend/gates/messagingpackreach_test.go)
// — a test supplying its own unit cannot see an apply loop that skips somebody
// else's.
func TestRegisterExtensionsAppliesDeclaredMessagingRules(t *testing.T) {
	const replyWindow = 9 * 24 * time.Hour
	code := unheldCode(t)
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:          "msg-ok",
		Version:       "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{code: code}},
		Messaging: []messagingrules.Rules{{
			Jurisdiction: code,
			Version:      1,
			ReplyWindow:  replyWindow,
		}},
	}}), nil, nil)
	if err != nil {
		t.Fatalf("RegisterExtensions: %v", err)
	}
	landed, ok := messagingrules.For(code)
	if !ok {
		t.Fatal("the declared rule set did not reach the messaging registry — the unit is still " +
			"reported as composed in, while the engine resolves its country to no rules at all")
	}
	// The CONTENT, not merely a row under that code. A registry entry carrying
	// somebody else's windows answers the engine as confidently as the right
	// one, and asking only whether the code is present cannot tell them apart.
	if landed.ReplyWindow != replyWindow {
		t.Errorf("the registered reply window is %v, want the declared %v", landed.ReplyWindow, replyWindow)
	}
}

// TestNoMessagingRulesApplyWhenTheSetIsInvalid is the other half: a rejected
// composition must leave the registry untouched.
//
// The registry is process-wide and has no deregister, so a rule set applied by
// a boot that then aborted would still be answering for that jurisdiction in
// whatever came next.
//
// The set is refused by an UNDECLARED JOB, which is deliberate.
// buildExtensionJobs is the last of the five fallible steps that run before
// anything applies, so a refusal there holds the whole validate-then-apply
// window. A refusal from the first step would say nothing about the other four:
// TestRegisterExtensionsRejectsAnInvalidUnitName beside it asserts the error and
// nothing about the registry, which is the shape this must not take.
func TestNoMessagingRulesApplyWhenTheSetIsInvalid(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:          "undeclared-job-msg",
		Version:       "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{code: "zp"}},
		Messaging:     []messagingrules.Rules{{Jurisdiction: "zp", Version: 1}},
		Jobs:          []extension.Job{{Name: "refresh", Handle: noopTick}},
	}}), nil, nil)
	// The MESSAGE, not merely an error. Asked as "did it fail", this would pass
	// on a refusal from any of the five steps — including one that fired before
	// the loop this is about, which would make the assertion below true for a
	// reason that says nothing about the window.
	if err == nil || !strings.Contains(err.Error(), "no kind in its api/jobs.yaml fragment declares it") {
		t.Fatalf("err = %v, want the undeclared-job rejection from buildExtensionJobs", err)
	}
	if _, ok := messagingrules.For("zp"); ok {
		t.Fatal("the unit's rules landed although the composed set failed validation")
	}
}

func TestRegisterExtensionsRejectsAnInvalidUnitName(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{Name: "Bad_Name"}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not a valid unit name") {
		t.Fatalf("err = %v, want the unit-name rejection", err)
	}
}

func TestRegisterExtensionsRejectsAPrivacyTableOutsideTheUnitsNamespace(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{Name: "demo", Version: "0.0.1", Privacy: []privacy.Table{{Name: "ext_other_note"}}}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "ext_other_note") {
		t.Fatalf("err = %v, want the namespace refusal", err)
	}
}

func TestRegisterExtensionsRejectsADuplicateUnit(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{
		{Name: "twice", Version: "0.0.1"},
		{Name: "twice", Version: "0.0.2"},
	}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "composed twice") {
		t.Fatalf("err = %v, want the duplicate-unit rejection", err)
	}
}

func TestRegisterExtensionsRejectsAMissingVersion(t *testing.T) {
	// NOT through composable: the empty version is this test's subject, and a
	// helper that filled it would assert the refusal of a unit that has one.
	_, err := RegisterExtensions([]extension.Extension{
		{Name: "unversioned", Description: "A unit composed by a test."},
	}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "version is empty") {
		t.Fatalf("err = %v, want the missing-version rejection", err)
	}
}

func TestRegisterExtensionsPreflightsDuplicateJurisdictions(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{
		{Name: "first", Version: "0.0.1", Jurisdictions: []jurisdiction.Pack{fakePack{code: "zv"}}},
		{Name: "second", Version: "0.0.1", Jurisdictions: []jurisdiction.Pack{fakePack{code: "zv"}}},
	}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), `both declare jurisdiction "zv"`) {
		t.Fatalf("err = %v, want the duplicate-jurisdiction rejection", err)
	}
	if _, ok := jurisdiction.For("zv"); ok {
		t.Fatal("a duplicate-declared pack landed although the set was rejected")
	}
}

func TestRegisterExtensionsRejectsABadNeed(t *testing.T) {
	good := extension.Need{Capability: extension.CapabilityModels, Reason: "Summarises a thread."}
	for name, needs := range map[string][]extension.Need{
		"unknown capability": {{Capability: "vault", Reason: "Reads tokens."}},
		"empty reason":       {{Capability: extension.CapabilityModels}},
		"declared twice":     {good, good},
	} {
		_, err := RegisterExtensions(composableAll([]extension.Extension{{Name: "needy", Version: "0.0.1", Needs: needs}}), nil, nil)
		if err == nil || !strings.Contains(err.Error(), `extension "needy"`) {
			t.Errorf("%s: err = %v, want the boot to refuse the unit", name, err)
		}
	}
}

// TestRegisterExtensionsRejectsAnUnknownRetentionClass: the class set is
// closed (vocabulary registration is deferred, ADR-0120 §13) — a typo'd
// or invented class would be a statutory floor that looks registered
// while no engine ever consults it, so the boot refuses it.
func TestRegisterExtensionsRejectsAnUnknownRetentionClass(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "typo-floor",
		Version: "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{
			code:    "zu",
			classes: []jurisdiction.RetentionClass{{Name: "comercial_correspondence", Keep: jurisdiction.Period{Years: 6}}},
		}},
	}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not in the closed class set") {
		t.Fatalf("err = %v, want the closed-set rejection", err)
	}
	if _, ok := jurisdiction.For("zu"); ok {
		t.Fatal("the pack landed although its retention class failed validation")
	}
}

// TestRegisterExtensionsRejectsANegativePeriod: a negative floor would
// anchor its cutoff in the future and silently shrink statutory
// protection — the boot refuses the set.
func TestRegisterExtensionsRejectsANegativePeriod(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "future-floor",
		Version: "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{
			code:    "zt",
			classes: []jurisdiction.RetentionClass{{Name: jurisdiction.CommercialCorrespondence, Keep: jurisdiction.Period{Years: -6}}},
		}},
	}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "negative component") {
		t.Fatalf("err = %v, want the negative-component rejection", err)
	}
	if _, ok := jurisdiction.For("zt"); ok {
		t.Fatal("the pack landed although its floor failed validation")
	}
}

// TestRegisterExtensionsRejectsAnUnknownAnchor: anchors are a closed
// set — an invented anchor would be a floor whose start the engine
// silently misreads.
func TestRegisterExtensionsRejectsAnUnknownAnchor(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "odd-anchor",
		Version: "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{
			code:    "zs",
			classes: []jurisdiction.RetentionClass{{Name: jurisdiction.CommercialCorrespondence, Keep: jurisdiction.Period{Years: 6}, Anchor: "fiscal_year_end"}},
		}},
	}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "closed anchor set") {
		t.Fatalf("err = %v, want the closed-anchor rejection", err)
	}
	if _, ok := jurisdiction.For("zs"); ok {
		t.Fatal("the pack landed although its anchor failed validation")
	}
}

// TestRegisterExtensionsRejectsADuplicateRetentionClass: one class, one
// floor — a pack declaring the same class twice with different
// Keep/Anchor values would leave the engine picking one silently.
func TestRegisterExtensionsRejectsADuplicateRetentionClass(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "double-floor",
		Version: "0.0.1",
		Jurisdictions: []jurisdiction.Pack{fakePack{
			code: "zr",
			classes: []jurisdiction.RetentionClass{
				{Name: jurisdiction.CommercialCorrespondence, Keep: jurisdiction.Period{Years: 6}},
				{Name: jurisdiction.CommercialCorrespondence, Keep: jurisdiction.Period{Years: 8}, Anchor: jurisdiction.AnchorCalendarYearEnd},
			},
		}},
	}}), nil, nil)
	if err == nil || !strings.Contains(err.Error(), `declares retention class "commercial_correspondence" twice`) {
		t.Fatalf("err = %v, want the duplicate-class rejection", err)
	}
	if _, ok := jurisdiction.For("zr"); ok {
		t.Fatal("the pack landed although its retention classes failed validation")
	}
}

// TestRegisterExtensionsPreflightsTools: a governed tool reaching boot
// (even outside the generator path) is validated through the published
// Tool.Validate, and a verb declared twice in one unit is rejected — the
// fail-closed boundary holds at boot, not only at gen time.
func TestRegisterExtensionsPreflightsTools(t *testing.T) {
	_, badTier := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "bad-tier-tool",
		Version: "0.0.1",
		Tools:   []extension.Tool{{Name: "ping", Handle: servedHandle}},
	}}), []extension.Verb{unitVerb("bad-tier-tool", "ping", "dynamic", extension.ScopeRead)}, nil)
	if badTier == nil || !strings.Contains(badTier.Error(), "not one an extension may request") {
		t.Fatalf("err = %v, want the tier rejection", badTier)
	}

	_, dup := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "dup-tool",
		Version: "0.0.1",
		Tools: []extension.Tool{
			{Name: "ping", Handle: servedHandle},
			{Name: "ping"},
		},
	}}), []extension.Verb{unitVerb("dup-tool", "ping", extension.TierAutoExecute, extension.ScopeRead)}, nil)
	if dup == nil || !strings.Contains(dup.Error(), `declares tool "ping" twice`) {
		t.Fatalf("err = %v, want the duplicate-tool rejection", dup)
	}

	// And the direction that only exists now that governance is contract-borne:
	// behavior for a verb NO contract operation declares. The generator refuses
	// it at the declaration's line; a set assembled outside that path has to be
	// refused here, or a capability nothing published would be registered into
	// the same registry the core tools ride.
	_, undeclared := RegisterExtensions(composableAll([]extension.Extension{{
		Name:    "undeclared-tool",
		Version: "0.0.1",
		Tools:   []extension.Tool{{Name: "ping", Handle: servedHandle}},
	}}), nil, nil)
	if undeclared == nil || !strings.Contains(undeclared.Error(), "no operation in its contract fragments declares it") {
		t.Fatalf("err = %v, want the undeclared-behavior rejection", undeclared)
	}
}

// TestNoCapabilityAppliesWhenTheSetIsInvalid: validation and application
// are separate phases — a clean unit's capabilities must not land when a
// later unit fails validation, or a crash-looping process would leave
// half-registered state behind.
func TestNoCapabilityAppliesWhenTheSetIsInvalid(t *testing.T) {
	_, err := RegisterExtensions(composableAll([]extension.Extension{
		{Name: "clean", Version: "0.0.1", Jurisdictions: []jurisdiction.Pack{fakePack{code: "zy"}}},
		{Name: "Invalid Name"},
	}), nil, nil)
	if err == nil {
		t.Fatal("RegisterExtensions succeeded, want the invalid unit to abort it")
	}
	if _, ok := jurisdiction.For("zy"); ok {
		t.Fatal("the clean unit's pack landed although the composed set failed validation")
	}
}
