// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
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
import { problemMessageOf, unwrap } from "../lib/problem";
import { LinkExistingDialog } from "./channellinkdialog";
import { ChannelSyncEnded } from "./channelsyncended";
import { ChannelSyncHealth } from "./channelsynchealth";
import { ChannelSyncSettings } from "./channelsyncsettings";
import {
  MESSENGER_PROVIDERS,
  type MessengerProvider,
} from "./messenger/messenger.queries";
import { useMessengerService } from "./messenger/messenger.service";

type LinkableChannel = components["schemas"]["LinkableChannel"];
type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type ChannelLink = components["schemas"]["ChannelLink"];
type ChannelInvites = components["schemas"]["ChannelInvites"];
type LinkChannelRequest = components["schemas"]["LinkChannelRequest"];
type RecordType = components["schemas"]["ChannelLinkRecordType"];

// A deal and its project share one channel, so every record's read goes stale
// when any link changes.
export const CHANNEL_LINK_KEY = "channel-link";

type RecordRef = Readonly<{ recordType: RecordType; recordId: string }>;

function linkPath({ recordType, recordId }: RecordRef) {
  return { params: { path: { record_type: recordType, id: recordId } } };
}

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
        {state?.last_sync && (
          <ChannelSyncEnded sync={state.last_sync} canEdit={canEdit} />
        )}
        {state?.state === "none" && (
          <UnlinkedBody record={ref} canEdit={canEdit} onCreated={setInvites} />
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
          />
        )}
        {state?.link && state.sync && state.state !== "paused" && (
          <ChannelSyncHealth
            health={state.sync}
            reading={state.link.save_channel_updates !== false}
          />
        )}
        {invites && <InvitesNotice invites={invites} />}
      </QueryStates>
    </OverviewCard>
  );
}

// The link verb both ways in: create posts no channel name, existing posts the
// one the reader typed. Each caller passes the whole request, so a click never
// sends a form state older than the one it was pressed on.
function useLinkChannel(
  record: RecordRef,
  onCreated?: (invites: ChannelInvites | null) => void,
) {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: LinkChannelRequest) =>
      unwrap(
        await api.POST("/channel-links/{record_type}/{id}", {
          ...linkPath(record),
          body,
        }),
        t,
      ),
    onSuccess: async (answer, body) => {
      if (body.mode === "create") onCreated?.(answer.invites ?? null);
      await qc.invalidateQueries({ queryKey: [CHANNEL_LINK_KEY] });
    },
  });
}

// The channels the record can be linked to. It is read only while the dialog
// is open, because the list is the bot's and changes in the chat.
function useLinkableChannels(
  record: RecordRef,
  open: boolean,
  provider: MessengerProvider,
) {
  const t = useT();
  return useQuery({
    queryKey: [
      CHANNEL_LINK_KEY,
      "linkable",
      provider,
      record.recordType,
      record.recordId,
    ],
    enabled: open,
    queryFn: async (): Promise<LinkableChannel[]> =>
      unwrap(
        await api.GET("/channel-links/{record_type}/{id}/channels", {
          params: {
            path: { record_type: record.recordType, id: record.recordId },
            query: { provider },
          },
        }),
        t,
      ).channels,
  });
}

function UnlinkedBody({
  record,
  canEdit,
  onCreated,
}: Readonly<{
  record: RecordRef;
  canEdit: boolean;
  onCreated: (invites: ChannelInvites | null) => void;
}>) {
  const t = useT();
  const link = useLinkChannel(record, onCreated);
  const service = useMessengerService();
  const provider =
    service.data?.active_provider ?? service.data?.providers?.[0] ?? "dispact";
  const createFailed = link.isError && link.variables?.mode === "create";
  return (
    <>
      <OverviewList>
        <OverviewRow
          title={t("channelLink.none")}
          sub={t("channelLink.noneSub")}
        />
      </OverviewList>
      <QueryStates query={service} pendingLabel={t("messenger.loading")}>
        {service.data?.providers?.length ? (
          <p>
            <ProviderMark providerKey={provider} />{" "}
            {MESSENGER_PROVIDERS.find((item) => item.value === provider)?.label}
          </p>
        ) : (
          <p>{t("messenger.chooseService")}</p>
        )}
      </QueryStates>
      {canEdit && Boolean(service.data?.providers?.length) && (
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
          />
        </div>
      )}
      {createFailed && (
        <Callout
          tone="danger"
          kind="outcome"
          title={t("channelLink.linkFailed")}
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
}: Readonly<{ record: RecordRef; label: string }>) {
  const service = useMessengerService();
  const provider =
    service.data?.active_provider ?? service.data?.providers?.[0];
  const [open, setOpen] = useState(false);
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
      <LinkExistingDialog
        key={provider}
        provider={provider}
        recordType={record.recordType}
        recordId={record.recordId}
        open={open}
        channels={linkable.data}
        onClose={() => {
          setOpen(false);
          link.reset();
        }}
        link={link}
      />
    </>
  );
}

// Shown once, right after a create. A member left out cannot read the channel
// until they have an account, or until an admin lets the app add them.
function InvitesNotice({ invites }: Readonly<{ invites: ChannelInvites }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const lines = [
    invites.not_in_chat > 0 &&
      plural("channelLink.notInChat", invites.not_in_chat, {
        count: formatNumber(invites.not_in_chat, locale),
      }),
    invites.not_added > 0 &&
      plural("channelLink.notAdded", invites.not_added, {
        count: formatNumber(invites.not_added, locale),
      }),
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
}: Readonly<{
  record: RecordRef;
  channel: ChannelLink;
  paused: boolean;
  postsBlocked: boolean;
  canEdit: boolean;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const [manage, Manage] = useState(false);
  const [review, setReview] = useState(false);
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
              onConfirmed={() => {
                setReview(true);
                Manage(true);
              }}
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
        <Button onClick={() => Manage(true)}>{t("channelLink.manage")}</Button>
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
