// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { ActionRow } from "../design-system/actionrow";
import { Button } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { CopyAction } from "../design-system/clipboardcopy";
import { ConfirmModal } from "../design-system/confirmmodal";
import { ErrorLine } from "../design-system/errorline";
import { OffsiteLink } from "../design-system/offsitelink";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../design-system/overviewcard";
import { ProviderMark } from "../design-system/provider-mark";
import { QueryStates } from "../design-system/querystates";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { problemCodeOf, problemMessageOf, unwrap } from "../lib/problem";
import {
  CHANNEL_LINK_KEY,
  linkPath,
  type RecordRef,
  useLinkableChannels,
  useLinkChannel,
} from "./channellink.queries";
import { LinkExistingDialog } from "./channellinkdialog";
import { ChannelCopyWarning } from "./channelprovidercopies";
import { ChannelSyncEnded } from "./channelsyncended";
import { ChannelSyncHealth } from "./channelsynchealth";
import { ChannelSyncSettings } from "./channelsyncsettings";
import { MESSENGER_PROVIDERS } from "./messenger/messenger.queries";
import {
  messengerServiceInUse,
  useMessengerService,
} from "./messenger/messenger.service";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type ChannelLink = components["schemas"]["ChannelLink"];
type ChannelInvites = components["schemas"]["ChannelInvites"];

export { CHANNEL_LINK_KEY } from "./channellink.queries";

/**
 * The team chat channel of a deal or project. It shows what it is linked to
 * and how much Margince posts there, and it links, tunes and unlinks it. One read
 * decides which of the four states the card draws.
 */
export function ChannelPanel({
  recordType,
  recordId,
  canEdit,
}: Readonly<RecordRef & { canEdit: boolean }>) {
  const t = useT();
  const ref = { recordType, recordId };
  const query = useQuery({
    queryKey: [CHANNEL_LINK_KEY, recordType, recordId],
    queryFn: async (): Promise<ChannelLinkState> =>
      unwrap(
        await api.GET("/channel-links/{record_type}/{id}", linkPath(ref)),
        t,
      ),
  });
  const state = query.data;
  // Held here, not in the unlinked body. A create moves the card to linked,
  // and the notice must outlive the body that asked for the channel.
  const [invites, setInvites] = useState<ChannelInvites | null>(null);
  if (query.isPending || (state?.state === "off" && !state.last_sync))
    return null;
  return (
    <OverviewCard title={t("channelLink.title")}>
      <QueryStates query={query} pendingLabel={t("channelLink.title")}>
        {state?.last_sync &&
          (state.state === "none" || state.state === "off") && (
            <ChannelSyncEnded sync={state.last_sync} canEdit={canEdit} />
          )}
        {state?.state === "none" && (
          <UnlinkedBody
            record={ref}
            canEdit={canEdit}
            hasEndedSync={Boolean(state.last_sync)}
            onCreated={setInvites}
          />
        )}
        {state?.link && (
          <LinkedBody
            record={ref}
            channel={state.link}
            paused={
              state.state === "paused" || channelNeedsConfirmation(state.link)
            }
            postsBlocked={
              state.sync?.delivery_error === "posting_review_required" ||
              state.sync?.delivery_error === "audience_changed" ||
              state.sync?.delivery_error === "access_lost"
            }
            canEdit={canEdit}
            hasEndedSync={Boolean(state.last_sync)}
          />
        )}
        {state?.link && state.sync && state.state !== "paused" && (
          <ChannelSyncHealth
            health={state.sync}
            reading={state.link.save_channel_updates !== false}
          />
        )}
        {state?.link && state.last_sync && canEdit && (
          <ChannelCopyWarning
            copies={state.last_sync}
            previousProvider={state.last_sync.provider}
          />
        )}
        {invites && <InvitesNotice invites={invites} />}
      </QueryStates>
    </OverviewCard>
  );
}

