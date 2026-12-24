// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package licenseentitlement renders the license posture onto the wire: the
// entitlement every license read answers, and who holds the license.
package licenseentitlement

import (
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
)

// Entitlement renders one posture and one count onto the wire.
//
// The reason a rejection carries is left out. It is the module's text about the
// installation's own configuration, and it quotes token content the module has
// not verified. It belongs in the boot error and the process log, never in a
// response.
func Entitlement(posture licensecheck.Posture, used int) identityapi.LicenseEntitlement {
	out := identityapi.LicenseEntitlement{
		State:     identityapi.LicenseEntitlementState(posture.State),
		SeatsUsed: used,
		CheckedAt: posture.CheckedAt,
	}
	if posture.State == licensecheck.StateValid {
		holder := Holder(posture.License, posture.CheckedAt)
		out.License = &holder
	}
	// The ceiling a new seat is held to. A refused license keeps the last valid
	// one, and the screen shows the number an invite is refused against.
	granted, capped := posture.SeatCeiling()
	if !capped {
		// Absent, never zero. A client rendering a missing cap as 0 would tell an
		// admin their license permits nobody. `over_limit` stays false because
		// there is no limit to be over, not because the installation is inside one.
		return out
	}
	out.SeatsGranted = &granted
	out.OverLimit = used > granted
	return out
}

// Holder renders who holds the license and how long it lasts.
//
// Every optional claim is rendered only when the token carries it. A license
// issued before those claims existed verifies like any other. A client shows the
// rows it has rather than placeholders for the rest.
//
// The token never appears here. It is a credential and this response reaches a
// browser.
func Holder(license licensecheck.License, now time.Time) identityapi.LicenseHolder {
	holder := identityapi.LicenseHolder{
		Id:      license.ID,
		Subject: license.Subject,
		Expiry:  license.Expiry,
		InGrace: license.InGrace,
		// True whenever the license is already on its grace period, so a client
		// that reads only this one still warns.
		RenewalDue: license.InGrace || renewalDue(license, now),
	}
	if license.GraceUntil.After(license.Expiry) {
		holder.GraceUntil = &license.GraceUntil
	}
	if license.Company != "" {
		holder.Company = &license.Company
	}
	if license.ContactName != "" {
		holder.ContactName = &license.ContactName
	}
	if license.ContactEmail != "" {
		holder.ContactEmail = &license.ContactEmail
	}
	return holder
}

// renewalDue opens the warning as long before expiry as the module's grace runs
// after it. With no grace end after expiry there is no window to measure. Then
// the renewal is due at once, because an early warning costs less than none.
func renewalDue(license licensecheck.License, now time.Time) bool {
	if !license.GraceUntil.After(license.Expiry) {
		return true
	}
	window := license.GraceUntil.Sub(license.Expiry)
	return !license.Expiry.After(now.Add(window))
}
