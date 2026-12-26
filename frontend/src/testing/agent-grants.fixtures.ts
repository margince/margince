// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { OVERNIGHT_AGENTS } from "../lib/overnight-grant";
import { jsonResponse } from "./story-utils";

export function grantsResponse(
  state: "granted" | "declined" | "never_asked",
  usable: boolean | ((spec: string) => boolean) = true,
  // Defaulted, because the field's ABSENCE from the response reads as false
  // and put the scope-renewal notice on every granted story in this file. A
  // story about anything else shows a covered credential.
  credentialFundsAgent = true,
  homeDefault = false,
) {
  const works = (spec: string) =>
    typeof usable === "boolean" ? usable : usable(spec);
  return jsonResponse({
    data: [...OVERNIGHT_AGENTS, "home_review"].map((spec) => ({
      spec,
      state,
      credential_usable: works(spec),
      credential_funds_agent: credentialFundsAgent,
      ...(state === "granted" && !works(spec)
        ? { stopped_at: "2026-08-20T03:00:00Z" }
        : {}),
      ...(spec === "home_review" && homeDefault
        ? { defaulted: true }
        : { decided_at: "2026-08-20T06:00:00Z" }),
    })),
  });
}
