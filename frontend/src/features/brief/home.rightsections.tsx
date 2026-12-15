// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { SheetSection } from "../../design-system/sheetsection";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { groupIssues, type HomeDeals } from "../../lib/homedeals";
import { worklistLaneHref } from "../../lib/worklistrouting";
import { useOvernightSection } from "./brief.doneforyou";
import { usePaymentsSection } from "./brief.payments";
import { issueTitle } from "./home.system";
import "./brief.css";

export { useOvernightSection, usePaymentsSection };

/** The Notices section: one line per group of system issues, each fixed from the Worklist's System tab. Null when there are none. */
export function useNoticesSection(data: HomeDeals | undefined): ReactNode {
  const t = useT();
  const { locale } = useLocale();
  const groups = groupIssues(data?.system.issues ?? []);
  if (groups.length === 0) return null;
  const systemTab = worklistLaneHref("system");
  return (
    <SheetSection title={t("home.notices.title")}>
      <ul className="home-notices">
        {groups.map(({ key, issue, occurrences }) => {
          const title = issueTitle(issue, t);
          return (
            <li className="home-notice" key={key}>
              <span className="home-notice-title">{title}</span>
              <span className="home-notice-count">
                {occurrences > 1 && `×${formatNumber(occurrences, locale)}`}
              </span>
              <AppLink
                className="quiet-link"
                href={systemTab}
                aria-label={t("home.row.verbFor", {
                  verb: t("home.system.fix"),
                  title,
                })}
              >
                {t("home.system.fix")}
              </AppLink>
            </li>
          );
        })}
      </ul>
    </SheetSection>
  );
}
