import { ShieldAlert } from "lucide-react";
import { memo } from "react";
import { Field } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import {
  asksWhy,
  type CommunicationContext,
  type ComposeReason,
  contextOfReason,
  reasonHint,
  reasonOf,
  reasonOptions,
} from "../../lib/compose-context";
import type { Activity } from "./compose";
import type { MeetingPick } from "./composemeeting";
import type { MissingField } from "./composesend";

// Why the reader is writing, asked where the record does not answer it. A
// reply derives its category from the thread it answers, which the checks say.
// The line under the pick says what the answer does to the message, so a rep
// sees that only marketing carries an unsubscribe link.
export const ComposeWhy = memo(function ComposeWhy({
  anchorActivity,
  anchorPending,
  needsReason,
  flagged,
  context,
  onContextChange,
  meeting,
}: Readonly<{
  anchorActivity: Activity | undefined;
  /** The answered message is named but not read yet. */
  anchorPending: boolean;
  /** The check could not settle why a reply is written, or a reason is set. */
  needsReason: boolean;
  flagged: ReadonlySet<MissingField>;
  context: CommunicationContext | "";
  onContextChange: (next: CommunicationContext | "") => void;
  meeting: MeetingPick;
}>) {
  const t = useT();
  const asked = needsReason || meeting.on;
  // Until the answered message is read, nobody knows whether it gives a reason.
  if (anchorPending && !asked) return null;
  if (!asksWhy(anchorActivity, asked)) {
    return null;
  }
  const reason = reasonOf(context, meeting.on);
  const missing = reason === "";
  const choose = (next: ComposeReason | "") => {
    meeting.setOn(next === "in_person");
    onContextChange(next === "" ? "" : contextOfReason(next));
  };
  // One strip in the warning band: what is missing and why it matters, with
  // the pick that fixes it at the end. Once picked it says what the pick does.
  return (
    <div
      className={
        missing ? "compose-strip compose-strip-warning" : "compose-strip"
      }
    >
      {missing && <ShieldAlert aria-hidden="true" />}
      <p className="compose-strip-text">
        {missing ? (
          <>
            <strong>{t("compose.whyMissing")}</strong>{" "}
            {t("compose.whyMissingText")}
          </>
        ) : (
          t(reasonHint(reason))
        )}
      </p>
      <Field
        className="compose-strip-field"
        label={t("compose.why")}
        labelHidden
        error={flagged.has("context") ? t("compose.missingWhy") : undefined}
      >
        {(control) => (
          <Select
            {...control}
            options={reasonOptions(t, meeting.canRecord || meeting.on)}
            value={reason}
            placeholder={t("compose.whyPick")}
            onChange={(value) => choose(value as ComposeReason | "")}
          />
        )}
      </Field>
      {meeting.on && meeting.failed && (
        <ErrorLine>{t("compose.met.failed")}</ErrorLine>
      )}
      {meeting.on && meeting.refusal !== null && (
        <ErrorLine error={meeting.refusal} />
      )}
    </div>
  );
});
