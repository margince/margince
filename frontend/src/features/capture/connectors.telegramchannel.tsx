// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Briefcase } from "lucide-react";
import { useState } from "react";
import {
  Panel,
  PanelBody,
  PanelGroupHead,
  PanelIntro,
} from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import {
  BUSINESS_LINKS_KEY,
  CHANNEL_CONNECTIONS_KEY,
} from "./channelconfiguration";
import { AddChannelDialog, useSetUpFocus } from "./connectors.addchannel";
import type { CustomerChannel } from "./connectors.addchannel.model";
import { ChannelSetUpRow, WithheldAccounts } from "./connectors.channelrows";
import { useChannelConnections, WorkspaceBotRows } from "./connectors.telegram";
import { TelegramBusinessRows } from "./connectors.telegrambusiness";

/** Telegram as one card: the company bot, then the Business accounts linked to
 *  it. Both Set up rows open the guided steps of Add customer channel, so a
 *  channel has one order and one set of instructions. Any reader of the list
 *  sees the bot, so one who may delete can remove a second; the Business list
 *  answers only to `update`. */
export function TelegramChannelPanel() {
  const t = useT();
  return (
    <Panel title={t("connectors.channel.telegram")}>
      <TelegramChannelBody />
    </Panel>
  );
}

// Drawn inside the Panel, so a connect that removes its Set up row can hand
// focus to the panel's title.
function TelegramChannelBody() {
  const t = useT();
  const qc = useQueryClient();
  const canCreate = useCanWrite("channel_connection", "create");
  const canChange = useCanWrite("channel_connection", "update");
  const query = useChannelConnections();
  const focus = useSetUpFocus();
  const [settingUp, setSettingUp] = useState<CustomerChannel | null>(null);
  const title = t("connectors.channel.telegram");
  const listed = query.data?.notConfigured ? undefined : query.data;
  const bot = listed?.data.find(
    (connection) => connection.provider === "telegram",
  );
  // The guided steps check the bot and list the other channels, which takes
  // `update`; a reader who may only create gets the bot's own token form.
  const setUp = (channel: CustomerChannel) =>
    canCreate && canChange
      ? () => {
          focus.opened();
          setSettingUp(channel);
        }
      : undefined;
  return (
    <>
      <PanelBody>
        <PanelIntro>{t("connectors.telegramSub")}</PanelIntro>
        <QueryStates query={query} pendingLabel={title} keep>
          <ProviderList headingLevel="h4">
            <WorkspaceBotRows
              provider="telegram"
              setUpFacts="connectors.channel.botFact"
              onSetUp={setUp("bot")}
            />
            {listed && !bot && (
              <ChannelSetUpRow
                mark={<Briefcase />}
                name={t("connectors.tgbiz.title")}
                facts={t("connectors.channel.businessFact")}
                lockedBy={
                  canCreate && canChange
                    ? t("connectors.channel.businessLocked")
                    : undefined
                }
              />
            )}
          </ProviderList>
        </QueryStates>
      </PanelBody>
      {bot && canChange && (
        <TelegramBusinessRows bot={bot} onSetUp={setUp("account")} />
      )}
      {bot && !canChange && <WithheldBusinessGroup />}
      {settingUp && (
        <AddChannelDialog
          startWith={settingUp}
          returnFocusTo={focus.target}
          onDone={focus.done}
          onClose={() => {
            focus.closed();
            setSettingUp(null);
            void qc.invalidateQueries({ queryKey: CHANNEL_CONNECTIONS_KEY });
            void qc.invalidateQueries({ queryKey: BUSINESS_LINKS_KEY });
          }}
        />
      )}
    </>
  );
}

function WithheldBusinessGroup() {
  const t = useT();
  const group = t("connectors.channel.businessGroup");
  return (
    <>
      <PanelGroupHead level="h4" title={group} />
      <PanelBody>
        <WithheldAccounts label={group} />
      </PanelBody>
    </>
  );
}
