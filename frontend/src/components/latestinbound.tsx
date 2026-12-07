// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { FileText, ListChecks, Mail, MessageCircle } from "lucide-react";
import {
  type ComponentProps,
  createContext,
  type ReactNode,
  useContext,
  useState,
} from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import type { FocusEvidence, FocusStep } from "../design-system/focuscard";
import { NextBar } from "../design-system/nextbar";
import { type Translator, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { taskWriteKeys } from "../lib/activitykeys";
import type { EntityKind } from "../lib/entity";
import { UNKNOWN_VALUE_LABEL } from "../lib/labelfor";
import { latestInboundQuery } from "../lib/latestinbound.queries";
import { useSourceOpener } from "../lib/opensource";
import { unwrap } from "../lib/problem";
import { readStored, STORAGE_KEYS, writeStored } from "../lib/storage";
import { useWritingVerbOffered } from "./activitygate";
import "./latestinbound.css";
import { itemWords, When } from "./latestinbound.words";

type Activity = components["schemas"]["Activity"];
type LatestInbound = components["schemas"]["LatestInbound"];
type LatestInboundKind = LatestInbound["kind"];

/** The item as a page holds it: `notice` sets it aside on this browser. */
export type JustIn = LatestInbound & Readonly<{ notice?: () => void }>;

function noticedKey(activityId: string) {
  return { family: STORAGE_KEYS.latestInboundNoticed, member: activityId };
}

/**
 * The newest thing they sent on this record that nobody has answered, unless
 * the reader pressed "Noticed" on it. The server judges what is unanswered and
 * leaves out what a task already stands for. Keyed under the record's timeline
 * key, so every write that refreshes the timeline refreshes this too.
 */
export function useLatestInbound(
  entityType: EntityKind,
  entityId: string,
): JustIn | undefined {
  // The ids set aside since mount; storage alone would not draw the page again.
  const [noticed, setNoticed] = useState<ReadonlySet<string>>(new Set());
  const query = useLatestInboundRead(entityType, entityId);
  // Only the newest item shows: once it is noticed, an older one does not take its place.
  const latest = query.data?.data[0];
  if (!latest) {
    return undefined;
  }
  const id = latest.activity.id;
  if (noticed.has(id) || readStored(noticedKey(id)) !== null) {
    return undefined;
  }
  const notice = () => {
    writeStored(noticedKey(id), "1");
    setNoticed((ids) => new Set(ids).add(id));
  };
  return { ...latest, notice };
}

/** The record's latest-inbound read; one request serves the item and the last exchange. */
export function useLatestInboundRead(entityType: EntityKind, entityId: string) {
  return useQuery(latestInboundQuery(entityType, entityId));
}

/** What a record page hands its Next bar about the item. */
type JustInScopeValue = Readonly<{
  latest: JustIn | undefined;
  entityType: EntityKind;
  entityId: string;
  // The verbs the record's timeline offers on that row, so the two agree.
  actions?: (activity: Activity) => ReactNode;
  // The record's own reads a new task changes, beside its timeline.
  refreshKeys?: readonly QueryKey[];
  // The page's own message drawer, where it has one; else the shell's.
  onOpenEmail?: (activityId: string) => void;
  // The contact whose page this is: a task from the item files under it.
  contact?: { readonly attachable?: boolean };
}>;

const JustInContext = createContext<JustInScopeValue | null>(null);

/** Makes the record's item known to the Next bar inside `children`. */
export function JustInScope({
  children,
  ...value
}: JustInScopeValue & Readonly<{ children: ReactNode }>) {
  return (
    <JustInContext.Provider value={value}>{children}</JustInContext.Provider>
  );
}

const KIND_ICON: Record<LatestInboundKind, ReactNode> = {
  email: <Mail aria-hidden="true" />,
  message: <MessageCircle aria-hidden="true" />,
  web_form: <FileText aria-hidden="true" />,
};

function kindLabel(kind: LatestInboundKind, t: Translator): string {
  switch (kind) {
    case "email":
      return t("latest.kind.email");
    case "message":
      return t("latest.kind.message");
    case "web_form":
      return t("latest.kind.webForm");
    default:
      return t(UNKNOWN_VALUE_LABEL);
  }
}

function readLabel(kind: LatestInboundKind, t: Translator): string {
  switch (kind) {
    case "email":
      return t("latest.read.email");
    case "message":
      return t("latest.read.message");
    case "web_form":
      return t("latest.read.webForm");
    default:
      return t(UNKNOWN_VALUE_LABEL);
  }
}

/** Opens the item in the shell's drawer, or undefined when it cannot open. */
function useOpenItem(scope: JustInScopeValue | null): (() => void) | undefined {
  const opener = useSourceOpener(scope?.onOpenEmail);
  const latest = scope?.latest;
  return latest
    ? opener({
        id: latest.activity.id,
        kind: latest.activity.kind,
        contentState: latest.activity.content_state,
      })
    : undefined;
}

type NextBarProps = ComponentProps<typeof NextBar>;

/**
 * A record's Next bar that knows what just came in. The item takes the bar
 * when nothing more urgent is next. So the page never says there is nothing to
 * do under a mail that asks for something. Otherwise it is one line above the
 * bar. `urgent` defaults to the bar saying it is late. A bar whose move cites
 * the item (`about`) already says it, so it draws alone. With nothing next,
 * the last exchange is a history line above the bar, unless the page shows
 * that exchange elsewhere on its Overview (`lastExchange={false}`).
 */
export function RecordNextBar({
  urgent,
  about = [],
  lastExchange = true,
  ...bar
}: NextBarProps &
  Readonly<{
    urgent?: boolean;
    about?: readonly (string | null | undefined)[];
    lastExchange?: boolean;
  }>) {
  const t = useT();
  const scope = useContext(JustInContext);
  const latest = scope?.latest;
  const open = useOpenItem(scope);
  if (!scope) {
    return <NextBar {...bar} />;
  }
  if (!latest || about.includes(latest.activity.id)) {
    // With nothing next, the last exchange shows as history above the bar.
    // It is never the bar's own content: a past meeting is not a next step.
    return bar.title === undefined && lastExchange ? (
      <>
        <LastExchangeLine scope={scope} />
        <NextBar {...bar} />
      </>
    ) : (
      <NextBar {...bar} />
    );
  }
  if (urgent ?? bar.late?.tone === "danger") {
    return (
      <>
        <LatestInboundLine
          latest={latest}
          onOpen={open}
          pressLabel={readLabel(latest.kind, t)}
        />
        <NextBar {...bar} />
      </>
    );
  }
  return (
    <JustInNextBar scope={scope} latest={latest} open={open} more={bar.more} />
  );
}

function JustInNextBar({
  scope,
  latest,
  open,
  more,
}: Readonly<{
  scope: JustInScopeValue;
  latest: JustIn;
  open?: () => void;
  more?: NextBarProps["more"];
}>) {
  const t = useT();
  const step = justInStep(scope, latest, open, t);
  return (
    <NextBar
      title={step.title}
      late={step.late}
      detail={step.detail}
      sub={step.sub}
      insight={step.insight}
      action={step.action}
      more={more}
    />
  );
}

/**
 * The record's unanswered item as a candidate for a Focus card's step slot,
 * unless the step already in hand cites it (`about`). Undefined outside a
 * `JustInScope`, or with nothing waiting.
 */
export function useJustInStep(
  about: readonly (string | null | undefined)[] = [],
): FocusStep | undefined {
  const t = useT();
  const scope = useContext(JustInContext);
  const open = useOpenItem(scope);
  const latest = scope?.latest;
  if (!scope || !latest || about.includes(latest.activity.id)) {
    return undefined;
  }
  return justInStep(scope, latest, open, t);
}

// One spelling of the item for the Next bar and the Focus card alike.
function justInStep(
  scope: JustInScopeValue,
  latest: JustIn,
  open: (() => void) | undefined,
  t: Translator,
): FocusStep {
  const { activity, kind, notice } = latest;
  const { subject, excerpt } = itemWords(activity);
  const sender = activity.email_summary?.counterparty?.trim();
  return {
    key: `inbound-${activity.id}`,
    kind: "inbound",
    title: subject ?? kindLabel(kind, t),
    late: { label: kindLabel(kind, t), tone: "success" },
    detail: excerpt !== subject ? excerpt : undefined,
    sub: (
      <span className="latest-sub">
        {sender && <span className="latest-sender">{sender} · </span>}
        <When activity={activity} />
      </span>
    ),
    insight: open && (
      <Button variant="link" onClick={open}>
        {readLabel(kind, t)}
      </Button>
    ),
    action: (
      <>
        {scope.actions?.(activity)}
        <TaskFromItem scope={scope} latest={latest} />
        {notice && (
          <Button variant="ghost" onClick={notice}>
            {t("latest.noticed")}
          </Button>
        )}
      </>
    ),
  };
}

type WhoseMove = components["schemas"]["LastExchange"]["whose_move"];

// Whose move the exchange leaves, where the server can tell. "neither" says
// nothing: no reply direction is no evidence that nothing is left to do.
const MOVE_WORDS: Partial<Record<WhoseMove, MessageKey>> = {
  them: "standing.exchange.them",
  us: "standing.exchange.us",
};

type ExchangeKind = "email" | "message" | "call" | "meeting";

const EXCHANGE_LAST: Record<ExchangeKind, MessageKey> = {
  email: "standing.exchange.last.email",
  message: "standing.exchange.last.message",
  call: "standing.exchange.last.call",
  meeting: "standing.exchange.last.meeting",
};

const EXCHANGE_VIEW: Record<ExchangeKind, MessageKey> = {
  email: "standing.exchange.view.email",
  message: "standing.exchange.view.message",
  call: "standing.exchange.view.call",
  meeting: "standing.exchange.view.meeting",
};

function exchangeKind(kind: Activity["kind"]): ExchangeKind | undefined {
  return Object.hasOwn(EXCHANGE_LAST, kind)
    ? (kind as ExchangeKind)
    : undefined;
}

/**
 * The record's last call, meeting, mail or message as evidence: what it was,
 * when, whose move it leaves where the server can tell, its subject, and a
 * verb that names what opens. Undefined while the read is out or when there
 * is no exchange.
 */
export function useLastExchange(
  entityType: EntityKind,
  entityId: string,
  onOpenEmail?: (activityId: string) => void,
): FocusEvidence | undefined {
  const t = useT();
  const opener = useSourceOpener(onOpenEmail);
  const exchange = useLatestInboundRead(entityType, entityId).data
    ?.last_exchange;
  if (!exchange) {
    return undefined;
  }
  const { activity, whose_move } = exchange;
  const kind = exchangeKind(activity.kind);
  const move = MOVE_WORDS[whose_move];
  return {
    head: (
      <>
        {kind ? t(EXCHANGE_LAST[kind]) : t("standing.exchange.last.other")} ·{" "}
        <When activity={activity} />
        {move && ` · ${t(move)}`}
      </>
    ),
    quote: itemWords(activity).subject,
    onOpen: opener({
      id: activity.id,
      kind: activity.kind,
      contentState: activity.content_state,
    }),
    openLabel: kind
      ? t(EXCHANGE_VIEW[kind])
      : t("standing.exchange.view.other"),
  };
}

// The last exchange as one history line above a Next bar with nothing next.
function LastExchangeLine({ scope }: Readonly<{ scope: JustInScopeValue }>) {
  const exchange = useLastExchange(
    scope.entityType,
    scope.entityId,
    scope.onOpenEmail,
  );
  if (!exchange) {
    return null;
  }
  return (
    <div className="latest-line latest-history">
      <span className="latest-line-text">
        <span className="latest-line-kind">{exchange.head}</span>
        {exchange.quote && (
          <span className="latest-line-subject">{exchange.quote}</span>
        )}
      </span>
      {exchange.onOpen && (
        <Button variant="link" onClick={exchange.onOpen}>
          {exchange.openLabel}
        </Button>
      )}
    </div>
  );
}

/**
 * Makes the item the reader's task. A request is accepted, so completing the
 * task settles it; anything else is a task made from the item. Either way the
 * server leaves the item out of the read once the task stands.
 */
function TaskFromItem({
  scope,
  latest,
}: Readonly<{ scope: JustInScopeValue; latest: JustIn }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const { activity, kind, accepts_request } = latest;
  const writable = useWritingVerbOffered("log_activity", scope.contact);
  const create = useMutation({
    mutationFn: async () => {
      const about = itemWords(activity).subject ?? kindLabel(kind, t);
      return unwrap(
        await api.POST("/tasks", {
          body: {
            subject: t(
              kind === "web_form" ? "latest.task.form" : "latest.task.reply",
              { subject: about },
            ),
            source: "manual",
            ...(accepts_request
              ? { request_activity_id: activity.id }
              : { source_activity_id: activity.id }),
          },
        }),
        t,
      );
    },
    onSuccess: () => {
      for (const key of [
        ...taskWriteKeys(scope.entityType, scope.entityId),
        ...(scope.refreshKeys ?? []),
      ]) {
        queryClient.invalidateQueries({ queryKey: key });
      }
    },
  });
  // The task reads the item's content, which a withheld row refuses.
  if (!writable || activity.content_state === "withheld") {
    return null;
  }
  return (
    <>
      <Button pending={create.isPending} onClick={() => create.mutate()}>
        <ListChecks aria-hidden />
        {t("latest.makeTask")}
      </Button>
      <ErrorLine error={create.error} inline />
    </>
  );
}

/** The item as one line: in the record's head on the other tabs, and above a
 *  Next bar with more urgent work. Without `onOpen` it says what came in. */
export function LatestInboundLine({
  latest,
  onOpen,
  pressLabel,
}: Readonly<{
  latest: JustIn | undefined;
  onOpen?: () => void;
  // What pressing it does, for a screen reader; going to the Overview by default.
  pressLabel?: string;
}>) {
  const t = useT();
  if (!latest) {
    return null;
  }
  const { activity, kind } = latest;
  const { subject, excerpt } = itemWords(activity);
  const label = kindLabel(kind, t);
  const content = (
    <>
      <span className="latest-line-mark">{KIND_ICON[kind]}</span>
      <span className="latest-line-text">
        <span className="latest-line-kind">
          {label} · <When activity={activity} />
        </span>
        {(subject ?? excerpt) && (
          <span className="latest-line-subject">{subject ?? excerpt}</span>
        )}
      </span>
    </>
  );
  if (!onOpen) {
    return <div className="latest-line">{content}</div>;
  }
  return (
    <button
      type="button"
      className="latest-line latest-line-button"
      onClick={onOpen}
      aria-label={pressLabel ?? t("latest.line.open", { kind: label })}
    >
      {content}
    </button>
  );
}
