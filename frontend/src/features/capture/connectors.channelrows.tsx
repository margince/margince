// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useMe } from "../../lib/session";

// The rows a channel card shows before any account of its own: the same
// ProviderRow a connected account takes, so the row and the account it becomes
// read as one thing, as the connect tiles under You → Connections do.

/** A channel this reader can add but nobody has yet. `onSetUp` absent with a
 *  `lockedBy` reason draws the verb locked; absent alone draws none, for a
 *  reader who may look but not add. */
export function ChannelSetUpRow({
  mark,
  name,
  facts,
  onSetUp,
  lockedBy,
}: Readonly<{
  mark: ReactNode;
  name: string;
  facts: string;
  onSetUp?: () => void;
  lockedBy?: string;
}>) {
  const t = useT();
  const label = t("connectors.channel.setUpLabel", { channel: name });
  let action: ReactNode;
  if (onSetUp) {
    action = (
      <Button aria-haspopup="dialog" aria-label={label} onClick={onSetUp}>
        {t("connectors.channel.setUp")}
      </Button>
    );
  } else if (lockedBy) {
    action = (
      <Button aria-label={label} reason={lockedBy}>
        {t("connectors.channel.setUp")}
      </Button>
    );
  }
  return (
    <ProviderRow
      mark={mark}
      name={name}
      status={{ tone: "default", label: t("connectors.tile.notSetUp") }}
      facts={facts}
      // Said on the row too: a touch screen never shows the button's hover.
      reason={onSetUp ? undefined : lockedBy}
      action={action}
    />
  );
}

/** A channel the installation does not serve: the row keeps its place, says
 *  why and who turns it on, and offers no verb. */
export function ChannelUnavailableRow({
  mark,
  name,
}: Readonly<{ mark: ReactNode; name: string }>) {
  const t = useT();
  return (
    <ProviderRow
      mark={mark}
      name={name}
      status={{ tone: "default", label: t("connectors.channel.unavailable") }}
      reason={t("connectors.channel.unavailableReason")}
    />
  );
}

/** Where a reader without `channel_connection:update` would see accounts:
 *  who sees them instead. The account lists answer 403 to this reader. */
export function WithheldAccounts({ label }: Readonly<{ label: string }>) {
  const t = useT();
  // Every grant reads false while /me is in flight, so this waits for it
  // rather than tell an administrator, for a moment, that they may not look.
  const me = useMe();
  const reason = t("connectors.channel.withheld");
  return (
    <QueryStates query={me} pendingLabel={label}>
      <SurfaceState
        labelLevel="h4"
        state="withheld"
        emptyLabel={reason}
        loadingLabel={label}
        detail={{ withheldReason: reason }}
      >
        {null}
      </SurfaceState>
    </QueryStates>
  );
}

/** A channel card whose accounts this reader may not see. */
export function ChannelWithheldPanel({
  title,
  intro,
}: Readonly<{ title: string; intro: string }>) {
  return (
    <Panel title={title}>
      <PanelBody>
        <PanelIntro>{intro}</PanelIntro>
        <WithheldAccounts label={title} />
      </PanelBody>
    </Panel>
  );
}

// Every card's capture and retry writes share one key, so a row can tell that
// its own write is out while another row's is too.
const WRITE_KEY = ["channel-connection-write"] as const;

function writtenId(variables: unknown): string | undefined {
  if (typeof variables === "string") return variables;
  if (
    typeof variables === "object" &&
    variables !== null &&
    "id" in variables &&
    typeof variables.id === "string"
  )
    return variables.id;
  return undefined;
}

/** Whether a capture or retry write on this connection is out now. */
export function useConnectionWriting(id: string): boolean {
  return useMutationState({
    filters: { mutationKey: WRITE_KEY, status: "pending" },
    select: (mutation) => writtenId(mutation.state.variables),
  }).includes(id);
}

/** Pause or resume capture on one account. The write lands on press, so its
 *  outcome is a toast: the row holds no line of its own under the list. */
export function useCaptureToggle(queryKey: QueryKey) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useToast();
  return useMutation({
    mutationKey: [...WRITE_KEY, "capture"],
    mutationFn: async ({ id, enabled }: { id: string; enabled: boolean }) =>
      unwrap(
        await api.PATCH("/channel-connections/{id}/capture", {
          params: { path: { id } },
          body: { enabled },
        }),
      ),
    onSuccess: async (_, { enabled }) => {
      await qc.invalidateQueries({ queryKey });
      toast.show(
        t(enabled ? "connectors.capture.resumed" : "connectors.capture.paused"),
      );
    },
    onError: (error) => {
      toast.show(problemMessageOf(error, t), { tone: "danger" });
    },
  });
}

export type CaptureToggle = ReturnType<typeof useCaptureToggle>;

/** The verb that turns one account's capture to `enabled`: Resume as a row's
 *  action, Pause in its menu. */
export function CaptureButton({
  toggle,
  id,
  enabled,
}: Readonly<{ toggle: CaptureToggle; id: string; enabled: boolean }>) {
  const t = useT();
  return (
    <Button
      pending={useConnectionWriting(id)}
      onClick={() => toggle.mutate({ id, enabled })}
    >
      {t(enabled ? "connectors.capture.resume" : "connectors.capture.pause")}
    </Button>
  );
}

/** Send one connection's failed events again, for a bot and for an account
 *  alike: the endpoint is the same, and so is how many went. */
export function useEventRetry(queryKey: QueryKey) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const qc = useQueryClient();
  const toast = useToast();
  return useMutation({
    mutationKey: [...WRITE_KEY, "retry"],
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: async ({ retried }) => {
      await qc.invalidateQueries({ queryKey });
      toast.show(
        plural("connectors.business.retryResult", retried, {
          count: formatNumber(retried, locale),
        }),
      );
    },
    onError: (error) => {
      toast.show(problemMessageOf(error, t), { tone: "danger" });
    },
  });
}
