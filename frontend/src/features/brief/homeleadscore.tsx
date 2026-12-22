// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type FocusEvent, useState } from "react";
import { api } from "../../api/client";
import { LeadScoreMark } from "../../components/leadscoremark";
import { useT } from "../../i18n";
import { leadKey } from "../../lib/leadkeys";
import { unwrap } from "../../lib/problem";

export function useHomeLead(id: string, enabled: boolean) {
  return useQuery({
    queryKey: leadKey(id),
    queryFn: async () =>
      unwrap(await api.GET("/leads/{id}", { params: { path: { id } } })),
    enabled,
  });
}

export function useHomeLeadScore(
  lead: { id: string; score: number },
  hidden: boolean,
  placement: "panel" | "card" = "card",
) {
  const [focused, setFocused] = useState(false);
  return {
    focusProps: {
      onFocus: (event: FocusEvent<HTMLElement>) =>
        setFocused(event.target.matches(":focus-visible")),
      onBlur: () => setFocused(false),
    },
    mark: hidden ? null : (
      <HomeLeadScore
        lead={lead}
        focused={focused}
        tabStop={placement === "panel"}
      />
    ),
  };
}

function HomeLeadScore({
  lead,
  focused,
  tabStop,
}: Readonly<{
  lead: { id: string; score: number };
  focused: boolean;
  tabStop: boolean;
}>) {
  const t = useT();
  const [active, setActive] = useState(false);
  const detail = useHomeLead(lead.id, active || focused);
  // Home carries the total only. Never pair it with a different total’s reason.
  const current = detail.data?.score === lead.score ? detail.data : undefined;
  return (
    <span
      onPointerEnter={() => setActive(true)}
      onPointerLeave={() => setActive(false)}
    >
      <LeadScoreMark
        lead={current ?? lead}
        showReason={focused && !tabStop}
        tabStop={tabStop}
        pendingReason={
          current
            ? undefined
            : detail.isLoading
              ? t("lead.scoreLoading")
              : detail.isPending
                ? ""
                : t("lead.scoreUnavailable")
        }
      />
    </span>
  );
}
