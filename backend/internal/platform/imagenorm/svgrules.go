// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imagenorm

import "strings"

// The renderer copies every declaration of a rule into each name the rule
// selects, and reads them again for each element of that class. These bounds
// keep both products near the size of the document.
const (
	// maxSVGRuleCells sums, over the rules, selector names times declarations.
	maxSVGRuleCells = 50_000
	// maxSVGProperties is how many distinct properties the rules may set.
	maxSVGProperties = 100
	// maxSVGRuleValue bounds one declaration's value, in bytes.
	maxSVGRuleValue = 512
)

// svgRuleMeter adds up the style rules of one document.
type svgRuleMeter struct {
	cells      int
	properties map[string]bool
}

// admit counts one piece of style text and reports whether the document is
// still within the bounds. The renderer reads each piece on its own and splits
// it with no regard for comments or strings, so the meter does the same.
func (m *svgRuleMeter) admit(css string) bool {
	for rule := range strings.SplitSeq(css, "}") {
		selectors, block, found := strings.Cut(rule, "{")
		if !found {
			continue
		}
		names := strings.Count(selectors, ",") + 1
		for declaration := range strings.SplitSeq(block, ";") {
			m.cells += names
			property, value, _ := strings.Cut(declaration, ":")
			if m.cells > maxSVGRuleCells || len(value) > maxSVGRuleValue {
				return false
			}
			if m.properties == nil {
				m.properties = map[string]bool{}
			}
			m.properties[strings.TrimSpace(property)] = true
			if len(m.properties) > maxSVGProperties {
				return false
			}
		}
	}
	return true
}
