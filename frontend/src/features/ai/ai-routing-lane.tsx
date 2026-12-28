// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { DataTable } from "../../design-system/datatable";
import { ErrorLine } from "../../design-system/errorline";
import { KeyedName } from "../../design-system/keyedname";
import { Popover } from "../../design-system/popover";
import { RowOpen } from "../../design-system/rowopen";
import { formatDateTime, formatNumber } from "../../format/format";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import type { ModelCatalogue, ModelLane } from "../../lib/ai-models";
import { providerName } from "../../lib/ai-provider-names";
import {
  DECIDE_PREMIUM_RUNG,
  DECIDE_RUNG,
  tierLabel,
} from "../../lib/ai-tier-label";
import { useViewerZone } from "../../lib/viewerzone";
import {
  TierCallsLine,
  TierSwitchedBadge,
  TierSwitchedLine,
} from "./ai-call-figures";
import { callCodeName, gaveUpLabel } from "./ai-decision-labels";
import { laneGloss, priceLabel, servingSort } from "./ai-routing-lane-text";
import { TermChip } from "./ai-terms";

// The Model tiers table: one row per lane the routing document binds. Those
// are the tiers, the embedder and the optional decision models. Each row joins
// the health rung that lane's calls are counted under. Apart from the card that holds it,
// because a row is a reading of one binding and knows nothing of the document
// around it.

type Rung = components["schemas"]["AiRungHealth"];
type Health = components["schemas"]["AiHealth"];
type Feature = components["schemas"]["AiFeatureRoute"];
type T = ReturnType<typeof useT>;

// The rung each off-ladder lane stamps on its calls (embedlane.go, decide.go).
const RUNG_OF: Readonly<Record<string, string>> = {
  embeddings: "embed",
  decisions: DECIDE_RUNG,
  premium_decisions: DECIDE_PREMIUM_RUNG,
};

// The decision tier each decision lane answers; a feature counts on the lane
// of its own tier only.
const DECISION_TIER_OF: Readonly<Record<string, string>> = {
  decisions: "default",
  premium_decisions: "premium",
};

/**
 * Whether a feature's calls run on this lane. A decision-first task counts on
 * its decision tier's lane and on its leading tier. It starts on the decision
 * model and falls through to that tier, so each row answers "what runs here".
 */
function runsOn(laneName: string, feature: Feature): boolean {
  const tier = DECISION_TIER_OF[laneName];
  if (tier === undefined) return feature.leading_tier === laneName;
  return (
    feature.decision_first && (feature.decision_tier ?? "default") === tier
  );
}

/** A lane the document leaves out, offered as a row to add it. */
export type AddableLane = Readonly<{
  name: string;
  lane: ModelLane;
  testId: string;
  onAdd: () => void;
}>;

function rungOf(laneName: string): string {
  return RUNG_OF[laneName] ?? laneName;
}

// The lane behind a rung nothing on the page binds, named as its lane would
// be: a health-only reader meets `embed` as "embeddings", the word the routing
// document and every gloss use.
function laneNameOf(rung: string): string {
  return (
    Object.keys(RUNG_OF).find((laneName) => RUNG_OF[laneName] === rung) ?? rung
  );
}

export type Lane = Readonly<{
  name: string;
  lane: ModelLane;
  binding?: {
    provider: string;
    model: string;
    base_url?: string;
    routing?: components["schemas"]["AiOpenRouterRouting"];
  };
  // What Edit opens; absent for a lane this reader may see and not bind.
  onEdit?: () => void;
  testId?: string;
}>;

type Row = Readonly<{
  lane: Lane;
  rung: Rung | undefined;
  tasks: number | undefined;
  // What Add opens, on a lane the document leaves out.
  onAdd?: () => void;
}>;

/**
 * Health and tasks are reads with their own grants; each half stays silent when
 * its read is not this reader's: an absent dot is not "healthy", and an absent
 * count is not "unused". A row with no binding is a rung that still receives
 * calls after its lane left the document, or one whose bindings this reader
 * may not see.
 */
