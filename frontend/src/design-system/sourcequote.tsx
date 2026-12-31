// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { tellingQuote } from "./sourcereceipt.quote";
import "./sourcequote.css";

/**
 * The words a value was read from. Draws nothing when they only repeat it.
 * `quiet` sets them back beside a value the reader is judging.
 */
export function SourceQuote({
  snippet,
  value,
  quiet = false,
  className,
}: Readonly<{
  snippet: string | null | undefined;
  value: string;
  quiet?: boolean;
  // How the quote sits in the layout around it.
  className?: string;
}>) {
  const quote = tellingQuote(snippet, value);
  if (!quote) {
    return null;
  }
  return (
    <blockquote
      className={["source-quote", className ?? ""].filter(Boolean).join(" ")}
      data-quiet={quiet || undefined}
    >
      {quote}
    </blockquote>
  );
}
