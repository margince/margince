// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The settings page offers Email for exactly the notification classes the
// server mails as they land. A class on one side only either refuses a choice
// the screen offered, or hides one the server would keep.

import (
	"regexp"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendNotificationSettings = "../frontend/src/features/settings/notification-settings.tsx"

var (
	tsMailedClasses = regexp.MustCompile(`(?s)const MAILED_CLASSES\b[^=]*=\s*new Set\(\[(.*?)\]\)`)
	tsClassName     = regexp.MustCompile(`["']([a-z_]+)["']`)
)

func TestTheSettingsPageOffersEmailForTheClassesTheServerMails(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadFile(frontendNotificationSettings)
	if err != nil {
		t.Fatalf("reading the notification settings page: %v", err)
	}
	set := tsMailedClasses.FindSubmatch(source)
	if set == nil {
		t.Fatalf("%s no longer declares MAILED_CLASSES as a Set literal; this gate is reading a shape that is gone", frontendNotificationSettings)
	}
	var onScreen []string
	for _, m := range tsClassName.FindAllSubmatch(tsComment.ReplaceAll(set[1], []byte(" ")), -1) {
		onScreen = append(onScreen, string(m[1]))
	}
	slices.Sort(onScreen)
	if len(onScreen) == 0 {
		t.Fatal("no class parsed out of MAILED_CLASSES; a gate that reads nothing agrees with everything")
	}
	if server := notices.MailedClasses(); !slices.Equal(onScreen, server) {
		t.Fatalf("the settings page offers email for %v, the server mails %v", onScreen, server)
	}
}
