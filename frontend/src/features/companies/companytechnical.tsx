import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Button } from "../../design-system/atoms";
import { EvidenceMark } from "../../design-system/evidencemark";
import { Server } from "../../design-system/icons";
import { QueryGate } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { throwProblem } from "../../lib/problem";
import { useCompanyFacts } from "./companyfacts.query";
import { RecordRow } from "./companyrecordrow";
import { useDerivedSource } from "./evidencesource";

type CompanyFact = components["schemas"]["CompanyFact"];
type TechnicalEnrichLane = components["schemas"]["TechnicalEnrichLane"];

/**
 * The kinds of value a technical lookup finds, in reading order.
 *
 * Not parted by source: a corrected value has the source `human`, and would
 * then belong to no list.
 */
const TECHNICAL_KINDS: readonly Readonly<{
  field: string;
  label: MessageKey;
}>[] = [
  { field: "mail_provider", label: "co.factField.mail_provider" },
  { field: "email_security", label: "co.factField.email_security" },
  { field: "technology", label: "co.tech.web" },
  { field: "operated_service", label: "co.tech.services" },
  { field: "hosting_provider", label: "co.tech.hosting" },
];

/** isTechnicalFact reports whether a fact belongs to the technical profile. */
export function isTechnicalFact(fact: CompanyFact): boolean {
  return (
    fact.category === "signal" &&
    TECHNICAL_KINDS.some((kind) => kind.field === fact.field)
  );
}

/**
 * What a company publicly runs, each value with the record that proved it.
 * It has no button: the read of the website queues the lookup.
 */
export function TechnicalProfilePanel({
  companyId,
}: Readonly<{ companyId: string }>): ReactNode {
  const t = useT();
  const facts = useCompanyFacts(companyId);

  // 204 means "never looked up", which is no failure. Read once, not polled:
  // this row starts no lookup it could wait for.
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

  return (
    <RecordRow icon={<Server />} title={t("co.tech.title")}>
      <QueryGate query={facts} pendingLabel={t("co.tech.title")}>
        {(rows) => (
          <TechnicalValues
            facts={rows.filter(isTechnicalFact)}
            lanes={lanes.data?.lanes ?? []}
            lanesFailed={lanes.isError}
            lanesPending={lanes.isPending}
          />
        )}
      </QueryGate>
    </RecordRow>
  );
}

function TechnicalValues({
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
  if (facts.length > 0) {
    return (
      <>
        <dl className="co-tech">
          {TECHNICAL_KINDS.map((kind) => {
            const held = facts.filter((fact) => fact.field === kind.field);
            return held.length > 0 ? (
              <TechnicalKind
                key={kind.field}
                label={t(kind.label)}
                facts={held}
              />
            ) : null;
          })}
        </dl>
        <LaneNotices lanes={lanes} />
      </>
    );
  }
  const notices = noticeLanes(lanes);
  if (notices.some((lane) => lane.outcome !== "not_configured")) {
    return <LaneNotices lanes={lanes} />;
  }
  return (
    <SurfaceState
      state={emptyState(lanesPending, lanesFailed)}
      emptyLabel={t(
        notices.length > 0 ? "co.tech.notSetUp" : "co.record.noTechnology",
      )}
      loadingLabel={t("co.tech.title")}
    >
      {null}
    </SurfaceState>
  );
}

function emptyState(pending: boolean, failed: boolean) {
  if (pending) {
    return "loading";
  }
  return failed ? "unavailable" : "empty";
}

const SHOWN = 6;

function TechnicalKind({
  label,
  facts,
}: Readonly<{ label: string; facts: readonly CompanyFact[] }>): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const sourceOf = useDerivedSource();
  const [open, setOpen] = useState(false);
  const rest = facts.length - SHOWN;
  const count = formatNumber(rest, locale);
  return (
    <div>
      <dt className="t-caption">{label}</dt>
      <dd className="co-tech-value">
        <ul className="co-tech-values">
          {(open ? facts : facts.slice(0, SHOWN)).map((fact) => (
            <li key={fact.value_key}>
              <EvidenceMark value={fact.value} source={sourceOf(fact)} />
            </li>
          ))}
          {rest > 0 && (
            <li>
              <Button
                variant="link"
                aria-expanded={open}
                aria-label={
                  open
                    ? t("co.facts.fewerOf", { kind: label })
                    : plural("co.facts.moreOf", rest, { count, kind: label })
                }
                onClick={() => setOpen(!open)}
              >
                {open
                  ? t("co.facts.showLess")
                  : plural("tasks.moreLinks", rest, { count })}
              </Button>
            </li>
          )}
        </ul>
      </dd>
    </div>
  );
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
 * Which sources did not answer. A failed one keeps its last values, so some of
 * the row can be older than the rest.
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
    <div className="co-tech-notes">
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
