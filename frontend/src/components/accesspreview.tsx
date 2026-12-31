// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components, operations } from "../api/schema";
import { QueryGate } from "../design-system/querystates";
import { stable } from "../format/collate";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { changeReach, readableKinds } from "../lib/accessreach";
import { useKindList } from "../lib/accesswords";
import { ENTITY_KINDS } from "../lib/entity";
import { unwrap } from "../lib/problem";
import "./accesspreview.css";

// What a seat will see, from the policy the server evaluates. The screen never
// interprets a role a second way.

type AccessPreview = components["schemas"]["AccessPreview"];
// The endpoint is a GET, so the role's type comes from its query.
type Role = operations["previewAccess"]["parameters"]["query"]["role"];

function useAccessPreview(role: Role, teamIds: string[]) {
  return useQuery({
    // `stable`, not the reader's collation: this is a cache key, so the same
    // set of teams has to spell the same key wherever it is read.
    queryKey: ["access-preview", role, [...teamIds].sort(stable).join(",")],
    queryFn: async (): Promise<AccessPreview> => {
      return unwrap(
        await api.GET("/users/access-preview", {
          params: { query: { role, team_ids: teamIds } },
        }),
      );
    },
  });
}

export function AccessPreviewPanel({
  role,
  teamIds,
}: Readonly<{ role: Role; teamIds: string[] }>) {
  const t = useT();
  const preview = useAccessPreview(role, teamIds);
  return (
    <div className="access-preview" aria-live="polite">
      <p>{t("users.access.title")}</p>
      <QueryGate query={preview} pendingLabel={t("users.access.title")}>
        {(access) => <AccessSummary access={access} />}
      </QueryGate>
    </div>
  );
}

function AccessSummary({ access }: Readonly<{ access: AccessPreview }>) {
  const t = useT();
  const verbs = (object: string): string => {
    const grant = access.objects?.[object];
    if (!grant?.read) {
      return t("users.access.none");
    }
    const parts = [t("users.access.read")];
    if (grant.create || grant.update) parts.push(t("users.access.write"));
    if (grant.delete) parts.push(t("users.access.delete"));
    return parts.join(" · ");
  };
  const kindList = useKindList();
  const readable = readableKinds(access.objects);
  const teams = (access.teams ?? []).map((team) => team.name).join(", ");
  const reach = changeReach(access.objects, access.row_scope);
  return (
    <ul className="access-list">
      <li>
        {readable.length === 0
          ? t("users.access.readsNone")
          : t("users.access.reads", { kinds: kindList(readable) })}
      </li>
      <li>
        {reach === "none"
          ? t("users.access.writesNone")
          : reach === "all"
            ? t("users.access.writesAll")
            : reach === "team"
              ? teams
                ? t("users.access.writesTeam", { teams })
                : t("users.access.writesTeamNone")
              : t("users.access.writesOwn")}
      </li>
      {ENTITY_KINDS.map((object) => (
        <li key={object}>
          {t(`users.access.object.${object}` satisfies MessageKey)}:{" "}
          {verbs(object)}
        </li>
      ))}
      {(access.field_masks ?? []).map((mask) => (
        <li key={`${mask.object}.${mask.field}`}>
          {t("users.access.mask", {
            field: `${mask.object}.${mask.field}`,
            when:
              mask.condition === "always"
                ? t("users.access.maskAlways")
                : t("users.access.maskOutside"),
          })}
        </li>
      ))}
    </ul>
  );
}
