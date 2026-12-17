// Display-side reading of a captured mail body. The stored body is the whole
// message — signature, quoted history and all — because the enrichment pass
// mines the sign-off for contact details, so nothing may be trimmed at rest.
// What a reader wants on a timeline row is the sentence the sender wrote, and
// that is what this file finds. The rest is handed back separately and folded
// behind a control rather than dropped: a heuristic that guesses wrong must
// stay one click from being wrong in public.
//
// A deliberate mirror of backend/internal/modules/activities/emailtext.go: the
// server composes a row's preview and this folds the tail in the drawer, so a
// table that drifted would make a row disagree with the message it opens.
// backend/gates/emailsplitterparity_test.go compares the two in both
// directions — an entry added on one side and not the other is a red build.

import { isForwardSubject } from "./mailsubject";

export type EmailBodyParts = {
  /** The `From:/To:` preamble capture folds into the body, when present. */
  header: string;
  /** What the sender actually wrote. Never empty when the body was not. */
  main: string;
  /**
   * Signature and quoted history, collapsed behind a control.
   *
   * Kept as one string because callers that only need "is there a tail" ask
   * this. What the tail IS — a sign-off, a quoted reply, or a sign-off with a
   * reply under it — is `tail`, and a caller labelling the control must read
   * that instead: folding a sender's own name behind "show quoted history"
   * hides it under a promise of history that is not there.
   */
  trimmed: string;
  /**
   * What the trimmed part starts with. "none" when there is no tail at all.
   *
   * A signature and a quote are trimmed for different reasons and read
   * differently to a contact: the sign-off is the sender still speaking, and
   * the quote is an older message. One label for both was the defect.
   */
  tail: "none" | "signature" | "quote";
};

// The preamble capture's mail mapper prepends verbatim. Peeled before any
// heuristic runs, or the `From:` line reads as an Outlook reply header and
// folds the entire message.
const PREAMBLE = /^From:[^\n]*\nTo:[^\n]*\n\n/;

// RFC 3676 §4.3: the sign-off delimiter is a line of exactly two hyphens.
// Trailing whitespace is allowed because mail clients strip it inconsistently.
const SIGNATURE_DELIMITER = /^--\s*$/;

// Attribution lines that introduce a quoted reply. Bounded repetition keeps a
// pathological body from backtracking.
const ATTRIBUTION = [
  /^On\s.{1,200}\swrote:\s*$/,
  /^Am\s.{1,200}\sschrieb\s?.{0,120}:\s*$/,
  /^Vào\s.{1,200}\sđã viết:\s*$/,
  /^-{2,}\s*(Original Message|Ursprüngliche Nachricht|Forwarded message|Weitergeleitete Nachricht|Thư được chuyển tiếp|Tin nhắn được chuyển tiếp)/i,
  /^Begin forwarded message:\s*$/i,
  /^(Thư được chuyển tiếp|Tin nhắn được chuyển tiếp):\s*$/i,
  /^Anfang der weitergeleiteten (E-Mail|Nachricht)/i,
  /^_{5,}\s*$/,
];

const FORWARD_ATTRIBUTION =
  /^(-{2,}\s*(Forwarded message|Weitergeleitete Nachricht|Thư được chuyển tiếp|Tin nhắn được chuyển tiếp)|Begin forwarded message:|Anfang der weitergeleiteten (E-Mail|Nachricht)|(Thư được chuyển tiếp|Tin nhắn được chuyển tiếp):)/i;

// The Outlook top-reply block: a From:/Von: line whose neighbours carry the
// sent-date field. Recognised as a pair because "Von:" alone is ordinary prose
// in German mail.
const REPLY_HEADER_FROM = /^\*{0,2}(Von|From|Từ):\*{0,2}\s/;
const REPLY_HEADER_SENT =
  /^\*{0,2}(Gesendet|Sent|Datum|Date|Đã gửi|Ngày gửi|Ngày):\*{0,2}\s/;

