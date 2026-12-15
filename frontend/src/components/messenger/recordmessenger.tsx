// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { DockedWindow, type DockState } from "../../design-system/dockedwindow";
import { IconAction } from "../../design-system/iconaction";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { unwrap } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { settingsHref } from "../../lib/settingsrouting";
import { useUrlParams } from "../../lib/urlstate";
import { LinkRecordChannelAction } from "../channellinkdialog";
import { CHANNEL_LINK_KEY, ConfirmChannelAction } from "../channelpanel";
import {
  channelNeedsConfirmation,
  usePostingReviewAfterLink,
} from "../channelpostingreview";
import { MessengerAccountActions } from "./messenger.account";
import { MessengerMessages } from "./messenger.messages";
import {
  type MessengerScope,
  useMessengerConversation,
  useMessengerIdentity,
} from "./messenger.queries";
import "./messenger.css";

type ChannelLink = components["schemas"]["ChannelLink"];
type ChannelLinkState = components["schemas"]["ChannelLinkState"];

type RecordType = components["schemas"]["ChannelLinkRecordType"];

export function RecordMessenger({
  recordType,
  recordId,
  disabled,
  reasonId,
}: Readonly<{
  recordType: RecordType;
  recordId: string;
  name: string;
  disabled?: boolean;
  reasonId?: string;
}>) {
  const t = useT();
  const [params, replaceParams] = useUrlParams();
  const [open, Open] = useState(() => params.has("messenger") && !disabled);
  return (
    <>
      <IconAction
        label={t("messenger.verb")}
        word={t("messenger.verb")}
        action="message"
        disabled={disabled}
        reasonId={reasonId}
        onClick={() => Open(true)}
      />
      {open && (
        <RecordMessengerWindow
          recordType={recordType}
          recordId={recordId}
          onClose={() => {
            Open(false);
            const next = new Map(params);
            next.delete("messenger");
            next.delete("provider");
            replaceParams(next);
          }}
        />
      )}
    </>
  );
}

function RecordMessengerWindow({
  recordType,
  recordId,
  onClose,
}: Readonly<{
  recordType: RecordType;
  recordId: string;
  onClose: () => void;
}>) {
  const t = useT();
  const [dock, setDock] = useState<DockState>("open");
  const seat = useViewerId();
  const link = useQuery({
    queryKey: [CHANNEL_LINK_KEY, recordType, recordId],
    queryFn: async () =>
      unwrap(
        await api.GET("/channel-links/{record_type}/{id}", {
          params: { path: { record_type: recordType, id: recordId } },
        }),
        t,
      ),
  });
  const { onLinked, review } = usePostingReviewAfterLink(
    { recordType, recordId },
    link.data,
  );
  const linked = link.data?.link;
  const provider = linked?.provider ?? "dispact";
  const confirmed =
    linked?.status === "active" && !channelNeedsConfirmation(linked);
  const identity = useMessengerIdentity(
    provider,
    Boolean(seat && confirmed),
    seat,
  );
  const scope: MessengerScope = {
    provider,
    account: JSON.stringify([
      seat,
      identity.data?.workspace,
      identity.data?.grant_version,
    ]),
    record_type: recordType,
    id: recordId,
  };
  const conversation = linked?.channel_slug ?? "";
  const context = useMessengerConversation(
    scope,
    conversation,
    confirmed && identity.data?.state === "connected",
  );
  const title = linked?.channel_name || t("messenger.verb");
  if (
    confirmed &&
    identity.data?.state === "connected" &&
    seat &&
    context.data
  ) {
    return (
      <>
        {review}
        <MessengerMessages
          key={JSON.stringify([linked.id, context.data.grant_version])}
          scope={scope}
          context={context.data}
          seat={seat}
          initialRoot={linked.root_id ?? ""}
          frame={(aside, transcript) => (
            <DockedWindow
              title={title}
              aside={aside}
              state={dock}
              onStateChange={setDock}
              onClose={onClose}
            >
              <div className="record-messenger">
                {context.isError && (
                  <div className="messenger-retry" role="status">
                    <span>{t("messenger.loadProblem")}</span>
                    <Button onClick={() => void context.refetch()}>
                      {t("common.retry")}
                    </Button>
                  </div>
                )}
                {transcript}
              </div>
            </DockedWindow>
          )}
        />
      </>
    );
  }
  // The review keeps the first slot in both returns, so the arriving
  // conversation does not remount it and drop a pending enable.
  return (
    <>
      {review}
      <DockedWindow
        title={title}
        state={dock}
        onStateChange={setDock}
        onClose={onClose}
      >
        <div className="record-messenger">
          <QueryStates query={link} pendingLabel={t("messenger.loading")}>
            <MessengerUnavailable
              linked={linked}
              confirmed={confirmed}
              identity={identity}
              context={context}
              scope={scope}
              onLinked={onLinked}
            />
          </QueryStates>
        </div>
      </DockedWindow>
    </>
  );
}

function MessengerUnavailable({
  linked,
  confirmed,
  identity,
  context,
  scope,
  onLinked,
}: Readonly<{
  onLinked: (answer: ChannelLinkState) => void;
  linked: ChannelLink | undefined;
  confirmed: boolean;
  identity: ReturnType<typeof useMessengerIdentity>;
  context: ReturnType<typeof useMessengerConversation>;
  scope: MessengerScope;
}>) {
  const t = useT();
  const canConfirm = useCanWrite(scope.record_type, "update");
  const record = { recordType: scope.record_type, recordId: scope.id };
  if (!linked) {
    return (
      <>
        <p>{t("channelLink.none")}</p>
        {canConfirm && (
          <LinkRecordChannelAction
            record={record}
            label={t("channelLink.linkCta")}
            onLinked={onLinked}
          />
        )}
      </>
    );
  }
  if (!confirmed) {
    const reason =
      linked.status === "channel_gone"
        ? "channelLink.pausedBody"
        : "channelLink.confirmHelp";
    return (
      <>
        <p>{t(reason)}</p>
        {channelNeedsConfirmation(linked) &&
          (canConfirm ? (
            <ConfirmChannelAction record={record} channel={linked} />
          ) : (
            <p>{t("channelLink.confirmNeedsEditor")}</p>
          ))}
      </>
    );
  }
  return (
    <QueryStates query={identity} pendingLabel={t("messenger.loading")}>
      {identity.data?.state === "connected" ? (
        <QueryStates query={context} pendingLabel={t("messenger.loading")}>
          {null}
        </QueryStates>
      ) : (
        <>
          <MessengerAccountActions
            provider={scope.provider}
            state={identity.data?.state}
            returnRecord={scope}
            showSettings={false}
          />
          <AppLink href={routeHash(settingsHref("connections", "messenger"))}>
            {t("messenger.settings")}
          </AppLink>
        </>
      )}
    </QueryStates>
  );
}
