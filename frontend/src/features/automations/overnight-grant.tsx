// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { GrantCostNotice } from "../../components/overnight-grant-choice";
import { Panel, PanelBody } from "../../design-system/panel";
import { PanelNotices } from "../../design-system/panelnotices";
import { QueryGate } from "../../design-system/querystates";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { StatusBadge } from "../../design-system/statusbadge";
import { Switch } from "../../design-system/switch";
import { formatDateAbbrev } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import {
  grantStanding,
  homeStanding,
  useAgentGrants,
  useSetAgentGrant,
} from "../../lib/overnight-grant";
import { useViewerZone } from "../../lib/viewerzone";

// The rep's standing answer: may an agent work as them overnight?
//
// The question is asked in two places. Onboarding asks beside the mailbox
// connect. Settings asks again, because an answer given once has to be findable
// later. Both read and write through lib/overnight-grant.ts so they cannot drift.
//
// Settings writes on flip. Onboarding's switch holds the answer until the step
// continues, and its description says so in words.

/**
 * The settings card: the same question, answered again later.
 *
 * It writes on flip rather than behind a Save button. It changes only whether
 * an agent works for the one rep flipping it, and is reversible in one click.
 */
export function OvernightGrantCard() {
  const t = useT();
  const query = useAgentGrants();
  const save = useSetAgentGrant();
  const review = useSetAgentGrant();
  // The cost is said when the reader switches it off here. On a later visit the
  // quiet note stands in, because a warning would read their own answer back to
  // them as a fault.
  const [withdrew, setWithdrew] = useState(false);

  return (
    <Panel title={t("overnightGrant.title")}>
      <QueryGate query={query} pendingLabel={t("overnightGrant.title")}>
        {(grants) => {
          const brief = grantStanding(grants);
          const home = grants.find((grant) => grant.spec === "home_review");
          const off = !(save.isPending
            ? save.variables.granted
            : brief.granted || brief.stoppedAt);
          return (
            <>
              <SettingList bleed="settings">
                <GrantRow
                  label={t("overnightGrant.label")}
                  help={t("overnightGrant.help")}
                  standing={brief}
                  save={save}
                  testId="overnight-grant-toggle"
                  onChange={(granted) => {
                    setWithdrew(!granted);
                    save.mutate({ granted, brief: true });
                  }}
                />
                {home && (
                  <GrantRow
                    label={t("homeReview.label")}
                    help={t(
                      home.defaulted
                        ? "homeReview.defaulted"
                        : "homeReview.help",
                    )}
                    standing={homeStanding(home)}
                    save={review}
                    onChange={(granted) =>
                      review.mutate({ granted, home: true })
                    }
                  />
                )}
              </SettingList>
              {off && (
                <PanelBody>
                  {withdrew ? (
                    <GrantCostNotice />
                  ) : (
                    <p className="t-caption">
                      <StatusBadge
                        kind="neutral"
                        label={t("overnightGrant.off")}
                      />{" "}
                      {t("overnightGrant.offNote")}
                    </p>
                  )}
                </PanelBody>
              )}
              <PanelNotices
                refused={
                  save.isError || review.isError
                    ? {
                        title: t("overnightGrant.writeFailedTitle"),
                        error: save.error ?? review.error,
                      }
                    : undefined
                }
              />
            </>
          );
        }}
      </QueryGate>
    </Panel>
  );
}

/** One switch. It is on only while the work is really done, so a yes that
 * stopped working shows as off and one flip starts it again. */
function GrantRow({
  label,
  help,
  standing,
  save,
  testId,
  onChange,
}: Readonly<{
  label: string;
  help: string;
  standing: ReturnType<typeof homeStanding>;
  save: ReturnType<typeof useSetAgentGrant>;
  testId?: string;
  onChange: (granted: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const { stoppedAt, outgrown } = standing;
  const runs = standing.granted && !stoppedAt && !outgrown;
  // While a flip is in flight the switch shows what the rep just chose. It
  // would otherwise snap back to the stored answer until the save returns.
  const checked = save.isPending ? save.variables.granted : runs;
  const stopped = save.isPending ? undefined : stoppedAt;
  return (
    <SettingRow
      label={label}
      description={
        <>
          {help}
          {checked && ` ${t("overnightGrant.staysOn")}`}
          {(stopped || (outgrown && !save.isPending)) && (
            <>
              <br />
              <StatusBadge
                kind="attention"
                label={t("overnightGrant.stopped")}
              />{" "}
              {stopped
                ? t("overnightGrant.stoppedSince", {
                    date: formatDateAbbrev(stopped, locale, zone),
                  })
                : t("overnightGrant.needsMore")}
            </>
          )}
        </>
      }
      control={(control) => (
        <Switch
          describedBy={control["aria-describedby"]}
          testId={testId}
          label={label}
          labelHidden
          checked={checked}
          pending={save.isPending}
          onChange={onChange}
        />
      )}
    />
  );
}
