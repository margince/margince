// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { refusedForGood, unwrap } from "../../lib/problem";
import { worklistKey } from "../../lib/workkeys";

// The notification query-hook family: the centre's own reads and writes, in one
// file because the settings page and the topbar panel are two views of one
// subject and share the cache keys below.

export type NotificationClass = components["schemas"]["NotificationClass"];
export type NotificationDelivery =
  components["schemas"]["NotificationDelivery"];
export type NotificationPreference =
  components["schemas"]["NotificationPreference"];
export type NotificationItem = components["schemas"]["NotificationItem"];

/**
 * The cache key for the centre itself.
 *
 * One key for the whole walk, not one per page: the unread count rides on every
 * page and the badge reads the FIRST one, so a reader who has paged back
 * through their history still sees a count about their whole unread set.
 */
const NOTIFICATIONS_KEY = ["notifications"] as const;

/**
 * The reads a notice's read state shows in. The Worklist's notices lane counts
 * the same rows as the centre, so refreshing one alone makes them disagree.
 */
export const NOTICE_READS = [NOTIFICATIONS_KEY, worklistKey] as const;

/**
 * The cache key for this seat's whole preference set.
 *
 * One key for the SET rather than one per class, because the server answers the
 * whole set to every write: a per-class key would leave five entries that the
 * answer to the sixth had already superseded.
 */
const PREFERENCES_KEY = ["notification-preferences"] as const;

const NOTICE_REFRESH_MS = 60_000;

/**
 * The reader's own notification centre, newest first, a page at a time.
 *
 * Notices arrive from flows the reader is not watching. So the list is asked
 * again on focus and each minute the tab is in view; a hidden tab asks nothing.
 *
 * Keyset, never an offset: notices arrive while somebody is reading, and an
 * offset page would show them a line twice for every one that landed above it.
 */
export function useNotifications({ enabled = true } = {}) {
  return useInfiniteQuery({
    queryKey: NOTIFICATIONS_KEY,
    enabled,
    refetchOnWindowFocus: true,
    refetchInterval: NOTICE_REFRESH_MS,
    refetchIntervalInBackground: false,
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) => {
      return unwrap(
        await api.GET("/notices", {
          params: { query: { cursor: pageParam ?? undefined } },
        }),
      );
    },
    // An ABSENT cursor is the last page. The endpoint declines to mint one
    // there on purpose, so a walk that treated "no cursor" as "ask again" would
    // never stop.
    getNextPageParam: (last) => last.next_cursor ?? null,
  });
}

function useRefreshNotices(): () => void {
  const queryClient = useQueryClient();
  return () => {
    for (const queryKey of NOTICE_READS) {
      queryClient.invalidateQueries({ queryKey });
    }
  };
}

// The server also settles notices the badge leaves out, so the toast quotes its
// `marked_read_count`, never a sum of the rows on screen.
export function useMarkAllNoticesRead() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const refresh = useRefreshNotices();
  const undo = useUndoMarkAllNoticesRead();
  return useMutation({
    mutationFn: async () => unwrap(await api.POST("/notices/read-all")),
    onSuccess: (press) => {
      refresh();
      if (!press || press.marked_read_count < 1) {
        return;
      }
      toast.show(
        plural("notifications.markedRead", press.marked_read_count, {
          count: formatNumber(press.marked_read_count, locale),
        }),
        { action: undoAction(t("common.undo"), () => undo(press.id)) },
      );
    },
  });
}

function useUndoMarkAllNoticesRead() {
  const t = useT();
  const toast = useToast();
  const refresh = useRefreshNotices();
  const { mutateAsync } = useMutation({
    mutationFn: async (pressId: string) => {
      unwrap(
        await api.POST("/notices/read-all/{id}/undo", {
          params: { path: { id: pressId } },
        }),
      );
    },
    // On a failure too: the server may have undone it and the answer been lost.
    onSettled: refresh,
  });
  const send = (pressId: string): void => {
    // Sticky: the centre may be closed by now, so it has no other place to land.
    mutateAsync(pressId).catch((error: unknown) =>
      toast.show(t("notifications.undoMarkAllFailed"), {
        tone: "danger",
        sticky: true,
        action: refusedForGood(error)
          ? undefined
          : undoAction(t("common.retry"), () => send(pressId)),
      }),
    );
  };
  return send;
}

export function useNotificationPreferences() {
  return useQuery({
    queryKey: PREFERENCES_KEY,
    queryFn: async () => {
      return unwrap(await api.GET("/me/notification-preferences"));
    },
  });
}

export function useSaveNotificationPreference() {
  const queryClient = useQueryClient();
  return useMutation({
    // One scope for every row, so two dropdowns changed in quick succession run
    // one after the other rather than racing. Each answer carries the WHOLE set,
    // so an older reply landing last would put the cache back to before the
    // newer choice — the screen would show a class as muted while the server
    // still sends it, which for this setting is the lie that matters.
    scope: { id: "notification-preferences" },
    // Class and delivery travel together as one variable, never read off a
    // render: the row that carries the dropdown is the row that names the class,
    // and a handler reaching back for either could act on the previous render's.
    //
    // Typed to the contract's own enums rather than to `string`, so a delivery
    // the endpoint does not accept cannot reach the wire from here at all.
    mutationFn: async (choice: {
      class: NotificationClass;
      delivery: NotificationDelivery;
    }) => {
      return unwrap(
        await api.PUT("/me/notification-preferences", {
          body: choice,
        }),
      );
    },
    // The server answers with the whole set, so the cache takes its word rather
    // than patching one row locally: `chosen` flips on the row that was written
    // and a hand-patched row would have to re-derive that flag from this side.
    onSuccess: (data) => {
      queryClient.setQueryData(PREFERENCES_KEY, data);
    },
  });
}
