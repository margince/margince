// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button, Checkbox, Disclosure, Modal } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { Heading } from "../design-system/heading";
import { Select } from "../design-system/select";
import { SettingList, SettingRow } from "../design-system/settingrow";
import { Switch } from "../design-system/switch";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { problemMessageOf, unwrap } from "../lib/problem";
import { ChannelConversationPicker } from "./channelconversationpicker";
import { ChannelDeliveryRecovery } from "./channeldeliveryreview";
import { ChannelHistoryProfile } from "./channelhistoryprofile";
import { isVerbosity, type Verbosity } from "./channellinkdialog";
import { ChannelOutboundPreview } from "./channeloutboundpreview";

type Link = components["schemas"]["ChannelLink"];
type Patch = components["schemas"]["SetChannelVerbosityRequest"];
type Kind = components["schemas"]["ChannelLinkRecordType"];

export function ChannelSyncSettings({
  channel,
  recordType,
  recordId,
  onClose,
  onSaved,
  initialPreview = false,
  paused = false,
  postingBlocked = false,
  children,
}: Readonly<{
  channel: Link;
  recordType: Kind;
  recordId: string;
  onClose: () => void;
  onSaved: () => void;
  initialPreview?: boolean;
  paused?: boolean;
  postingBlocked?: boolean;
  children: ReactNode;
}>) {
  const t = useT();
  const [previewOpen, setPreviewOpen] = useState(initialPreview);
  const heading = useId();
  const toast = useToast();
  const mutation = useMutation({
    mutationFn: async ({
      recordType,
      recordId,
      body,
    }: Readonly<{ recordType: Kind; recordId: string; body: Patch }>) =>
      unwrap(
        await api.PATCH("/channel-links/{record_type}/{id}", {
          params: { path: { record_type: recordType, id: recordId } },
          body,
        }),
      ),
    onSuccess: () => {
      onSaved();
      toast.show(t("settings.saved"));
      setPreviewOpen(false);
    },
  });
  const patch = (body: Patch) =>
    mutation.mutate({
      recordType,
      recordId,
      body: { ...body, expected_link_id: channel.id },
    });
  return (
    <Modal
      open
      intent="form"
      labelledBy={heading}
      onClose={onClose}
      closeDisabled={mutation.isPending}
    >
      <Heading size="large" className="t-h2 modal-title" id={heading}>
        {t("channelLink.manage")}
      </Heading>
      <div className="form-stack">
        <p>{channel.channel_name}</p>
        {paused && <p>{t("channelLink.recapsPaused")}</p>}
        {(paused || postingBlocked) && <p>{t("channelLink.postsPaused")}</p>}
        <Switch
          label={t("channelLink.readDirection")}
          checked={channel.save_channel_updates ?? true}
          pending={mutation.isPending}
          onChange={(value) =>
            patch({
              save_channel_updates: value,
            })
          }
        />
        {channel.can_send_crm_updates === false && (
          <p>{t("channelLink.privateTeamsReadOnly")}</p>
        )}
        <Switch
          label={t("channelLink.postDirection")}
          disabled={paused || channel.can_send_crm_updates === false}
          checked={channel.send_crm_updates ?? true}
          pending={mutation.isPending}
          onChange={(value) => {
            if (value) setPreviewOpen(true);
            else patch({ send_crm_updates: false });
          }}
        />
        {!paused && channel.can_send_crm_updates !== false && (
          <Button
            disabled={mutation.isPending}
            onClick={() => setPreviewOpen(true)}
          >
            {t("channelPreview.title")}
          </Button>
        )}
        {previewOpen && !paused && (
          <ChannelOutboundPreview
            channel={channel}
            recordType={recordType}
            recordId={recordId}
            busy={mutation.isPending}
            error={mutation.error ? problemMessageOf(mutation.error, t) : null}
            onClose={() => setPreviewOpen(false)}
            onConfirm={(preview) =>
              patch({
                send_crm_updates: true,
                expected_link_id: preview.link_id,
                expected_version: preview.version,
              })
            }
          />
        )}
        <ChannelDeliveryRecovery
          channel={channel}
          recordType={recordType}
          recordId={recordId}
          busy={mutation.isPending}
        />
        {channel.provider === "slack" && (
          <Disclosure summary={t("channelProfile.details")}>
            <ChannelHistoryProfile profile={channel.history_profile} />
          </Disclosure>
        )}
        <VerbositySetting
          recordType={recordType}
          recordId={recordId}
          verbosity={channel.verbosity}
          canEdit={!paused}
          onSaved={onSaved}
        />
        <ConversationSetting
          channel={channel}
          recordType={recordType}
          recordId={recordId}
          canEdit={!paused}
          busy={mutation.isPending}
          onChoose={(root) => patch({ root_id: root })}
        />
        {children}
        {mutation.isError && (
          <Callout tone="danger" title={t("channelLink.verbosityFailed")}>
            {problemMessageOf(mutation.error, t)}
          </Callout>
        )}
      </div>
      <div className="actions">
        <Button onClick={onClose} disabled={mutation.isPending}>
          {t("common.close")}
        </Button>
      </div>
    </Modal>
  );
}

