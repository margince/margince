// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Briefcase } from "lucide-react";
import { useState } from "react";
import { ErrorLine } from "../../design-system/errorline";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { AddChannelDialog } from "./connectors.addchannel";
import type { CustomerChannel } from "./connectors.addchannel.model";
import {
  ChannelSetUpRow,
  ChannelWithheldPanel,
} from "./connectors.channelrows";
import { useChannelConnections, WorkspaceBotRows } from "./connectors.telegram";
import { TelegramBusinessRows } from "./connectors.telegrambusiness";

/** Telegram as one card: the company bot, then the Business accounts linked to
 *  it. Both Set up rows open the guided steps of Add customer channel, so a
 *  channel has one order and one set of instructions. */
export function TelegramChannelPanel() {
  const t = useT();
  const qc = useQueryClient();
  const canCreate = useCanWrite("channel_connection", "create");
  const canChange = useCanWrite("channel_connection", "update");
  const query = useChannelConnections();
  const [settingUp, setSettingUp] = useState<CustomerChannel | null>(null);
  const title = t("connectors.channel.telegram");
  const intro = t("connectors.telegramSub");
  if (!canChange) return <ChannelWithheldPanel title={title} intro={intro} />;
  const listed = query.data?.notConfigured ? undefined : query.data;
  const live = listed !== undefined;
  const bot = listed?.data.find(
    (connection) => connection.provider === "telegram",
  );
  const setUp = (channel: CustomerChannel) =>
    canCreate ? () => setSettingUp(channel) : undefined;
  return (
    <Panel title={title}>
      <PanelBody>
        <PanelIntro>{intro}</PanelIntro>
        {/* Once read, the rows stay through a failed refresh: they hold the
            bot's dialogs, and a poll that fails must not close an open one. */}
        {query.data ? (
          <>
            {query.isError && <ErrorLine error={query.error} />}
            <ProviderList headingLevel="h4">
              <WorkspaceBotRows
                provider="telegram"
                setUpFacts="connectors.channel.botFact"
                onSetUp={setUp("bot")}
              />
              {live && !bot && (
                <ChannelSetUpRow
                  mark={<Briefcase />}
                  name={t("connectors.tgbiz.title")}
                  facts={t("connectors.channel.businessFact")}
                  lockedBy={
                    canCreate
                      ? t("connectors.channel.businessLocked")
                      : undefined
                  }
                />
              )}
            </ProviderList>
          </>
        ) : (
          <QueryStates query={query} pendingLabel={title}>
            {null}
          </QueryStates>
        )}
      </PanelBody>
      {bot && <TelegramBusinessRows bot={bot} onSetUp={setUp("account")} />}
      {settingUp && (
        <AddChannelDialog
          startWith={settingUp}
          onClose={() => {
            setSettingUp(null);
            void qc.invalidateQueries({ queryKey: ["channel-connections"] });
            void qc.invalidateQueries({
              queryKey: ["telegram-business-connections"],
            });
          }}
        />
      )}
    </Panel>
  );
}
