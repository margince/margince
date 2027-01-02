// The forecast card: what read_forecast answered. A period's readings lead
// with the weighted figure, with each reading as a bar against the largest. A
// movement leads with the change and lists its causes.
//
// The input checks have no picture of their own, so they get a short verdict
// and leave the detail to the assistant. The card calls no tool itself.

import { askAssistant } from "../actions";
import { badge } from "../badge";
import { el } from "../bridge";
import { hero, share } from "../hero";
import { panel, panelBody, rowAction, viewRenderer } from "../parts";
import { refusalPanel } from "../summary";
import {
  asFiniteNumber,
  asList,
  asRecord,
  asText,
  type ToolCall,
  type Warning,
} from "../types";
import { ABSENT, compactMoney, day } from "../values";
import { inSentence, say, sayCount, type WordKey } from "../words";
import "../view.css";

/** render draws the card, keeping the reader's place across a redraw. */
export const render = viewRenderer(draw);

function draw(
  root: HTMLElement,
  data: unknown,
  _warnings: Warning[],
  call: ToolCall,
): void {
  root.replaceChildren();
  if (call.refusal !== null) {
    root.appendChild(refusalPanel(say("mcpApps.nothingToShow"), call.refusal));
    return;
  }
  const answer = asRecord(data);
  if ("weighted_minor" in answer) {
    root.appendChild(readingsCard(answer));
  } else if (Array.isArray(answer.buckets)) {
    root.appendChild(movementCard(answer));
  } else if ("readiness" in answer || "eligible_deals" in answer) {
    root.appendChild(checksCard(answer));
  } else if (Array.isArray(answer.data)) {
    root.appendChild(findingsCard(answer));
  } else if (Array.isArray(answer.sources)) {
    root.appendChild(
      sourcesCard(answer) ?? refusalPanel(say("mcpApps.nothingToShow"), null),
    );
  } else {
    root.appendChild(refusalPanel(say("mcpApps.nothingToShow"), null));
  }
}

type Bar = Readonly<{ label: string; value: number; shown: string }>;

/** bars draws each value as a bar against the largest, with its figure. */
function bars(rows: readonly Bar[]): HTMLElement {
  const most = Math.max(0, ...rows.map((r) => Math.abs(r.value)));
  const list = el("ul", "view-bars");
  for (const r of rows) {
    const item = el("li", "view-bar");
    item.append(
      el("span", "view-bar-label", r.label),
      share(most > 0 ? Math.abs(r.value) / most : 0, "flat"),
      el("span", "figure view-bar-figure", r.shown),
    );
    list.appendChild(item);
  }
  return list;
}

function readingsCard(answer: Record<string, unknown>): HTMLElement {
  const currency = answer.base_currency;
  const amount = (key: string) => asFiniteNumber(answer[key]) ?? 0;
  const shown = (key: string) => compactMoney(answer[key], currency);
  const from = day(answer.period_start);
  const to = day(answer.period_end);
  const period = say("mcpApps.fc.period", { from, to });
  const card = panel(say("mcpApps.fc.title"), {
    level: "h1",
    action: badge(period),
  });
  const body = panelBody();
  const eligible = asFiniteNumber(answer.eligible_count) ?? 0;
  const priced = asFiniteNumber(answer.priced_count) ?? 0;
  body.appendChild(
    hero({
      figure: shown("weighted_minor"),
      caption: say("mcpApps.fc.weighted"),
      sentence: say("mcpApps.fc.sentence", {
        won: shown("won_minor"),
        open: shown("open_minor"),
        deals: sayCount("mcpApps.dealCount", eligible),
      }),
      picture: bars([
        {
          label: say("reporting.movement.won"),
          value: amount("won_minor"),
          shown: shown("won_minor"),
        },
        {
          label: say("mcpApps.fc.likely"),
          value: amount("evidence_minor"),
          shown: shown("evidence_minor"),
        },
        {
          label: say("mcpApps.fc.open"),
          value: amount("open_minor"),
          shown: shown("open_minor"),
        },
      ]),
    }),
  );
  if (answer.scope_limited === true) {
    body.appendChild(el("p", "readings-floor", say("mcpApps.fc.scopeLimited")));
  }
  const note = asText(answer.coverage_note);
  if (note !== "") body.appendChild(el("p", "readings-floor", note));
  else if (priced < eligible) {
    body.appendChild(
      el(
        "p",
        "readings-floor",
        sayCount("mcpApps.fc.noAmount", eligible - priced, {
          total: eligible,
        }),
      ),
    );
  }
  body.appendChild(
    rowAction(say("mcpApps.fc.whatMoved"), () =>
      askAssistant(
        `What moved my forecast for ${from} to ${to}? Read the movement between its last two snapshots and name the deals behind it.`,
      ),
    ),
  );
  card.appendChild(body);
  return card;
}

