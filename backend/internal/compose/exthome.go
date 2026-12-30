// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"fmt"

	"github.com/margince/margince/backend/pkg/extension"
)

// preflightHomes holds, at server start, what make gen holds. Each unit's Home
// passes Home.Validate. Every section or replacement it draws is gated on an
// object one of its operations gates on. The set passes CheckHomes, so a
// second replacement of Home refuses the boot.
func preflightHomes(exts []extension.Extension, verbs []extension.Verb) error {
	gated := extensionObjects(verbs)
	homes := map[extension.Name]extension.Home{}
	for _, e := range exts {
		if e.Home == nil {
			continue
		}
		if err := e.Home.Validate(e.Name); err != nil {
			return fmt.Errorf("compose: extension %q: %w", e.Name, err)
		}
		objects := []string{}
		if e.Home.Replace != nil {
			objects = append(objects, e.Home.Replace.Object)
		}
		for _, c := range e.Home.Changes {
			if c.Action == extension.HomeAdd {
				objects = append(objects, c.Object)
			}
		}
		for _, object := range objects {
			if !gated[e.Name][object] {
				return fmt.Errorf("compose: extension %q: its Home is gated on %q, which none of the unit's operations gates on", e.Name, object)
			}
		}
		homes[e.Name] = *e.Home
	}
	if err := extension.CheckHomes(homes); err != nil {
		return fmt.Errorf("compose: %w", err)
	}
	return nil
}

func extensionObjects(verbs []extension.Verb) map[extension.Name]map[string]bool {
	gated := map[extension.Name]map[string]bool{}
	for _, v := range verbs {
		if gated[v.Unit] == nil {
			gated[v.Unit] = map[string]bool{}
		}
		gated[v.Unit][v.RbacObject] = true
	}
	return gated
}
