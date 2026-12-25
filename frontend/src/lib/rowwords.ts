// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useNow } from "../format/now";
import { useLocale, useT } from "../i18n";
import { useCompanyZone } from "./companyzone";
import type { RowWords } from "./homedealrow";
import { useViewerZone } from "./viewerzone";

/** The reader's words for a row of work. The clock moves once a minute. */
export function useRowWords(): RowWords {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const now = useNow(60_000);
  return { t, locale, zone, companyZone, now };
}
