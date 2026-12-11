// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo } from "react";
import {
  currentParams,
  type UrlParams,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import {
  ACCOUNT_STEP,
  CHANNEL_STEPS,
  type ConnectedVia,
  CUSTOMER_CHANNELS,
  type CustomerChannel,
  needsAccount,
  type StepId,
  stepAfterConnect,
} from "./connectors.addchannel.model";

/** The dial Meta's login returns with: ready, denied or failed. The backend
 *  writes it, so its spelling is the redirect's. */
export const SIGNUP_DIAL = "whatsapp_signup";

/** The flow's place in the page address, so a reload, a shared link and
 *  Meta's return open the same step. `add_from` is present while it is open.
 *  `add_pick` keeps Meta's answer through a close, until a number is picked
 *  or the pick is cancelled. `add_since` is what a waiting step read first, so
 *  a check that came while the flow was closed still counts on reopening. */
export const FLOW_DIALS = {
  from: "add_from",
  channel: "add_channel",
  step: "add_step",
  account: "add_account",
  via: "add_via",
  pick: "add_pick",
  since: "add_since",
  /** Set while the flow is an account's Setup guide, opened from its row. */
  guide: "add_guide",
} as const;

/** The `add_since` of a step whose first read found no check at all. */
export const NOTHING_SINCE = "none";

/** Who draws the open flow: the page's Add customer channel button, or the
 *  card whose Set up opened it, so focus returns where it left. */
export const FLOW_OPENERS = [
  "button",
  "whatsapp",
  "zalo-oa",
  "telegram",
] as const;
export type FlowOpener = (typeof FLOW_OPENERS)[number];

/** Where Meta's return lands, as the server names it on the address. It
 *  mirrors whatsappsignup.Outcomes, and backend/gates holds the two equal. */
export const SIGNUP_OUTCOMES = [
  "ready",
  "expired",
  "other_browser",
  "denied",
  "no_code",
  "no_access",
  "read_only_seat",
  "no_app",
  "code_refused",
  "app_refused",
  "meta_unreachable",
  "no_account",
  "failed",
] as const;
export type SignupOutcome = (typeof SIGNUP_OUTCOMES)[number];

/** The outcome the address names. One this client does not know yet, from a
 *  newer server, still connected nothing, so it reads as the plain failure. */
function signupOutcome(value: string | undefined): SignupOutcome | undefined {
  if (!value) return undefined;
  return oneOf(SIGNUP_OUTCOMES, value) ?? "failed";
}

export type FlowPlace = Readonly<{
  from: FlowOpener;
  /** Absent, with `step`, while the reader chooses the channel. */
  channel?: CustomerChannel;
  step?: StepId;
  account?: string;
  via?: ConnectedVia;
  /** Meta's answer, on the connect step it returned to. */
  signup?: SignupOutcome;
  /** The admin opened the account's Setup guide, which asks the provider at once. */
  guide?: true;
}>;

function oneOf<T extends string>(
  values: readonly T[],
  value: string | undefined,
): T | undefined {
  return values.find((candidate) => candidate === value);
}

const META_RETURN = {
  from: "whatsapp",
  channel: "whatsapp",
  step: "connect",
} as const satisfies FlowPlace;

/** The address without Meta's answer. The flow it opened gets dials of its
 *  own first, so a move after the return keeps it open. */
function withoutSignup(params: UrlParams): Map<string, string> {
  const next = new Map(params);
  if (next.delete(SIGNUP_DIAL) && !next.has(FLOW_DIALS.from)) {
    next.set(FLOW_DIALS.from, META_RETURN.from);
    next.set(FLOW_DIALS.channel, META_RETURN.channel);
    next.set(FLOW_DIALS.step, META_RETURN.step);
  }
  return next;
}

/** The open flow the address names, or undefined while it is closed. Meta's
 *  return names no flow, so it opens WhatsApp's connect step on its card. A
 *  channel without a step of its own is the choice, and a step that needs an
 *  account the address does not name is the step that makes one. */
export function readPlace(params: UrlParams): FlowPlace | undefined {
  const signup = signupOutcome(params.get(SIGNUP_DIAL));
  const from = oneOf(FLOW_OPENERS, params.get(FLOW_DIALS.from));
  if (!from && signup) return { ...META_RETURN, signup };
  if (!from) return undefined;
  const channel = oneOf(CUSTOMER_CHANNELS, params.get(FLOW_DIALS.channel));
  const named =
    channel && oneOf(CHANNEL_STEPS[channel], params.get(FLOW_DIALS.step));
  const account = params.get(FLOW_DIALS.account);
  const step =
    named && !account && needsAccount(channel, named)
      ? ACCOUNT_STEP[channel]
      : named;
  const picking =
    channel === "whatsapp" &&
    step === "connect" &&
    params.get(FLOW_DIALS.pick) === "ready";
  return {
    from,
    ...(step ? { channel, step } : {}),
    account,
    via: account ? oneOf(["meta"], params.get(FLOW_DIALS.via)) : undefined,
    signup: signup ?? (picking ? "ready" : undefined),
    ...(account && params.has(FLOW_DIALS.guide) ? { guide: true } : {}),
  };
}

/**
 * The address with the flow on `channel`, or on the choice when there is
 * none. A flow closed on the same channel opens on the step it closed on. One
 * that went back to the choice resumes its account at the account's next
 * unfinished step. Any other channel starts at its first.
 */
function onChannel(
  params: UrlParams,
  channel: CustomerChannel | undefined,
): Map<string, string> {
  const next = new Map(params);
  next.delete(SIGNUP_DIAL);
  const kept = oneOf(CUSTOMER_CHANNELS, next.get(FLOW_DIALS.channel));
  const resumed = channel ?? kept;
  if (resumed && resumed === kept) {
    if (oneOf(CHANNEL_STEPS[resumed], next.get(FLOW_DIALS.step))) return next;
    if (next.has(FLOW_DIALS.account)) {
      const via = oneOf(["meta"], next.get(FLOW_DIALS.via));
      next.set(FLOW_DIALS.step, stepAfterConnect(resumed, via));
      return next;
    }
  }
  next.delete(FLOW_DIALS.account);
  next.delete(FLOW_DIALS.via);
  next.delete(FLOW_DIALS.pick);
  next.delete(FLOW_DIALS.since);
  next.delete(FLOW_DIALS.guide);
  if (channel) {
    next.set(FLOW_DIALS.channel, channel);
    next.set(FLOW_DIALS.step, CHANNEL_STEPS[channel][0] ?? "connect");
  } else {
    next.delete(FLOW_DIALS.channel);
    next.delete(FLOW_DIALS.step);
  }
  return next;
}

export function openedAt(
  params: UrlParams,
  from: FlowOpener,
  channel?: CustomerChannel,
): UrlParams {
  const next = onChannel(params, channel);
  next.set(FLOW_DIALS.from, from);
  return next;
}

/** The flow on another step, or back on the choice. The choice keeps a
 *  connected account, so choosing its channel again resumes it. A move that
 *  names an account names how it was connected too; `null` forgets both. */
export type FlowMove =
  | Readonly<{ choose: CustomerChannel | null }>
  | Readonly<{ step: StepId; account?: string | null; via?: ConnectedVia }>;

/** A step of an account already connected, so its row can open the steps
 *  again there and re-run their checks. */
export type FlowStepAt = Readonly<{ step: StepId; account: string }>;

/** Every move leaves the step, with Meta's number pick and what it read first. */
export function movedTo(params: UrlParams, move: FlowMove): UrlParams {
  const next = withoutSignup(params);
  next.delete(FLOW_DIALS.pick);
  next.delete(FLOW_DIALS.since);
  // Back on the choice, the admin has left the account's guide.
  if ("choose" in move) next.delete(FLOW_DIALS.guide);
  if ("choose" in move && move.choose) return onChannel(next, move.choose);
  if ("choose" in move) {
    next.delete(FLOW_DIALS.step);
    return next;
  }
  next.set(FLOW_DIALS.step, move.step);
  if (move.account === undefined) return next;
  next.delete(FLOW_DIALS.account);
  next.delete(FLOW_DIALS.via);
  if (move.account) next.set(FLOW_DIALS.account, move.account);
  if (move.account && move.via) next.set(FLOW_DIALS.via, move.via);
  return next;
}

/** The flow opened as an account's Setup guide, at `at`, or as a plain open
 *  when there is no account. */
export function guidedAt(params: UrlParams, at?: FlowStepAt): UrlParams {
  if (!at) {
    const next = new Map(params);
    next.delete(FLOW_DIALS.guide);
    return next;
  }
  const next = new Map(movedTo(params, at));
  next.set(FLOW_DIALS.guide, "1");
  return next;
}

/** A closed flow keeps its channel, step and account, so opening it again
 *  resumes them; a finished one leaves nothing behind, and nor does a Setup
 *  guide, whose account is not a connect to resume. A close during Meta's
 *  number pick keeps the pick, so opening WhatsApp again offers the numbers. */
export function closedAt(params: UrlParams, done: boolean): UrlParams {
  const finished = done || params.has(FLOW_DIALS.guide);
  const next = new Map(params);
  const place = readPlace(params);
  if (!finished && place?.signup === "ready" && place.step === "connect") {
    next.set(FLOW_DIALS.channel, META_RETURN.channel);
    next.set(FLOW_DIALS.step, META_RETURN.step);
    next.set(FLOW_DIALS.pick, "ready");
    next.delete(FLOW_DIALS.account);
    next.delete(FLOW_DIALS.via);
  }
  const dropped = finished ? Object.values(FLOW_DIALS) : [FLOW_DIALS.from];
  for (const dial of [...dropped, SIGNUP_DIAL]) next.delete(dial);
  return next;
}

/** The flow's place and its one set of writers. Each write builds on the
 *  address as it is now, not on the render's copy. */
export function useFlowAddress() {
  const [params] = useUrlParams();
  const { replaceParams } = useAddressWriters();
  const place = useMemo(() => readPlace(params), [params]);
  return {
    place,
    open: (from: FlowOpener, channel?: CustomerChannel, at?: FlowStepAt) =>
      replaceParams(guidedAt(openedAt(currentParams(), from, channel), at)),
    move: (move: FlowMove) => replaceParams(movedTo(currentParams(), move)),
    since: params.get(FLOW_DIALS.since),
    keepSince: (first: string) => {
      const next = new Map(currentParams());
      next.set(FLOW_DIALS.since, first);
      replaceParams(next);
    },
    close: () => replaceParams(closedAt(currentParams(), false)),
    finish: () => replaceParams(closedAt(currentParams(), true)),
  };
}
