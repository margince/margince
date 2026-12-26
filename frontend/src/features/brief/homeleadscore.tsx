// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type FocusEvent, useState } from "react";
import type { components } from "../../api/schema";
import { LeadScoreMark } from "../../components/leadscoremark";

export function useHomeLeadScore(
  lead: Pick<
    components["schemas"]["HomeLeadRow"],
    "score" | "score_hidden" | "score_reason" | "score_override_reason"
  >,
  hidden: boolean,
  placement: "panel" | "card" | "print" = "card",
  also?: readonly (string | undefined)[],
) {
  const [focused, setFocused] = useState(false);
  return {
    focusProps: {
      onFocus: (event: FocusEvent<HTMLElement>) =>
        setFocused(event.target.matches(":focus-visible")),
      onBlur: () => setFocused(false),
    },
    mark: hidden ? null : (
      <LeadScoreMark
        lead={lead}
        showReason={focused && placement === "card"}
        tabStop={placement !== "card"}
        words={placement === "print"}
        also={also}
      />
    ),
  };
}
