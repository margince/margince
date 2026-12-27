// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { SegmentedControl } from "../../design-system/atoms";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { usePhoneViewport } from "../../lib/viewport";
import { WeekTeamSelect } from "./brief.teamselect";
import { type BriefAddress, type BriefView, VIEWS } from "./brief.view";

import "./brief.dials.css";

// The dials above the page: the day or the week, and on Weekly whose week. A
// phone gets the period as one menu naming the active one, so it fits beside
// the nameplate.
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
        <Select
          aria-label={t("brief.view.label")}
          options={VIEWS.map((view) => ({ value: view, label: labels[view] }))}
          value={address.view}
          onChange={(value) => {
            const view = VIEWS.find((option) => option === value);
            if (view) onChange({ ...address, view });
          }}
        />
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
