// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { useUnsavedGuard } from "../../components/unsaved";
import { Button, Modal, SegmentedControl } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DialogCancel } from "../../design-system/dialogcancel";
import { Heading } from "../../design-system/heading";
import { useLastSubject } from "../../design-system/presence";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useSignOff } from "../mail/composesignoff";
import { GmailSignatureImport } from "./gmailsignatureimport";
import type { EmailSignature, useSaveSignature } from "./settingssignature";
import {
  type SignatureDraft as Draft,
  type SignatureFormat as Format,
  SignatureFields,
} from "./settingssignatureeditor";

/** The loaded signature an opening edits; `nth` tells two openings apart. */
export type SignatureOpening = Readonly<{
  signature: EmailSignature;
  nth: number;
}>;

type Save = Pick<
  ReturnType<typeof useSaveSignature>,
  "mutate" | "isPending" | "error"
>;

const FORMATS: readonly Format[] = ["text", "html"];

export function SignatureDialog({
  opened,
  onClose,
  save,
}: Readonly<{
  opened: SignatureOpening | null;
  onClose: () => void;
  save: Save;
}>) {
  const t = useT();
  const titleId = useId();
  const formId = useId();
  const opening = useLastSubject(opened);
  return (
    <Modal
      open={opened !== null}
      onClose={onClose}
      labelledBy={titleId}
      intent="form"
      closeDisabled={save.isPending}
      initialFocusTo={() =>
        document
          .getElementById(formId)
          ?.querySelector<HTMLElement>("textarea, input") ?? null
      }
    >
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t("settings.signature")}
      </Heading>
      {opening && (
        <SignatureForm
          key={opening.nth}
          id={formId}
          signature={opening.signature}
          open={opened !== null}
          onClose={onClose}
          save={save}
        />
      )}
    </Modal>
  );
}

function SignatureForm({
  id,
  signature,
  open,
  onClose,
  save,
}: Readonly<{
  id: string;
  signature: EmailSignature;
  open: boolean;
  onClose: () => void;
  save: Save;
}>) {
  const t = useT();
  const droppedId = useId();
  const stored = storedDraft(signature);
  const [draft, setDraft] = useState(stored);
  const [importedFrom, setImportedFrom] = useState("");
  const templated = signature.template_active;
  const next = {
    body: draft.body,
    title: draft.title,
    phone: draft.phone,
    html: draft.format === "html" ? draft.html : "",
  };
  const dirty =
    next.body !== stored.body ||
    next.title !== stored.title ||
    next.phone !== stored.phone ||
    next.html !== stored.html;
  // A failed save may still have landed, so nothing here is known to be stored.
  const unknown = save.error !== null;
  useUnsavedGuard(open && (dirty || unknown || save.isPending));
  const dropsHtml = draft.format === "text" && stored.html !== "";
  // Preview uses the same draft fields the save submits.
  const rendered = useSignOff("", "", {
    title: next.title,
    phone: next.phone,
    html: next.html,
  }).signOff;

  return (
    <>
      {/* A real form: nothing is written until Save is pressed. */}
      <form
        id={id}
        className="form-stack"
        onSubmit={(event) => {
          event.preventDefault();
          if (save.isPending) return;
          if (unknown) save.mutate(next);
          else if (dirty) save.mutate(changesOf(stored, next));
        }}
      >
        <WriteRefused titleKey="settings.saveFailed" error={save.error} />
        <p className="t-caption">
          {t(
            templated
              ? "settings.signatureChoiceTemplate"
              : "settings.signatureChoicePlain",
          )}
        </p>
        <GmailSignatureImport
          disabled={save.isPending}
          onImported={(html, text, address) => {
            setImportedFrom(address);
            setDraft((before) => ({
              ...before,
              html,
              body: text,
              format: "html",
            }));
          }}
        />
        <SegmentedControl
          options={FORMATS}
          value={draft.format}
          onChange={(format) => {
            if (!save.isPending) setDraft((before) => ({ ...before, format }));
          }}
          labels={{
            text: t("settings.signatureFormatText"),
            html: t("settings.signatureFormatHtml"),
          }}
          label={t("settings.signatureFormat")}
          describedBy={dropsHtml ? droppedId : undefined}
        />
        {dropsHtml && (
          <Callout
            id={droppedId}
            tone="warning"
            kind="outcome"
            title={t("settings.signatureHtmlDropped")}
          />
        )}
        <SignatureFields
          shown={draft}
          mode={editorMode(draft.format, templated)}
          previewHtml={
            draft.format === "html" || templated ? rendered?.html : undefined
          }
          htmlHint={
            templated
              ? "settings.signatureHtmlHintTemplate"
              : "settings.signatureHtmlHintPlain"
          }
          disabled={save.isPending}
          importedFrom={importedFrom}
          change={(field, value) =>
            setDraft((before) => ({ ...before, [field]: value }))
          }
        />
      </form>
      <div className="actions">
        <DialogCancel
          variant="ghost"
          onClose={onClose}
          disabled={save.isPending}
        >
          {t("settings.signatureCancel")}
        </DialogCancel>
        <Button
          type="submit"
          form={id}
          variant="primary"
          disabled={!save.isPending && !dirty && !unknown}
          pending={save.isPending}
          busyLabel={t("settings.signatureSaving")}
        >
          {t("record.save")}
        </Button>
      </div>
    </>
  );
}

function storedDraft({ body, title, phone, html }: EmailSignature): Draft {
  return { body, title, phone, html, format: html ? "html" : "text" };
}

type SignatureValues = Omit<Draft, "format">;

// The server keeps a field the request leaves out; it always needs the body.
function changesOf(stored: SignatureValues, next: SignatureValues) {
  return {
    body: next.body,
    html: next.html === stored.html ? undefined : next.html,
    title: next.title === stored.title ? undefined : next.title,
    phone: next.phone === stored.phone ? undefined : next.phone,
  };
}

function editorMode(format: Format, templated: boolean) {
  if (format === "html") return "html";
  return templated ? "template" : "plain";
}
