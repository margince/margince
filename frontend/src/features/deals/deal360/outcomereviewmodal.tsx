import { useEffect, useId, useState } from "react";
import {
  Button,
  Checkbox,
  Field,
  Modal,
  Textarea,
} from "../../../design-system/atoms";
import { DialogCancel } from "../../../design-system/dialogcancel";
import { ErrorLine } from "../../../design-system/errorline";
import { Heading } from "../../../design-system/heading";
import { useFieldFaults } from "../../../design-system/savepage";
import { useLocale, useT } from "../../../i18n";
import { fieldCheckSentence } from "../../../lib/problem";
import { shippedLabel } from "../../../lib/shippedlabels";
import {
  type ReviewTemplate,
  useCreateOutcomeReview,
} from "../outcomereview.queries";
import "../../../design-system/querystates.css";

/**
 * Writing a review of how the deal went.
 *
 * The questions come from the TEMPLATE for the outcome the deal recorded — a
 * win review and a loss review ask different things. They are rendered in the
 * template's own order, and the answers are filed under each question's stable
 * key, so rewording a question later never orphans what somebody wrote.
 */
export function OutcomeReviewModal({
  open,
  onClose,
  dealId,
  closingOccurrenceId,
  template,
  prefill,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  dealId: string;
  // The closing being reviewed. The server refuses a review of any closing but
  // the one the deal is on now, so passing it is how a reopen that happened
  // while this modal sat open comes back as a conflict instead of a review
  // filed against the wrong outcome.
  closingOccurrenceId: string;
  template: ReviewTemplate;
  // Answers already written elsewhere, keyed by question key. The close dialog
  // asks for a reason before it will close a deal, and that reason answers the
  // review's own first question in different words — so it arrives here as a
  // starting point rather than being typed twice. Seeded on the OPENING edge
  // like every other value in this form, and fully editable afterwards: it is
  // a draft of the answer, not the answer.
  prefill?: Readonly<Record<string, string>>;
}>) {
  const t = useT();
  const headingId = useId();
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [choiceAnswers, setChoiceAnswers] = useState<Record<string, string[]>>(
    {},
  );
  const [body, setBody] = useState("");
  // One id per OPENING of the modal, not one per submission attempt. It is what
  // makes a retry idempotent: a save that timed out and was pressed again
  // returns the review that already landed rather than writing a second one.
  // A deliberate second review means opening the modal again, which is when a
  // new id is minted.
  const [submissionId, setSubmissionId] = useState(() => crypto.randomUUID());
  const create = useCreateOutcomeReview(dealId);
  const resetCreate = create.reset;
  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();

  // The closing the draft is ABOUT, captured when the modal opened rather than
  // read at save time.
  //
  // A background refresh can move the deal onto a new closing while this modal
  // sits open — it was reopened and reclosed elsewhere. Sending whatever the
  // prop says by then would file answers written about the old outcome against
  // the new one, and the server would accept them, because the id it was handed
  // is current. Sending the captured one instead makes the server's own
  // stale-closing refusal fire, which is the answer the reader needs: these
  // questions were about a closing that is no longer the one in play.
  const [draftClosing, setDraftClosing] = useState(closingOccurrenceId);
  const [draftTemplate, setDraftTemplate] = useState(template);

  // Re-taken on every open. The modal is mounted for the life of the panel
  // rather than remounted per open, so without this a second review would
  // reuse the first one's submission id and be answered with the first
  // review — silently, looking like a successful save.
  const [wasOpen, setWasOpen] = useState(false);
  if (open !== wasOpen) {
    setWasOpen(open);
    faults.show(new Map());
    if (open) {
      setAnswers({ ...prefill });
      setBody("");
      setChoiceAnswers({});
      setSubmissionId(crypto.randomUUID());
      setDraftClosing(closingOccurrenceId);
      setDraftTemplate(template);
    }
  }
  // A reset also drops the callbacks of a save still out, so one that lands
  // late cannot close this opening.
  useEffect(() => {
    if (open) resetCreate();
  }, [open, resetCreate]);

  const missing = draftTemplate.questions.filter(
    (q) =>
      q.required &&
      (q.type === "multiselect"
        ? !choiceAnswers[q.key]?.length
        : !answers[q.key]?.trim()),
  );

  function close() {
    create.reset();
    onClose();
  }

  function submit() {
    const blank = new Map(
      missing.map((q) => [
        q.key,
        fieldCheckSentence("required", locale, shippedLabel(q, t)),
      ]),
    );
    if (faults.show(blank)) return;
    create.mutate(
      {
        closing_occurrence_id: draftClosing,
        submission_id: submissionId,
        answers,
        choice_answers: choiceAnswers,
        template_version: draftTemplate.version,
        template_key: draftTemplate.key,
        body: body.trim() ? body : null,
      },
      { onSuccess: close },
    );
  }

  return (
    <Modal open={open} onClose={close} labelledBy={headingId} intent="form">
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {shippedLabel(draftTemplate, t)}
      </Heading>
      <div className="form-stack" ref={faultsRoot}>
        {draftTemplate.questions.map((question) =>
          question.type === "multiselect" ? (
            <fieldset key={question.key} className="field-multiselect">
              <legend className="t-label">
                {shippedLabel(question, t)}
                {question.required ? " *" : ""}
              </legend>
              {(question.options ?? []).map((option, index) => (
                <Checkbox
                  key={option}
                  label={option}
                  disabled={create.isPending}
                  aria-invalid={
                    index === 0 && faults.of(question.key) ? true : undefined
                  }
                  checked={(choiceAnswers[question.key] ?? []).includes(option)}
                  onChange={() => {
                    faults.edited(question.key);
                    setChoiceAnswers((prev) => {
                      const selected = prev[question.key] ?? [];
                      return {
                        ...prev,
                        [question.key]: selected.includes(option)
                          ? selected.filter((value) => value !== option)
                          : [...selected, option],
                      };
                    });
                  }}
                />
              ))}
              <ErrorLine>{faults.of(question.key)}</ErrorLine>
            </fieldset>
          ) : (
            <Field
              key={question.key}
              label={shippedLabel(question, t)}
              required={question.required}
              error={faults.of(question.key)}
            >
              {(control) => (
                <Textarea
                  {...control}
                  value={answers[question.key] ?? ""}
                  disabled={create.isPending}
                  onChange={(event) => {
                    faults.edited(question.key);
                    setAnswers((prev) => ({
                      ...prev,
                      [question.key]: event.target.value,
                    }));
                  }}
                />
              )}
            </Field>
          ),
        )}
        {/* Prose beside the answers, not instead of them. The review is written
            as a note on the timeline, and this is that note's own words. */}
        <Field label={t("outcomeReview.notes")}>
          {(control) => (
            <Textarea
              {...control}
              value={body}
              disabled={create.isPending}
              onChange={(event) => setBody(event.target.value)}
            />
          )}
        </Field>
        <ErrorLine error={create.error} />
      </div>
      <div className="actions">
        <DialogCancel
          variant="ghost"
          onClose={close}
          disabled={create.isPending}
        >
          {t("deals.cancel")}
        </DialogCancel>
        <Button onClick={submit} disabled={create.isPending}>
          {t("outcomeReview.save")}
        </Button>
      </div>
    </Modal>
  );
}