export function TiersTable({
  lanes,
  health,
  features,
  catalogue,
  canManage,
  addable = [],
}: Readonly<{
  lanes: readonly Lane[];
  health: Health | undefined;
  features: readonly Feature[] | undefined;
  catalogue: ModelCatalogue;
  canManage: boolean;
  // The optional lanes the document leaves out.
  addable?: readonly AddableLane[];
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const rows = tierRows(lanes, health, features, addable);
  const opener = (row: Row) =>
    row.onAdd ? (canManage ? row.onAdd : undefined) : row.lane.onEdit;
  const opens = rows.some((row) => opener(row) !== undefined);
  return (
    <DataTable<Row>
      bleed
      fold
      label={t("aiRouting.title")}
      rows={rows}
      rowKey={(row) => row.lane.name}
      rowTestId={(row) => row.lane.testId ?? `ai-routing-tier-${row.lane.name}`}
      onRowClick={opens ? (row) => opener(row)?.() : undefined}
      rowOpens={(row) => opener(row) !== undefined}
      columns={[
        {
          key: "tier",
          header: t("aiTerms.tier"),
          render: (row) => <TierCell row={row} health={health} />,
        },
        {
          key: "model",
          header: t("aiRouting.model.label"),
          grow: true,
          render: (row) =>
            row.onAdd ? (
              <span className="t-sub">{absentLabel(row.lane.name, t)}</span>
            ) : (
              <BindingCell row={row} catalogue={catalogue} />
            ),
        },
        {
          key: "tasks",
          header: t("aiRouting.colTasks"),
          align: "end",
          render: (row) =>
            row.tasks === undefined ? null : (
              <TermChip term="task">
                {plural("aiRouting.taskCount", row.tasks, {
                  count: formatNumber(row.tasks, locale),
                })}
              </TermChip>
            ),
        },
        ...(opens
          ? [
              {
                key: "open",
                header: t("table.actions"),
                headerHidden: true,
                align: "end" as const,
                fold: "end" as const,
                render: (row: Row) => (
                  <OpenVerb
                    row={row}
                    canManage={canManage}
                    onOpen={opener(row)}
                  />
                ),
              },
            ]
          : []),
      ]}
    />
  );
}

function tierRows(
  lanes: readonly Lane[],
  health: Health | undefined,
  features: readonly Feature[] | undefined,
  addable: readonly AddableLane[],
): Row[] {
  const known = new Set(lanes.map((l) => rungOf(l.name)));
  return [
    ...lanes.map((lane) => ({
      lane,
      rung: health?.rungs.find((r) => r.tier === rungOf(lane.name)),
      tasks: features?.filter((f) => runsOn(lane.name, f)).length,
    })),
    ...(health?.rungs ?? [])
      .filter((r) => !known.has(r.tier))
      .map((rung) => ({
        lane: { name: laneNameOf(rung.tier), lane: "chat" as const },
        rung,
        tasks: undefined,
      })),
    ...addable.map(({ name, lane, testId, onAdd }) => ({
      lane: { name, lane, testId },
      rung: undefined,
      tasks: undefined,
      onAdd,
    })),
  ];
}

function absentLabel(laneName: string, t: T): string {
  return laneName === "premium_decisions"
    ? t("aiRouting.decisions.absentPremium")
    : t("aiRouting.decisions.absent");
}

function addLabel(laneName: string, t: T): string {
  return laneName === "premium_decisions"
    ? t("aiRouting.decisions.addPremium")
    : t("aiRouting.decisions.add");
}

function TierCell({
  row,
  health,
}: Readonly<{ row: Row; health: Health | undefined }>) {
  const t = useT();
  const { lane, rung, onAdd } = row;
  const gloss = laneGloss(lane.name, t);
  return (
    <span className="ai-tier-who">
      {health && !onAdd && (
        <HealthDot
          lane={lane.name}
          rung={rung}
          health={health}
          sort={servingSort(lane.binding, t)}
        />
      )}
      <CellStack>
        <span>{tierLabel(lane.name, t)}</span>
        {gloss && <span className="t-caption ai-tier-gloss">{gloss}</span>}
      </CellStack>
    </span>
  );
}

function BindingCell({
  row,
  catalogue,
}: Readonly<{ row: Row; catalogue: ModelCatalogue }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { lane, rung } = row;
  const { binding } = lane;
  if (!binding) {
    return failing(rung) ? (
      <ErrorLine inline>{failure(rung, t, plural, locale)}</ErrorLine>
    ) : (
      <Badge>{t("aiRouting.notBound")}</Badge>
    );
  }
  // A bound model the sheet cannot price says so, in the price's own place: a
  // blank line reads as a price of nothing.
  const price =
    priceLabel(
      catalogue,
      binding.provider,
      binding.model,
      lane.lane,
      locale,
      t,
    ) || t("aiRouting.noPrice");
  return (
    <span className="ai-tier-binding">
      <span className="ai-tier-modelline">
        <TermChip term="provider">{providerName(binding.provider, t)}</TermChip>
        <span className="ai-tier-model">{binding.model}</span>
        <TierSwitchedBadge tier={rungOf(lane.name)} />
      </span>
      {failing(rung) ? (
        <ErrorLine inline>{failure(rung, t, plural, locale)}</ErrorLine>
      ) : (
        <span className="t-caption">{price}</span>
      )}
    </span>
  );
}

function failing(rung: Rung | undefined): rung is Rung {
  return rung !== undefined && !rung.healthy;
}

function failure(
  rung: Rung,
  t: T,
  plural: ReturnType<typeof usePlural>,
  locale: Locale,
): string {
  return [
    plural("aiHealth.callCounts", rung.calls, {
      count: formatNumber(rung.calls, locale),
      failures: formatNumber(rung.failures, locale),
    }),
    rung.last_sentinel ? gaveUpLabel(rung.last_sentinel, t) : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

function OpenVerb({
  row,
  canManage,
  onOpen,
}: Readonly<{
  row: Row;
  canManage: boolean;
  onOpen: (() => void) | undefined;
}>) {
  const t = useT();
  if (!onOpen) return null;
  return (
    <RowOpen
      label={
        row.onAdd
          ? addLabel(row.lane.name, t)
          : t(canManage ? "aiRouting.editNamed" : "aiRouting.openNamed", {
              name: tierLabel(row.lane.name, t),
            })
      }
      opensDialog
      onOpen={onOpen}
    />
  );
}

// One dot per lane: green when it answered, red when it did not, grey when it
// took no calls in the window. It opens a popover with the numbers behind it,
// the same way the decision table explains its fallback rate. Its name leads
// with the lane, so seven dots read as seven different controls.
function HealthDot({
  lane,
  rung,
  health,
  sort,
}: Readonly<{
  lane: string;
  rung: Rung | undefined;
  health: Health;
  sort?: string;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const state = !rung ? "idle" : rung.healthy ? "ok" : "bad";
  const reading = !rung
    ? t("aiHealth.noCalls", {
        hours: formatNumber(health.window_hours, locale),
      })
    : rung.healthy
      ? t("aiHealth.answering")
      : t("aiHealth.notAnswering");
  return (
    <Popover
      label={
        <>
          <span
            className={`ai-health-dot ai-health-dot-${state}`}
            aria-hidden
          />
          <span className="sr-only">{`${tierLabel(lane, t)}: ${reading}`}</span>
        </>
      }
    >
      <p>{reading}</p>
      {rung && (
        <>
          <p>
            {plural("aiHealth.callCounts", rung.calls, {
              count: formatNumber(rung.calls, locale),
              failures: formatNumber(rung.failures, locale),
            })}
          </p>
          <p>
            {t("aiRouting.median", {
              ms: formatNumber(rung.median_latency_ms, locale),
            })}
          </p>
          {rung.last_call_at && (
            <p>
              {t("aiRouting.lastResponse", {
                when: formatDateTime(rung.last_call_at, locale, zone),
              })}
            </p>
          )}
          {rung.last_sentinel && (
            <KeyedName
              name={callCodeName(rung.last_sentinel, t)}
              code={rung.last_sentinel}
            />
          )}
        </>
      )}
      <p>
        <TierCallsLine tier={rungOf(lane)} sort={sort} />
      </p>
      <TierSwitchedLine tier={rungOf(lane)} />
    </Popover>
  );
}
