import { ArrowRight } from "lucide-react";
import { type ReactNode, useRef, useState } from "react";
import { usePlural, useT } from "../i18n";
import { Badge } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { type FoldEnds, useFold } from "./fold";
import "./panel.css"; // StagingCard's box is drawn by the panel-ai family.
import "./trust.css";

// The Margince trust primitives (B-EP09.3a, design-language §4): the
// vocabulary that makes AI-authored state legible — where a value came from,
// how sure the system is, and whether it is real yet. The universal triad is
// Accept / Edit / Dismiss; an Edit flips the value to human-typed while
// retaining the original evidence (§4.4).

export type ConfidenceLevel = "high" | "med" | "low";

export type Evidence = {
  snippet: string;
  source: string;
  /**
   * WHERE in the source the snippet sits, as 1-based line numbers — a
   * transcript reading cites them so the contact who was in the meeting can go
   * back to the exact exchange rather than re-reading the whole call. Absent on
   * a source that has no lines to point at (a web page, an email body).
   */
  lines?: readonly number[];
};

/**
 * The cited lines as one reference: consecutive numbers close into a range,
 * because [12, 13, 14] is ONE place in the transcript and "12, 13, 14" asks the
 * reader to work that out. Gaps stay separate for the same reason.
 */
export function formatSourceLines(lines: readonly number[]): string {
  const ordered = [...new Set(lines)].sort((a, b) => a - b);
  const runs: string[] = [];
  let start: number | undefined;
  let end: number | undefined;
  for (const line of ordered) {
    if (start === undefined || end === undefined) {
      start = line;
      end = line;
    } else if (line === end + 1) {
      end = line;
    } else {
      runs.push(start === end ? `${start}` : `${start}–${end}`);
      start = line;
      end = line;
    }
  }
  if (start !== undefined && end !== undefined) {
    runs.push(start === end ? `${start}` : `${start}–${end}`);
  }
  return runs.join(", ");
}

// The contract's `evidence` is an untyped free-form object (agent actors
// only; no fixed shape yet at the contract level) — narrow it to the trust
// vocabulary's Evidence before handing it to EvidenceChip. Anything that
// doesn't carry both fields is treated as "no evidence" rather than guessed.
// Shared by every screen that renders an audit/history row's evidence
// (settings' audit log, the record History timelines, the context panel) so
// there is one narrowing, not a copy per call site.
//
// The parameter is `unknown` because this function IS the boundary: a caller
// that has to assert its value into a shape before handing it over has done the
// narrowing itself, unchecked, which is what this function exists to prevent.
export function toEvidence(raw: unknown): Evidence | null {
  if (
    typeof raw === "object" &&
    raw !== null &&
    "snippet" in raw &&
    "source" in raw &&
    typeof raw.snippet === "string" &&
    typeof raw.source === "string"
  ) {
    return { snippet: raw.snippet, source: raw.source };
  }
  return null;
}

/**
 * `withLabel` prints the tier's word beside the dot where the dot is the whole
 * answer. A colour alone tells nothing to a reader who cannot see it apart.
 */
export function AutonomyDot({
  tier,
  withLabel = false,
}: Readonly<{ tier: "auto" | "confirm"; withLabel?: boolean }>) {
  const t = useT();
  const word = tier === "auto" ? t("autonomy.auto") : t("autonomy.confirm");
  if (withLabel) {
    return (
      <span className="autonomy">
        <span className={`dot dot-${tier}`} aria-hidden="true" />
        {word}
      </span>
    );
  }
  return (
    <span
      className={`dot dot-${tier}`}
      // NOSONAR: CSS-drawn status glyph (no bitmap); <img> would need a src the design has none of, and .dot styling targets the span
      role="img"
      aria-label={word}
    />
  );
}

// A source-length reasonable inline, past which the disclosure toggle would
// otherwise run the row wide before the reader even asks to see it.
const SOURCE_DISPLAY_MAX = 40;

