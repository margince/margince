import { splitEmailBody } from "../format/emailtext";
import { useT } from "../i18n";
import { Disclosure } from "./disclosure";
import {
  type MessageLanguage,
  ReaderRendering,
  type TranslatePress,
  TranslateToggle,
  usePressFocus,
} from "./readerrendering";
import "./emailtext.css";

// Both the full reader and preview preserve the author's paragraphs and sign-off.
export function EmailText({
  body,
  subject,
  renderedSubject,
  press,
}: Readonly<{
  body: string;
  /** The mail's own subject, which says whether it forwards. */
  subject: string | null | undefined;
  /** The subject in the reader's language, while a rendering is shown. */
  renderedSubject?: string;
  press?: TranslatePress | null;
}>) {
  const t = useT();
  // Envelope fields are rendered by the reader; the body splitter can also
  // identify a quoted envelope header, which is not part of the message text.
  const parts = splitEmailBody(body, subject ?? "");
  const signed = parts.tail === "signature";
  // The press follows the sender's last own words; quoted history is not theirs.
  const toggle = press && <TranslateToggle {...press} />;
  const pressFocus = usePressFocus();
  return (
    <div className="emailtext" {...pressFocus}>
      {renderedSubject && renderedSubject !== subject && (
        <p className="readerrendering__subject">{renderedSubject}</p>
      )}
      <p className="emailtext__main">
        {parts.main}
        {!signed && toggle}
      </p>
      {signed && (
        <p className="emailtext__signoff">
          {parts.trimmed}
          {toggle}
        </p>
      )}
      {parts.tail === "quote" && (
        <Disclosure
          className="emailtext__quoted"
          summary={t("email.detail.showQuoted")}
        >
          <p>{parts.trimmed}</p>
        </Disclosure>
      )}
    </div>
  );
}

// A received mail as the reader reads it. A mail with no text has nothing to
// translate, so it says so instead of offering the press.
export function EmailReading({
  activityId,
  language,
  body,
  subject,
  textUnreadable = false,
}: Readonly<{
  activityId: string;
  language: MessageLanguage | null | undefined;
  body: string | null | undefined;
  /** The mail's own subject, which says whether it forwards. */
  subject: string | null | undefined;
  /** The reader already says why the text is missing. */
  textUnreadable?: boolean;
}>) {
  const t = useT();
  if (!body?.trim()) {
    return textUnreadable ? null : (
      <p className="emailtext__none t-caption">{t("email.thread.noText")}</p>
    );
  }
  return (
    <ReaderRendering activityId={activityId} language={language}>
      {(view) => (
        <EmailText
          body={view.body ?? body}
          subject={subject}
          renderedSubject={view.subject}
          press={view.press}
        />
      )}
    </ReaderRendering>
  );
}
