// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Disclosure } from "../../design-system/atoms";
import { History } from "../../design-system/icons";
import { reasonText, STATUS_TONE } from "../../design-system/pipelineladder";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatDateTimeAbbrev } from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { RecordRow } from "./companyrecordrow";
import "./companytriage.css";

// GET /companies/{id}/capture-triage — why this company record exists.
//
// The pipeline's company check asks about a mail DOMAIN, and a domain is
// checked once for every message that ever arrives from it. So the per-message
// ladder cannot carry the answer without implying that the message a member
// happens to be looking at was the cause; it names this surface instead, and
// this is where the answer is.
//
// The rungs are the ladder's own vocabulary, resolved through the ladder's own
// catalog (`reasonText`), so the two surfaces cannot come to describe one check
// with two sentences.

type Triage = components["schemas"]["CompanyCaptureTriage"];
type TriagedDomain = components["schemas"]["CompanyTriagedDomain"];

export function CompanyTriageSection({
  companyId,
}: Readonly<{ companyId: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const query = useQuery({
    queryKey: ["company-capture-triage", companyId],
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/companies/{id}/capture-triage", {
          params: { path: { id: companyId } },
        }),
      );
      // `?? []` would leave the row out, as if no domain was ever checked.
      if (!data || !Array.isArray(data.domains)) {
        throw new Error("malformed company-capture-triage response");
      }
      return data;
    },
  });

  const state = triageState(query);
  // Most companies were not created from mail, and a row saying so is noise.
  if (state === "empty") {
    return null;
  }
  const domains = query.data?.domains ?? [];
  return (
    <RecordRow icon={<History />} title={t("companyTriage.title")}>
      <SurfaceState
        loadingLabel={t("companyTriage.title")}
        loadingLines={1}
        state={state}
        emptyLabel={t("companyTriage.title")}
      >
        <ol className="company-triage__list">
          {domains.map((entry) => (
            <TriagedDomainRow
              key={entry.domain}
              entry={entry}
              locale={locale}
              zone={zone}
            />
          ))}
        </ol>
      </SurfaceState>
    </RecordRow>
  );
}

// Empty and unavailable are different answers: nobody checked a domain into
// this company, or the read failed and nothing is known.
function triageState(
  query: Readonly<{ isPending: boolean; isError: boolean; data?: Triage }>,
): "loading" | "unavailable" | "empty" | "ready" {
  if (query.isPending) {
    return "loading";
  }
  if (query.isError || !query.data) {
    return "unavailable";
  }
  return query.data.domains.length === 0 ? "empty" : "ready";
}

function TriagedDomainRow({
  entry,
  locale,
  zone,
}: Readonly<{ entry: TriagedDomain; locale: Locale; zone: string }>) {
  const t = useT();
  const { rung } = entry;
  return (
    <li>
      <Disclosure
        className="co-record-disclosure"
        summary={
          <span className="company-triage__head">
            {/* Verbatim: a member searches their own mail for this string. */}
            <span>{entry.domain}</span>
            <Badge tone={STATUS_TONE[rung.status]}>
              {t(`pipeline.status.${rung.status}`)}
            </Badge>
          </span>
        }
      >
        <p className="t-caption">
          {[
            reasonText(rung, t),
            rung.at &&
              t("companyTriage.checkedAt", {
                when: formatDateTimeAbbrev(rung.at, locale, zone),
              }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </Disclosure>
    </li>
  );
}
