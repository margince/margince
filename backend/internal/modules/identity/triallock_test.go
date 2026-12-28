// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func lockedBy(err error) Handlers {
	return Handlers{}.WithInstallationLock(func(context.Context) error { return err })
}

// A locked installation refuses every change with the lock's own reason. The
// few left open let a seat sign in, end the lock, answer for the data it holds,
// or let a recipient withdraw from mail.
func TestALockedInstallationRefusesEveryChangeButTheOnesThatEndOrSurviveIt(t *testing.T) {
	cases := []struct {
		method, path string
		refused      bool
	}{
		{http.MethodPost, "/v1/contacts", true},
		{http.MethodPatch, "/v1/deals/0190a000-0000-7000-8000-000000000001", true},
		{http.MethodDelete, "/v1/companies/0190a000-0000-7000-8000-000000000001", true},
		{http.MethodPost, "/v1/public/bookings", true},
		{http.MethodPost, "/v1/public/preferences/stands-in-for-a-token/unsubscribe", false},
		{http.MethodPost, "/v1/public/preferences/stands-in-for-a-token/stop", false},
		{http.MethodPut, "/v1/public/preferences/stands-in-for-a-token", false},
		{http.MethodGet, "/v1/contacts", false},
		{http.MethodGet, "/v1/me", false},
		{http.MethodPost, changePasswordPath, false},
		{http.MethodPost, "/v1/installation/license/check", false},
		{http.MethodPost, "/v1/exports", false},
		{http.MethodPatch, "/v1/data-subject-requests/0190a000-0000-7000-8000-000000000001", false},
	}
	for _, reason := range []error{apperrors.ErrTrialEnded, apperrors.ErrLicenseLapsed} {
		h := lockedBy(reason)
		for _, c := range cases {
			err := h.refuseWhenLocked(context.Background(), httptest.NewRequest(c.method, c.path, nil))
			if refused := errors.Is(err, reason); refused != c.refused {
				t.Errorf("%v: %s %s: refused = %v (err %v), want %v", reason, c.method, c.path, refused, err, c.refused)
			}
		}
	}
}

func TestAnUnlockedInstallationRefusesNothing(t *testing.T) {
	for name, h := range map[string]Handlers{"no lock wired": {}, "not locked": lockedBy(nil)} {
		if err := h.refuseWhenLocked(context.Background(), httptest.NewRequest(http.MethodPost, "/v1/contacts", nil)); err != nil {
			t.Errorf("%s: refuseWhenLocked = %v, want nil", name, err)
		}
	}
}

// A lock that cannot be read is a server fault, not a pass. The mutation is
// refused with the read's own error, never admitted on a guess.
func TestALockThatCannotBeReadRefusesTheChangeWithThatError(t *testing.T) {
	broken := errors.New("database unreachable")
	err := lockedBy(broken).refuseWhenLocked(context.Background(), httptest.NewRequest(http.MethodPost, "/v1/contacts", nil))
	if !errors.Is(err, broken) {
		t.Errorf("refuseWhenLocked = %v, want %v", err, broken)
	}
}

// /me tells every seat which lock holds, and says nothing while there is none.
func TestMeReportsTheLockByItsReason(t *testing.T) {
	lock := lockedBy(apperrors.ErrTrialEnded).lockForMe(context.Background())
	if lock.trialEnded == nil || !*lock.trialEnded || lock.licenseLapsed != nil || lock.readOnlyUntil != nil {
		t.Errorf("ended trial: lockForMe = %+v, want only trial_ended", lock)
	}
	lock = lockedBy(apperrors.ErrLicenseLapsed).lockForMe(context.Background())
	if lock.licenseLapsed == nil || !*lock.licenseLapsed || lock.trialEnded != nil || lock.readOnlyUntil != nil {
		t.Errorf("lapsed license: lockForMe = %+v, want only license_lapsed", lock)
	}
	for name, h := range map[string]Handlers{
		"no lock wired":   {},
		"not locked":      lockedBy(nil),
		"unreadable lock": lockedBy(errors.New("database unreachable")),
	} {
		if lock := h.lockForMe(context.Background()); lock != (meLock{}) {
			t.Errorf("%s: lockForMe = %+v, want no field", name, lock)
		}
	}
}

// In the read-only period /me says the license lapsed and the day the period
// ends. So every seat reads the app instead of the lock screen.
func TestMeReportsTheReadOnlyPeriodWithItsEnd(t *testing.T) {
	until := clocktest.Now(t)
	lock := lockedBy(&licensecheck.ReadOnlyPeriod{Until: until}).lockForMe(context.Background())
	if lock.licenseLapsed == nil || !*lock.licenseLapsed || lock.trialEnded != nil {
		t.Errorf("read-only period: lockForMe = %+v, want license_lapsed", lock)
	}
	if lock.readOnlyUntil == nil || !lock.readOnlyUntil.Equal(until) {
		t.Errorf("read-only period: license_read_only_until = %v, want %v", lock.readOnlyUntil, until)
	}
}

// The read-only period refuses every change the full lock refuses, and lets
// through the same ones.
func TestTheReadOnlyPeriodRefusesChangesLikeTheLock(t *testing.T) {
	h := lockedBy(&licensecheck.ReadOnlyPeriod{Until: clocktest.Now(t)})
	refused := h.refuseWhenLocked(context.Background(), httptest.NewRequest(http.MethodPost, "/v1/contacts", nil))
	if !errors.Is(refused, apperrors.ErrLicenseLapsed) {
		t.Errorf("POST /v1/contacts: refuseWhenLocked = %v, want %v", refused, apperrors.ErrLicenseLapsed)
	}
	for _, path := range []string{"/v1/exports", "/v1/installation/license/check"} {
		if err := h.refuseWhenLocked(context.Background(), httptest.NewRequest(http.MethodPost, path, nil)); err != nil {
			t.Errorf("POST %s: refuseWhenLocked = %v, want nil", path, err)
		}
	}
}

// A signed-in member may take access away under the lock, and may not give any.
func TestOnlyRequestsThatEndAccessPassTheLock(t *testing.T) {
	const id = "0190a000-0000-7000-8000-000000000001"
	for request, want := range map[string]bool{
		"POST /v1/users/" + id + "/deactivate":                          true,
		"DELETE /v1/users/" + id + "/sessions/" + id:                    true,
		"DELETE /v1/passports/" + id:                                    true,
		"POST /v1/deal-rooms/" + id + "/participants/" + id + "/revoke": true,
		"DELETE /v1/forecast/shares/" + id:                              true,
		"POST /v1/users/" + id + "/reactivate":                          false,
		"POST /v1/users/" + id + "/password-link":                       false,
		"POST /v1/users/invite":                                         false,
		"PATCH /v1/users/" + id:                                         false,
		"DELETE /v1/users/" + id + "/mfa":                               false,
		"DELETE /v1/users/" + id:                                        false,
		"POST /v1/passports":                                            false,
		"DELETE /v1/passports/" + id + "/app-binding":                   false,
		"POST /v1/deal-rooms/" + id + "/participants":                   false,
		"POST /v1/forecast/shares":                                      false,
		"DELETE /v1/companies/" + id:                                    false,
	} {
		method, path, _ := strings.Cut(request, " ")
		if got := endsAccess(httptest.NewRequest(method, path, nil)); got != want {
			t.Errorf("%s: ends access = %v, want %v", request, got, want)
		}
	}
}
