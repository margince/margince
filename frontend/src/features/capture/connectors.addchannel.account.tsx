// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { isTeam } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ChoiceList } from "../../design-system/choicelist";
import { CopyableText } from "../../design-system/clipboardcopy";
import { ErrorLine } from "../../design-system/errorline";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { problemMessageOf } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  accountArrival,
  accountReadiness,
  pendingLinks,
  type Readiness,
} from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  StepActions,
  type StepNav,
  useBaseline,
} from "./connectors.addchannel.parts";
import { LISTEN_MS, useTelegramBot } from "./connectors.addchannel.telegram";
import { businessAccountProgress } from "./connectors.businesshealth";
import { botStopReason } from "./connectors.telegram";
import { readers, useBusinessConnections } from "./connectors.telegrambusiness";
import { ApproveBusinessDialog } from "./connectors.telegrambusiness.dialogs";
import { useTelegramSetupCheck } from "./connectors.telegramsetup";
import { BotConnectForm } from "./telegram-connect-form";

type ChannelConnection = components["schemas"]["ChannelConnection"];

/**
 * A Telegram account through Chat Automation. The bot must poll and allow
 * Business Mode before the owner links it, or Margince never sees the link.
 * Then the link is approved, and a test message proves the account files.
 */
export function AccountFlow({
  step,
  nav,
}: Readonly<{ step: number; nav: StepNav }>) {
  const t = useT();
  const { query, bot } = useTelegramBot();
  const links = useBusinessConnections(Boolean(bot), LISTEN_MS);
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const [connectingBot, setConnectingBot] = useState(false);
  const [linkId, setLinkId] = useState<string>();
  let body = null;
  if (step === 0) {
    const before = {
      bot,
      teams: roster.isSuccess ? teams : undefined,
      nav,
      onConnectBot: () => setConnectingBot(true),
    };
    body = (
      <QueryStates query={query} pendingLabel={t("connectors.telegramTitle")}>
        {bot ? (
          <BeforeWithBot {...before} bot={bot} />
        ) : (
          <BeforeYouStart {...before} businessMode={undefined} />
        )}
        <RosterFailedLine kind="team" roster={roster} />
      </QueryStates>
    );
  } else if (bot && step === 1) {
    body = (
      <OwnerLinks
        bot={bot}
        links={links}
        picked={linkId}
        onPick={setLinkId}
        nav={nav}
      />
    );
  } else if (step === 2) {
    body = (
      <ApproveLink
        link={links.data?.find((link) => link.id === linkId)}
        teams={teams}
        nav={nav}
      />
    );
  } else {
    body = (
      <LinkFirstMessage
        link={links.data?.find((link) => link.id === linkId)}
        nav={nav}
      />
    );
  }
  return (
    <>
      {body}
      <BotConnectForm
        provider="telegram"
        open={connectingBot}
        onClose={() => setConnectingBot(false)}
        onConnected={() => setConnectingBot(false)}
      />
    </>
  );
}

type Team = components["schemas"]["Team"];

type BeforeProps = Readonly<{
  bot: ChannelConnection | undefined;
  teams: readonly Team[] | undefined;
  nav: StepNav;
  onConnectBot: () => void;
}>;

function BeforeWithBot(props: BeforeProps & { bot: ChannelConnection }) {
  const check = useTelegramSetupCheck(props.bot.id);
  return (
    <BeforeYouStart
      {...props}
      businessMode={check.data?.businessMode}
      check={check}
    />
  );
}

