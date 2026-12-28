// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Writing the greeting register: a plain column a rep sets or clears.

import (
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
)

// fieldGreetingRegister is the wire field and the column of the register.
const fieldGreetingRegister = "greeting_register"

// patchGreetingRegister stages a set register beside the other columns. A clear
// is staged by ApplyClears through clearableContactColumns.
func patchGreetingRegister(p *storekit.Patch, current commonapi.Contact, in UpdateContactInput) error {
	if in.GreetingRegister == nil {
		return nil
	}
	register := *in.GreetingRegister
	if !greetingregister.Valid(register) {
		return httperr.Validation(fieldGreetingRegister, "invalid", "unknown greeting register")
	}
	p.Set(fieldGreetingRegister, current.GreetingRegister, string(register))
	return nil
}

// greetingRegisterText is the stored register as the plain text a column patch
// takes, nil when none is set.
func greetingRegisterText(contact commonapi.Contact) *string {
	if contact.GreetingRegister == nil {
		return nil
	}
	text := string(*contact.GreetingRegister)
	return &text
}
