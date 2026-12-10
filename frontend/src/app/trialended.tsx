// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useState } from "react";
import type { components } from "../api/schema";
import { AuthCardTitle, AuthExperience } from "../components/auth-core";
import { usePageTitle, Wordmark } from "../components/auth-identity";
import {
  type LockReason,
  TrialContactDialog,
} from "../components/trialcontact";
import { Button } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { Heading } from "../design-system/heading";
import {
  LicenseCheckResult,
  useLicenseCheck,
} from "../features/settings/license";
import { formatDate } from "../format/format";
import { useLocale, useT } from "../i18n";
import { useCan, useCanWriteWhileLocked } from "../lib/capability";
import {
  LICENSE_ENTITLEMENT_KEY,
  useLicenseEntitlement,
  useTrialStanding,
} from "../lib/license-posture";
import { logUnexpectedError } from "../lib/problem";
import { useLogout } from "../lib/session";
import { useViewerZone } from "../lib/viewerzone";
import "../components/auth-core.css";
import "./trialended.css";

/**
 * What every seat sees once the installation is locked: its trial has ended,
 * or its license expired or was refused. The server refuses every change by
 * then, and this screen says why. It holds the one way out, the message to the
 * Margince team. An admin is also told where the license goes, and one who may
 * change the installation can check it again.
 */
export function TrialEndedScreen({ reason }: Readonly<{ reason: LockReason }>) {
  const t = useT();
  const copy = reason === "license" ? LICENSE_COPY : TRIAL_COPY;
  usePageTitle(t(copy.pageTitle));
  const admin = useCan("license", "read");
  const standing = useTrialStanding();
  const entitlement = useLicenseEntitlement(admin);
  useFreshEntitlement(reason === "license" && admin);
  const logout = useLogout();
  const [writing, setWriting] = useState(false);
  return (
    <AuthExperience phase="unavailable" notice>
      <Wordmark alt={t("auth.title")} />
      <section className="auth-card">
        <AuthCardTitle as="h1">{t(copy.title)}</AuthCardTitle>
        <p>{t(copy.body)}</p>
        {reason === "license" && (
          <GraceEnd license={entitlement.data?.license} />
        )}
        {!admin && <p>{t("trial.locked.member")}</p>}
        <div className="auth-actions">
          <Button variant="primary" onClick={() => setWriting(true)}>
            {t("trial.contact.title")}
          </Button>
          <Button
            variant="ghost"
            pending={logout.isPending}
            onClick={() => logout.mutate()}
          >
            {t("auth.signOut")}
          </Button>
        </div>
        <ErrorLine error={logout.error} />
        {admin && <LicenseKeyHelp />}
      </section>
      {writing && (
        <TrialContactDialog
          standing={standing}
          seatsUsed={entitlement.data?.seats_used}
          lockReason={reason}
          onClose={() => setWriting(false)}
        />
      )}
    </AuthExperience>
  );
}

const TRIAL_COPY = {
  pageTitle: "trial.locked.pageTitle",
  title: "trial.locked.title",
  body: "trial.locked.body",
} as const;

const LICENSE_COPY = {
  pageTitle: "license.locked.pageTitle",
  title: "license.locked.title",
  body: "license.locked.body",
} as const;

type LicenseHolder = components["schemas"]["LicenseHolder"];

/**
 * A session open since before the lock holds an entitlement read before
 * expiry, with no grace in it. The lock reads it again once.
 */
function useFreshEntitlement(enabled: boolean): void {
  const client = useQueryClient();
  useEffect(() => {
    if (!enabled) {
      return;
    }
    client
      .invalidateQueries({ queryKey: LICENSE_ENTITLEMENT_KEY, exact: true })
      .catch(logUnexpectedError);
  }, [client, enabled]);
}

/**
 * The day an expired license stops being accepted at all. The lock is the one
 * screen a seat reaches in the grace period, so the date is stated here.
 */
function GraceEnd({
  license,
}: Readonly<{ license: LicenseHolder | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (!license?.in_grace || !license.grace_until) {
    return null;
  }
  return (
    <p>
      {t("license.locked.graceUntil", {
        expiry: formatDate(license.expiry, locale, zone),
        graceUntil: formatDate(license.grace_until, locale, zone),
      })}
    </p>
  );
}

/** Where an admin's license key goes, set apart from the way out above it. */
function LicenseKeyHelp() {
  const t = useT();
  const heading = useId();
  const canCheck = useCanWriteWhileLocked("installation_settings", "update");
  const check = useLicenseCheck();
  return (
    <section className="trialended-key" aria-labelledby={heading}>
      <Heading size="small" as="h2" id={heading}>
        {t("trial.locked.adminTitle")}
      </Heading>
      <p>{t("trial.locked.admin")}</p>
      {canCheck && (
        <Button
          variant="link"
          onClick={() => check.mutate()}
          pending={check.isPending}
        >
          {t("license.check.button")}
        </Button>
      )}
      <LicenseCheckResult check={check} />
    </section>
  );
}
