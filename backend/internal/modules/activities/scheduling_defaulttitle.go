// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

type storedSchedulingProfile struct {
	activitiesapi.SchedulingProfile
	DefaultTitle bool `json:"_default_title,omitempty"` //nolint:tagliatelle // The private envelope key cannot collide with a public contract field.
}

// shownTitle is the title in today's words. A page on the default keeps the
// wording it was stored in until a title edit, so no write changes it unaudited.
func (p storedSchedulingProfile) shownTitle() string {
	if p.DefaultTitle {
		return systemtext.Reworded("booking.meeting", p.Title)
	}
	return p.Title
}

// schedulingProfileToStore keeps a page on the default when a client omits the
// flag and sends back any wording of it. A reader may have been shown it in
// another locale than the one the save carries.
func schedulingProfileToStore(profile activitiesapi.SchedulingProfile, before *storedSchedulingProfile, canonicalDefault string) storedSchedulingProfile {
	defaultTitle := profile.UseDefaultTitle != nil && *profile.UseDefaultTitle
	if profile.UseDefaultTitle == nil && before != nil && before.DefaultTitle {
		defaultTitle = profile.Title == before.Title || systemtext.SaysInAnyLanguage("booking.meeting", profile.Title)
	}
	if defaultTitle && before != nil && before.DefaultTitle {
		canonicalDefault = before.Title
	}
	profile.UseDefaultTitle = nil
	if defaultTitle {
		profile.Title = canonicalDefault
	}
	return storedSchedulingProfile{SchedulingProfile: profile, DefaultTitle: defaultTitle}
}
