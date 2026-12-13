// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import { ActionRow } from "../../design-system/actionrow";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ErrorLine } from "../../design-system/errorline";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useViewerZone } from "../../lib/viewerzone";
import {
  type Arrival,
  type ConnectedVia,
  ECHO_WAIT_MS,
  type ReplyEcho,
  type StepId,
} from "./connectors.addchannel.model";

/** How a step moves the flow: one back, one on, and the way out at the end. */
export type StepNav = Readonly<{
  back: () => void;
  /** `account` is the one this step picked, kept for the steps after it. */
  next: (account?: string) => void;
  /** Keeps the account a connect made. One connected `via` Meta goes on to
   *  its next step at once; one entered by hand shows what the connect proved. */
  connected: (account: string, via?: ConnectedVia) => void;
  /** What a step works on is gone: back to `to`, or to the step that makes
   *  the account, with the account forgotten. */
  lost: (to?: StepId) => void;
  /** `proved` says the step saw the test message filed. */
  done: (proved: boolean) => void;
  last: boolean;
}>;

/** Back and the way on. `waitFor` says what the step still needs, and holds
 *  the way on until the product can see it. `unproved` marks a last step
 *  whose reader cannot see the test message arrive. */
export function StepActions({
  nav,
  waitFor,
  unproved = false,
}: Readonly<{ nav: StepNav; waitFor?: string; unproved?: boolean }>) {
  const t = useT();
  return (
    <ActionRow
      primary={
        <Button
          variant="primary"
          reason={waitFor}
          onClick={nav.last ? () => nav.done(!unproved) : () => nav.next()}
        >
          {t(nav.last ? "addChannel.done" : "addChannel.next")}
        </Button>
      }
    >
      <Button onClick={nav.back}>{t("addChannel.back")}</Button>
    </ActionRow>
  );
}

/** The parts of a list query a lost check reads. */
type ListRead = Readonly<{
  isSuccess: boolean;
  isFetching: boolean;
  refetch: () => Promise<unknown>;
}>;

/**
 * Whether `named`, what the address names, is gone from `list`. A cached list
 * may predate it, so a list that lacks it is read again first. Only a read
 * made for the name as it now stands says it went.
 */
export function useNamedGone(
  list: ListRead,
  named: string | undefined,
  found: boolean,
): boolean {
  const [confirmed, setConfirmed] = useState<string>();
  const [asked, setAsked] = useState(named);
  if (asked !== named) {
    setAsked(named);
    setConfirmed(undefined);
  }
  const missing = named !== undefined && list.isSuccess && !found;
  const { refetch } = list;
  useEffect(() => {
    if (!missing || confirmed === named) return;
    let current = true;
    void refetch().then(() => {
      if (current) setConfirmed(named);
    });
    return () => {
      current = false;
    };
  }, [missing, named, confirmed, refetch]);
  return missing && confirmed === named && !list.isFetching;
}

/**
 * The value `read` gives the first time `ready` holds, kept from then on. A
 * listening step compares what arrives with it, so a message that came before
 * the step opened never reads as the test message.
 */
export function useBaseline<T>(ready: boolean, read: () => T): T | undefined {
  const [baseline, setBaseline] = useState<{ value: T }>();
  if (baseline === undefined && ready) {
    const value = read();
    setBaseline({ value });
    return value;
  }
  return baseline?.value;
}

const LATE_TICK_MS = 10_000;

/**
 * The last step: what to send, then whether it arrived and was filed. The
 * list is a polite live region, so a screen reader hears the answer arrive.
 */
