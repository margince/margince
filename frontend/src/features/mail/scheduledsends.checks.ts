// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  keepPreviousData,
  useIsMutating,
  useQuery,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useT } from "../../i18n";
import { throwProblem, unwrap } from "../../lib/problem";
import {
  answersEveryone,
  SEND_PERMISSION_KEY,
} from "../../lib/usesendpermission";
import type { ScheduledSend } from "./scheduledqueue";

export type SendCheckAnswer =
  | Readonly<{
      preview: components["schemas"]["SendAuthorizationPreview"];
    }>
  | "unanswered";

export type CheckOf = (send: ScheduledSend) => SendCheckAnswer | undefined;

const awaitsCheck = (send: ScheduledSend) =>
  send.status === "scheduled" && !send.channel_provider;

// Asked when the page opens or regains focus, after a write, and when the waiting
// messages or their versions change. A poll that brings the same ones asks nothing.
export function useSendChecks(
  sends: readonly ScheduledSend[],
  listReading: boolean,
): CheckOf {
  const t = useT();
  // Each check is costly, so one waits for a write and the list read after it.
  // A poll does not pause it, because ending a pause asks a failed check again.
  const writing = useIsMutating() > 0;
  const [held, setHeld] = useState(true);
  const holds = writing || (held && listReading);
  if (holds !== held) setHeld(holds);
  const waiting = sends
    .filter(awaitsCheck)
    .map(({ id, version }) => `${id}:${version}`);
  const query = useQuery({
    // Under this prefix, a write that may change what the engine says asks again.
    queryKey: [...SEND_PERMISSION_KEY, "scheduled-sends", waiting],
    enabled: waiting.length > 0 && !holds,
    queryFn: async ({ signal }) => {
      const { data } = unwrap(
        await api.GET("/scheduled-sends/send-checks", { signal }),
        t,
      );
      if (!Array.isArray(data)) {
        throwProblem({ title: "send checks: the answer is not a list" });
      }
      return data;
    },
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    refetchOnWindowFocus: "always",
    placeholderData: keepPreviousData,
  });
  // A check with no answer of its own forgets its error while it is asked again.
  const failed =
    query.isError || (query.dataUpdatedAt === 0 && query.errorUpdateCount > 0);
  return (send) => {
    if (!awaitsCheck(send)) return undefined;
    if (failed) return "unanswered";
    const preview = query.data?.find(
      ({ id, version }) => id === send.id && version === send.version,
    )?.preview;
    const addresses = [...send.to, ...(send.cc ?? []), ...(send.bcc ?? [])];
    if (answersEveryone(preview, addresses)) return { preview };
    return query.isSuccess && !query.isPlaceholderData
      ? "unanswered"
      : undefined;
  };
}
