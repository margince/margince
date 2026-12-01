// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind falsification H2

package gates

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// What a workflow job's `if:` decides on one event, read from its event atoms
// alone. Any other atom, a scope output or an upstream result, may be either
// value. So a condition is "never" only when its event atoms rule the job out,
// and a guard OR'd with such an atom guards nothing.

type verdict int

const (
	never verdict = iota
	maybe
	always
)

func verdictOf(holds bool) verdict {
	if holds {
		return always
	}
	return never
}

func either(a, b verdict) verdict {
	switch {
	case a == always || b == always:
		return always
	case a == never && b == never:
		return never
	}
	return maybe
}

func both(a, b verdict) verdict {
	switch {
	case a == never || b == never:
		return never
	case a == always && b == always:
		return always
	}
	return maybe
}

func negate(v verdict) verdict {
	return always - v
}

type eventCase struct {
	name  string
	draft bool
}

var (
	draftPullRequest = eventCase{name: "pull_request", draft: true}
	mergeQueue       = eventCase{name: "merge_group"}
	eventAtom        = regexp.MustCompile(`^github\.event_name (==|!=) '([a-z_]+)'$`)
)

const draftGuard = "github.event.pull_request.draft == false"

// atom reads one atom. One that reads github.event_name other than by == or !=,
// startsWith(...) say, is refused: read as "maybe", it would pass every gate.
func (e eventCase) atom(text string) (verdict, error) {
	text = normalizeCondition(text)
	if m := eventAtom.FindStringSubmatch(text); m != nil {
		return verdictOf((m[2] == e.name) == (m[1] == "==")), nil
	}
	if strings.Contains(text, "github.event_name") {
		return maybe, fmt.Errorf("%q reads github.event_name other than by == or !=; "+
			"spell the event out, as github.event_name == 'pull_request'", text)
	}
	switch text {
	case "false":
		return never, nil
	case "true":
		return always, nil
	case draftGuard:
		// Off a pull request the field is absent, and GitHub compares an
		// absent value with false as equal.
		if e.name != "pull_request" {
			return maybe, nil
		}
		return verdictOf(!e.draft), nil
	}
	return maybe, nil
}

// on is what cond decides on the event. A job with no condition always runs.
func (e eventCase) on(cond string) (verdict, error) {
	cond = strings.TrimSpace(cond)
	cond = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(cond, "${{"), "}}"))
	if cond == "" {
		return always, nil
	}
	p := conditionParser{text: cond, event: e}
	v := p.or()
	p.skipSpace()
	if p.err == nil && p.pos != len(p.text) {
		p.err = fmt.Errorf("cannot read %q past offset %d", cond, p.pos)
	}
	return v, p.err
}

// conditionParser reads ||, &&, ! and parentheses. Everything between them,
// a comparison or a call such as `cancelled()`, is one atom.
type conditionParser struct {
	text  string
	pos   int
	event eventCase
	err   error
}

func (p *conditionParser) skipSpace() {
	for p.pos < len(p.text) && p.text[p.pos] == ' ' {
		p.pos++
	}
}

func (p *conditionParser) take(token string) bool {
	p.skipSpace()
	if strings.HasPrefix(p.text[p.pos:], token) {
		p.pos += len(token)
		return true
	}
	return false
}

func (p *conditionParser) or() verdict {
	v := p.and()
	for p.take("||") {
		v = either(v, p.and())
	}
	return v
}

func (p *conditionParser) and() verdict {
	v := p.unary()
	for p.take("&&") {
		v = both(v, p.unary())
	}
	return v
}

func (p *conditionParser) unary() verdict {
	p.skipSpace()
	rest := p.text[p.pos:]
	if strings.HasPrefix(rest, "!") && !strings.HasPrefix(rest, "!=") {
		p.pos++
		return negate(p.unary())
	}
	if p.take("(") {
		v := p.or()
		if !p.take(")") && p.err == nil {
			p.err = fmt.Errorf("an unclosed parenthesis in %q", p.text)
		}
		return v
	}
	v, err := p.event.atom(p.atom())
	if err != nil && p.err == nil {
		p.err = err
	}
	return v
}

// atom reads up to a top-level && or ||, or the ) that closes its group.
func (p *conditionParser) atom() string {
	start, depth := p.pos, 0
	for p.pos < len(p.text) {
		rest := p.text[p.pos:]
		switch {
		case rest[0] == '\'':
			end := strings.IndexByte(rest[1:], '\'')
			if end < 0 {
				p.pos = len(p.text)
				continue
			}
			p.pos += end + 2
			continue
		case rest[0] == '(':
			depth++
		case rest[0] == ')':
			if depth == 0 {
				return p.text[start:p.pos]
			}
			depth--
		case depth == 0 && (strings.HasPrefix(rest, "&&") || strings.HasPrefix(rest, "||")):
			return p.text[start:p.pos]
		}
		p.pos++
	}
	return p.text[start:p.pos]
}

func TestEventConditionReadsItsEventAtomsAlone(t *testing.T) {
	t.Parallel()
	const (
		laneGuard = "needs.changes.outputs.frontend == 'true' && " +
			"(github.event_name != 'pull_request' || github.event.pull_request.draft == false)"
		advisoryGuard = "needs.changes.outputs.frontend == 'true' && " +
			"((github.event_name == 'pull_request' && github.event.pull_request.draft == false) " +
			"|| github.event_name == 'workflow_dispatch')"
	)
	cases := []struct {
		cond         string
		draft, queue verdict
	}{
		{laneGuard, never, maybe},
		{advisoryGuard, never, never},
		// A guard OR'd with an atom that is not the event's guards nothing.
		{"github.event.pull_request.draft == false || needs.changes.outputs.frontend == 'true'", maybe, maybe},
		{"github.event_name != 'merge_group' || needs.changes.outputs.frontend == 'true'", always, maybe},
		{"!cancelled() && github.event_name != 'merge_group'", maybe, never},
		{"github.event.pull_request.draft == false", never, maybe},
		{"false", never, never},
		{"always()", maybe, maybe},
		{"", always, always},
		{"${{ github.event_name == 'pull_request' }}", always, never},
	}
	for _, tc := range cases {
		for _, run := range []struct {
			event eventCase
			want  verdict
		}{{draftPullRequest, tc.draft}, {mergeQueue, tc.queue}} {
			got, err := run.event.on(tc.cond)
			if err != nil {
				t.Errorf("%q on %+v: %v", tc.cond, run.event, err)
			}
			if got != run.want {
				t.Errorf("%q on %+v = %d, want %d", tc.cond, run.event, got, run.want)
			}
		}
	}
	if _, err := mergeQueue.on("(github.event_name == 'pull_request' && x"); err == nil {
		t.Error("an unclosed parenthesis read as a condition")
	}
	// Read as "maybe", each would pass every gate while it skips the queue.
	for _, cond := range []string{
		"startsWith(github.event_name, 'pull_request') && github.event.pull_request.draft == false",
		"!contains(github.event_name, 'merge_group')",
	} {
		_, err := mergeQueue.on(cond)
		if err == nil || !strings.Contains(err.Error(), "spell the event out") {
			t.Errorf("%q read without asking for the event spelled out: %v", cond, err)
		}
	}
}
