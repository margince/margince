// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Suspense, useState } from "react";
import { SparksMark } from "../../design-system/sparksmark";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import type { HomeDeals } from "../../lib/homedeals";
import { openQueue } from "./brief.queue";

// The press and its PDF load on the first press of their link, not with Home.
const DailyPress = lazy(async () => ({
  default: (await import("./daily.press")).DailyPress,
}));

/** The foot of the paper: who writes it, the ways on from it, and its PDF. */
export function DailyColophon({
  firstName,
  data,
  stale = false,
}: Readonly<{
  firstName: string | null;
  /** Today's read; last week has none, and no PDF. */
  data?: HomeDeals;
  stale?: boolean;
}>) {
  const t = useT();
  const [printing, setPrinting] = useState(false);
  if (printing && (!data || stale)) setPrinting(false);
  return (
    <footer className="daily-colophon">
      {/* The paper marks no text by itself, so its foot says once who writes. */}
      <p className="daily-byline">
        {/* The nameplate names the reader where it has the room. */}
        <span className="daily-byline-edition">
          {firstName
            ? t("daily.edition", { name: firstName })
            : t("daily.editionYours")}
        </span>
        <SparksMark />
        <span>{t("daily.end.byline")}</span>{" "}
        <span className="daily-byline-own">{t("daily.end.byTask")}</span>
      </p>
      <p className="daily-colophon-links">
        <button
          type="button"
          className="link-button"
          onClick={() =>
            document
              .querySelector(".daily-head")
              ?.scrollIntoView({ behavior: "smooth", block: "start" })
          }
        >
          {t("daily.end.top")}
        </button>
        <button
          type="button"
          className="link-button"
          onClick={() => openQueue(undefined, "focus")}
        >
          {t("daily.end.worklist")}
        </button>
        {data && (
          <button
            type="button"
            className="link-button"
            disabled={stale}
            onClick={() => setPrinting(true)}
          >
            {t("daily.press.open")}
          </button>
        )}
      </p>
      {printing && data && !stale && (
        <Suspense fallback={null}>
          <DailyPress
            data={data}
            firstName={firstName}
            stale={stale}
            onClose={() => setPrinting(false)}
          />
        </Suspense>
      )}
    </footer>
  );
}
