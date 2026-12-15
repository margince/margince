// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { SheetSection } from "../../design-system/sheetsection";
import { useLocale, usePlural, useT } from "../../i18n";
import { groupIssues, type HomeDeals } from "../../lib/homedeals";
import { useOvernightSection } from "./brief.doneforyou";
import { usePaymentsSection } from "./brief.payments";
import { fixVerb, issueSentence } from "./home.system";
import { useSystemFixHref } from "./home.systemfix";
import "./brief.css";

export { useOvernightSection, usePaymentsSection };

/** The Notices section: one sentence per group of system issues, each with the verb that opens its fix. Null when there are none. */
export function useNoticesSection(data: HomeDeals | undefined): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const fixHref = useSystemFixHref();
  const groups = groupIssues(data?.system.issues ?? []);
  if (groups.length === 0) return null;
  return (
    <SheetSection title={t("home.notices.title")}>
      <ul className="home-notices">
        {groups.map(({ key, issue, occurrences }) => {
          const sentence = issueSentence(issue, occurrences, {
            t,
            plural,
            locale,
          });
          const verb = fixVerb(issue, t);
          return (
            <li className="home-notice" key={key}>
              <p className="home-notice-text">{sentence}</p>
              <AppLink
                className="quiet-link home-notice-verb"
                href={fixHref(issue.fix)}
                aria-label={t("home.row.verbFor", { verb, title: sentence })}
              >
                {`${verb} →`}
              </AppLink>
            </li>
          );
        })}
      </ul>
    </SheetSection>
  );
}