function BeforeYouStart({
  bot,
  teams,
  nav,
  onConnectBot,
  businessMode,
  check,
}: BeforeProps &
  Readonly<{
    businessMode: boolean | undefined;
    check?: ReturnType<typeof useTelegramSetupCheck>;
  }>) {
  const t = useT();
  const polling = bot?.status === "connected";
  const rows = accountReadiness({
    botPolling: polling,
    businessMode: check?.data?.tokenAccepted ? businessMode : undefined,
    teams: teams?.length,
  });
  const ready = rows.every((row) => row.state === "done");
  return (
    <>
      <Checklist label={t("addChannel.step.before")}>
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
  check?: ReturnType<typeof useTelegramSetupCheck>;
  onConnectBot: () => void;
}>) {
  const t = useT();
  const { state } = row;
  if (row.id === "bot") {
    if (state === "done" && bot) {
      return (
        <ChecklistStep
          state="done"
          title={t("addChannel.account.botOk", { username: bot.channelLabel })}
        />
      );
    }
    const stop = bot && botStopReason(bot.status);
    return (
      <ChecklistStep
        state={state}
        title={
          bot
            ? t("addChannel.account.botStopped", { username: bot.channelLabel })
            : t("addChannel.account.botMissing")
        }
        caption={stop ? t(stop) : t("addChannel.account.botMissingHelp")}
        action={
          bot ? undefined : (
            <Button aria-haspopup="dialog" onClick={onConnectBot}>
              {t("addChannel.account.connectBot")}
            </Button>
          )
        }
      />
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
  check?: ReturnType<typeof useTelegramSetupCheck>;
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
  const again = (
    <Button
      pending={check.isFetching}
      onClick={() => {
        void check.refetch();
      }}
    >
      {t("connectors.telegramSetup.checkAgain")}
    </Button>
  );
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
      title={t(
        check.data
          ? "connectors.telegramSetup.businessOff"
          : "connectors.telegramSetup.checking",
      )}
      caption={check.data && t("connectors.telegramSetup.businessOffHelp")}
      action={again}
    />
  );
}

type Link = components["schemas"]["TelegramBusinessConnection"];

function OwnerLinks({
  bot,
  links,
  picked,
  onPick,
  nav,
}: Readonly<{
  bot: ChannelConnection;
  links: ReturnType<typeof useBusinessConnections>;
  picked: string | undefined;
  onPick: (id: string) => void;
  nav: StepNav;
}>) {
  const t = useT();
  const pending = pendingLinks(links.data);
  const chosen =
    pending.find((link) => link.id === picked) ?? pending.at(0) ?? undefined;
  return (
    <>
      <p>{t("connectors.tgbiz.stepsTitle")}</p>
      <ol>
        <li>{t("connectors.tgbiz.step1")}</li>
        <li>{t("connectors.tgbiz.step2", { username: bot.channelLabel })}</li>
        <li>{t("connectors.tgbiz.step3")}</li>
      </ol>
      <CopyableText
        text={`@${bot.channelLabel}`}
        label={t("addChannel.account.botName")}
      />
      {pending.length > 1 && (
        <ChoiceList
          legend={t("addChannel.account.whichLink")}
          value={chosen?.id ?? ""}
          onChange={onPick}
          choices={pending.map((link) => ({
            value: link.id,
            label: link.ownerLabel,
          }))}
        />
      )}
      <div aria-live="polite">
        <Checklist label={t("addChannel.step.ownerLinks")}>
          {chosen ? (
            <ChecklistStep
              state="done"
              title={t("addChannel.account.linkReceived", {
                owner: chosen.ownerLabel,
              })}
              caption={t("addChannel.account.linkReceivedHelp")}
            />
          ) : (
            <ChecklistStep
              state="waiting"
              waitingLabel={t("addChannel.listening")}
              title={t("addChannel.account.waitLink")}
              caption={t("connectors.tgbiz.emptyNote")}
            />
          )}
        </Checklist>
      </div>
      <ErrorLine error={links.isError && links.error} />
      <StepActions
        nav={{
          ...nav,
          next: () => {
            if (chosen) onPick(chosen.id);
            nav.next();
          },
        }}
        waitFor={chosen ? undefined : t("addChannel.account.linkFirst")}
      />
    </>
  );
}

function ApproveLink({
  link,
  teams,
  nav,
}: Readonly<{
  link: Link | undefined;
  teams: readonly Team[];
  nav: StepNav;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const [approving, setApproving] = useState(false);
  const refresh = () =>
    qc.invalidateQueries({ queryKey: ["telegram-business-connections"] });
  const approved = link?.status === "connected";
  const team = teams.find((candidate) => candidate.id === link?.readerTeamId);
  return (
    <>
      {link && approved && (
        <Checklist label={t("addChannel.step.approve")}>
          <ChecklistStep
            state="done"
            title={t("addChannel.account.approved", { owner: link.ownerLabel })}
            caption={readers(
              link,
              team?.name ?? t("sharedMailboxes.unknownTeam"),
              t,
            )}
          />
        </Checklist>
      )}
      {link && link.status === "pending_approval" && (
        <>
          <p>{t("connectors.tgbiz.approveBody")}</p>
          <div>
            <Button aria-haspopup="dialog" onClick={() => setApproving(true)}>
              {t("connectors.tgbiz.approve")}
            </Button>
          </div>
        </>
      )}
      {link?.status === "disconnected" && (
        <p>{t("connectors.tgbiz.offReason")}</p>
      )}
      {approving && link && (
        <ApproveBusinessDialog
          connection={link}
          teams={teams}
          onClose={() => setApproving(false)}
          onDone={() => {
            setApproving(false);
            void refresh();
          }}
          onSwitchedOff={() => void refresh()}
        />
      )}
      <StepActions
        nav={nav}
        waitFor={approved ? undefined : t("addChannel.account.approveFirst")}
      />
    </>
  );
}

function LinkFirstMessage({
  link,
  nav,
}: Readonly<{ link: Link | undefined; nav: StepNav }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const baseline = useBaseline(
    link !== undefined,
    () => link?.lastReceivedAt ?? null,
  );
  const arrival = accountArrival(link, baseline);
  return (
    <>
      <ArrivalSteps
        arrival={arrival}
        send={t("addChannel.account.send", { owner: link?.ownerLabel ?? "" })}
        failure={
          link &&
          businessAccountProgress(
            link,
            t,
            (instant) => formatDateTime(instant, locale, zone),
            { now },
          )
        }
      />
      <StepActions
        nav={nav}
        waitFor={
          arrival.state === "filed" ? undefined : t("addChannel.waitMessage")
        }
      />
    </>
  );
}
