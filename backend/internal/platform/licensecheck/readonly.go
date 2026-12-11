// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package licensecheck

import (
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// ReadOnlyLength is how long an installation stays readable after its license
// expires. The commercial terms fix it for every license, so it is a product
// constant counted from the license's own expiry. It is shorter than the
// module's grace period, so a license in it still verifies.
const ReadOnlyLength = 10 * 24 * time.Hour

// ReadOnlyUntil is the first instant a lapsed license no longer leaves the
// installation readable.
func (l License) ReadOnlyUntil() time.Time { return l.Expiry.Add(ReadOnlyLength) }

// ReadOnlyPeriod is the lock of an installation whose license expired less than
// ReadOnlyLength ago. It is apperrors.ErrLicenseLapsed to every caller that
// refuses a change, so a caller that does not know the period stays locked.
type ReadOnlyPeriod struct {
	// Until is the first instant the installation locks fully.
	Until time.Time
}

func (p *ReadOnlyPeriod) Error() string { return apperrors.ErrLicenseLapsed.Error() }

func (p *ReadOnlyPeriod) Unwrap() error { return apperrors.ErrLicenseLapsed }
