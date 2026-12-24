// The attention card: what read_attention answered, led by the figure that
// matters and a picture of its parts, then a ranked list a reader scans. One
// tool answers three questions, and the answer's shape says which: deals
// slipping this week, relationships at risk, or promises still open.
//
// Each row's "Catch me up" puts the follow-up question in the chat. The card
// calls no tool itself, so it declares no actions.

import { monogramOf } from "../../design-system/avatarfallback";
import { formatDueCompact, isRenderableZone } from "../../format/format.dates";
import { sumMinor } from "../../format/minorsum";
import { UTC_ZONE } from "../../format/timezone";
import { askAssistant } from "../actions";
import { badge } from "../badge";
import { el } from "../bridge";
import { hero, type Part, ring, segments, share } from "../hero";
import { arrowAction, avatar, panel, panelBody, viewRenderer } from "../parts";
import { refusalPanel } from "../summary";
import {
  asFiniteNumber,
  asList,
  asRecord,
  asText,
  type ToolCall,
  type Warning,
} from "../types";
import { compactMoney, money } from "../values";
import { hostLang, say, sayCount } from "../words";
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
  if (Array.isArray(answer.commitments)) {
    root.appendChild(commitmentsCard(answer));
  } else if ("deals_scanned" in answer) {
    root.appendChild(atRiskCard(answer));
  } else if (Array.isArray(answer.deals)) {
    root.appendChild(slippingCard(answer));
  } else {
    root.appendChild(refusalPanel(say("mcpApps.nothingToShow"), null));
  }
}

/** The card's frame: a head with the count, and a body for the lead. */
function frame(
  title: string,
  count: number,
): { card: HTMLElement; body: HTMLElement } {
  const card = panel(title, { level: "h1", action: badge(String(count)) });
  const body = panelBody();
  card.appendChild(body);
  return { card, body };
}

type Row = Readonly<{
  marker: HTMLElement;
  name: string;
  reasons: HTMLElement[];
  figure?: string;
  bar?: HTMLElement;
  urgent?: boolean;
  question: string;
}>;

/** A ranked row: the marker, what it is and why, its figure, and the door. */
function row(r: Row): HTMLElement {
  const item = el("li", "attention-row");
  if (r.urgent === true) item.dataset.urgent = "";
  const text = el("div", "attention-text");
  const why = el("div", "attention-reasons");
  why.append(...r.reasons);
  const name = el("p", "name attention-name");
  name.append(el("span", "attention-mark"), r.name);
  text.append(name, why);
  const end = el("div", "attention-end");
  if (r.figure !== undefined) {
    end.appendChild(el("span", "figure attention-figure", r.figure));
  }
  if (r.bar !== undefined) end.appendChild(r.bar);
  item.append(
    r.marker,
    text,
    end,
    arrowAction(say("mcpApps.att.catchMe", { name: r.name }), () =>
      askAssistant(r.question),
    ),
  );
  return item;
}

/** A deal's tile: its monogram on a quiet square, as a list of companies
 *  reads in the app. */
function dealTile(name: string): HTMLElement {
  const node = el("span", "attention-tile", monogramOf(name, "deal"));
  node.setAttribute("aria-hidden", "true");
  return node;
}

/** reasonLine is one reason an item is on the card, in the server's words,
 *  which are written in the workspace's own language. */
function reasonLine(words: string): HTMLElement {
  return el("span", "meta attention-reason", words);
}

function slippingCard(answer: Record<string, unknown>): HTMLElement {
  const deals = asList(answer.deals).map(asRecord);
  const { card, body } = frame(say("mcpApps.att.slipTitle"), deals.length);
  if (deals.length === 0) {
    body.appendChild(el("p", "intro", say("mcpApps.att.slipNone")));
    return card;
  }
  const stake = atStake(deals);
  const quiet = deals.filter((d) =>
    asList(d.evidence).some((e) =>
      [
        "deal.last_activity_at",
        "deal.created_at",
        "activity.stakeholder",
      ].includes(asText(asRecord(e).source)),
    ),
  ).length;
  body.appendChild(
    hero({
      figure: stake.figure,
      caption:
        stake.total === null
          ? say("mcpApps.att.slipCaption")
          : say("mcpApps.att.atStake"),
      sentence: `${sayCount("mcpApps.att.slipping", deals.length)} ${sayCount("mcpApps.att.quiet", quiet)}`,
      ...(stake.parts.length > 1 ? { picture: segments(stake.parts) } : {}),
    }),
  );
  const list = el("ol", "attention-list");
  deals.forEach((deal, index) => {
    const name = asText(deal.name) || say("mcpApps.att.unnamedDeal");
    const asked = asText(deal.name) || "Unnamed deal";
    const amount = asFiniteNumber(deal.amount_minor);
    const rank = asFiniteNumber(deal.rank) ?? index + 1;
    list.appendChild(
      row({
        marker: dealTile(name),
        name,
        reasons: asList(deal.evidence)
          .map(asRecord)
          .map((e) => reasonLine(asText(e.snippet))),
        ...(amount === null
          ? {}
          : { figure: money(deal.amount_minor, deal.currency) }),
        ...(amount === null || stake.total === null || stake.total <= 0
          ? {}
          : { bar: share(amount / stake.total, "flat") }),
        urgent: rank === 1,
        question: `Catch me up on the deal “${asked}” (${asText(deal.deal_id)}): what happened, and what is my next step?`,
      }),
    );
  });
  card.appendChild(list);
  return card;
}