/** bucketLabel names a cause of movement as the app's waterfall does. */
function bucketLabel(name: string): string {
  switch (name) {
    case "new":
      return say("reporting.movement.new");
    case "pulled_in":
      return say("reporting.movement.pulled_in");
    case "pushed_out":
      return say("reporting.movement.pushed_out");
    case "amount":
      return say("reporting.movement.amount");
    case "category":
      return say("reporting.movement.category");
    case "stage_weight":
      return say("reporting.movement.stage_weight");
    case "excluded":
      return say("mcpApps.fc.excluded");
    case "reinstated":
      return say("mcpApps.fc.reinstated");
    case "not_checked":
      return say("mcpApps.fc.notChecked");
    case "won":
      return say("reporting.movement.won");
    case "lost":
      return say("reporting.movement.lost");
    case "reopened_or_archived":
      return say("reporting.movement.reopened_or_archived");
    case "fx":
      return say("reporting.movement.fx");
    case "definition":
      return say("reporting.movement.definition");
    case "model":
      return say("reporting.movement.model");
    default:
      return say("mcpApps.fc.otherChanges");
  }
}

/** signedPercent states a change as a share of where it started. */
function signedPercent(change: number, opening: number): string {
  const rounded = Math.round((change / opening) * 100);
  return rounded > 0 ? `+${rounded}%` : `${rounded}%`;
}

/**
 * movementCard draws the change between two snapshots. The answer names no
 * currency, so the card states shares of the opening figure, never money.
 */
function movementCard(answer: Record<string, unknown>): HTMLElement {
  const opening = asFiniteNumber(answer.opening_minor) ?? 0;
  const closing = asFiniteNumber(answer.closing_minor) ?? 0;
  const buckets = asList(answer.buckets)
    .map(asRecord)
    .map((b) => ({
      label: bucketLabel(asText(b.name)),
      amount: asFiniteNumber(b.amount_minor) ?? 0,
      deals: asFiniteNumber(b.deal_count) ?? 0,
    }))
    .filter((b) => b.amount !== 0 || b.deals > 0)
    .sort((a, b) => Math.abs(b.amount) - Math.abs(a.amount));
  const moved = asList(answer.deals).length;
  const card = panel(say("mcpApps.fc.changes"), {
    level: "h1",
    action: badge(sayCount("mcpApps.dealCount", moved)),
  });
  const body = panelBody();
  const [largest] = buckets;
  body.appendChild(
    hero({
      figure:
        opening === 0
          ? String(moved)
          : signedPercent(closing - opening, opening),
      caption:
        opening === 0
          ? say("mcpApps.fc.dealsMoved")
          : say("mcpApps.fc.sinceOpening"),
      sentence:
        largest === undefined
          ? say("mcpApps.fc.unchanged")
          : say("mcpApps.fc.mostMoved", { label: largest.label }),
      ...(buckets.length > 0
        ? {
            picture: bars(
              buckets.map((b) => ({
                label: `${b.label} (${sayCount("mcpApps.dealCount", b.deals)})`,
                value: b.amount,
                shown:
                  opening === 0
                    ? String(b.deals)
                    : signedPercent(b.amount, opening),
              })),
            ),
          }
        : {}),
    }),
  );
  if (moved > 0) {
    body.appendChild(
      rowAction(say("mcpApps.fc.nameDeals"), () =>
        askAssistant(
          "Name the deals that moved my forecast between these two snapshots, biggest change first, with a link to each.",
        ),
      ),
    );
  }
  card.appendChild(body);
  return card;
}

