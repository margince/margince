// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCanWrite } from "../../lib/capability";
import { useCompanyContextCapabilities } from "../../lib/companycontextreach";
import { useOnboardingProgress } from "./onboarding-progress";

// The second half of the onboarding gate, for a DESCRIBED installation. A
// human whose own journey is not recorded as finished is walked through it.
// Only a reader with a step to take is held: a role that may train a voice or
// record what a connected mailbox captures. Read-only and a read seat may not.
// Below the `onboarding` rollout stage, or after a FAILED read, nobody is held;
// the next load asks again.
export function useJourneyProgress(
  authed: boolean,
  described: boolean | undefined,
): Readonly<{
  pending: boolean;
  unfinished: boolean;
}> {
  // useCanWrite folds the seat in, and both read false until /me answers.
  const trainsVoice = useCanWrite("voice_profile", "create");
  const connectsMail = useCanWrite("activity", "create");
  const wanted = authed && described === true && (trainsVoice || connectsMail);
  const rollout = useCompanyContextCapabilities(authed);
  const walkable = wanted && rollout.data?.onboarding_enabled === true;
  const progress = useOnboardingProgress(walkable);
  return {
    pending: wanted && (rollout.isPending || (walkable && progress.isPending)),
    unfinished:
      walkable &&
      progress.isSuccess &&
      (progress.data === null || progress.data.step !== "complete"),
  };
}
