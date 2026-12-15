// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { SignatureHtml } from "../../components/signaturehtml";
import { Field, Textarea, TextInput } from "../../design-system/atoms";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { characterCount } from "../../lib/charactercount";

// The server's cap on personal HTML, counted on the trimmed raw input.
// backend/gates/frontendsignaturecap_test.go fails when it and the contract disagree.
export const SIGNATURE_HTML_MAX_CHARS = 10_000;
// The counter shows once the input passes this share of the cap.
const COUNTER_FROM = 0.8;

export type SignatureFormat = "text" | "html";
export type SignatureDraft = Pick<
  components["schemas"]["EmailSignature"],
  "body" | "html" | "title" | "phone"
> & { format: SignatureFormat };

function PreviewSource({ address }: Readonly<{ address?: string }>) {
  const t = useT();
  if (!address) {
    return null;
  }
  return (
    <p className="t-caption">
      {t("settings.signaturePreviewFrom", { address })}
    </p>
  );
}

export function SignatureFields({
  shown,
  mode,
  previewHtml,
  htmlHint,
  importedFrom,
  change,
  disabled,
}: Readonly<{
  shown: SignatureDraft;
  mode: "plain" | "html" | "template" | "retained";
  previewHtml?: string;
  htmlHint?:
    | "settings.signatureHtmlHintTemplate"
    | "settings.signatureHtmlHintPlain";
  disabled: boolean;
  /** The mailbox a draft was imported from, named on the preview. */
  importedFrom?: string;
  change: (
    field: Exclude<keyof SignatureDraft, "format">,
    value: string,
  ) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const max = formatNumber(SIGNATURE_HTML_MAX_CHARS, locale);
  const count = characterCount(shown.html.trim());
  const counter = count > SIGNATURE_HTML_MAX_CHARS * COUNTER_FROM && (
    <span
      className={count > SIGNATURE_HTML_MAX_CHARS ? "field-error" : undefined}
    >
      {plural("common.characterCount", count, {
        count: formatNumber(count, locale),
        max,
      })}
    </span>
  );
  return (
    <>
      {(mode === "plain" || mode === "retained") && (
        <>
          <Field label={t("settings.signatureLabel")}>
            {(control) => (
              <Textarea
                {...control}
                disabled={disabled}
                value={shown.body}
                placeholder={t("settings.signaturePlaceholder")}
                onChange={(event) => change("body", event.target.value)}
              />
            )}
          </Field>
          {mode === "plain" && (
            <p className="t-caption">{t("settings.signatureHint")}</p>
          )}
        </>
      )}
      {(mode === "html" || mode === "retained") && (
        <>
          <Field label={t("settings.signatureHtmlLabel")}>
            {(control) => (
              <Textarea
                {...control}
                disabled={disabled}
                value={shown.html}
                onChange={(event) => change("html", event.target.value)}
              />
            )}
          </Field>
          {(mode === "html" || counter) && (
            <p className="t-caption">
              {mode === "html" &&
                t(htmlHint ?? "settings.signatureHtmlHintPlain", { max })}{" "}
              {counter}
            </p>
          )}
        </>
      )}
      {(mode === "template" || mode === "retained") && (
        <>
          {mode === "template" && (
            <p className="t-caption">{t("settings.signatureTemplateHint")}</p>
          )}
          <Field label={t("settings.signatureTitle")}>
            {(control) => (
              <TextInput
                {...control}
                disabled={disabled}
                value={shown.title}
                onChange={(event) => change("title", event.target.value)}
              />
            )}
          </Field>
          <Field label={t("settings.signaturePhone")}>
            {(control) => (
              <TextInput
                {...control}
                disabled={disabled}
                value={shown.phone}
                onChange={(event) => change("phone", event.target.value)}
              />
            )}
          </Field>
        </>
      )}
      <PreviewSource address={importedFrom} />
      {previewHtml && (
        <SignatureHtml
          html={previewHtml}
          title={t("settings.signaturePreview")}
        />
      )}
    </>
  );
}
