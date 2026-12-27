// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, SegmentedControl } from "../../design-system/atoms";
import { ChevronLeft, ChevronRight } from "../../design-system/icons";
import { useT } from "../../i18n";
import { usePhoneViewport } from "../../lib/viewport";
import { WeekTeamSelect } from "./brief.teamselect";
import { type BriefAddress, type BriefView, VIEWS } from "./brief.view";

import "./brief.dials.css";

// The dials above the page: the day or the week, and on Weekly whose week. A
// phone gets a link to the other one instead: a switch over the paper's section
// tabs reads as a second row of tabs.
export function BriefDials({
  address,
  onChange,
}: Readonly<{
  address: BriefAddress;
  onChange: (next: BriefAddress) => void;
}>) {
  const t = useT();
  const phone = usePhoneViewport();
  const labels = {
    morning: t("brief.view.morning"),
    weekly: t("brief.view.weekly"),
  };
  return (
    <div className="brief-dials">
      {phone ? (
        <PhoneViewLink address={address} onChange={onChange} />
      ) : (
        <SegmentedControl<BriefView>
          label={t("brief.view.label")}
          options={VIEWS}
          value={address.view}
          labels={labels}
          onChange={(view) => onChange({ ...address, view })}
        />
      )}
      {address.view === "weekly" && (
        <WeekTeamSelect
          team={address.team}
          onChange={(team) => onChange({ ...address, team })}
        />
      )}
    </div>
  );
}

/** Today leads to the weekly report, and the report leads back. */
function PhoneViewLink({
  address,
  onChange,
}: Readonly<{
  address: BriefAddress;
  onChange: (next: BriefAddress) => void;
}>) {
  const t = useT();
  if (address.view === "weekly")
    return (
      <Button
        variant="link"
        className="brief-view-back"
        onClick={() => onChange({ ...address, view: "morning" })}
      >
        <ChevronLeft aria-hidden />
        {t("brief.view.morning")}
      </Button>
    );
  return (
    <Button
      variant="link"
      onClick={() => onChange({ ...address, view: "weekly" })}
    >
      {t("brief.view.weeklyReport")}
      <ChevronRight aria-hidden />
    </Button>
  );
}
