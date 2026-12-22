// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode/utf8"
)

// The modes an AITaskOverride may take.
const (
	OverrideModeAppend  = "append"
	OverrideModePrepend = "prepend"
	OverrideModeReplace = "replace"
)

// Bounds on an override's stated reason, in characters.
const (
	overrideReasonMin = 10
	overrideReasonMax = 300
)

// AITaskOverride is one entry of a unit's api/ai-task-overrides.yaml, read by
// gen-composition and re-emitted into the generated composition as a literal.
// It changes the system text of one overridable site of a core AI task, and may
// add optional fields to that site's answer. It never changes the user message,
// the parser, the validators or the routing.
type AITaskOverride struct {
	// Unit is the declaring unit's directory name.
	Unit Name
	// Task and Site name what the override changes.
	Task string
	Site string
	// Mode is append (the default), prepend or replace.
	Mode string
	// System is the text added to the core system text, or used in its place.
	System string
	// AnswerSchema is a JSON Schema patch, empty for none. It names only what it
	// adds: new optional fields. The router merges it into the core schema.
	AnswerSchema string
	// Reason is why the unit changes the site. Settings shows it.
	Reason string
}

// ContentHash names the text in force: the mode, the system text and the schema
// patch. A call log row carries it, so a bad answer traces to what was sent.
func (o AITaskOverride) ContentHash() string {
	sum := sha256.Sum256([]byte(o.Mode + "\x00" + o.System + "\x00" + o.AnswerSchema))
	return hex.EncodeToString(sum[:])
}

// Validate holds the override to the rules that need no core data.
func (o AITaskOverride) Validate() error {
	switch o.Mode {
	case OverrideModeAppend, OverrideModePrepend, OverrideModeReplace:
	default:
		return fmt.Errorf("mode must be %s, %s or %s, not %q", OverrideModeAppend, OverrideModePrepend, OverrideModeReplace, o.Mode)
	}
	if o.Mode == OverrideModeReplace && o.System == "" {
		return errors.New("mode replace needs a system text to put in place of the core one")
	}
	if o.System == "" && o.AnswerSchema == "" {
		return errors.New("it changes nothing: give a system text, an answer_schema or both")
	}
	if n := utf8.RuneCountInString(o.Reason); n < overrideReasonMin || n > overrideReasonMax {
		return fmt.Errorf("reason must be %d to %d characters, it is %d", overrideReasonMin, overrideReasonMax, n)
	}
	return nil
}
