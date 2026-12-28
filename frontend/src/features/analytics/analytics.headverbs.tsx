// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, OverflowMenu } from "../../design-system/atoms";
import { ChevronDown, FileText } from "../../design-system/icons";
import { createPortalSlot } from "../../design-system/portalslot";
import { useT } from "../../i18n";
import {
  openAnalyticsSection,
  type Section,
} from "../../lib/analytics.address";
import { navigate } from "../../lib/router";
import { SETUP_LABEL, type SetupSection } from "./analytics.tabs";

/** Where an Overview's own views stand: beside the page's name. */
export const AnalyticsViewsSlot = createPortalSlot();

/** The head beside the page's name: first the page's views. The saved reports
 * and the Setup menu close the row, as a list page holds its verbs. */
export function PageHeadVerbs({
  library,
  setup,
  section,
  viewsSlot,
}: Readonly<{
  library: Section | undefined;
  setup: readonly SetupSection[];
  section: Section;
  viewsSlot: (element: HTMLElement | null) => void;
}>) {
  const t = useT();
  return (
    <div className="analytics-head">
      <span className="analytics-views-slot" ref={viewsSlot} />
      <span className="analytics-page-verbs">
        {library && (
          <Button
            variant="ghost"
            aria-current={section === library ? "page" : undefined}
            onClick={() => openAnalyticsSection(library)}
          >
            <FileText aria-hidden="true" />
            {t(
              library === "reports"
                ? "analytics.sectionReports"
                : "analytics.sectionQuestions",
            )}
          </Button>
        )}
        {setup.length > 0 && (
          <OverflowMenu
            label={t("analytics.setup")}
            text={t("analytics.setup")}
            face="button"
            icon={<ChevronDown aria-hidden="true" />}
            glyphs="none"
          >
            {setup.map((candidate) => (
              <Button
                key={candidate}
                onClick={() => openAnalyticsSection(candidate)}
              >
                {t(SETUP_LABEL[candidate])}
              </Button>
            ))}
            {/* Revenue goals are set on their own page; whoever reads targets
                reads them. */}
            {setup.includes("targets") && (
              <Button onClick={() => navigate({ screen: "goals" })}>
                {t("nav.salesGoals")}
              </Button>
            )}
          </OverflowMenu>
        )}
      </span>
    </div>
  );
}
