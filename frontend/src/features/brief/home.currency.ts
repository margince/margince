// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  SectionDetail,
  SectionState,
} from "../../design-system/surfacestate";
import { formatDateTime } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeSectionState } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { type Currency, currencyOf } from "./home.model";

// The surface states the five displays map onto: loading, current (ready),
// last checked (stale), partly available (partial) and confirmed empty. A
// section that could not be built at all is the sixth, failed.
const STATE: Record<Currency, SectionState> = {
  loading: "loading",
  current: "ready",
  last_checked: "stale",
  partial: "partial",
  confirmed_empty: "empty",
  failed: "failed",
};

const SOURCE_WORD: Record<string, MessageKey> = {
  mail: "home.sources.mail",
  email: "home.sources.mail",
  calendar: "home.sources.calendar",
  tasks: "home.sources.tasks",
  deals: "home.sources.deals",
  accounting: "home.sources.accounting",
  accounting_sync: "home.sources.accounting",
  decisions: "home.sources.decisions",
  meetings: "home.sources.calendar",
};

/** The unavailable sources as one phrase, in the words every section uses. */
export function useSourceNames(codes: readonly string[]): string {
  const t = useT();
  const { locale } = useLocale();
  const names = codes.map((code) =>
    SOURCE_WORD[code] ? t(SOURCE_WORD[code]) : code.replaceAll("_", " "),
  );
  return names.length
    ? listFormat(locale, { type: "conjunction" }).format(names)
    : t("home.sources.generic");
}

/** The one Home read, as every section of the page is handed it. */
export type SectionRead = Readonly<{
  pending: boolean;
  refreshFailed: boolean;
  /** When the answer the screen still holds was read, in ms. */
  answeredAt?: number;
  onRetry: () => void;
}>;

/** What a section says about itself: its display, and the words that go with it. */
export function useSectionView(
  section: HomeSectionState | undefined,
  rows: number,
  read: SectionRead,
): Readonly<{
  currency: Currency;
  state: SectionState;
  detail: SectionDetail;
  emptyLabel: string;
  /** True when "all clear" may be said about this section. */
  answered: boolean;
}> {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const currency = currencyOf(section, rows, read);
  const sources = useSourceNames(section?.failed_sources ?? []);
  const checked =
    section?.last_good_check_at ??
    (read.refreshFailed && read.answeredAt
      ? new Date(read.answeredAt).toISOString()
      : undefined);
  return {
    currency,
    state: STATE[currency],
    detail: {
      onRetry: read.onRetry,
      sources,
      staleAsOf: checked ? formatDateTime(checked, locale, zone) : undefined,
    },
    emptyLabel:
      section?.empty_reason === "work_outside_today"
        ? t("home.empty.outsideToday")
        : t("home.empty.nothingDue"),
    answered: currency === "current" || currency === "confirmed_empty",
  };
}