function UnlinkedBody({
  record,
  canEdit,
  hasEndedSync,
  onCreated,
}: Readonly<{
  record: RecordRef;
  canEdit: boolean;
  hasEndedSync: boolean;
  onCreated: (invites: ChannelInvites | null) => void;
}>) {
  const t = useT();
  const link = useLinkChannel(record, onCreated);
  const service = useMessengerService();
  const provider = messengerServiceInUse(service.data);
  const createFailed = link.isError && link.variables?.mode === "create";
  const nameTaken =
    createFailed && problemCodeOf(link.error) === "channel_name_taken";
  const [linkRequested, setLinkRequested] = useState(false);
  return (
    <>
      {!hasEndedSync && (
        <OverviewList>
          <OverviewRow
            title={t("channelLink.none")}
            sub={t("channelLink.noneSub")}
          />
        </OverviewList>
      )}
      <QueryStates query={service} pendingLabel={t("messenger.loading")}>
        {provider ? (
          <p>
            <ProviderMark providerKey={provider} />{" "}
            {MESSENGER_PROVIDERS.find((item) => item.value === provider)?.label}
          </p>
        ) : (
          <p>{t("messenger.chooseService")}</p>
        )}
      </QueryStates>
      {canEdit && provider && (
        <div className="card-actions">
          {provider !== "teams" && (
            <Button
              variant="primary"
              pending={link.isPending && link.variables?.mode === "create"}
              disabled={link.isPending}
              onClick={() => link.mutate({ mode: "create", provider })}
            >
              {t("channelLink.create")}
            </Button>
          )}
          {provider === "teams" && <p>{t("channelLink.createInTeams")}</p>}
          <LinkRecordChannelAction
            record={record}
            label={t("channelLink.linkExisting")}
            requested={linkRequested}
            onRequestHandled={() => setLinkRequested(false)}
          />
        </div>
      )}
      {createFailed && (
        <Callout
          tone="danger"
          kind="outcome"
          title={t("channelLink.linkFailed")}
          actions={
            nameTaken ? (
              <Button onClick={() => setLinkRequested(true)}>
                {t("channelLink.linkExisting")}
              </Button>
            ) : undefined
          }
        >
          {problemMessageOf(link.error, t)}
        </Callout>
      )}
    </>
  );
}

export function LinkRecordChannelAction({
  record,
  label,
  requested = false,
  onRequestHandled,
}: Readonly<{
  record: RecordRef;
  label: string;
  requested?: boolean;
  onRequestHandled?: () => void;
}>) {
  const service = useMessengerService();
  const provider = messengerServiceInUse(service.data);
  const [chosen, setOpen] = useState(false);
  const open = chosen || requested;
  const link = useLinkChannel(record);
  const linkable = useLinkableChannels(
    record,
    open && Boolean(provider),
    provider ?? "dispact",
  );
  if (!provider) return null;
  return (
    <>
      <Button onClick={() => setOpen(true)} aria-haspopup="dialog">
        {label}
      </Button>
      {/* Mounted only while open, so each open starts from an empty form. */}
      {open && (
        <LinkExistingDialog
          key={provider}
          provider={provider}
          open
          channels={linkable.data}
          channelsError={linkable.error}
          onRetryChannels={() => void linkable.refetch()}
          onClose={() => {
            setOpen(false);
            onRequestHandled?.();
            link.reset();
          }}
          link={link}
        />
      )}
    </>
  );
}

// Shown once, right after a create. A member left out cannot read the channel
// until they have an account, or until an admin lets the app add them.
function InvitesNotice({ invites }: Readonly<{ invites: ChannelInvites }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const lines = [
    invites.not_in_chat > 0 &&
      plural("channelLink.notInChat", invites.not_in_chat, {
        count: formatNumber(invites.not_in_chat, locale),
      }),
    invites.not_in_audience > 0 &&
      plural("channelLink.notInAudience", invites.not_in_audience, {
        count: formatNumber(invites.not_in_audience, locale),
      }),
    invites.not_added > 0 &&
      plural("channelLink.notAdded", invites.not_added, {
        count: formatNumber(invites.not_added, locale),
      }),
    invites.owner === "refused" && t("channelLink.ownerRefused"),
  ].filter((line): line is string => typeof line === "string");
  if (lines.length === 0) return null;
  return <Callout tone="info" kind="outcome" title={lines.join(" ")} />;
}