/** What is at stake: one total, and each deal's part of it, when every deal
 *  has an amount in one currency. Otherwise there is no total to state. */
function atStake(deals: Record<string, unknown>[]): {
  figure: string;
  total: number | null;
  parts: Part[];
} {
  const priced = deals.filter(
    (d) => asFiniteNumber(d.amount_minor) !== null && asText(d.currency) !== "",
  );
  const currencies = new Set(priced.map((d) => asText(d.currency)));
  const [only] = [...currencies];
  if (
    priced.length !== deals.length ||
    currencies.size !== 1 ||
    only === undefined
  ) {
    return { figure: String(deals.length), total: null, parts: [] };
  }
  const total = sumMinor(
    priced.map((d) => asFiniteNumber(d.amount_minor) ?? 0),
  );
  // A sum past the exact range would draw a wrong figure; the count stands in.
  if (total === undefined) {
    return { figure: String(deals.length), total: null, parts: [] };
  }
  const parts: Part[] = priced.map((d, i) => ({
    label: asText(d.name) || say("mcpApps.att.unnamedDeal"),
    value: asFiniteNumber(d.amount_minor) ?? 0,
    shown: compactMoney(d.amount_minor, only),
    tone: i === 0 ? "warning" : "neutral",
  }));
  return { figure: compactMoney(total, only), total, parts };
}

function atRiskCard(answer: Record<string, unknown>): HTMLElement {
  const deals = asList(answer.deals).map(asRecord);
  const scanned = asFiniteNumber(answer.deals_scanned) ?? 0;
  const { card, body } = frame(say("mcpApps.att.riskTitle"), deals.length);
  const floor =
    answer.truncated === true
      ? sayCount("mcpApps.att.stopped", scanned)
      : answer.coverage_withheld === true
        ? say("mcpApps.att.withheld")
        : undefined;
  body.appendChild(
    hero({
      figure: String(deals.length),
      caption: sayCount("mcpApps.att.ofDeals", scanned),
      sentence:
        deals.length === 0
          ? floor === undefined
            ? say("mcpApps.att.riskNone")
            : say("mcpApps.att.riskNoneChecked")
          : say("mcpApps.att.riskSome"),
      picture: segments([
        {
          label: say("mcpApps.att.atRisk"),
          value: deals.length,
          tone: "warning",
        },
        {
          label: say("mcpApps.att.covered"),
          value: Math.max(0, scanned - deals.length),
          tone: "neutral",
        },
      ]),
    }),
  );
  if (floor !== undefined) body.appendChild(el("p", "readings-floor", floor));
  if (deals.length === 0) return card;
  const list = el("ol", "attention-list");
  deals.forEach((deal) => {
    const name = asText(deal.name) || say("mcpApps.att.unnamedDeal");
    const asked = asText(deal.name) || "Unnamed deal";
    list.appendChild(
      row({
        marker: dealTile(name),
        name,
        reasons: asList(deal.risks).map(asRecord).map(riskLine),
        question: `Catch me up on the deal “${asked}” (${asText(deal.deal_id)}): who does my team know there, and how can my team widen its reach there?`,
      }),
    );
  });
  card.appendChild(list);
  return card;
}

function riskLine(risk: Record<string, unknown>): HTMLElement {
  const names = asList(risk.contacts)
    .map((c) => asText(asRecord(c).name))
    .filter((n) => n !== "");
  const summary = asText(risk.summary);
  return reasonLine(
    names.length > 0 ? `${summary} (${names.join(", ")})` : summary,
  );
}

