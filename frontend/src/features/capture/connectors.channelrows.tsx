// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryKey,
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import { type ReactNode, useEffect, useRef } from "react";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { accessRefused, problemMessageOf, unwrap } from "../../lib/problem";
import { useMe } from "../../lib/session";

// The rows a channel card shows before it has an account. They are the
// ProviderRow a connected account takes, so the two read as one thing.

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
  // Every grant reads false while /me is in flight. Waiting for it spares an
  // administrator a moment of being told they may not look.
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

/** A channel card whose accounts this reader may not see. `children` are rows
 *  with a gate of their own, such as the app the accounts sign in with. */
export function ChannelWithheldPanel({
  title,
  intro,
  children,
}: Readonly<{ title: string; intro: string; children?: ReactNode }>) {
  return (
    <Panel title={title}>
      <PanelBody>
        <PanelIntro>{intro}</PanelIntro>
        <WithheldAccounts label={title} />
        {children && <ProviderList headingLevel="h4">{children}</ProviderList>}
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

// The two list shapes the cards cache: a bare array, or one under `data`.
function mapCachedRows(
  cached: unknown,
  rows: (items: readonly unknown[]) => unknown[],
): unknown {
  if (Array.isArray(cached)) return rows(cached);
  if (
    typeof cached === "object" &&
    cached !== null &&
    "data" in cached &&
    Array.isArray(cached.data)
  )
    return { ...cached, data: rows(cached.data) };
  return cached;
}

function hasId(item: unknown, id: string): item is object {
  return (
    typeof item === "object" && item !== null && "id" in item && item.id === id
  );
}

// A read in flight was sent before the write. Its answer is cancelled so it
// cannot land over the confirmed rows, and the list is then read again. A list
// the server refused stays refused: writing it would mark the rows readable.
async function confirmCachedRows(
  qc: QueryClient,
  queryKey: QueryKey,
  rows: (items: readonly unknown[]) => unknown[],
) {
  await qc.cancelQueries({ queryKey });
  if (!accessRefused(qc.getQueryState(queryKey)?.error))
    qc.setQueryData<unknown>(queryKey, (cached: unknown) =>
      mapCachedRows(cached, rows),
    );
  await qc.invalidateQueries({ queryKey });
}

/** Writes a change the server confirmed into one connection of a cached list,
 *  so a failed refresh after it, which keeps the list, cannot undo it. */
export function updateCachedConnection(
  qc: QueryClient,
  queryKey: QueryKey,
  id: string,
  change: Readonly<Record<string, unknown>>,
) {
  return confirmCachedRows(qc, queryKey, (items) =>
    items.map((item) => (hasId(item, id) ? { ...item, ...change } : item)),
  );
}

/** The fields a reader change sets: its visibility, and its team when it sent
 *  one. The rest of its answer is a snapshot that may predate another admin's
 *  change since, so the cache keeps its own. */
export function readerFields<
  T extends { mailVisibility?: unknown; readerTeamId?: unknown },
>(
  changed: T,
  sentTeam: string | undefined,
): Partial<Pick<T, "mailVisibility" | "readerTeamId">> {
  return sentTeam === undefined
    ? { mailVisibility: changed.mailVisibility }
    : {
        mailVisibility: changed.mailVisibility,
        readerTeamId: changed.readerTeamId,
      };
}

/** Puts a connection the server created into a cached list, so a failed
 *  refresh after it cannot keep the list without the row. */
export function addCachedConnection(
  qc: QueryClient,
  queryKey: QueryKey,
  created: Readonly<{ id: string }>,
) {
  return confirmCachedRows(qc, queryKey, (items) => [
    ...items.filter((item) => !hasId(item, created.id)),
    created,
  ]);
}

/** Takes a connection the server removed out of a cached list, so a failed
 *  refresh after it cannot keep the row. */
export function dropCachedConnection(
  qc: QueryClient,
  queryKey: QueryKey,
  id: string,
) {
  return confirmCachedRows(qc, queryKey, (items) =>
    items.filter((item) => !hasId(item, id)),
  );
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
    onSuccess: async (_, { id, enabled }) => {
      await updateCachedConnection(qc, queryKey, id, {
        captureEnabled: enabled,
      });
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

/** Where focus goes once this row's own Pause or Resume lands. The write swaps
 *  the row's verbs, so focus follows the one that undoes it: Resume on the row,
 *  or Pause in the menu named `menuLabel`. Focus the reader moved on is left. */
export function useCaptureFocus(capturing: boolean, menuLabel: string) {
  const row = useRef<HTMLDivElement>(null);
  const resume = useRef<HTMLButtonElement>(null);
  const pressed = useRef(false);
  const shown = useRef(capturing);
  useEffect(() => {
    // A poll that renames the row leaves the press waiting for its own write.
    if (shown.current === capturing) return;
    shown.current = capturing;
    if (!pressed.current) return;
    pressed.current = false;
    const menu = labelledButton(row.current, menuLabel);
    if (!focusStaysWith(row.current, menu)) return;
    const resumeShown = resume.current?.closest("[hidden]") === null;
    (!capturing && resumeShown ? resume.current : menu)?.focus();
  }, [capturing, menuLabel]);
  return {
    row,
    focus: {
      resume,
      pressed: () => {
        pressed.current = true;
      },
      failed: () => {
        pressed.current = false;
      },
    },
  };
}

export type CaptureFocus = ReturnType<typeof useCaptureFocus>["focus"];

function labelledButton(
  row: HTMLElement | null,
  label: string,
): HTMLButtonElement | undefined {
  return [...(row?.querySelectorAll("button") ?? [])].find(
    (button) => button.getAttribute("aria-label") === label,
  );
}

// Focus is still ours when it fell to the page with the pressed verb. It is
// also ours inside the row, or inside its menu's panel, portalled elsewhere.
function focusStaysWith(
  row: HTMLElement | null,
  menu: HTMLElement | undefined,
): boolean {
  const active = document.activeElement;
  if (!active || active === document.body) return true;
  const panelId = menu?.getAttribute("aria-controls");
  const panel = panelId ? document.getElementById(panelId) : null;
  return Boolean(row?.contains(active) || panel?.contains(active));
}

/** The verb that turns one account's capture to `enabled`: Resume as a row's
 *  action, Pause in its menu. */
export function CaptureButton({
  toggle,
  id,
  enabled,
  focus,
}: Readonly<{
  toggle: CaptureToggle;
  id: string;
  enabled: boolean;
  /** The row's focus, which this press hands to the verb that undoes it. */
  focus?: CaptureFocus;
}>) {
  const t = useT();
  return (
    <Button
      ref={enabled ? focus?.resume : undefined}
      pending={useConnectionWriting(id)}
      onClick={() => {
        focus?.pressed();
        // Per-call callbacks run only for the latest press, so a refusal is
        // caught on this press's own promise. The hook's onError shows it.
        toggle.mutateAsync({ id, enabled }).catch(() => focus?.failed());
      }}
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