// Sign-offs, matched only in the trailing region. The multi-word forms may open
// a line, since a name usually follows on the same one.
const SIGN_OFF_PREFIXES = [
  "mit freundlichen grüßen",
  "mit freundlichem gruß",
  "mit besten grüßen",
  "freundliche grüße",
  "viele grüße",
  "beste grüße",
  "herzliche grüße",
  "liebe grüße",
  "schöne grüße",
  "best regards",
  "kind regards",
  "warm regards",
  "many thanks",
  "thanks and regards",
  "diese e-mail wurde von avast",
  "this email and any attachments are confidential",
  "this e-mail and any attachments are confidential",
  "confidentiality notice",
  "diese e-mail enthält vertrauliche",
];

// Mobile-client boilerplate. Matched against the WHOLE line rather than as a
// prefix: "Sent from my perspective, the contract is not ready" opens a
// sentence with the same three words and is the message, not the footer.
const SIGN_OFF_LINES = [
  /^von meinem (iphone|ipad|android|mobilteil|samsung)\b.*gesendet$/,
  /^sent from my \w[\w\s]{0,30}$/,
  /^gesendet mit \w[\w\s]{0,30}$/,
  /^get outlook for \w+$/,
];

// The short forms. A whole-line match only: "LG" opens a sentence about a
// washing machine as readily as it closes a mail, and "Best" mid-paragraph is
// not a sign-off at all.
const SIGN_OFF_EXACT = new Set([
  "mfg",
  "vg",
  "lg",
  "vlg",
  "best",
  "regards",
  "cheers",
  "thanks",
  "thank you",
  "danke",
  "gruß",
  "grüße",
  "bg",
]);

// How many written lines up from the end of the sender's own text a sign-off is
// looked for. A sign-off belongs to the closing of a mail. The same words in the
// opening paragraph are prose; scanning the whole body would fold the message
// away on the strength of one line. A German business footer alone runs to
// about fifteen lines (name, title, contact lines, address, register).
const TRAILING_SCAN_LINES = 20;

/**
 * signOffFloor is the first line of the trailing region: the last
 * TRAILING_SCAN_LINES non-blank lines above `end`. Counting blank lines, or the
 * quoted mail below `end`, put the sign-off of a long footer out of reach.
 */
function signOffFloor(lines: readonly string[], end: number): number {
  let written = 0;
  for (let i = end - 1; i >= 0; i -= 1) {
    if ((lines[i] ?? "").trim() === "") {
      continue;
    }
    written += 1;
    if (written === TRAILING_SCAN_LINES) {
      return i;
    }
  }
  return 0;
}

function isSignOff(line: string): boolean {
  const normalized = line
    .trim()
    .toLowerCase()
    // The lookbehind is what keeps this linear. Without it the engine retries
    // the trailing run from every position in the line, which is quadratic on a
    // line that is all punctuation — and an inbound mail body is not ours.
    .replace(/(?<![,.!])[,.!]+$/, "");
  if (!normalized) {
    return false;
  }
  if (SIGN_OFF_EXACT.has(normalized)) {
    return true;
  }
  if (SIGN_OFF_LINES.some((pattern) => pattern.test(normalized))) {
    return true;
  }
  return SIGN_OFF_PREFIXES.some((prefix) => normalized.startsWith(prefix));
}

function startsQuote(lines: readonly string[], index: number): boolean {
  const line = lines[index] ?? "";
  if (line.startsWith(">")) {
    return true;
  }
  if (ATTRIBUTION.some((pattern) => pattern.test(line))) {
    return true;
  }
  // The Outlook block: the sent-date field within the next few lines is what
  // separates a reply header from a sentence that opens "Von:".
  return index > 0 && opensReplyHeader(lines, index);
}

function opensReplyHeader(lines: readonly string[], index: number): boolean {
  if (!REPLY_HEADER_FROM.test(lines[index] ?? "")) {
    return false;
  }
  return lines
    .slice(index + 1, index + 5)
    .some((next) => REPLY_HEADER_SENT.test(next));
}

const isBlank = (line: string | undefined): boolean => !line?.trim();

