// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Suspense, useState } from "react";
import type { components } from "../api/schema";
import { Disclosure } from "../design-system/disclosure";
import { formatActivityWhen } from "../format/activitywhen";
import { type Locale, type Translator, useLocale, useT } from "../i18n";
import { lazy } from "../i18n/lazy";
import { useViewerZone } from "../lib/viewerzone";

type Arrival = Pick<
  components["schemas"]["HomeQuietLead"],
  "last_inbound_at" | "last_inbound_precision" | "arrived_at"
> & { created_at?: string };

/** When the lead last wrote, or was added, in words; `at` is the moment itself. */
export function leadArrival(
  lead: Arrival,
  t: Translator,
  locale: Locale,
  zone: string,
): { at: string; text: string } | undefined {
  const at = lead.last_inbound_at ?? lead.arrived_at ?? lead.created_at;
  if (!at) return undefined;
  const precision = lead.last_inbound_precision ?? "instant";
  const when = formatActivityWhen(at, precision, locale, zone);
  return {
    at: precision === "day" ? at.slice(0, 10) : at,
    text: t(lead.last_inbound_at ? "lead.latestInquiry" : "lead.addedAt", {
      when,
    }),
  };
}

export function LeadArrival({ lead }: Readonly<{ lead: Arrival }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const arrival = leadArrival(lead, t, locale, zone);
  if (!arrival) return null;
  return (
    <time className="t-caption" dateTime={arrival.at}>
      {arrival.text}
    </time>
  );
}

const InquiryText = lazy(async () => ({
  default: (await import("./leadinquirytext")).InquiryText,
}));

export function LeadInquiry({
  id,
  expanded = false,
}: Readonly<{ id: string; expanded?: boolean }>) {
  const t = useT();
  const [open, setOpen] = useState(expanded);
  return (
    <Disclosure
      summary={t("lead.inquiryMessage")}
      open={open}
      onToggle={setOpen}
    >
      {open && (
        <Suspense fallback={<p>{t("common.loading")}</p>}>
          <InquiryText id={id} />
        </Suspense>
      )}
    </Disclosure>
  );
}
