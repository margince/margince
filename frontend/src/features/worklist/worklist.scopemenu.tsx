// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whose work the drawer shows, as one button: the scope and the queue in view
// on its face, and the two controls that set them behind it. The drawer's head
// has one line for this, so the two dials share a face instead of a row each.

import { ChevronDown, UserRoundX, Users } from "lucide-react";
import { useAssignableUserOptions } from "../../components/assigneepicker";
import { Avatar, SegmentedControl } from "../../design-system/atoms";
import { Popover } from "../../design-system/popover";
import { useT } from "../../i18n";
import { useMe } from "../../lib/session";
import { OwnerPicker, useNobodyNamedLabel } from "./worklist.manager";
import type { WorklistScope } from "./worklist.queries";

/**
 * The scope button and its panel. Drawn only when the seat has a choice: a rep
 * who sees only their own work gets no button that opens onto nothing.
 */
export function WorklistScopeMenu({
  scopes,
  scope,
  owner,
  onScope,
  onOwner,
}: Readonly<{
  scopes: readonly WorklistScope[];
  scope: WorklistScope;
  owner: string;
  onScope: (next: WorklistScope) => void;
  onOwner: (next: string) => void;
}>) {
  const t = useT();
  const picksOwner = scopes.includes("team");
  if (scopes.length < 2 && !picksOwner) return null;
  return (
    <Popover
      variant="ghost"
      className="worklist-scope-button"
      panelClassName="worklist-scope-panel"
      dialog
      width="wide"
      align="end"
      label={<ScopeFace scope={scope} owner={owner} />}
    >
      {scopes.length > 1 && (
        <div className="worklist-scope-field">
          <span className="t-label">{t("worklist.scope.label")}</span>
          <SegmentedControl
            options={scopes}
            value={scope}
            onChange={onScope}
            label={t("worklist.scope.label")}
            labels={{
              mine: t("worklist.scope.mine"),
              unassigned: t("worklist.scope.unassigned"),
              team: t("worklist.scope.team"),
              all: t("worklist.scope.all"),
            }}
          />
        </div>
      )}
      {/* The same tier the server admits a named owner on, as on the page. */}
      {picksOwner && (
        <OwnerPicker owner={owner} onOwner={onOwner} scope={scope} />
      )}
    </Popover>
  );
}

// The face reads the scope, then the queue in view: "Mine · My Worklist",
// "Team · Lena Fischer". A press on a scope clears the owner, so the two
// never disagree.
function ScopeFace({
  scope,
  owner,
}: Readonly<{ scope: WorklistScope; owner: string }>) {
  const t = useT();
  const nobody = useNobodyNamedLabel(scope);
  const named = useOwnerName(owner);
  const viewing = owner === "" ? nobody : (named ?? nobody);
  return (
    <span
      className="worklist-scope-face"
      data-named={owner === "" ? undefined : true}
    >
      <span className="worklist-scope-mark" aria-hidden="true">
        <ScopeMark scope={scope} owner={owner} name={named} />
      </span>
      <span>{t(`worklist.scope.${scope}` as const)}</span>
      <span className="worklist-scope-viewing">
        <span aria-hidden="true">·</span>
        <span className="sr-only">, </span>
        {viewing}
      </span>
      <ChevronDown className="worklist-scope-chevron" aria-hidden="true" />
    </span>
  );
}

// The named owner's name, read from the roster the picker uses. Asked only
// while an owner is named: the reader's own queue needs no roster to say so.
function useOwnerName(owner: string): string | undefined {
  const { options } = useAssignableUserOptions(owner !== "");
  return options.find((option) => option.value === owner)?.label;
}

// Whose face the button wears: the person in view, the reader on their own
// queue, and a group or nobody where no one person is in view.
function ScopeMark({
  scope,
  owner,
  name,
}: Readonly<{ scope: WorklistScope; owner: string; name?: string }>) {
  const me = useMe().data?.user;
  if (owner !== "") {
    return <Avatar identity={owner} name={name ?? ""} />;
  }
  if (scope === "mine" && me) {
    return <Avatar identity={me.id} name={me.display_name ?? ""} />;
  }
  if (scope === "unassigned") {
    return <UserRoundX className="worklist-scope-glyph" aria-hidden="true" />;
  }
  return <Users className="worklist-scope-glyph" aria-hidden="true" />;
}
