// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { SignatureHtml } from "../../components/signaturehtml";
import { AppLink } from "../../design-system/applink";
import { PenLine } from "../../design-system/icons";
import { useT } from "../../i18n";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { closingLine, useSignOff } from "../../lib/signoff";

/**
 * The block a send appends under the body, read-only, as the server will
 * append it. The server is asked rather than the signature read here: a sender
 * with no signature gets a closing in the message's language, and only the
 * send path knows which.
 */
export function SignOffPreview({
  body,
  subject,
}: Readonly<{ body: string; subject: string }>) {
  const t = useT();
  const { signOff, stale, failed } = useSignOff(body, subject);
  if (failed) {
    return (
      <p className="t-caption compose-signoff">{t("compose.signOffFailed")}</p>
    );
  }
  if (!signOff?.text || signOff.kind === "none") {
    return null;
  }
  // While the words have moved on and the answer has not, the block is drawn
  // as updating: the closing's language may be about to change.
  const className = stale ? "compose-signoff is-stale" : "compose-signoff";
  // A closing is one line of the product's own words, said in a sentence with
  // the way to replace it. A signature is the sender's own block, shown whole.
  if (signOff.kind === "closing") {
    return (
      <section
        className={className}
        aria-label={t("compose.signOff")}
        aria-busy={stale}
      >
        <PenLine aria-hidden="true" />
        <p className="t-caption">
          {t("compose.signsOffAs", {
            closing: closingLine(signOff.text),
          })}{" "}
          {t("compose.signOffClosing")}
        </p>
        <AppLink href={routeHash(settingsHref("account"))}>
          {t("compose.signOffSet")}
        </AppLink>
      </section>
    );
  }
  return (
    <section
      className={`${className} is-signature`}
      aria-label={t("compose.signOff")}
      aria-busy={stale}
    >
      <span className="t-caption">{t("compose.signOff")}</span>
      {signOff.html ? (
        <SignatureHtml html={signOff.html} title={t("compose.signOff")} />
      ) : (
        <p className="compose-signoff-text">{signOff.text}</p>
      )}
    </section>
  );
}
