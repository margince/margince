// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  Activity,
  BadgeCheck,
  Building2,
  Euro,
  FileSignature,
  Info,
  Landmark,
  Layers,
  type LineIcon,
  MailWarning,
  Package,
  PauseCircle,
  RotateCw,
  Target,
  Timer,
  TriangleAlert,
  UserRoundX,
  UsersRound,
} from "../../design-system/icons";
import type { WorkKindMark } from "../../design-system/workrow";
import type { Translator } from "../../i18n";
import { valueFor } from "../../lib/labelfor";
import {
  type SignalKind,
  signalSeverityLabel,
  signalTone,
} from "../../lib/recordlabels";
import type { Signal } from "./companychanges.fold";

const KIND_ICONS: Readonly<Record<SignalKind, LineIcon>> = {
  stalled_deal: Timer,
  champion_left: UserRoundX,
  reengagement: RotateCw,
  buying_intent: Euro,
  risk: TriangleAlert,
  other: Info,
  contract_ended: FileSignature,
  new_opportunity: Target,
  commitment_made: BadgeCheck,
  ghosted_thread: MailWarning,
  project_gone_quiet: PauseCircle,
  funding: Landmark,
  leadership_change: UsersRound,
  expansion: Building2,
  product_launch: Package,
  technical_change: Layers,
};

/** The mark of the row that holds several technology changes. */
export const TECHNOLOGY_MARK: WorkKindMark = {
  icon: KIND_ICONS.technical_change,
};

/** A change's kind as its icon, toned and worded by how serious it is. */
export function changeMark(
  { kind, severity }: Pick<Signal, "kind" | "severity">,
  t: Translator,
): WorkKindMark {
  const icons: Readonly<Record<string, LineIcon>> = KIND_ICONS;
  return {
    icon: valueFor(icons, kind, Activity),
    tone: signalTone(severity),
    label: signalSeverityLabel(severity, t),
  };
}