/**
 * checksCard states whether the forecast's inputs can be trusted. A verdict on
 * records that changed since is shown as out of date, never as current.
 */
function checksCard(answer: Record<string, unknown>): HTMLElement {
  const verdict = readinessWords(asText(answer.readiness));
  const freshness = asRecord(answer.freshness);
  const stale = asText(freshness.state) === "out_of_date";
  const card = panel(say("mcpApps.fc.inputs"), {
    level: "h1",
    action: stale
      ? badge(say("mcpApps.fc.outOfDate"), "warning")
      : badge(verdict.label, verdict.tone),
  });
  const deals = asFiniteNumber(answer.eligible_deals);
  const changed = asFiniteNumber(freshness.changed_deals) ?? 0;
  const sentences = [
    stale
      ? say("mcpApps.fc.stale", {
          changed:
            changed > 0 ? ` (${sayCount("mcpApps.dealCount", changed)})` : "",
          verdict: inSentence(verdict.label),
        })
      : verdict.sentence,
    deals === null ? undefined : sayCount("mcpApps.fc.checkRead", deals),
  ].filter((sentence) => sentence !== undefined && sentence !== "");
  if (sentences.length > 0) {
    const body = panelBody();
    body.appendChild(el("p", "intro", sentences.join(" ")));
    card.appendChild(body);
  }
  return card;
}

function readinessWords(readiness: string): {
  label: string;
  tone: "success" | "warning" | "danger" | "default";
  sentence?: string;
} {
  switch (readiness) {
    case "ready":
      return { label: say("mcpApps.fc.ready"), tone: "success" };
    case "ready_with_exceptions":
      return { label: say("mcpApps.fc.readyExceptions"), tone: "warning" };
    case "needs_review":
      return { label: say("mcpApps.fc.needsReview"), tone: "danger" };
    default:
      return {
        label: say("mcpApps.fc.notChecked"),
        tone: "default",
        sentence: say("mcpApps.fc.incomplete"),
      };
  }
}

/** words turns a stored name such as stage_weight into reading words. */
function words(name: string): string {
  return upperFirst(name.replaceAll("_", " "));
}

