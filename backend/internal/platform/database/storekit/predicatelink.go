// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import "fmt"

// negatedLinkLeaf negates a link leaf's verdict. For a field that sets
// HiddenLinkRefutes it also refuses the records whose linked row LinkScope hides.
func negatedLinkLeaf(field Field, sql string, arg func(any) int) (string, error) {
	negated := "NOT " + sql
	if !field.HiddenLinkRefutes || field.LinkScope == nil {
		return negated, nil
	}
	bound, err := field.LinkScope(arg)
	if err != nil || bound == "" {
		return negated, err
	}
	return "(" + negated + " AND NOT " + fmt.Sprintf(field.Link, "NOT ("+bound+")") + ")", nil
}
