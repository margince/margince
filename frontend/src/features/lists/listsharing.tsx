// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Who may find a list: asked the same way wherever a list is made or changed,
// and said back the same way wherever one is shown. The server's rule is
// auth.listSharingPredicate; this file only puts it into the reader's words.

import { rosterMissLabel } from "../../components/entityref";
import { useRoster, useRosterPartial } from "../../components/roster";
import { Field } from "../../design-system/atoms";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { useInNoTeam, useNewListSharing } from "../../lib/listaudience";
import type { List } from "../../lib/lists.queries";
import { useMe } from "../../lib/session";
import { ownedByReader } from "./library";

const SHARINGS = ["private", "team", "workspace"] as const;

const SHARING_LABEL: Record<List["sharing"], MessageKey> = {
  private: "lists.sharing.private",
  team: "lists.sharing.team",
  workspace: "lists.sharing.workspace",
};

/** A list's audience as the form holds it; `teamId` null is the owner's teams. */
export type ListAudience = Readonly<{
  sharing: List["sharing"];
  teamId: string | null;
}>;

const TEAM_AUDIENCE: ListAudience = { sharing: "team", teamId: null };
const PRIVATE_AUDIENCE: ListAudience = { sharing: "private", teamId: null };

/** What a new list starts with: the reader's default sharing, naming no team. */
export function useDefaultAudience(): ListAudience {
  return useNewListSharing() === "private" ? PRIVATE_AUDIENCE : TEAM_AUDIENCE;
}

// A Select value cannot be null, so the owner's-teams choice needs a spelling
// no team id can collide with.
const OWNER_TEAMS = "owner-teams";

/** A team's name off the roster, or the honest reason there is none yet. */
function useTeamName(): (teamId: string) => string {
  const t = useT();
  const teams = useRoster("team", true);
  const partial = useRosterPartial("team", true);
  return (teamId) => {
    const found = teams.data?.find((team) => team.id === teamId);
    if (found && "name" in found) {
      return found.name;
    }
    return rosterMissLabel(teams, partial, t, t("lists.audience.unknownTeam"));
  };
}

/**
 * "Who can find it", and which team when the answer is a team.
 *
 * `ownerIsReader` decides how the owner's-teams choice is worded: a list's
 * owner reads it as their own teams, a steward editing someone else's list
 * does not. `openedWith` is an existing list's sharing as the form opened.
 */
export function ListAudienceFields({
  value,
  onChange,
  ownerIsReader,
  openedWith,
}: Readonly<{
  value: ListAudience;
  onChange: (next: ListAudience) => void;
  ownerIsReader: boolean;
  openedWith?: List["sharing"];
}>) {
  const t = useT();
  const me = useMe();
  const teamName = useTeamName();
  const inNoTeam = useInNoTeam();
  const mine = me.data?.teams ?? [];
  // A list already shared with a team keeps that answer, and that team, on
  // offer, so opening the form never silently proposes a different one.
  const teamBarred =
    ownerIsReader && inNoTeam && (openedWith ?? value.sharing) !== "team";
  const teamIds =
    value.teamId !== null && !mine.includes(value.teamId)
      ? [...mine, value.teamId]
      : mine;
  return (
    <>
      <Field
        label={t("lists.sharingLabel")}
        hint={
          teamBarred
            ? `${t("lists.sharing.noTeamHint")} ${t("lists.sharingHint")}`
            : t("lists.sharingHint")
        }
      >
        {(control) => (
          <Select
            {...control}
            value={value.sharing}
            onChange={(next) =>
              onChange({ ...value, sharing: next as List["sharing"] })
            }
            options={SHARINGS.map((sharing) => ({
              value: sharing,
              label: t(labelFor(SHARING_LABEL, sharing)),
              disabled: sharing === "team" && teamBarred,
            }))}
          />
        )}
      </Field>
      {value.sharing === "team" && (
        <Field label={t("lists.teamLabel")}>
          {(control) => (
            <Select
              {...control}
              value={value.teamId ?? OWNER_TEAMS}
              onChange={(next) =>
                onChange({
                  ...value,
                  teamId: next === OWNER_TEAMS ? null : next,
                })
              }
              options={[
                {
                  value: OWNER_TEAMS,
                  label: t(
                    ownerIsReader
                      ? "lists.team.allMine"
                      : "lists.team.allOwners",
                  ),
                },
                ...teamIds.map((teamId) => ({
                  value: teamId,
                  label: teamName(teamId),
                })),
              ]}
            />
          )}
        </Field>
      )}
    </>
  );
}

/**
 * Who can find a list, named from where the reader stands: their own list
 * reads as theirs.
 *
 * Returned as a function so a table reads the roster and the session once for
 * all of its rows.
 */
export function useListAudienceLabel(): (
  list: Pick<List, "sharing" | "team_id" | "owner_id" | "steward_id">,
) => string {
  const audienceOf = useListAudience();
  return (list) => audienceOf(list).label;
}

type Reach = Readonly<{ reach: List["sharing"]; label: string }>;

/** Who can find a list: the sharing that holds in effect, and its name. */
export function useListAudience(): (
  list: Pick<List, "sharing" | "team_id" | "owner_id" | "steward_id">,
) => Reach {
  const t = useT();
  const me = useMe();
  const teamName = useTeamName();
  const inNoTeam = useInNoTeam();
  return (list) => {
    const ownerIsReader = ownedByReader(list, me.data?.user.id);
    const alone: Reach = {
      reach: "private",
      label: t(privateAudienceOf(list, ownerIsReader)),
    };
    if (list.sharing === "private") {
      return alone;
    }
    if (list.sharing !== "team") {
      return {
        reach: list.sharing,
        label: t(labelFor(SHARING_LABEL, list.sharing)),
      };
    }
    if (list.team_id) {
      return { reach: "team", label: teamName(list.team_id) };
    }
    // A team list that names no team and has lost its owner is findable by
    // every seat, so nobody is left unable to take it over.
    if (!list.owner_id) {
      return { reach: "workspace", label: t("lists.sharing.workspace") };
    }
    // The owner's teams are read when the list is found, so an owner in no
    // team is found by nobody but themselves and the steward.
    if (ownerIsReader && inNoTeam) {
      return alone;
    }
    return {
      reach: "team",
      label: ownerIsReader
        ? t("lists.audience.yourTeams")
        : t("lists.audience.ownerTeams"),
    };
  };
}

/** Who finds a private list: its owner and its steward, and nobody else. */
function privateAudienceOf(
  list: Pick<List, "owner_id" | "steward_id">,
  ownerIsReader: boolean,
): MessageKey {
  const otherSteward =
    Boolean(list.steward_id) && list.steward_id !== list.owner_id;
  if (!list.owner_id) {
    return "lists.audience.stewardOnly";
  }
  if (ownerIsReader) {
    return otherSteward
      ? "lists.audience.youAndSteward"
      : "lists.sharing.private";
  }
  return otherSteward
    ? "lists.audience.ownerAndSteward"
    : "lists.audience.ownerOnly";
}
