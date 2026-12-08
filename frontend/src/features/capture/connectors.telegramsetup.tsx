// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, Modal } from "../../design-system/atoms";
import {
  Checklist,
  ChecklistStep,
  type ChecklistStepState,
} from "../../design-system/checklist";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { formatNumber } from "../../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { unwrap } from "../../lib/problem";
import { CHANNEL_CONNECTIONS_KEY } from "./channelconfiguration";

type TelegramBotSetup = components["schemas"]["TelegramBotSetup"];

/** One answer of the check as a step: what Telegram said, and what to do when
 *  it is not yet right. A counted title names its plural base and count. */
export type TelegramSetupStep = Readonly<
  {
    id: "stopped" | "token" | "webhook" | "backlog" | "business";
    state: Exclude<ChecklistStepState, "waiting">;
    help?: MessageKey;
    /** A sentence already written, for a cause that carries a date. */
    note?: string;
  } & (
    | { title: MessageKey; counted?: never }
    | { title?: never; counted: { base: PluralBase; count: number } }
  )
>;

/** The steps in the order a bot comes to work: a token Telegram accepts, no
 *  webhook in the poller's way, nothing left waiting, then Business Mode. The
 *  first step not done is current. Business Mode never is, because only
 *  Telegram Business accounts need it. A refused token is the one answer, as
 *  Telegram says nothing more about a bot it does not accept. A parked bot's
 *  `stopReason` leads, as a second poller leaves Telegram's answers clean. */
export function telegramSetupSteps(
  setup: TelegramBotSetup,
  stopReason?: MessageKey,
  silentNote?: string,
): TelegramSetupStep[] {
  if (!setup.tokenAccepted) {
    return [
      {
        id: "token",
        state: "current",
        title: "connectors.telegramSetup.tokenRefused",
        help: "connectors.telegramSetup.tokenRefusedHelp",
      },
    ];
  }
  const pending = setup.pendingUpdates ?? 0;
  const stopped: TelegramSetupStep[] =
    stopReason || silentNote
      ? [
          {
            id: "stopped",
            state: "open",
            title: "addChannel.account.botStopped",
            help: stopReason,
            note: silentNote,
          },
        ]
      : [];
  const steps: TelegramSetupStep[] = [
    ...stopped,
    { id: "token", state: "done", title: "connectors.telegramSetup.tokenOk" },
    setup.webhookRegistered
      ? {
          id: "webhook",
          state: "open",
          title: "connectors.telegramSetup.webhookSet",
          help: "connectors.telegramSetup.webhookSetHelp",
        }
      : {
          id: "webhook",
          state: "done",
          title: "connectors.telegramSetup.webhookNone",
        },
    pending > 0
      ? {
          id: "backlog",
          state: "open",
          counted: { base: "connectors.telegramSetup.backlog", count: pending },
          help: "connectors.telegramSetup.backlogHelp",
        }
      : {
          id: "backlog",
          state: "done",
          title: "connectors.telegramSetup.backlogNone",
        },
    setup.businessMode
      ? {
          id: "business",
          state: "done",
          title: "connectors.telegramSetup.businessOn",
        }
      : {
          id: "business",
          state: "open",
          title: "connectors.telegramSetup.businessOff",
          help: "connectors.telegramSetup.businessOffHelp",
        },
  ];
  const next = steps.find(
    (step) => step.state !== "done" && step.id !== "business",
  );
  return steps.map((step) =>
    step === next ? { ...step, state: "current" } : step,
  );
}

async function checkTelegramSetup(id: string): Promise<TelegramBotSetup> {
  return unwrap(
    await api.GET("/channel-connections/{id}/setup", {
      params: { path: { id } },
    }),
  );
}

/** Asks Telegram about a connected bot. The check changes nothing, so a
 *  mount runs it and `refetch` repeats it. */
export function useTelegramSetupCheck(connectionId: string) {
  return useQuery({
    queryKey: ["telegram-setup", connectionId],
    queryFn: () => checkTelegramSetup(connectionId),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
}

/** Asks Telegram again, and reads the bots again: whether Margince polls a bot
 *  is on its row, not in the check. */
export function useCheckAgain(
  check: Pick<ReturnType<typeof useTelegramSetupCheck>, "refetch">,
): () => void {
  const qc = useQueryClient();
  return () => {
    void check.refetch();
    void qc.invalidateQueries({ queryKey: CHANNEL_CONNECTIONS_KEY });
  };
}

/** What the check found, one step per answer, and the press that asks again. */
export function TelegramSetupChecklist({
  check,
  username,
  stopReason,
  silentNote,
}: Readonly<{
  check: ReturnType<typeof useTelegramSetupCheck>;
  username: string;
  /** The row's reason the poller parked the bot, from `botStopReason`. */
  stopReason?: MessageKey;
  /** Why a connected bot that stopped polling is silent, already written. */
  silentNote?: string;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const checkAgain = useCheckAgain(check);
  const steps = check.data
    ? telegramSetupSteps(check.data, stopReason, silentNote)
    : [];
  const botName = check.data?.botUsername ?? username;
  return (
    <>
      {check.isFetching && <p>{t("connectors.telegramSetup.checking")}</p>}
      {steps.length > 0 && !check.isError && (
        <Checklist label={t("connectors.telegramSetup.label")}>
          {steps.map((step) => (
            <ChecklistStep
              key={step.id}
              state={step.state}
              title={
                step.counted
                  ? plural(step.counted.base, step.counted.count, {
                      count: formatNumber(step.counted.count, locale),
                    })
                  : t(step.title, { username: botName })
              }
              caption={step.note ?? (step.help && t(step.help))}
            />
          ))}
        </Checklist>
      )}
      <ErrorLine error={!check.isFetching && check.isError && check.error} />
      <div>
        <Button pending={check.isFetching} onClick={checkAgain}>
          {t("connectors.telegramSetup.checkAgain")}
        </Button>
      </div>
    </>
  );
}

/** Asks Telegram about a connected bot. The check changes nothing, so opening
 *  the dialog runs it and Check again repeats it. */
export function TelegramSetupDialog({
  connectionId,
  username,
  stopReason,
  silentNote,
  onClose,
}: Readonly<{
  connectionId: string;
  username: string;
  stopReason?: MessageKey;
  silentNote?: string;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const check = useTelegramSetupCheck(connectionId);
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t("connectors.telegramSetup.title", { username })}
      </Heading>
      <div className="form-stack">
        <p>{t("connectors.telegramSetup.changesNothing")}</p>
        <TelegramSetupChecklist
          check={check}
          username={username}
          stopReason={stopReason}
          silentNote={silentNote}
        />
      </div>
      <div className="actions">
        <Button variant="primary" onClick={onClose}>
          {t("common.close")}
        </Button>
      </div>
    </Modal>
  );
}
