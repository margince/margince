// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type Ref, useEffect, useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ErrorLine } from "../../design-system/errorline";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import { throwProblem } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { entryOutcomeWords } from "./capture-activity-messages";
import type { FlowPlace } from "./connectors.addchannel.address";
import { botArrival, settledAnswer } from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  StepActions,
  type StepNav,
  useBaseline,
  useNamedGone,
} from "./connectors.addchannel.parts";
import { botStopReason } from "./connectors.botstatus";
import {
  awaitingFirstPoll,
  notPolledReason,
  polledRecently,
} from "./connectors.businesshealth";
import { PROVIDER_LINKS, StepLinks } from "./connectors.businesssetup";
import { useChannelConnections } from "./connectors.telegram";
import {
  TelegramSetupChecklist,
  useTelegramSetupCheck,
} from "./connectors.telegramsetup";
import { BotConnectForm } from "./telegram-connect-form";

type ChannelConnection = components["schemas"]["ChannelConnection"];
type TraceEntry = components["schemas"]["CaptureTraceEntry"];

// A test message is waited for in front of the reader, so the lists are read
// more often here than on the panels.
export const LISTEN_MS = 5000;

// Saving a bot queues its first poll, which Telegram answers at once.
const FIRST_POLL_MS = 2000;

/** Reads a bot often while its first poll is on its way, so its setup goes on
 *  as soon as it lands. Once the server calls the bot stopped, it stops. */
export function useFirstPollRefetch(
  bot: Pick<ChannelConnection, "status" | "lastPolledAt" | "pollingStopped">,
) {
  useChannelConnections(awaitingFirstPoll(bot) ? FIRST_POLL_MS : false);
}

export function useTelegramBot() {
  const query = useChannelConnections();
  const bot = query.data?.data.find(
    (connection) => connection.provider === "telegram",
  );
  return { query, bot };
}

/**
 * The bot's connect form: a token for a new bot, or a replacement for the one
 * that exists. The form keeps the bot it opened for, so the new bot landing
 * in the list does not remount it over its success view.
 */
export function useBotForm(returnFocusTo?: () => HTMLElement | null) {
  const [target, setTarget] = useState<ChannelConnection | "new" | null>(null);
  const replacing = target !== null && target !== "new" ? target : undefined;
  const close = () => setTarget(null);
  const form = (
    <BotConnectForm
      key={replacing?.id ?? "new"}
      provider="telegram"
      open={target !== null}
      connection={replacing}
      onClose={close}
      onConnected={close}
      returnFocusTo={returnFocusTo}
    />
  );
  return { open: (bot?: ChannelConnection) => setTarget(bot ?? "new"), form };
}

function ReplaceToken({
  onClick,
  ref,
}: Readonly<{ onClick: () => void; ref?: Ref<HTMLButtonElement> }>) {
  const t = useT();
  return (
    <Button ref={ref} aria-haspopup="dialog" onClick={onClick}>
      {t("connectors.telegramEditToken")}
    </Button>
  );
}

/** Token, then what Telegram says about the bot, then a test message. */
export function BotFlow({
  step,
  place,
  nav,
}: Readonly<{ step: number; place: FlowPlace; nav: StepNav }>) {
  const t = useT();
  const { query, bot } = useTelegramBot();
  // A first connect takes away the Paste button that opened the form; its
  // place goes to Replace token.
  const replaceButton = useRef<HTMLButtonElement>(null);
  const botForm = useBotForm(() => replaceButton.current);
  const replace = () => botForm.open(bot);
  // A reload or a shared address may name a later step after its bot went,
  // even when another bot has replaced it.
  const gone = useNamedGone(
    query,
    step > 0 ? place.account : undefined,
    bot !== undefined && bot.id === place.account,
  );
  const { lost } = nav;
  useEffect(() => {
    if (gone) lost();
  }, [gone, lost]);
  let body = null;
  if (step === 0) {
    body = (
      <>
        <QueryStates query={query} pendingLabel={t("connectors.telegramTitle")}>
          {bot ? (
            <Checklist label={t("addChannel.step.token")}>
              <ChecklistStep
                state="done"
                title={t("addChannel.bot.connected", {
                  username: bot.channelLabel,
                })}
                action={<ReplaceToken ref={replaceButton} onClick={replace} />}
              />
            </Checklist>
          ) : (
            <>
              <p>{t("addChannel.bot.tokenHelp")}</p>
              <StepLinks
                links={[
                  {
                    href: PROVIDER_LINKS.telegramBotFather,
                    label: "addChannel.bot.botFatherLink",
                  },
                ]}
              />
              <div>
                <Button aria-haspopup="dialog" onClick={() => botForm.open()}>
                  {t("addChannel.bot.paste")}
                </Button>
              </div>
            </>
          )}
        </QueryStates>
        <StepActions
          nav={{ ...nav, next: () => nav.next(bot?.id) }}
          waitFor={bot ? undefined : t("addChannel.bot.connectFirst")}
        />
      </>
    );
  } else if (bot && step === 1) {
    body = <BotChecks bot={bot} nav={nav} onReplaceToken={replace} />;
  } else if (bot) {
    body = <BotFirstMessage bot={bot} nav={nav} />;
  }
  return (
    <>
      {body}
      {botForm.form}
    </>
  );
}

