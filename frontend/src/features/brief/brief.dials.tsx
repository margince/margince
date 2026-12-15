// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { FoldVertical } from "lucide-react";
import { SegmentedControl } from "../../design-system/atoms";
import { IconAction } from "../../design-system/iconaction";
import { useT } from "../../i18n";
import { type BriefAddress, type BriefView, VIEWS } from "./brief.view";
import { turnMasthead, useCompactMasthead } from "./mastheadview";

import "./brief.dials.css";

// The masthead's controls at the ear's end: the compact view, then the edition
// switch. The switch closes the line on both papers, so neither moves between them.
export function BriefDials({
  address,
  onChange,
}: Readonly<{
  address: BriefAddress;
  onChange: (next: BriefAddress) => void;
}>) {
  const t = useT();
  const [compact, setCompact] = useCompactMasthead();
  return (
    <div className="brief-dials">
      <IconAction
        label={t("brief.view.compact")}
        icon={<FoldVertical aria-hidden="true" />}
        pressed={compact}
        onClick={() => turnMasthead(() => setCompact(!compact))}
      />
      <SegmentedControl<BriefView>
        label={t("brief.view.label")}
        options={VIEWS}
        value={address.view}
        labels={{
          morning: t("brief.view.morning"),
          weekly: t("brief.view.weekly"),
        }}
        onChange={(view) => onChange({ ...address, view })}
      />
    </div>
  );
}