function LinkedBody({
  record,
  channel,
  paused,
  postsBlocked,
  canEdit,
  hasEndedSync,
}: Readonly<{
  record: RecordRef;
  channel: ChannelLink;
  paused: boolean;
  postsBlocked: boolean;
  canEdit: boolean;
  hasEndedSync: boolean;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const [manage, Manage] = useState(false);
  const [review, setReview] = useState(false);
  const openReview = () => {
    setReview(true);
    Manage(true);
  };
  return (
    <>
      <OverviewList>
        <OverviewRow
          title={
            <>
              <OffsiteLink
                href={channel.channel_url}
                label={t("channelLink.open", { name: channel.channel_name })}
              >
                {channel.channel_name}
              </OffsiteLink>
              <CopyAction
                text={channel.channel_url}
                labels={{
                  copy: t("channelLink.copy"),
                  copied: t("channelLink.copied"),
                  remedy: t("channelLink.copyRemedy"),
                }}
              />
            </>
          }
        />
      </OverviewList>
      {paused && (
        <Callout tone="warning" title={t("channelLink.paused")}>
          <p>
            {t(
              channelNeedsConfirmation(channel)
                ? "channelLink.confirmHelp"
                : "channelLink.pausedBody",
            )}
          </p>
          {canEdit && channelNeedsConfirmation(channel) && (
            <ConfirmChannelAction
              record={record}
              channel={channel}
              onConfirmed={openReview}
            />
          )}
        </Callout>
      )}
      <p>
        {t(
          paused
            ? "channelLink.recapsPaused"
            : channel.save_channel_updates === false
              ? "channelLink.readOff"
              : "channelLink.readOn",
        )}{" "}
        ·{" "}
        {t(
          paused || postsBlocked
            ? "channelLink.postsPaused"
            : channel.send_crm_updates === false
              ? "channelLink.postOff"
              : "channelLink.postOn",
        )}
      </p>
      {channel.overview_card_paused && <p>{t("channelDelivery.cardPaused")}</p>}
      {canEdit && (
        <ActionRow
          primary={
            hasEndedSync &&
            !paused &&
            channel.send_crm_updates === false &&
            channel.can_send_crm_updates !== false && (
              <Button variant="primary" onClick={openReview}>
                {t("channelPreview.title")}
              </Button>
            )
          }
        >
          <Button onClick={() => Manage(true)}>
            {t("channelLink.manage")}
          </Button>
        </ActionRow>
      )}
      {manage && (
        <ChannelSyncSettings
          channel={channel}
          recordType={record.recordType}
          recordId={record.recordId}
          initialPreview={review && !paused}
          paused={paused}
          postingBlocked={postsBlocked}
          onClose={() => {
            Manage(false);
            setReview(false);
          }}
          onSaved={() => {
            void qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
          }}
        >
          <UnlinkVerb record={record} channel={channel} />
        </ChannelSyncSettings>
      )}
    </>
  );
}

export function channelNeedsConfirmation(link: ChannelLink): boolean {
  return (
    link.status === "identity_needs_review" ||
    (link.status === "active" &&
      link.provider === "dispact" &&
      link.native_identity !== true)
  );
}

export function ConfirmChannelAction({
  record,
  channel,
  onConfirmed,
}: Readonly<{
  record: RecordRef;
  channel: ChannelLink;
  onConfirmed?: () => void;
}>) {
  const t = useT();
  const link = useLinkChannel(record);
  return (
    <>
      <Button
        pending={link.isPending}
        onClick={() =>
          link.mutate(
            {
              mode: "existing",
              provider: channel.provider,
              channel: channel.channel_slug,
              summarize_history: false,
            },
            { onSuccess: onConfirmed },
          )
        }
      >
        {t("channelLink.confirmChannel")}
      </Button>
      <ErrorLine error={link.error} />
    </>
  );
}

function UnlinkVerb({
  record,
  channel,
}: Readonly<{ record: RecordRef; channel: ChannelLink }>) {
  const t = useT();
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const unlink = useMutation({
    mutationFn: async (target: RecordRef) => {
      unwrap(
        await api.DELETE("/channel-links/{record_type}/{id}", linkPath(target)),
        t,
      );
    },
    onSuccess: () => {
      setConfirming(false);
      void qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
    },
  });
  const verb = (
    <Button
      variant="danger"
      aria-haspopup="dialog"
      aria-label={t("channelLink.unlinkNamed", { name: channel.channel_name })}
      onClick={() => setConfirming(true)}
    >
      {t("channelLink.unlink")}
    </Button>
  );
  return (
    <>
      {verb}
      <ConfirmModal
        open={confirming}
        onClose={() => setConfirming(false)}
        title={t("channelLink.unlinkTitle")}
        confirmLabel={t("channelLink.unlink")}
        confirmVariant="danger"
        pending={unlink.isPending}
        error={unlink.isError ? problemMessageOf(unlink.error, t) : null}
        onConfirm={() => unlink.mutate(record)}
      >
        <p>{t("channelLink.unlinkBody")}</p>
      </ConfirmModal>
    </>
  );
}