export function ArrivalSteps({
  arrival,
  send,
  late,
  failure,
  filedNote,
  before,
  after,
}: Readonly<{
  arrival: Arrival;
  /** What to check once the step has listened `ECHO_WAIT_MS` with nothing new. */
  late: string;
  /** A step already done on the way here, listed first. */
  before?: ReactNode;
  /** A step that follows the arrival, listed last. */
  after?: ReactNode;
  /** Who sends what to where, for the test. */
  send: string;
  /** Why an arrival was not filed, and what to do. */
  failure?: string;
  /** What the filing decided, when the source says. */
  filedNote?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const at = "at" in arrival ? formatDateTime(arrival.at, locale, zone) : "";
  // Counted on the browser's clock from when the step began to listen: the
  // baseline reads the clock itself, as the ticking now may be up to a tick old.
  const now = useNow(LATE_TICK_MS);
  const since = useBaseline(arrival.state === "listening", Date.now);
  const waited = since === undefined ? 0 : now - since;
  const listeningCaption = waited >= ECHO_WAIT_MS ? `${send} ${late}` : send;
  return (
    <div aria-live="polite">
      <Checklist label={t("addChannel.step.firstMessage")}>
        {before}
        {/* Nothing invites a test before the baseline is read, or the
            message would land in it and never count as new. */}
        {arrival.state === "starting" && (
          <ChecklistStep
            state="waiting"
            waitingLabel={t("addChannel.preparing")}
            title={t("addChannel.preparingTitle")}
          />
        )}
        {arrival.state === "listening" && (
          <ChecklistStep
            state="waiting"
            waitingLabel={t("addChannel.listening")}
            title={t("addChannel.testTitle")}
            caption={listeningCaption}
          />
        )}
        {arrival.state === "received" && (
          <ChecklistStep
            state="waiting"
            waitingLabel={t("addChannel.filing")}
            title={t("addChannel.received", { time: at })}
            caption={t("addChannel.filingHelp")}
          />
        )}
        {arrival.state === "filed" && (
          <ChecklistStep
            state="done"
            title={t("addChannel.filed", { time: at })}
            caption={[filedNote, t("addChannel.filedHelp")]
              .filter(Boolean)
              .join(" · ")}
          />
        )}
        {arrival.state === "failed" && (
          <ChecklistStep
            state="current"
            title={t("addChannel.notFiled", { time: at })}
            caption={failure}
          />
        )}
        {after}
      </Checklist>
    </div>
  );
}

/** The line after a filed test message: a reply typed in the provider's own
 *  app, which the provider sends back to be filed in the same conversation.
 *  `ask` says where to reply, `app` links to that place, `missing` why no
 *  reply may have come, and `failure` why the newest delivery was not filed. */
export function ReplyEchoStep({
  echo,
  ask,
  app,
  missing,
  failure,
}: Readonly<{
  echo: ReplyEcho;
  ask: string;
  app?: ReactNode;
  missing: string;
  failure?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (echo.state === "arrived") {
    const title = t("addChannel.echo.arrived", {
      time: formatDateTime(echo.at, locale, zone),
    });
    return echo.failed ? (
      <ChecklistStep state="current" title={title} caption={failure} />
    ) : (
      <ChecklistStep
        state="waiting"
        waitingLabel={t("addChannel.listening")}
        title={title}
        caption={t("addChannel.filingHelp")}
      />
    );
  }
  if (echo.state === "filed") {
    return (
      <ChecklistStep
        state="done"
        title={t("addChannel.echo.filed", {
          time: formatDateTime(echo.at, locale, zone),
        })}
        caption={t("addChannel.echo.filedHelp")}
      />
    );
  }
  if (echo.state === "late") {
    return (
      <ChecklistStep
        state="current"
        title={t("addChannel.echo.notFiled")}
        caption={`${ask} ${missing}`}
      >
        {app}
      </ChecklistStep>
    );
  }
  return (
    <ChecklistStep
      state="waiting"
      waitingLabel={t("addChannel.listening")}
      title={t("addChannel.echo.title")}
      caption={ask}
    >
      {app}
    </ChecklistStep>
  );
}

/** The words of one provider's webhook check, done and waiting. */
export type WebhookCheckCopy = Readonly<{
  done: MessageKey;
  doneHelp: MessageKey;
  waiting: MessageKey;
  waitingHelp: MessageKey;
}>;

/** Whether a check of the webhook URL reached Margince, as the last step of
 *  the list it follows: ticked with its time, or waiting for it. */
export function WebhookCheckStep({
  at,
  copy,
}: Readonly<{ at?: string | null; copy: WebhookCheckCopy }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return at ? (
    <ChecklistStep
      live
      state="done"
      title={t(copy.done, { time: formatDateTime(at, locale, zone) })}
      caption={t(copy.doneHelp)}
    />
  ) : (
    <ChecklistStep
      live
      state="waiting"
      waitingLabel={t("addChannel.listening")}
      title={t(copy.waiting)}
      caption={t(copy.waitingHelp)}
    />
  );
}

/** The connect step of an account already connected, with what the connect
 *  in this flow proved. A check can write at the provider, so it runs on a
 *  press, or at once when the admin opened the account's Setup guide. */
export function AccountRecheck<Result>({
  queryKey,
  run,
  proved,
  auto = false,
  facts,
  nav,
}: Readonly<{
  queryKey: readonly unknown[];
  run: () => Promise<Result>;
  proved?: Result;
  auto?: boolean;
  facts: (result: Result) => ReactNode;
  nav: StepNav;
}>) {
  const t = useT();
  const check = useQuery({
    queryKey,
    queryFn: run,
    initialData: proved,
    enabled: auto && proved === undefined,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const result =
    check.data !== undefined && !check.isError ? check.data : undefined;
  return (
    <>
      {result !== undefined && facts(result)}
      <ErrorLine error={!check.isFetching && check.isError && check.error} />
      <div>
        <Button
          pending={check.isFetching}
          onClick={() => {
            void check.refetch();
          }}
        >
          {t("connectors.check.again")}
        </Button>
      </div>
      <StepActions
        nav={nav}
        waitFor={
          check.isFetching || check.isError
            ? t("addChannel.fixFirst")
            : undefined
        }
      />
    </>
  );
}
