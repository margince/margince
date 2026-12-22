// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseMutationResult } from "@tanstack/react-query";
import { useId, useState } from "react";
import type { components } from "../api/schema";
import { Button, Checkbox, Field, Modal } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { ComboBox } from "../design-system/combobox";
import { DialogCancel } from "../design-system/dialogcancel";
import { ErrorLine } from "../design-system/errorline";
import { Heading } from "../design-system/heading";
import { useFieldFaults } from "../design-system/savepage";
import { Select } from "../design-system/select";
import { type Translator, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { labelFor } from "../lib/labelfor";
import { blankRequired, problemMessageOf } from "../lib/problem";
import {
  type RecordRef,
  useLinkableChannels,
  useLinkChannel,
} from "./channellink.queries";
import {
  messengerServiceInUse,
  useMessengerService,
} from "./messenger/messenger.service";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type LinkChannelRequest = components["schemas"]["LinkChannelRequest"];
type LinkableChannel = components["schemas"]["LinkableChannel"];
export type Verbosity = components["schemas"]["ChannelVerbosity"];

const VERBOSITY_LABEL: Readonly<Record<Verbosity, MessageKey>> = {
  everything: "channelLink.verbosity.everything",
  important: "channelLink.verbosity.important",
  silent: "channelLink.verbosity.silent",
};
// The order the pickers offer them in, the default first.
const VERBOSITIES: readonly Verbosity[] = ["important", "everything", "silent"];
const DEFAULT_VERBOSITY: Verbosity = "important";

export function isVerbosity(value: string): value is Verbosity {
  return Object.hasOwn(VERBOSITY_LABEL, value);
}

export function verbosityOptions(t: Translator) {
  return VERBOSITIES.map((value) => ({
    value,
    label: t(labelFor(VERBOSITY_LABEL, value)),
  }));
}

// Typed text that equals one offered channel's name is that channel, so its
// identity is sent. The match ignores letter case and a leading "#". Text that
// already is an offered identity in any letter case, as the server reads it,
// wins over a name match. Any other text goes as typed and the server resolves it.
function suggestedValue(
  typed: string,
  channels: readonly LinkableChannel[] | undefined,
): string {
  const text = typed.trim();
  const identity = (channels ?? []).find(
    (offered) => offered.slug.toLowerCase() === text.toLowerCase(),
  );
  if (identity) {
    return identity.slug;
  }
  const name = text.replace(/^#/, "").toLowerCase();
  const matches = (channels ?? []).filter(
    (offered) => offered.name.toLowerCase() === name,
  );
  const [only, ...others] = matches;
  return only && others.length === 0 ? only.slug : text;
}

// The form that links a channel the team already talks in. The history summary
// is asked for by default, as the talk so far is what a new reader of the
// record lacks. The field offers the channels the bot is in, and still takes a
// typed name or link. A failed read of those channels shows under the field.
// Otherwise an empty list would look like a bot that is in no channel. The
// bot joins channels in the chat while this is open, so the list reloads.
export function LinkExistingDialog({
  open,
  onClose,
  link,
  channels,
  channelsError,
  channelsReloading = false,
  onReloadChannels,
  provider = "dispact",
}: Readonly<{
  provider?: components["schemas"]["MessengerProvider"];
  open: boolean;
  onClose: () => void;
  link: UseMutationResult<ChannelLinkState, Error, LinkChannelRequest>;
  channels: readonly LinkableChannel[] | undefined;
  channelsError?: unknown;
  channelsReloading?: boolean;
  onReloadChannels?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const headingId = useId();
  const formId = useId();
  const [faults, faultsRoot] = useFieldFaults();
  const [channel, setChannel] = useState("");
  const [summarize, setSummarize] = useState(true);
  const [verbosity, setVerbosity] = useState<Verbosity>(DEFAULT_VERBOSITY);
  const channelLabel = t("channelLink.channelField");
  const failed = link.isError && link.variables?.mode === "existing";
  const close = () => {
    faults.show(new Map());
    onClose();
  };
  return (
    <Modal
      open={open}
      onClose={close}
      labelledBy={headingId}
      intent="form"
      initialFocusTo={() =>
        document.getElementById(formId)?.querySelector("input") ?? null
      }
    >
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {t("channelLink.linkExisting")}
      </Heading>
      <form
        id={formId}
        ref={faultsRoot}
        className="form-stack"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          const blank = blankRequired(locale, {
            channel: [channelLabel, channel],
          });
          if (faults.show(blank) || link.isPending) return;
          link.mutate(
            {
              mode: "existing",
              provider,
              channel: suggestedValue(channel, channels),
              verbosity,
              summarize_history: summarize,
            },
            { onSuccess: onClose },
          );
        }}
      >
        <Field
          label={channelLabel}
          required
          labelEnd={
            onReloadChannels &&
            !channelsError && (
              <Button
                variant="link"
                onClick={onReloadChannels}
                pending={channelsReloading}
                busyLabel={t("channelLink.refreshingList")}
              >
                {t("channelLink.refreshList")}
              </Button>
            )
          }
          hint={t("channelLink.channelHint")}
          error={faults.of("channel")}
        >
          {(control) => (
            <ComboBox
              {...control}
              value={channel}
              onChange={(next) => {
                setChannel(next);
                faults.edited("channel");
              }}
              suggestions={(channels ?? []).map((offered) => ({
                value: offered.slug,
                label: offered.name,
              }))}
            />
          )}
        </Field>
        <ErrorLine
          error={channelsError}
          actions={
            onReloadChannels && (
              <Button onClick={onReloadChannels}>{t("common.retry")}</Button>
            )
          }
        />

        <Field label={t("channelLink.verbosity")}>
          {(control) => (
            <Select
              id={control.id}
              aria-describedby={control["aria-describedby"]}
              options={verbosityOptions(t)}
              value={verbosity}
              onChange={(value) => {
                if (isVerbosity(value)) setVerbosity(value);
              }}
            />
          )}
        </Field>
        <Checkbox
          label={t("channelLink.summarize")}
          checked={summarize}
          onChange={(event) => setSummarize(event.target.checked)}
        />
        <p>{t("channelLink.postsStartOff")}</p>
        {failed && (
          <Callout
            tone="danger"
            kind="outcome"
            title={t("channelLink.linkFailed")}
          >
            {problemMessageOf(link.error, t)}
          </Callout>
        )}
      </form>
      <div className="actions">
        <DialogCancel type="button" onClose={close} disabled={link.isPending}>
          {t("create.cancel")}
        </DialogCancel>
        <Button
          variant="primary"
          type="submit"
          form={formId}
          pending={link.isPending}
          busyLabel={t("create.saving")}
        >
          {t("channelLink.linkCta")}
        </Button>
      </div>
    </Modal>
  );
}

export function LinkRecordChannelAction({
  record,
  label,
  requested = false,
  onRequestHandled,
  onLinked,
}: Readonly<{
  record: RecordRef;
  label: string;
  requested?: boolean;
  onRequestHandled?: () => void;
  onLinked?: (answer: ChannelLinkState) => void;
}>) {
  const service = useMessengerService();
  const provider = messengerServiceInUse(service.data);
  const [chosen, setOpen] = useState(false);
  const open = chosen || requested;
  const link = useLinkChannel(record, onLinked);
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
          channelsReloading={linkable.isFetching}
          onReloadChannels={() => void linkable.refetch()}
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
