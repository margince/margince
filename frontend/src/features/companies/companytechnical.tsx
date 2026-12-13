import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { EvidenceMark } from "../../design-system/evidencemark";
import { Eyebrow } from "../../design-system/eyebrow";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { throwProblem, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { factsKey } from "./companyfactspanel";
import { derivedSource } from "./evidencesource";

type CompanyFact = components["schemas"]["CompanyFact"];
type TechnicalEnrichLane = components["schemas"]["TechnicalEnrichLane"];

/**
 * The fact fields a technical lookup owns, grouped as a reader thinks about
 * them: how they get mail, what their site is built with, what they operate,
 * where it runs.
 *
 * Partitioned by FIELD and never by source, which looks equivalent and is not:
 * a contact correcting a machine-read value rewrites the row's source to
 * `human`, and a source-partitioned card would drop exactly the rows somebody
 * cared enough to fix.
 */
const TECHNICAL_SECTIONS: readonly {
  heading: MessageKey;
  fields: readonly string[];
}[] = [
  { heading: "co.tech.mail", fields: ["mail_provider", "email_security"] },
  { heading: "co.tech.web", fields: ["technology"] },
  { heading: "co.tech.services", fields: ["operated_service"] },
  { heading: "co.tech.hosting", fields: ["hosting_provider"] },
];

/** TECHNICAL_FIELDS is every field this card claims, so the general evidence
 * card can exclude them and no fact renders twice. */
export const TECHNICAL_FIELDS: readonly string[] = TECHNICAL_SECTIONS.flatMap(
  (section) => section.fields,
);

/** isTechnicalFact reports whether a fact belongs to the technical profile. */
export function isTechnicalFact(fact: CompanyFact): boolean {
  return fact.category === "signal" && TECHNICAL_FIELDS.includes(fact.field);
}

/**
 * TechnicalProfilePanel shows what a company publicly runs.
 *
 * It reads and never asks: the lookup is queued by the site read, so this card
 * has no button. A reader who wants it refreshed reads the site.
 *
 * Every value carries the public record that proved it — the MX host, the
 * certificate hostname, the matched marker — through the same evidence mark
 * the rest of the record uses, because "how do you know?" is the first
 * question a claim like this invites.
 */
export function TechnicalProfilePanel({
  companyId,
}: Readonly<{ companyId: string }>): ReactNode {
  const t = useT();

  const facts = useQuery({
    queryKey: factsKey(companyId),
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/companies/{id}/facts", {
          params: { path: { id: companyId } },
        }),
      );
      return data.data ?? [];
    },
  });

  // 204 means "never looked up". The card stays empty rather than reporting a
  // failure nobody caused.
  //
  // Read once, not polled. The lookup is queued by the site read that
  // preceded it, so by the time a reader is looking at this card the work is
  // either done or running in a worker; a card that polled would be watching
  // for an event it did not start.
  const lanes = useQuery({
    queryKey: ["company-technical-latest", companyId],
    queryFn: async () => {
      const { data, error, response } = await api.GET(
        "/companies/{id}/technical-enrich/latest",
        { params: { path: { id: companyId } } },
      );
      if (response.status === 204) {
        return null;
      }
      if (error) {
        throwProblem(error);
      }
      return data ?? null;
    },
  });

  const settledEmpty =
    facts.isSuccess &&
    !lanes.isPending &&
    !lanes.isError &&
    !facts.data.some(isTechnicalFact) &&
    noticeLanes(lanes.data?.lanes ?? []).length === 0;
  if (settledEmpty) {
    return null;
  }

  return (
    <Panel title={t("co.tech.title")}>
      <PanelBody>
        <QueryGate query={facts} pendingLabel={t("co.tech.title")}>
          {(rows) => (
            <TechnicalSections
              facts={rows.filter(isTechnicalFact)}
              lanes={lanes.data?.lanes ?? []}
              lanesFailed={lanes.isError}
              lanesPending={lanes.isPending}
            />
          )}
        </QueryGate>
      </PanelBody>
    </Panel>
  );
}

/** TechnicalSections draws the four groups. With no fact it says why, not
 * four empty headings. The lookup is not set up, a source did not answer,
 * or the lanes could not be read. */
