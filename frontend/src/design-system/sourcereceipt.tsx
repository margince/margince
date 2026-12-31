// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { webUrl } from "../format/weburl";
import { type Translator, useT } from "../i18n";
import { Button } from "./atoms";
import { OffsiteLink } from "./offsitelink";
import { agentName } from "./provenance";
import { tellingQuote } from "./sourcereceipt.quote";
import { SparksGlyph } from "./sparksmark";
import {
  type ConfidenceLevel,
  type Provenance,
  provenanceLabel,
} from "./trust";
import "./sourcereceipt.css";

export type EvidenceMarkSource = {
  provenance: Provenance;
  confidence?: ConfidenceLevel;
  snippet?: string | null;
  // The value itself, so that a snippet that only repeats it is left out.
  value?: string;
  // Where the claim was read when that is a record rather than a page, such as
  // "From a meeting on 12 Nov 2026".
  origin?: string | null;
  // Opens the record the origin names; absent when this reader may not.
  openOrigin?: () => void;
  sourceUrl?: string | null;
  // The day, already formatted. A value read out of a text or a page says
  // "Read on" before it; any other value shows the day alone.
  at?: string | null;
};

/**
 * Where one value came from: who captured it and how sure that is, the quoted
 * text, its page, and the day. The content of a panel, which the caller owns.
 */
export function SourceReceipt({
  source,
  onOpenHistory,
  historyLabel,
  onLeave,
}: Readonly<{
  source: EvidenceMarkSource;
  onOpenHistory?: () => void;
  historyLabel?: string;
  // Runs before the receipt opens a record or the history, so the panel closes.
  onLeave?: () => void;
}>) {
  const t = useT();
  const leaveFor = (open: () => void) => () => {
    onLeave?.();
    open();
  };
  const quote = tellingQuote(source.snippet, source.value ?? "");
  const wasRead = Boolean(source.snippet || source.sourceUrl);
  return (
    <div className="source-receipt">
      <p className="source-receipt-by">
        <span className="source-receipt-who">
          {source.provenance.kind === "agent" && <SparksGlyph size={14} />}
          {capturedBy(source.provenance, t)}
        </span>
        {source.confidence && (
          <span>{t(`evidence.confidence.${source.confidence}`)}</span>
        )}
      </p>
      {quote && (
        <blockquote className="source-receipt-quote">{quote}</blockquote>
      )}
      {source.origin && (
        <p className="source-receipt-line">
          {source.openOrigin ? (
            <Button
              variant="link"
              align="start"
              onClick={leaveFor(source.openOrigin)}
            >
              {source.origin}
            </Button>
          ) : (
            source.origin
          )}
        </p>
      )}
      {source.sourceUrl && <SourcePage url={source.sourceUrl} />}
      {source.at && (
        <p className="source-receipt-line t-caption">
          {wasRead ? t("evidence.readOn", { date: source.at }) : source.at}
        </p>
      )}
      {onOpenHistory && (
        <Button onClick={leaveFor(onOpenHistory)}>
          {historyLabel ?? t("evidence.fullHistory")}
        </Button>
      )}
    </div>
  );
}

// The spark already says an agent did it, so the agent's own name is enough.
function capturedBy(provenance: Provenance, t: Translator) {
  const name =
    provenance.kind === "agent" && !provenance.forName
      ? agentName(provenance, t)
      : undefined;
  return name ?? provenanceLabel(provenance, t, undefined);
}

function SourcePage({ url }: Readonly<{ url: string }>) {
  const page = webUrl(url);
  const shown = page
    ? `${page.host.replace(/^www\./, "")}${page.pathname.replace(/\/$/, "")}`
    : url;
  return (
    <p className="source-receipt-line">
      <OffsiteLink
        href={url}
        title={url}
        className="link-button source-receipt-page"
      >
        <span className="source-receipt-address">{shown}</span>
      </OffsiteLink>
    </p>
  );
}
