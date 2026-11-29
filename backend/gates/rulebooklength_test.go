// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H3

//go:build !integration

package gates

// A rulebook is read in full by every session and, for its Craftsmanship
// section, by every gate prompt, so its length is a running cost rather than a
// matter of taste. Left alone it only grows: each addition is individually
// defensible, nothing ever asks whether the whole still earns its size, and the
// file arrives at a thousand lines nobody reads to the end.
//
// So this is a RATCHET, not a target. The ceiling is the size a rulebook
// actually is; the rule is that the number goes DOWN. Lowering it is an ordinary
// part of a change that shortens a file. Raising it is the thing to argue about,
// and a reviewer sees the argument because the number moves in the diff.
//
// Deliberately not a target of 150 or 200: a rulebook is the size its binding
// rules take, and a ceiling below that would be met by deleting a rule rather
// than by writing better — the one outcome this must not buy.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// defaultRulebookCeiling applies to a rulebook this test does not name. It is
// deliberately generous: an unnamed rulebook is a NEW one, and the point is to
// notice it, not to dictate its size before anybody has read it.
const defaultRulebookCeiling = 400

// ceilings is keyed by path relative to the repo root. Lower an entry when a
// change shortens that rulebook; a raise needs a reason in the pull request.
//
// This map does not decide WHICH files are checked — rulebookDirs walks the tree
// for that. A gate that carried its own list of rulebooks would be the second
// copy of the tree that *Reuse before you build* rule 5 is about, and it would go
// quietly short the day a directory grew one.
var ceilings = map[string]int{
	// Each number is the size that rulebook actually is. Raising one is how a new
	// rule pays for itself in a diff a reviewer can see; the alternative — trimming
	// unrelated lines elsewhere to stay under a fixed number — buys the number and
	// loses the rule.
	// +5 for the scoped-lane paragraph under "Build and test", paid for in part
	// by deleting a "Do not touch" bullet that restated Layout rule 4. The
	// paragraph is a running SAVING rather than a running cost: without it the
	// rulebook names only `make check`, so every iteration of every session pays
	// the whole gate to learn about one lane.
	//
	// +10 for the red-`main` claim rule. It is a running SAVING for the same
	// reason: `main` is red often here by design, every open pull request
	// inherits it, and without this rule each session pays a rebase and a local
	// lane to learn that a failure is not its own — then several of them
	// diagnose the same one at once. Nine lines here replace that. It cannot
	// live only in `docs/`: a session that has not read the rule has no reason
	// to go looking for the page, and by the time it would, it has already spent
	// what the rule saves.
	//
	// +2 more for the collision tie-break. Listing claims and then creating one
	// is not atomic, and two sessions reaching the same red within the same few
	// seconds both find nothing and both claim it — which is the race the rule
	// exists to end, arriving through the rule itself. The tie-break has to be
	// in the rulebook rather than only in the how-to, because the session that
	// has to stand down is the one that never opened the page.
	//
	// +9 for the comment budget. It is a running SAVING: the rulebook already
	// exempts comment lines from the function ceiling and T1 asks only that a
	// change match the surrounding file's density, which at 0.43 ratifies the
	// drift rather than correcting it. Nine lines here are what every session
	// otherwise pays back as prose nobody asked for — and the bar has to be in
	// the rulebook, because a session writing the comment is the one that never
	// opened the page.
	//
	// +16 for the issue claim. Same running SAVING as the red-`main` rule and the
	// same reason it cannot live only in `docs/`: a session that has not read the
	// rule has no reason to open the page, and by the time it would, it has
	// written the diff a colleague is already writing.
	//
	// +1 for how a claim ends: closing strips the label, so a session finishing
	// through `Closes #N` knows it owes no release.
	//
	// +6 for "The repository knows no running instance". No test can catch it:
	// an issue, a PR body or a review reply is never read by a gate, and a
	// session debugging a live deployment has its hosts, accounts and measured
	// figures at hand and every reason to paste them as evidence. The rule has to
	// be in front of the session before it writes, so it cannot live only in
	// `docs/`.
	//
	// +5 for the docs prose pointer: the gate holds the mechanics, and a
	// session that never opens the style page writes the facts and audience it
	// cannot see. The prose cleanup that added it shrank this file by more.
	//
	// +3 for the paid-lane rule. Without it an agent stops to ask before a
	// paid run. An agent in a loop then waits for an answer that never comes.
	// +3 so an issue decision is checked against current code and every affected reader and writer.
	"AGENTS.md": 381,
	// Raised from 160 for the AI-hue rule: indigo marks agent-authored content,
	// and a reader who does not know that paints the meaning onto a decoration.
	// The reasoning lives in the design-system README; what is here is the twelve
	// lines a caller has to obey.
	//
	// +4 for the one-Badge rule: a second spelling of a pill is invisible to a
	// reviewer who has not read that there is one, and the gate that refuses it
	// names itself only here.
	//
	// +7 for the copy-style pointer: the gate holds only mechanics, and an author
	// who never opens the style page writes the tone and vocabulary it cannot see.
	//
	// +27 for where a frontend test goes: each layer and the play tag are rules
	// an author obeys. The census that fails a play names its tags only here.
	"frontend/AGENTS.md": 220,
}

func TestNoRulebookGrowsPastItsCeiling(t *testing.T) {
	t.Parallel()
	dirs := rulebookDirs(t)
	if len(dirs) == 0 {
		t.Fatal("rulebookDirs found no AGENTS.md at all — this gate would pass by " +
			"having nothing to check, which is the one way it must not break")
	}

	for _, dir := range dirs {
		path := filepath.Join(dir, "AGENTS.md")
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			t.Fatalf("relativise %s: %v", path, err)
		}
		rel = filepath.ToSlash(rel)

		raw, err := gatekit.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		got := len(strings.Split(strings.TrimRight(string(raw), "\n"), "\n"))

		ceiling, named := ceilings[rel]
		if !named {
			// A rulebook nobody has set a ceiling for still gets one, so it cannot
			// grow without limit while it waits to be named.
			if got > defaultRulebookCeiling {
				t.Errorf("%s is %d lines and this test does not name it, so it fell back to "+
					"the default ceiling of %d. Add it to `ceilings` with the size it should be.",
					rel, got, defaultRulebookCeiling)
			}
			continue
		}

		if got > ceiling {
			t.Errorf("%s is %d lines, over its ceiling of %d.\n"+
				"Every session pays for this file, so it is a ratchet: cut the addition down, "+
				"move the reasoning to docs/, or — if the rule genuinely belongs here and cannot "+
				"be shorter — raise the ceiling and say why in the pull request.", rel, got, ceiling)
		}
		// A ceiling far above the file is not a ratchet any more: it stops
		// noticing growth long before the number is reached.
		if slack := ceiling - got; slack > 60 {
			t.Errorf("%s is %d lines against a ceiling of %d — %d lines of slack. "+
				"Lower the ceiling to about the current size; a ratchet this far above its "+
				"subject reports PASS through the growth it was written to catch.",
				rel, got, ceiling, slack)
		}
	}
}