function TechnicalSections({
  facts,
  lanes,
  lanesFailed,
  lanesPending,
}: Readonly<{
  facts: readonly CompanyFact[];
  lanes: readonly TechnicalEnrichLane[];
  lanesFailed: boolean;
  lanesPending: boolean;
}>): ReactNode {
  const t = useT();
  if (facts.length === 0) {
    const notices = noticeLanes(lanes);
    if (lanesPending) {
      return (
        <SurfaceState
          state="loading"
          emptyLabel={t("co.tech.notSetUp")}
          loadingLabel={t("co.tech.title")}
        >
          {null}
        </SurfaceState>
      );
    }
    if (lanesFailed) {
      return (
        <SurfaceState
          state="unavailable"
          emptyLabel={t("co.tech.notSetUp")}
          loadingLabel={t("co.tech.title")}
        >
          {null}
        </SurfaceState>
      );
    }
    if (notices.some((lane) => lane.outcome !== "not_configured")) {
      return <LaneNotices lanes={lanes} />;
    }
    return (
      <SurfaceState
        state="empty"
        emptyLabel={t("co.tech.notSetUp")}
        loadingLabel={t("co.tech.title")}
      >
        {null}
      </SurfaceState>
    );
  }
  return (
    <>
      {TECHNICAL_SECTIONS.map((section) => {
        const rows = facts.filter((fact) =>
          section.fields.includes(fact.field),
        );
        if (rows.length === 0) {
          return null;
        }
        return (
          <div key={section.heading} className="co-facts-group">
            <Eyebrow as="h3">{t(section.heading)}</Eyebrow>
            {rows.map((fact) => (
              <TechnicalRow
                key={`${fact.field}:${fact.value_key}`}
                fact={fact}
              />
            ))}
          </div>
        );
      })}
      <LaneNotices lanes={lanes} />
    </>
  );
}

/** One technical value, with the public record that proved it. */
function TechnicalRow({ fact }: Readonly<{ fact: CompanyFact }>): ReactNode {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  return (
    <div className="co-field">
      <span className="t-label">{t(technicalFieldLabel(fact.field))}</span>
      <div>
        <EvidenceMark
          value={fact.value}
          source={derivedSource(fact, locale, readerZone)}
        />
      </div>
    </div>
  );
}

/** technicalFieldLabel names one technical field in the reader's language. */
function technicalFieldLabel(field: string): MessageKey {
  switch (field) {
    case "mail_provider":
      return "co.factField.mail_provider";
    case "email_security":
      return "co.factField.email_security";
    case "hosting_provider":
      return "co.factField.hosting_provider";
    case "operated_service":
      return "co.factField.operated_service";
    default:
      return "co.factField.technology";
  }
}

/** noticeLanes keeps the lanes that gave no answer and so have a note. */
function noticeLanes(
  lanes: readonly TechnicalEnrichLane[],
): readonly TechnicalEnrichLane[] {
  return lanes.filter(
    (lane) =>
      lane.outcome === "failed" ||
      lane.outcome === "refused" ||
      lane.outcome === "not_configured",
  );
}

/**
 * LaneNotices says which sources did not answer.
 *
 * Worth a line because of what it means: a lane that failed left what it read
 * last time alone, so part of this card can be a week older than the rest, and
 * a reader deciding whether to trust "no webshop" deserves to know the
 * certificate log has been down.
 */
function LaneNotices({
  lanes,
}: Readonly<{ lanes: readonly TechnicalEnrichLane[] }>): ReactNode {
  const t = useT();
  const notices = noticeLanes(lanes);
  if (notices.length === 0) {
    return null;
  }
  return (
    <div className="co-facts-group">
      {notices.map((lane) => (
        <p key={lane.lane}>
          <Badge tone="warning">{t(laneLabel(lane.lane))}</Badge>{" "}
          {laneNotice(lane, t)}
        </p>
      ))}
    </div>
  );
}

/** What one lane that gave no answer says, by why it gave none. */
function laneNotice(
  lane: TechnicalEnrichLane,
  t: ReturnType<typeof useT>,
): string {
  const name = t(laneLabel(lane.lane));
  switch (lane.outcome) {
    case "refused":
      return t("co.tech.laneRefused");
    case "not_configured":
      return t("co.tech.laneNotSetUp", { lane: name });
    default:
      // A previous result is promised only where one was ever read.
      return t(
        lane.last_success_at ? "co.tech.laneFailed" : "co.tech.laneFailedFirst",
        { lane: name },
      );
  }
}

function laneLabel(lane: TechnicalEnrichLane["lane"]): MessageKey {
  switch (lane) {
    case "dns":
      return "co.tech.lane.dns";
    case "certlog":
      return "co.tech.lane.certlog";
    default:
      return "co.tech.lane.homepage";
  }
}