function upperFirst(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** The app's own words for the check types, severities, sources and source
 *  states the server names. A value not listed reads through `words`. */
const FINDING_TYPE: Readonly<Record<string, WordKey>> = {
  unlinked_signal: "review.unlinkedSignal",
  close_past: "review.closePast",
  close_unconfirmed: "review.closeUnconfirmed",
  close_pushed: "review.closePushed",
  amount_vs_offer: "review.amountVsOffer",
  amount_vs_contract: "review.amountVsContract",
  no_next_step: "review.noNextStep",
  no_economic_buyer: "review.noEconomicBuyer",
  buyer_silent: "review.buyerSilent",
  commit_unpriced: "review.commitUnpriced",
  stage_exit_unmet: "review.stageExitUnmet",
  forecast_call_moved: "review.forecastCallMoved",
  duplicate_motion: "review.duplicateMotion",
  deal_undecided: "review.dealUndecided",
};
const DECISION_REASON: Readonly<Record<string, WordKey>> = {
  unanswered_request: "review.decision.unanswered",
  refused_then_contact: "review.decision.refused",
  cold_outreach: "review.decision.cold",
  expired_offer: "review.decision.expired",
  silent_close_off: "review.decision.silentOff",
};
const SEVERITY: Readonly<Record<string, WordKey>> = {
  low: "review.severityLow",
  medium: "review.severityMedium",
  high: "review.severityHigh",
};
const SOURCE: Readonly<Record<string, WordKey>> = {
  mail: "review.source.mail",
  calendar: "review.source.calendar",
  documents: "review.source.documents",
  contracts: "review.source.contracts",
  offers: "review.source.offers",
  incumbent: "review.source.incumbent",
};
const SOURCE_STATE: Readonly<Record<string, WordKey>> = {
  checked: "analytics.covChecked",
  stale: "analytics.covStale",
  unavailable: "analytics.covUnavailable",
  permission_limited: "analytics.covPermissionLimited",
  not_connected: "analytics.covNotConnected",
};

function known(table: Readonly<Record<string, WordKey>>, wire: string): string {
  const key = Object.hasOwn(table, wire) ? table[wire] : undefined;
  return key === undefined ? words(wire) : say(key);
}

/** Why no rule settles a deal, and when it is looked at again. */
function decisionLines(finding: Record<string, unknown>): string[] {
  const observed = asRecord(finding.observed);
  const reason = asText(observed.reason);
  const key = Object.hasOwn(DECISION_REASON, reason)
    ? DECISION_REASON[reason]
    : undefined;
  const lines = key ? [say(key, { days: String(observed.days ?? "") })] : [];
  const review = day(finding.review_at);
  if (review !== ABSENT) {
    lines.push(say("review.decision.reviewOn", { date: review }));
  }
  return lines;
}

/** findingsCard lists what the inputs still need, most material first. */
function findingsCard(answer: Record<string, unknown>): HTMLElement {
  const findings = asList(answer.data).map(asRecord);
  const card = panel(say("mcpApps.fc.items"), {
    level: "h1",
    action: badge(sayCount("mcpApps.fc.finding", findings.length)),
  });
  if (findings.length === 0) return card;
  const body = panelBody();
  const list = el("ul", "context-lines");
  for (const finding of findings.slice(0, 5)) {
    const item = el("li", "context-line");
    const severity = known(SEVERITY, asText(finding.severity));
    item.append(
      el("p", "context-line-text", known(FINDING_TYPE, asText(finding.type))),
      el(
        "p",
        "meta",
        asFiniteNumber(finding.affected_minor) === null
          ? severity
          : say("mcpApps.fc.atStake", {
              severity,
              amount: compactMoney(finding.affected_minor, finding.currency),
            }),
      ),
    );
    for (const line of decisionLines(finding)) {
      item.appendChild(el("p", "meta", line));
    }
    list.appendChild(item);
  }
  body.appendChild(list);
  body.appendChild(
    rowAction(say("mcpApps.fc.walk"), () =>
      askAssistant(
        "Walk me through what my forecast’s inputs still need, most material first, and what to fix.",
      ),
    ),
  );
  card.appendChild(body);
  return card;
}

/** sourcesCard says which sources the last check read, and how far. */
function sourcesCard(answer: Record<string, unknown>): HTMLElement | null {
  const sources = asList(answer.sources).map(asRecord);
  const asOf = day(answer.as_of);
  if (sources.length === 0 && asOf === ABSENT) return null;
  const card = panel(say("mcpApps.fc.sources"), {
    level: "h1",
    action: badge(asOf),
  });
  if (sources.length === 0) return card;
  const body = panelBody();
  const list = el("ul", "context-lines");
  for (const source of sources) {
    const through = day(source.checked_through);
    const item = el("li", "context-line");
    item.append(
      el(
        "p",
        "context-line-text",
        upperFirst(known(SOURCE, asText(source.source))),
      ),
      el(
        "p",
        "meta",
        asText(source.state) === "checked" && through !== ABSENT
          ? say("mcpApps.fc.checkedThrough", { date: through })
          : known(SOURCE_STATE, asText(source.state)),
      ),
    );
    list.appendChild(item);
  }
  body.appendChild(list);
  card.appendChild(body);
  return card;
}