function VerbositySetting({
  recordType,
  recordId,
  verbosity,
  canEdit,
  onSaved,
}: Readonly<{
  recordType: Kind;
  recordId: string;
  verbosity: Verbosity;
  canEdit: boolean;
  onSaved: () => void;
}>) {
  const t = useT();
  const change = useMutation({
    mutationFn: async (next: Verbosity) =>
      unwrap(
        await api.PATCH("/channel-links/{record_type}/{id}", {
          params: { path: { record_type: recordType, id: recordId } },
          body: { verbosity: next },
        }),
        t,
      ),
    onSuccess: onSaved,
  });
  return (
    <>
      <SettingList>
        <SettingRow
          label={t("channelLink.verbosity")}
          description={t("channelLink.verbosityHint")}
          control={(control) => (
            <Select
              {...control}
              options={[
                ...(verbosity === "everything" || verbosity === "milestones"
                  ? [
                      {
                        value: verbosity,
                        label: t(`channelLink.verbosity.${verbosity}`),
                      },
                    ]
                  : []),
                {
                  value: "important",
                  label: t("channelLink.verbosity.important"),
                },
                { value: "silent", label: t("channelLink.verbosity.silent") },
              ]}
              value={change.isPending ? change.variables : verbosity}
              disabled={!canEdit}
              aria-busy={change.isPending}
              onChange={(value) => {
                if (isVerbosity(value)) change.mutate(value);
              }}
            />
          )}
        />
      </SettingList>
      {change.isError && (
        <Callout
          tone="danger"
          kind="outcome"
          title={t("channelLink.verbosityFailed")}
        >
          {problemMessageOf(change.error, t)}
        </Callout>
      )}
    </>
  );
}

// A whole-channel link may narrow to one conversation, once, when it was made
// through a chat that reads single conversations: the server's native_identity.
function ConversationSetting({
  channel,
  recordType,
  recordId,
  canEdit,
  busy,
  onChoose,
}: Readonly<{
  channel: Link;
  recordType: Kind;
  recordId: string;
  canEdit: boolean;
  busy: boolean;
  onChoose: (root: string) => void;
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [root, setRoot] = useState("");
  const chosen = Boolean(channel.root_id);
  if (!chosen && !channel.native_identity) return null;
  const choosing = !chosen && canEdit;
  return (
    <SettingList>
      <SettingRow
        label={t("channelLink.conversation")}
        description={t(
          chosen
            ? "channelLink.conversationChosen"
            : "channelLink.conversationHint",
        )}
        value={
          choosing
            ? undefined
            : t(
                chosen
                  ? "channelLink.oneConversation"
                  : "channelLink.wholeChannel",
              )
        }
        layout={choosing ? "stack" : "inline"}
        control={
          choosing && (
            <div className="form-stack">
              <Checkbox
                label={t("channelLink.followOne")}
                checked={open}
                onChange={(event) => {
                  setOpen(event.target.checked);
                  setRoot("");
                }}
              />
              {open && (
                <>
                  <ChannelConversationPicker
                    provider={channel.provider}
                    recordType={recordType}
                    recordId={recordId}
                    channel={channel.channel_slug}
                    value={root}
                    onChange={setRoot}
                  />
                  <Button
                    disabled={!root}
                    pending={busy}
                    onClick={() => onChoose(root)}
                  >
                    {t("channelLink.followConversation")}
                  </Button>
                </>
              )}
            </div>
          )
        }
      />
    </SettingList>
  );
}