// The index after the ">" lines a quote at `index` opens, or -1 when the quote
// carries no ">" lines.
function markedRunEnd(lines: readonly string[], index: number): number {
  let first = index;
  if (!lines[first]?.startsWith(">")) {
    first += 1;
    while (first < lines.length && isBlank(lines[first])) {
      first += 1;
    }
    if (!lines[first]?.startsWith(">")) {
      return -1;
    }
  }
  let after = first;
  while (
    after < lines.length &&
    (lines[after]?.startsWith(">") || isBlank(lines[after]))
  ) {
    after += 1;
  }
  return after;
}

function isBlankFrom(lines: readonly string[], from: number): boolean {
  for (let i = from; i < lines.length; i += 1) {
    if (!isBlank(lines[i])) {
      return false;
    }
  }
  return true;
}

// The attribution line directly above a quoted block introduces it, so it
// travels with the quote rather than trailing the message.
function attributedStart(lines: readonly string[], index: number): number {
  const above = lines[index - 1]?.trim() ?? "";
  const marked = lines[index]?.startsWith(">") ?? false;
  return marked && index > 0 && above.endsWith(":") ? index - 1 : index;
}

/**
 * forwardedBlockEnd is the line after the header block of the mail a forward
 * passes on. It is 0 for any other mail, and when the first quote opens no
 * block. Gmail and Apple Mail write that block under a forward line, and
 * Outlook writes it bare.
 */
function forwardedBlockEnd(lines: readonly string[], subject: string): number {
  if (!isForwardSubject(subject)) {
    return 0;
  }
  const header = forwardedHeader(lines);
  if (header < 0) {
    return 0;
  }
  return forwardedHeaderEnd(lines, header);
}

function forwardedHeaderEnd(lines: readonly string[], header: number): number {
  let end = header + 1;
  while (
    end < lines.length &&
    !isBlank(lines[end]) &&
    !startsQuote(lines, end)
  ) {
    end += 1;
  }
  return end;
}

// The line the forwarded mail's header block opens on, or -1 when there is
// none. An inline reply in the note is the note's own text.
function forwardedHeader(lines: readonly string[]): number {
  let i = 0;
  while (i < lines.length) {
    if (!startsQuote(lines, i) && !opensReplyHeader(lines, i)) {
      i += 1;
      continue;
    }
    const after = markedRunEnd(lines, i);
    if (after < 0) {
      return headerAt(lines, i);
    }
    if (isBlankFrom(lines, after)) {
      return -1;
    }
    i = after;
  }
  return -1;
}

// The header a quote at `index` opens: that line, or the first after a forward
// line and blank lines. -1 when another line comes first.
function headerAt(lines: readonly string[], index: number): number {
  let header = index;
  while (header < lines.length && !opensReplyHeader(lines, header)) {
    if (header > index && !isBlank(lines[header])) {
      return -1;
    }
    header += 1;
  }
  return header === lines.length ? -1 : header;
}

/**
 * ownTextEnd is the index of the first line of quoted or forwarded mail, or
 * `lines.length` when the sender wrote every line.
 *
 * A line a mail program writes above quoted mail ends the text. A quote marked
 * with ">" ends it only when nothing follows, so an inline reply stays whole.
 * A forward passes its first quoted mail on, which only its subject tells.
 */
type ForwardedBlock = { header: number; body: number };

const FORWARD_SUBJECT_LABELS = ["subject", "betreff", "chủ đề", "tiêu đề"];

function forwardedSubject(
  lines: readonly string[],
  header: number,
  end: number,
): string {
  for (const line of lines.slice(header, end)) {
    const [label, ...value] = line.split(":");
    if (
      FORWARD_SUBJECT_LABELS.some(
        (subjectLabel) =>
          subjectLabel ===
          (label ?? "").toLowerCase().replaceAll("*", "").trim(),
      )
    ) {
      return value.join(":").replaceAll("*", "").trim();
    }
  }
  return "";
}

function nestedForwardHeader(
  lines: readonly string[],
  index: number,
  subject: string,
): number {
  if (
    FORWARD_ATTRIBUTION.test((lines[index] ?? "").trim()) ||
    (isForwardSubject(subject) && opensReplyHeader(lines, index))
  ) {
    return headerAt(lines, index);
  }
  return -1;
}

