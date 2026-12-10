// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { problemMessageOf } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  accountReadiness,
  type Readiness,
  settledAnswer,
} from "./connectors.addchannel.model";
import { StepActions, type StepNav } from "./connectors.addchannel.parts";
import { useFirstPollRefetch } from "./connectors.addchannel.telegram";
import { botStopReason } from "./connectors.botstatus";
import {
  awaitingFirstPoll,
  notPolledReason,
  polledRecently,
} from "./connectors.businesshealth";
import {
  useCheckAgain,
  useTelegramSetupCheck,
} from "./connectors.telegramsetup";

type ChannelConnection = components["schemas"]["ChannelConnection"];
type Team = components["schemas"]["Team"];

type BeforeProps = Readonly<{
  bot: ChannelConnection | undefined;
  teams: readonly Team[] | undefined;
  nav: StepNav;
  onConnectBot: () => void;
}>;

/**
 * What a Telegram account needs before its owner links the bot: a bot that
 * polls, Business Mode on it, and a team. Telegram is asked about the bot
 * only once there is one.
 */
export function AccountReadiness(props: BeforeProps) {
  const { bot } = props;
  return bot ? (
    <BeforeWithBot {...props} bot={bot} />
  ) : (
    <BeforeYouStart {...props} />
  );
}

function BeforeWithBot(props: BeforeProps & { bot: ChannelConnection }) {
  const check = useTelegramSetupCheck(props.bot.id);
  useFirstPollRefetch(props.bot);
  return <BeforeYouStart {...props} check={check} />;
}

type SetupCheck = ReturnType<typeof useTelegramSetupCheck>;

function BeforeYouStart({
  bot,
  teams,
  nav,
  onConnectBot,
  check,
}: BeforeProps & Readonly<{ check?: SetupCheck }>) {
  const t = useT();
  const answer = check && settledAnswer(check);
  // A stopped worker, an outage or a webhook ends the polling. The owner's
  // link would then never arrive.
  const rows = accountReadiness({
    botPolling:
      bot?.status === "connected" &&
      polledRecently(bot) &&
      answer?.webhookRegistered !== true,
    businessMode: answer?.tokenAccepted ? answer.businessMode : undefined,
    teams: teams?.length,
  });
  const ready = rows.every((row) => row.state === "done");
  return (
    <>
      <Checklist label={t("addChannel.step.checks")}>
        {rows.map((row) => (
          <ReadinessStep
            key={row.id}
            row={row}
            bot={bot}
            teams={teams}
            check={check}
            onConnectBot={onConnectBot}
          />
        ))}
      </Checklist>
      <p className="t-caption">{t("addChannel.account.order")}</p>
      <StepActions
        nav={nav}
        waitFor={ready ? undefined : t("addChannel.account.readyFirst")}
      />
    </>
  );
}

function ReadinessStep({
  row,
  bot,
  teams,
  check,
  onConnectBot,
}: Readonly<{
  row: Readiness;
  bot: ChannelConnection | undefined;
  teams: readonly Team[] | undefined;
  check?: SetupCheck;
  onConnectBot: () => void;
}>) {
  const t = useT();
  const { state } = row;
  if (row.id === "bot") {
    return (
      <BotStep row={row} bot={bot} check={check} onConnectBot={onConnectBot} />
    );
  }
  if (row.id === "business") {
    return <BusinessModeStep row={row} hasBot={Boolean(bot)} check={check} />;
  }
  return (
    <ChecklistStep
      state={state}
      title={t(teamTitle(teams))}
      caption={
        teams && teams.length > 0
          ? teams.map((team) => team.name).join(", ")
          : teams && t("addChannel.account.teamsNoneHelp")
      }
    />
  );
}

function BotStep({
  row,
  bot,
  check,
  onConnectBot,
}: Readonly<{
  row: Readiness;
  bot: ChannelConnection | undefined;
  check?: SetupCheck;
  onConnectBot: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (row.state === "done" && bot) {
    return (
      <ChecklistStep
        state="done"
        title={t("addChannel.account.botOk", { username: bot.channelLabel })}
      />
    );
  }
  if (bot?.status === "connected" && check) {
    const webhook = settledAnswer(check)?.webhookRegistered === true;
    return (
      <ChecklistStep
        state={row.state}
        title={
          webhook
            ? t("connectors.telegramSetup.webhookSet")
            : t(
                awaitingFirstPoll(bot)
                  ? "addChannel.account.botFirstPoll"
                  : "addChannel.account.botStopped",
                { username: bot.channelLabel },
              )
        }
        caption={
          webhook
            ? t("connectors.telegramSetup.webhookSetHelp")
            : notPolledReason(bot, t, (instant) =>
                formatDateTime(instant, locale, zone),
              )
        }
        action={<CheckAgain check={check} />}
      />
    );
  }
  const stop = bot && botStopReason(bot.status);
  // Both reasons a bot stops end on Replace token, so the step offers it.
  return (
    <ChecklistStep
      state={row.state}
      title={
        bot
          ? t("addChannel.account.botStopped", { username: bot.channelLabel })
          : t("addChannel.account.botMissing")
      }
      caption={stop ? t(stop) : t("addChannel.account.botMissingHelp")}
      action={
        <Button aria-haspopup="dialog" onClick={onConnectBot}>
          {t(
            bot
              ? "connectors.telegramEditToken"
              : "addChannel.account.connectBot",
          )}
        </Button>
      }
    />
  );
}

function CheckAgain({ check }: Readonly<{ check: SetupCheck }>) {
  const t = useT();
  const checkAgain = useCheckAgain(check);
  return (
    <Button pending={check.isFetching} onClick={checkAgain}>
      {t("connectors.telegramSetup.checkAgain")}
    </Button>
  );
}

function teamTitle(teams: readonly Team[] | undefined): MessageKey {
  if (teams === undefined) return "addChannel.account.teamsLoading";
  return teams.length > 0
    ? "addChannel.account.teamsOk"
    : "addChannel.account.teamsNone";
}

function BusinessModeStep({
  row,
  hasBot,
  check,
}: Readonly<{
  row: Readiness;
  hasBot: boolean;
  check?: SetupCheck;
}>) {
  const t = useT();
  if (row.state === "done") {
    return (
      <ChecklistStep
        state="done"
        title={t("connectors.telegramSetup.businessOn")}
      />
    );
  }
  if (!hasBot || !check) {
    return (
      <ChecklistStep
        state={row.state}
        title={t("addChannel.account.businessUnchecked")}
      />
    );
  }
  const again = <CheckAgain check={check} />;
  if (check.isFetching) {
    return (
      <ChecklistStep
        state={row.state}
        title={t("connectors.telegramSetup.checking")}
        action={again}
      />
    );
  }
  if (check.isError) {
    return (
      <ChecklistStep
        state={row.state}
        title={t("addChannel.account.businessUnread")}
        caption={problemMessageOf(check.error, t)}
        action={again}
      />
    );
  }
  if (check.data?.tokenAccepted === false) {
    return (
      <ChecklistStep
        state={row.state}
        title={t("connectors.telegramSetup.tokenRefused")}
        caption={t("connectors.telegramSetup.tokenRefusedHelp")}
        action={again}
      />
    );
  }
  return (
    <ChecklistStep
      state={row.state}
      title={t("connectors.telegramSetup.businessOff")}
      caption={t("connectors.telegramSetup.businessOffHelp")}
      action={again}
    />
  );
}