function BotChecks({
  bot,
  nav,
  onReplaceToken,
}: Readonly<{
  bot: ChannelConnection;
  nav: StepNav;
  onReplaceToken: () => void;
}>) {
  const t = useT();
  const check = useTelegramSetupCheck(bot.id);
  const answer = settledAnswer(check);
  const stopReason = botStopReason(bot.status);
  const { locale } = useLocale();
  const zone = useViewerZone();
  useFirstPollRefetch(bot);
  // A parked or silent poller stops messages outright. A backlog and Business
  // Mode do not stop a test message from arriving.
  const polls =
    !stopReason &&
    answer?.tokenAccepted === true &&
    answer.webhookRegistered !== true &&
    polledRecently(bot);
  return (
    <>
      <p>{t("connectors.telegramSetup.changesNothing")}</p>
      <TelegramSetupChecklist
        check={check}
        username={bot.channelLabel}
        stopReason={stopReason}
      />
      {!polls &&
        !stopReason &&
        answer?.tokenAccepted === true &&
        answer.webhookRegistered !== true && (
          <p>
            {notPolledReason(bot, t, (instant) =>
              formatDateTime(instant, locale, zone),
            )}
          </p>
        )}
      {(stopReason || answer?.tokenAccepted === false) && (
        <div>
          <ReplaceToken onClick={onReplaceToken} />
        </div>
      )}
      <StepActions
        nav={nav}
        waitFor={polls ? undefined : t("addChannel.fixFirst")}
      />
    </>
  );
}

async function readSharedChannelActivity(): Promise<TraceEntry[]> {
  const { data, error } = await api.GET("/capture/activity/workspace", {});
  if (error) throwProblem(error);
  return data.data;
}

/** The bot keeps no receipt time of its own, so the company's capture
 *  activity is where its test message shows. */
function BotFirstMessage({
  bot,
  nav,
}: Readonly<{ bot: ChannelConnection; nav: StepNav }>) {
  const t = useT();
  const canRead = useCan("capture_trace", "read");
  const activity = useQuery({
    queryKey: ["add-channel", "shared-activity"],
    queryFn: readSharedChannelActivity,
    enabled: canRead,
    refetchInterval: LISTEN_MS,
    gcTime: 0,
  });
  const seen = useBaseline(
    activity.data !== undefined,
    () => new Set((activity.data ?? []).map((entry) => entry.id)),
  );
  const arrival = botArrival(activity.data, seen);
  const entry =
    arrival.state === "filed" || arrival.state === "failed"
      ? arrival.entry
      : undefined;
  const outcome = entry && entryOutcomeWords(entry, t);
  const outcomeLine =
    outcome && [outcome.words, outcome.caption].filter(Boolean).join(" · ");
  return (
    <>
      {canRead ? (
        <ArrivalSteps
          arrival={arrival}
          send={t("addChannel.bot.send", { username: bot.channelLabel })}
          late={t("addChannel.bot.late")}
          filedNote={outcomeLine}
          failure={outcomeLine}
        />
      ) : (
        <p>{t("addChannel.bot.noActivityAccess")}</p>
      )}
      <ErrorLine error={activity.isError && activity.error} />
      <StepActions
        nav={nav}
        waitFor={
          canRead && arrival.state !== "filed"
            ? t("addChannel.waitMessage")
            : undefined
        }
        unproved={!canRead}
      />
    </>
  );
}
