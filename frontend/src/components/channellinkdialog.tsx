// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseMutationResult } from "@tanstack/react-query";
import { useId, useState } from "react";
import type { components } from "../api/schema";
import { Button, Checkbox, Field, Modal } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { ComboBox } from "../design-system/combobox";
import { Heading } from "../design-system/heading";
import { useFieldFaults } from "../design-system/savepage";
import { Select } from "../design-system/select";
import { type Translator, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { labelFor } from "../lib/labelfor";
import { blankRequired, problemMessageOf } from "../lib/problem";
import { ChannelConversationPicker } from "./channelconversationpicker";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type LinkChannelRequest = components["schemas"]["LinkChannelRequest"];
type LinkableChannel = components["schemas"]["LinkableChannel"];
export type Verbosity = components["schemas"]["ChannelVerbosity"];

const VERBOSITY_LABEL: Readonly<Record<Verbosity, MessageKey>> = {
  everything: "channelLink.verbosity.everything",
  important: "channelLink.verbosity.important",
  milestones: "channelLink.verbosity.milestones",
  silent: "channelLink.verbosity.silent",
};
const VERBOSITIES: readonly Verbosity[] = [
  "everything",
  "important",
  "milestones",
  "silent",
];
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
// typed name or link.
export function LinkExistingDialog({
  open,
  onClose,
  link,
  channels,
  provider = "dispact",
  recordType,
  recordId,
}: Readonly<{
  provider?: components["schemas"]["MessengerProvider"];
  recordType?: components["schemas"]["ChannelLinkRecordType"];
  recordId?: string;
  open: boolean;
  onClose: () => void;
  link: UseMutationResult<ChannelLinkState, Error, LinkChannelRequest>;
  channels: readonly LinkableChannel[] | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const headingId = useId();
  const formId = useId();
  const [faults, faultsRoot] = useFieldFaults();
  const [channel, setChannel] = useState("");
  const [root, Root] = useState("");
  const [specific, Specific] = useState(false);
  const [summarize, setSummarize] = useState(true);
  const [verbosity, setVerbosity] = useState<Verbosity>(DEFAULT_VERBOSITY);
  const channelLabel = t("channelLink.channelField");
  const failed = link.isError && link.variables?.mode === "existing";
  return (
    <Modal
      open={open}
      onClose={() => {
        faults.show(new Map());
        onClose();
      }}
      labelledBy={headingId}
      intent="form"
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
          if (faults.show(blank) || link.isPending || (specific && !root))
            return;
          link.mutate(
            {
              mode: "existing",
              provider,
              ...(specific ? { root_id: root } : {}),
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
          hint={t("channelLink.channelHint")}
          error={faults.of("channel")}
        >
          {(control) => (
            <ComboBox
              {...control}
              value={channel}
              onChange={(next) => {
                setChannel(next);
                Root("");
                faults.edited("channel");
              }}
              suggestions={(channels ?? []).map((offered) => ({
                value: offered.slug,
                label: offered.name,
              }))}
            />
          )}
        </Field>
        {provider !== "dispact" && recordType && recordId && (
          <>
            <Checkbox
              label={t("channelLink.specificConversation")}
              checked={specific}
              onChange={(event) => {
                Specific(event.target.checked);
                Root("");
              }}
            />
            {specific && channel && (
              <ChannelConversationPicker
                key={channel}
                provider={provider}
                recordType={recordType}
                recordId={recordId}
                channel={channel}
                value={root}
                onChange={Root}
              />
            )}
          </>
        )}
        <Field label={t("channelLink.verbosity")}>
          {(control) => (
            <Select
              id={control.id}
              aria-describedby={control["aria-describedby"]}
              options={verbosityOptions(t).filter(
                (option) =>
                  option.value === "important" || option.value === "silent",
              )}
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
        <Button type="button" onClick={onClose} disabled={link.isPending}>
          {t("create.cancel")}
        </Button>
        <Button
          variant="primary"
          type="submit"
          form={formId}
          pending={link.isPending}
          disabled={specific && !root}
          busyLabel={t("create.saving")}
        >
          {t("channelLink.linkCta")}
        </Button>
      </div>
    </Modal>
  );
}