function commitmentsCard(answer: Record<string, unknown>): HTMLElement {
  const promises = asList(answer.commitments).map(asRecord);
  const count = (s: string) =>
    promises.filter((p) => asText(p.state) === s).length;
  const overdue = count("overdue");
  const unowned = promises.filter((p) => asText(p.assignee_name) === "").length;
  const { card, body } = frame(say("mcpApps.att.commitTitle"), promises.length);
  if (promises.length === 0) {
    body.appendChild(el("p", "intro", say("mcpApps.att.commitNone")));
    return card;
  }
  const parts: Part[] = [
    { label: say("mcpApps.att.overdue"), value: overdue, tone: "danger" },
    {
      label: say("mcpApps.att.comingUp"),
      value: count("upcoming"),
      tone: "accent",
    },
    {
      label: say("mcpApps.att.noDate"),
      value: count("undated"),
      tone: "neutral",
    },
  ];
  body.appendChild(
    hero({
      figure: String(overdue),
      caption: say("mcpApps.att.overdueCaption"),
      sentence:
        unowned === 0
          ? say("mcpApps.att.allOwned")
          : sayCount("mcpApps.att.unowned", unowned),
      beside: ring(parts, String(promises.length), say("mcpApps.att.open")),
    }),
  );
  const list = el("ol", "attention-list");
  // The installation's zone, where a due date is a day. An answer from a
  // server older than the field names none, and UTC is what it judged in.
  const zone = isRenderableZone(asText(answer.time_zone))
    ? asText(answer.time_zone)
    : UTC_ZONE;
  for (const promise of promises) list.appendChild(promiseRow(promise, zone));
  card.appendChild(list);
  return card;
}

function promiseRow(
  promise: Record<string, unknown>,
  zone: string,
): HTMLElement {
  const subject = asText(promise.subject) || say("mcpApps.att.aCommitment");
  const asked = asText(promise.subject) || "A commitment";
  const owner = asText(promise.assignee_name);
  const status = el("span", "meta attention-status");
  status.append(dueBadge(promise, zone), " ");
  status.append(
    owner === "" ? badge(say("mcpApps.att.nobodyOwns"), "warning") : owner,
  );
  const reasons = [status];
  const about = asList(promise.about)
    .map((a) => asText(asRecord(a).name))
    .filter((n) => n !== "");
  if (about.length > 0) {
    reasons.push(
      reasonLine(say("mcpApps.att.forAbout", { names: about.join(", ") })),
    );
  }
  const quote = asText(promise.quote);
  if (quote !== "") reasons.push(el("p", "attention-quote", quote));
  return row({
    marker: avatar(owner === "" ? "?" : owner, asText(promise.assignee_id)),
    name: subject,
    reasons,
    urgent: asText(promise.state) === "overdue",
    question: `Catch me up on the commitment “${asked}”${about.length > 0 ? ` to ${about.join(", ")}` : ""} (${promiseRef(promise)}): where does it stand, and what should happen next?`,
  });
}

/** promiseRef names the record a promise lives on, so two promises worded
 *  alike still reach the assistant as two. */
function promiseRef(promise: Record<string, unknown>): string {
  const task = asText(promise.task_id);
  return task !== ""
    ? `task_id ${task}`
    : `claim_id ${asText(promise.claim_id)}`;
}

// The chosen clock a promise's task was given, when the read served one.
function dueIntentOf(
  promise: Record<string, unknown>,
): { wall_clock: string; timezone: string } | undefined {
  const intent = asRecord(promise.due_intent);
  const wall = asText(intent.wall_clock);
  const zone = asText(intent.timezone);
  return wall !== "" && zone !== ""
    ? { wall_clock: wall, timezone: zone }
    : undefined;
}

// The due date as every task screen prints it: the day in the installation's
// zone, with the time of day only for a promise that has one.
function dueBadge(promise: Record<string, unknown>, zone: string): HTMLElement {
  const at = asText(promise.due_at);
  const due =
    at === "" || Number.isNaN(Date.parse(at))
      ? ""
      : formatDueCompact(
          at,
          promise.due_has_time === true,
          hostLang(),
          zone,
          dueIntentOf(promise),
        );
  switch (asText(promise.state)) {
    case "overdue": {
      const days = asFiniteNumber(promise.days_overdue) ?? 0;
      return badge(
        days === 0
          ? say("mcpApps.att.late")
          : sayCount("mcpApps.att.daysLate", days),
        "danger",
      );
    }
    case "upcoming":
      return badge(
        due === ""
          ? say("mcpApps.att.comingUp")
          : say("mcpApps.att.due", { date: due }),
      );
    default:
      return badge(say("mcpApps.att.noDate"));
  }
}
