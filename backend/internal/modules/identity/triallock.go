// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// InstallationLock answers why the installation is locked: ErrTrialEnded,
// ErrLicenseLapsed, nil when it is not, or another error for a failed read. The
// composition root answers it from the license posture and the workspace's
// creation time, neither of which this module owns.
type InstallationLock func(context.Context) error

// WithInstallationLock installs the check every admission door runs before a
// mutation, and that /me reports so every seat sees the lock, not only admins.
func (h Handlers) WithInstallationLock(lock InstallationLock) Handlers {
	h.installationLock = lock
	return h
}

// refuseWhenLocked answers the lock's error for a mutation it stops, and nil for
// everything else. Reads stay open, so the data stays reachable.
func (h Handlers) refuseWhenLocked(ctx context.Context, r *http.Request) error {
	if h.installationLock == nil || !isMutating(r.Method) || mayMutateWhenLocked(r) {
		return nil
	}
	return h.installationLock(ctx)
}

// meLock is the lock as /me reports it; each field is absent when it does not hold.
type meLock struct {
	trialEnded, licenseLapsed *bool
	readOnlyUntil             *time.Time
}

// lockForMe answers /me's lock fields. A failed read reports no lock: /me is
// how a seat signs in, and the mutation gate still refuses.
func (h Handlers) lockForMe(ctx context.Context) meLock {
	if h.installationLock == nil {
		return meLock{}
	}
	locked := true
	err := h.installationLock(ctx)
	if errors.Is(err, apperrors.ErrTrialEnded) {
		return meLock{trialEnded: &locked}
	}
	if !errors.Is(err, apperrors.ErrLicenseLapsed) {
		return meLock{}
	}
	lock := meLock{licenseLapsed: &locked}
	if period, ok := errors.AsType[*licensecheck.ReadOnlyPeriod](err); ok {
		lock.readOnlyUntil = &period.Until
	}
	return lock
}

// The mutations a locked installation still admits. A seat's own credentials (the
// read-seat list) and the license that ends the lock keep a way out. A data
// export and data-subject requests are owed whether or not it pays. So is a
// recipient's own preference centre. A withdrawal has to be recorded during the
// lock, because nothing replays it once mail resumes.
var (
	licensePathPrefix            = httpserver.BaseURL + "/installation/license"
	exportPath                   = httpserver.BaseURL + "/exports"
	dataSubjectRequestPathPrefix = httpserver.BaseURL + "/data-subject-requests"
	recipientPreferencePrefix    = httpserver.BaseURL + "/public/preferences/"
)

func mayMutateWhenLocked(r *http.Request) bool {
	requested := r.URL.Path
	return readSeatMayMutate(r) ||
		strings.HasPrefix(requested, licensePathPrefix) ||
		(r.Method == http.MethodPost && requested == exportPath) ||
		strings.HasPrefix(requested, dataSubjectRequestPathPrefix) ||
		strings.HasPrefix(requested, recipientPreferencePrefix)
}

// accessEndings are the requests that only take access away. Reads stay open
// under the lock, so these do too. Each names a method and a path pattern.
var accessEndings = map[string]string{
	"/users/*/deactivate":                 http.MethodPost,
	"/users/*/sessions/*":                 http.MethodDelete,
	"/passports/*":                        http.MethodDelete,
	"/deal-rooms/*/participants/*/revoke": http.MethodPost,
	"/forecast/shares/*":                  http.MethodDelete,
}

func endsAccess(r *http.Request) bool {
	for pattern, method := range accessEndings {
		// The patterns are constants, so a match cannot fail on their syntax.
		if matched, err := path.Match(httpserver.BaseURL+pattern, r.URL.Path); err == nil && matched && r.Method == method {
			return true
		}
	}
	return false
}