function readOwnText(
  lines: readonly string[],
  subject: string,
): { end: number; blocks: ForwardedBlock[] } {
  let enclosedSubject = subject;
  const blocks: ForwardedBlock[] = [];
  const start = forwardedBlockEnd(lines, subject);
  if (start > 0) {
    const header = forwardedHeader(lines);
    blocks.push({ header, body: start });
    enclosedSubject = forwardedSubject(lines, header, start);
  }
  let i = start;
  while (i < lines.length) {
    if (!startsQuote(lines, i)) {
      i += 1;
      continue;
    }
    const header =
      blocks.length > 0 ? nestedForwardHeader(lines, i, enclosedSubject) : -1;
    if (header >= 0) {
      const end = forwardedHeaderEnd(lines, header);
      blocks.push({ header, body: end });
      enclosedSubject = forwardedSubject(lines, header, end);
      i = end;
      continue;
    }
    const after = markedRunEnd(lines, i);
    if (after < 0) {
      return { end: i, blocks };
    }
    if (isBlankFrom(lines, after)) {
      return { end: attributedStart(lines, i), blocks };
    }
    i = after;
  }
  return { end: lines.length, blocks };
}

/**
 * boundaryIndex is the first line that belongs to the tail rather than the
 * message, and which kind of tail it opens. A sign-off counts only above the
 * quoted earlier mail.
 *
 * `at` is -1 when the whole body is the message.
 */
function boundaryIndex(
  lines: readonly string[],
  subject: string,
): {
  at: number;
  kind: "signature" | "quote";
} {
  const { end: quote, blocks } = readOwnText(lines, subject);
  const floor = signOffFloor(lines, quote);
  // A sign-off above a forwarded mail closes the note, not the message.
  for (let i = blocks.at(-1)?.body ?? 0; i < quote; i += 1) {
    const line = lines[i] ?? "";
    if (SIGNATURE_DELIMITER.test(line) || (i >= floor && isSignOff(line))) {
      return { at: i, kind: "signature" };
    }
  }
  return { at: quote < lines.length ? quote : -1, kind: "quote" };
}

/**
 * splitEmailBody separates a stored mail body into the part worth reading on a
 * row and the tail worth keeping but not showing. The subject is the mail's
 * own, which says whether it forwards.
 *
 * The message is never allowed to become empty: a body that is nothing but a
 * greeting is a real message, and a heuristic that folds it away has hidden the
 * mail rather than tidied it.
 */
export function splitEmailBody(body: string, subject = ""): EmailBodyParts {
  if (!body.trim()) {
    return { header: "", main: "", trimmed: "", tail: "none" };
  }
  const preamble = PREAMBLE.exec(body);
  const header = preamble ? preamble[0].trim() : "";
  const rest = preamble ? body.slice(preamble[0].length) : body;

  // A body that is only a preamble has no message under it. The header is the
  // whole of what was captured, so it IS the message: the invariant is that a
  // non-empty body never renders as nothing.
  if (!rest.trim()) {
    return { header: "", main: body.trim(), trimmed: "", tail: "none" };
  }

  const lines = rest.split("\n");
  const cut = boundaryIndex(lines, subject);
  if (cut.at < 0) {
    return { header, main: rest.trim(), trimmed: "", tail: "none" };
  }
  const main = lines.slice(0, cut.at).join("\n").trim();
  if (!main) {
    return { header, main: rest.trim(), trimmed: "", tail: "none" };
  }
  return {
    header,
    main,
    trimmed: lines.slice(cut.at).join("\n").trim(),
    tail: cut.kind,
  };
}

/**
 * emailSummaryText is the message on one line, for a row title or a memory
 * entry: the sender's own words, never their sign-off and never the `From:`
 * preamble.
 */
export function emailSummaryText(body: string, subject = ""): string {
  const { main } = splitEmailBody(body, subject);
  const collapsed = main.replace(/\s+/g, " ").trim();
  // A body that is only a quoted forward has no message of its own. The whole
  // text is a better title than an empty one.
  return collapsed || body.replace(/\s+/g, " ").trim();
}
