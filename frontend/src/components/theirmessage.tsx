// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Suspense } from "react";
import { FactLine } from "../design-system/factline";
import {
  type ActivityMoment,
  activityDayNearYear,
  activityTimeOfDay,
} from "../format/activitywhen";
import { useNow } from "../format/now";
import { useLocale, useT } from "../i18n";
import { lazy } from "../i18n/lazy";
import { useViewerZone } from "../lib/viewerzone";
import "./theirmessage.css";

const InquiryText = lazy(async () => ({
  default: (await import("./leadinquirytext")).InquiryText,
}));

/**
 * The message that waits for our reply: who wrote and when, then their own
 * words, open and plain. The text is read under the reader's own access.
 */
export function TheirMessage({
  id,
  name,
  wrote,
}: Readonly<{
  id: string;
  /** Whoever wrote, as the pane calls them. */
  name?: string;
  wrote?: ActivityMoment;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const day =
    wrote &&
    Number.isFinite(Date.parse(wrote.at)) &&
    activityDayNearYear(wrote.at, wrote.precision, locale, zone, new Date(now));
  const clock =
    day && activityTimeOfDay(wrote.at, wrote.precision, locale, zone);
  const when = [day, clock].filter(Boolean).join(", ");
  const who = name ? t("home.pane.wrote", { name }) : t("lead.inquiryMessage");
  return (
    <section className="their-message" aria-label={who}>
      <p className="t-caption">
        <FactLine facts={when ? [who, when] : [who]} />
      </p>
      <Suspense fallback={<p>{t("common.loading")}</p>}>
        <InquiryText id={id} />
      </Suspense>
    </section>
  );
}
