// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstimport

import "errors"

// The reasons a file is refused. The file reader's own errors are translated
// into these where it is opened, so this package never depends on its internals.
var (
	ErrNotPST    = errors.New("pstimport: not an Outlook data file")
	ErrANSI      = errors.New("pstimport: an ANSI data file")
	ErrFourK     = errors.New("pstimport: a 4K-page data file")
	ErrEncrypted = errors.New("pstimport: an encrypted data file")
	ErrDamaged   = errors.New("pstimport: a damaged data file")
	ErrTooLarge  = errors.New("pstimport: the data file exceeds a limit")
)
