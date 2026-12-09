// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstimport

import (
	"errors"
	"net/http"
)

// The reasons a file is refused. The file reader's own errors are translated
// into these where it is opened, so this package never depends on its internals.
var (
	ErrNotPST    = errors.New("pstimport: not an Outlook data file")
	ErrANSI      = errors.New("pstimport: an ANSI data file")
	ErrEncrypted = errors.New("pstimport: an encrypted data file")
	ErrDamaged   = errors.New("pstimport: a damaged data file")
	ErrTooLarge  = errors.New("pstimport: the data file exceeds a limit")
)

// Refusal is how a refused file is told to the caller: a status, a stable
// code, and a detail that says what to do next.
type Refusal struct {
	Status int
	Code   string
	Detail string
}

// RefusalOf maps an open or read error to its refusal. ok is false for an
// error that is not about the file, which the caller reports as a fault.
func RefusalOf(err error) (Refusal, bool) {
	switch {
	case errors.Is(err, ErrNotPST):
		return Refusal{http.StatusUnprocessableEntity, "pst_not_a_pst", "This is not an Outlook data file. Choose a .pst file exported from Outlook."}, true
	case errors.Is(err, ErrANSI):
		return Refusal{http.StatusUnprocessableEntity, "pst_ansi", "This is an older ANSI data file, which cannot be read. In Outlook, create a new Outlook data file (.pst), copy the mail into it and export that."}, true
	case errors.Is(err, ErrEncrypted):
		return Refusal{http.StatusUnprocessableEntity, "pst_encrypted", "This data file is password protected or encrypted. Remove the protection in Outlook and export it again."}, true
	case errors.Is(err, ErrDamaged):
		return Refusal{http.StatusUnprocessableEntity, "pst_damaged", "This data file is damaged. Repair it with Outlook's inbox repair tool and upload it again."}, true
	case errors.Is(err, ErrTooLarge):
		return Refusal{http.StatusUnprocessableEntity, "pst_too_many_items", "This data file holds more folders, messages or nesting than one import reads. Export part of the mailbox and import it in pieces."}, true
	}
	return Refusal{}, false
}
