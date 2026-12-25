// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useAutomationRetry } from "../../components/taskactions";
import { Button } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { worklistKey } from "./worklist.queries";

// Running a failed rule again, from the row that reported it.
//
// The answer is more than success or failure. The server may refuse with a
// reason: the firing was stopped, the rule is not cleared to repeat, or the
// event behind it is gone. The reader needs each said in words. A refusal is a
// normal response, read from the resolved value, not guessed at on an error path.
export function AutomationRetry({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const toast = useToast();
  const retry = useAutomationRetry([worklistKey]);
  return (
    <Button
      action="retry"
      pending={retry.isPending}
      onClick={() =>
        retry.mutate(id, {
          onSuccess: (result) =>
            toast.show(
              result?.retried === true
                ? t("worklist.verb.retryStarted")
                : t(refusalMessage(result?.refusal)),
              // `info` and not `success`: an accepted retry has started, not
              // finished, and the work is still in flight.
              { tone: result?.retried === true ? "info" : "danger" },
            ),
          // A rejected retry leaves the button idle with nothing on screen to
          // say so, which looks like a click that did nothing.
          onError: () =>
            toast.show(t("worklist.verb.retryFailed"), { tone: "danger" }),
        })
      }
    >
      {t("worklist.verb.retry")}
    </Button>
  );
}

// The reason a retry was declined, in the reader's words. An unknown refusal
// falls back to the generic failure, not a raw enum. A value this build cannot
// word is still a thing that did not happen.
function refusalMessage(
  refusal: string | undefined,
): Parameters<ReturnType<typeof useT>>[0] {
  switch (refusal) {
    case "not_failed":
      return "worklist.verb.retryRefusedNotFailed";
    case "repeats_its_effect":
      return "worklist.verb.retryRefusedRepeats";
    case "trigger_event_unavailable":
      return "worklist.verb.retryRefusedEventGone";
    case "passport_revoked":
      return "worklist.verb.retryRefusedPassportRevoked";
    default:
      return "worklist.verb.retryFailed";
  }
}