// A record reference, which is what the contract documents an evidence source to
// be ("Provenance ref, e.g. \"activity:018f…\""): a record KIND and the uuid of
// one row. Matched on a whole uuid rather than on any hex, so a free-text source
// that happens to carry a colon ("gmail:msg-18c2", "deal_coverage_risk:margin")
// stays the words somebody wrote.
const RECORD_REF =
  /^([a-z][a-z_]{0,31}):[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function recordKind(source: string): string | null {
  return RECORD_REF.exec(source)?.[1] ?? null;
}

// What a reader sees where the source goes.
//
// A chip exists to make a claim checkable, and a uuid is checkable by nobody: a
// record page proved a name with `lead:019fff1e-8439-…` and the panel read as
// noise to the one contact it was written for. The kind is the half of a
// reference that means something on screen, so that is the half that shows —
// never the row id, which stays on the title attribute for whoever has to trace
// the row back. Every other source is somebody's words and is shown as written.
function sourceLabel(source: string): string {
  return recordKind(source) ?? source;
}

// The same chip shortened to just its origin: strip the scheme and a leading
// "www.", keep the bare host once the path is root, otherwise show host+path so
// two snippets from the same site still read apart. Anything that isn't a URL (a
// free-text source, e.g. "email 12 Jun") comes back as-is, only truncated.
function shortenSource(source: string): string {
  const kind = recordKind(source);
  if (kind !== null) {
    // Before the URL branch, which would otherwise read a reference as a
    // scheme plus a path and hand back the bare uuid as its "host".
    return kind;
  }
  let display: string;
  try {
    const url = new URL(source);
    const host = url.hostname.replace(/^www\./, "");
    display =
      url.pathname === "" || url.pathname === "/"
        ? host
        : `${host}${url.pathname}`;
  } catch {
    display = source;
  }
  if (display.length <= SOURCE_DISPLAY_MAX) {
    return display;
  }
  const head = Math.ceil((SOURCE_DISPLAY_MAX - 1) / 2);
  const tail = Math.floor((SOURCE_DISPLAY_MAX - 1) / 2);
  return `${display.slice(0, head)}…${display.slice(display.length - tail)}`;
}

export function EvidenceChip({
  evidence,
  onOpen,
  collapsed,
}: Readonly<{
  evidence: Evidence;
  onOpen?: () => void;
  /** The compact form for a dense row: a button naming only the source,
   * expanding the verbatim snippet beneath it on demand. Every existing
   * caller leaves this unset and keeps the always-open chip unchanged. */
  collapsed?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const [expanded, setExpanded] = useState(false);
  const fold = useRef<HTMLSpanElement>(null);
  const snippetShown = useFold(fold, expanded, evidenceEnds);
  const cited = evidence.lines ?? [];
  // Beside the snippet in both forms, never behind the disclosure: the line
  // reference is what makes a claim checkable, and a reader scanning a list of
  // proposals decides which one to open by it.
  const lineRef =
    cited.length > 0 ? (
      <span className="evidence-lines">
        {plural("trust.evidenceLine", cited.length, {
          lines: formatSourceLines(cited),
        })}
      </span>
    ) : null;
  const text = (
    <>
      "{evidence.snippet}" · {sourceLabel(evidence.source)}
      {lineRef}
    </>
  );
  // Undefined for a source that is already shown in full: a tooltip repeating
  // the text under the cursor tells the reader nothing.
  const fullRef =
    recordKind(evidence.source) === null ? undefined : evidence.source;
  if (collapsed) {
    return (
      <span className="evidence-chip-collapsed" ref={fold}>
        <button
          type="button"
          className="evidence-chip evidence-chip-toggle"
          title={fullRef}
          aria-expanded={expanded}
          aria-label={t("trust.evidenceFrom", {
            source: shortenSource(evidence.source),
          })}
          onClick={() => setExpanded((prev) => !prev)}
        >
          {shortenSource(evidence.source)}
          {lineRef}
          <ExpanderChevron />
        </button>
        {snippetShown && (
          <span className="evidence-chip-snippet">"{evidence.snippet}"</span>
        )}
      </span>
    );
  }
  if (onOpen) {
    return (
      <button
        type="button"
        className="evidence-chip"
        title={fullRef}
        onClick={onOpen}
      >
        {text}
      </button>
    );
  }
  return (
    <span className="evidence-chip" title={fullRef}>
      {text}
    </span>
  );
}

const evidenceEnds: FoldEnds = (box) => {
  const top = box.getBoundingClientRect().top;
  const bottom = (selector: string) =>
    box.querySelector(`:scope > ${selector}`)?.getBoundingClientRect().bottom;
  const shut = (bottom(".evidence-chip-toggle") ?? top) - top;
  return {
    shut,
    open: (bottom(".evidence-chip-snippet") ?? top + shut) - top,
  };
};

/**
 * A wire confidence (0..1) as the level `ConfidenceMeter` draws. The ONE
 * spelling of these bands: eight surfaces read it, and a screen that banded
 * 0.55 as "med" while its neighbour called it "low" would be two answers to one
 * number.
 *
 * Null in, null out. An unrecorded confidence is not a low one, and drawing it
 * as low would put a claim on the screen the data never made.
 */
export function confidenceLevel(
  confidence: number | null | undefined,
): ConfidenceLevel | null {
  if (confidence == null) {
    return null;
  }
  if (confidence >= 0.8) {
    return "high";
  }
  if (confidence >= 0.5) {
    return "med";
  }
  return "low";
}

// Low confidence is shown as low, never hidden (§4.2) — there is no prop to
// suppress the glyph.
export function ConfidenceMeter({
  level,
}: Readonly<{ level: ConfidenceLevel }>) {
  const t = useT();
  return (
    <span className={`confidence confidence-${level}`}>
      <span className="dot" />
      {t(`confidence.${level}`)}
    </span>
  );
}

// Where a value came from lives in provenance.tsx beside this file: the trust
// primitives are about a value's STATE — staged or real, how sure, on what
// evidence — and provenance is about its ORIGIN, which four screens render
// without staging anything at all.
//
// Re-exported here because that is where every caller already imports it from,
// and moving a file is not a reason to touch eight screens.
export {
  type Provenance,
  ProvenanceTag,
  provenanceLabel,
  type RelaySend,
  type SourceAuthor,
} from "./provenance";

export function StagingCard({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  return (
    <section className="staging-card" aria-label={t("trust.stagedProposal")}>
      {children}
    </section>
  );
}

// The inline old→new field diff: struck-through prior value, arrow, highlighted
// new value. A null side is an honest marker, never a blank or a guessed value.
export function FieldDiff({
  oldValue,
  newValue,
}: Readonly<{ oldValue: string | null; newValue: string | null }>) {
  const t = useT();
  return (
    // A div, not a span: the long-value side below is a focusable scroll
    // container, which is flow content and invalid inside phrasing content.
    // The row still reads as one line — `.field-diff` is inline-flex.
    <div className="field-diff">
      {oldValue === null ? (
        <span className="field-diff-empty">{t("history.created")}</span>
      ) : (
        <DiffSide
          className="field-diff-from"
          value={oldValue}
          label={t("history.oldValue")}
        />
      )}
      <ArrowRight aria-hidden size={14} />
      {newValue === null ? (
        <span className="field-diff-empty">{t("history.cleared")}</span>
      ) : (
        <DiffSide
          className="field-diff-to"
          value={newValue}
          label={t("history.newValue")}
        />
      )}
    </div>
  );
}

// One side of a diff. A stored value can be a whole jsonb document, so the
// side is capped and scrolls — and a scroll container that is not focusable is
// content a keyboard reader cannot reach at all. Long values therefore get a
// named, tab-reachable container; short ones stay plain text, because a tab
// stop on every diff in a history is its own obstacle.
const DIFF_SCROLLS_ABOVE = 160;

function DiffSide({
  className,
  value,
  label,
}: Readonly<{ className: string; value: string; label: string }>) {
  if (value.length <= DIFF_SCROLLS_ABOVE) {
    return <span className={className}>{value}</span>;
  }
  return (
    // The tab stop is the point: WCAG 2.1.1 requires a scrollable region to be
    // operable by keyboard, and without it the text below the fold cannot be
    // reached by anyone not using a mouse.
    //
    // A div rather than a named `section`, because a named section IS a
    // landmark — and one history can hold dozens of long diffs, which would
    // put dozens of regions in a screen reader's landmark list and bury the
    // page's real ones. The label still names this control; it just does not
    // claim to be a division of the page.
    <div
      className={`${className} field-diff-long`}
      // biome-ignore lint/a11y/noNoninteractiveTabindex: the tab stop is what makes the scrolled-out text reachable at all
      tabIndex={0}
    >
      {/* Named for a screen reader without an aria-label, which on a named
          `section` made every long diff a LANDMARK — one history holds dozens,
          and they would bury the page's real landmarks in the list. */}
      <span className="sr-only">{label}</span>
      {value}
    </div>
  );
}

// The agent passport a change was made under: the "Agent" chip, and the name
// beside it. The name is plain text, since a chip's capitals would respell it. The caller
// resolves the name; without one the chip stands alone, and never shows an id.
// `bare` is the name alone, beside a tag that already says "Agent".
export function PassportChip({
  name,
  bare,
}: Readonly<{ name?: string; bare?: boolean }>) {
  const t = useT();
  const named = name?.trim();
  if (bare) return named ? <span>{named}</span> : null;
  return (
    <span className="provenance-line">
      <Badge job="category" tone="ai" detail={t("history.passport")}>
        {t("aiBadge.agent")}
      </Badge>
      {named && <span>{named}</span>}
    </span>
  );
}
