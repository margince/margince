// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { isTeam } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ChoiceList } from "../../design-system/choicelist";
import { ErrorLine } from "../../design-system/errorline";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { AccountReadiness } from "./connectors.addchannel.before";
import { accountArrival, linkChoices } from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  StepActions,
  type StepNav,
  useBaseline,
} from "./connectors.addchannel.parts";
import {
  LISTEN_MS,
  useBotForm,
  useTelegramBot,
} from "./connectors.addchannel.telegram";
import { businessAccountProgress } from "./connectors.businesshealth";
import { SetupValue } from "./connectors.businesssetup";
import { readers, useBusinessConnections } from "./connectors.telegrambusiness";
import { ApproveBusinessDialog } from "./connectors.telegrambusiness.dialogs";
import "./connectors.css";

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
  const botForm = useBotForm();
  const [linkId, setLinkId] = useState<string>();
  let body = null;
  if (step === 0) {
    const before = {
      bot,
      teams: roster.isSuccess ? teams : undefined,
      nav,
      onConnectBot: () => botForm.open(bot),
    };
    body = (
      <QueryStates query={query} pendingLabel={t("connectors.telegramTitle")}>
        <AccountReadiness {...before} />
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
      {botForm.form}
    </>
  );
}

type Team = components["schemas"]["Team"];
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
  const stepsId = useId();
  const { choices, chosen } = linkChoices(links.data, picked);
  return (
    <>
      <p id={stepsId}>{t("connectors.tgbiz.stepsTitle")}</p>
      <ol className="form-stack business-setup-steps" aria-labelledby={stepsId}>
        <li>{t("addChannel.account.ownerOpens")}</li>
        <li>{t("addChannel.account.ownerTaps")}</li>
        <li>
          <div className="form-stack">
            {t("addChannel.account.ownerEnters")}
            <SetupValue
              label={t("addChannel.account.botName")}
              copy={t("addChannel.account.copyBotName")}
              value={`@${bot.channelLabel}`}
            />
          </div>
        </li>
        <li>{t("addChannel.account.ownerChooses")}</li>
      </ol>
      {choices.length > 1 && (
        <ChoiceList
          legend={t("addChannel.account.whichLink")}
          value={chosen?.id ?? ""}
          onChange={onPick}
          choices={choices.map((link) => ({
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
