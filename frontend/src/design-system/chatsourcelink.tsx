// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { useNow } from "../format/now";
import { useT } from "../i18n";
import { unwrap } from "../lib/problem";
import { routeHash } from "../lib/router";
import { useMe } from "../lib/session";
import { settingsHref } from "../lib/settingsrouting";
import { AppLink } from "./applink";
import { Button } from "./atoms";
import { OffsiteLink } from "./offsitelink";

export function ChatSourceLink({
  activityId,
  provider,
}: Readonly<{ activityId: string; provider: string }>) {
  const t = useT();
  const account = useMe().data?.user.id;
  const check = useMutation({
    mutationFn: async ({
      activity,
    }: Readonly<{ activity: string; account: string }>) =>
      unwrap(
        await api.GET("/activities/{id}/chat-source", {
          params: { path: { id: activity } },
        }),
      ),
  });
  const now = useNow();
  const sameReader =
    Boolean(account) &&
    check.variables?.account === account &&
    check.variables?.activity === activityId;
  const proof =
    sameReader && check.data?.user_id === account ? check.data : undefined;
  if (
    proof?.available &&
    proof.url &&
    proof.valid_until &&
    Date.parse(proof.valid_until) > now
  ) {
    return (
      <OffsiteLink href={proof.url}>
        {t("timeline.chatSummary.open", { provider })}
      </OffsiteLink>
    );
  }
  return (
    <span>
      {((sameReader && check.isError) || proof?.available === false) && (
        <span role="status">
          <ChatSourceStatus reason={proof?.unavailable_reason} />
        </span>
      )}
      <Button
        variant="link"
        disabled={!account || check.isPending}
        aria-busy={check.isPending}
        onClick={() => {
          if (account) check.mutate({ activity: activityId, account });
        }}
      >
        {t(
          check.isPending
            ? "timeline.chatSummary.sourceChecking"
            : "timeline.chatSummary.sourceCheck",
        )}
      </Button>
    </span>
  );
}

function ChatSourceStatus({
  reason,
}: Readonly<{
  reason: components["schemas"]["ChatSourceAccess"]["unavailable_reason"];
}>) {
  const t = useT();
  switch (reason) {
    case "connect_account":
      return (
        <AppLink href={routeHash(settingsHref("connections", "messenger"))}>
          {t("timeline.chatSummary.connectSource")}
        </AppLink>
      );
    case "access_lost":
      return t("timeline.chatSummary.sourceNoAccess");
    case "missing_source":
      return t("timeline.chatSummary.sourceMissing");
    case "source_changed":
      return t("timeline.chatSummary.sourceChanged");
    default:
      return t("timeline.chatSummary.sourceUnavailable");
  }
}
