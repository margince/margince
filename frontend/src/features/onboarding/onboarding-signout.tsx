// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useLogout } from "../../lib/session";

/**
 * The way out of an unfinished setup. The gate keeps every other screen away
 * until the journey is done, so the band is the one place this can stand.
 */
export function OnboardingSignOut() {
  const t = useT();
  const logout = useLogout();
  return (
    <>
      <Button
        variant="ghost"
        pending={logout.isPending}
        onClick={() => logout.mutate()}
      >
        {t("auth.signOut")}
      </Button>
      <ErrorLine error={logout.error} inline />
    </>
  );
}
