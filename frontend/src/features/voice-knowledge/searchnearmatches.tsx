// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Search } from "lucide-react";
import type { components } from "../../api/schema";
import { PaletteRowParts } from "../../components/paletterow";
import { AppLink } from "../../design-system/applink";
import { Eyebrow } from "../../design-system/eyebrow";
import { Panel } from "../../design-system/panel";
import { useT } from "../../i18n";
import type { Command } from "../../lib/palettecommand";
import { routeHash } from "../../lib/router";
import { searchHitRoute } from "../../lib/searchkinds";
import { echoedQuery } from "./searchecho";
import { AskRow } from "./searchpanel";
import "./search.css";

type SearchNearMatch = components["schemas"]["SearchNearMatch"];

/**
 * A search that found nothing. It says what was not found and how to widen
 * it. It lists the names spelt close to it and offers to ask a question.
 */
export function NothingFound({
  q,
  matches,
}: Readonly<{ q: string; matches?: readonly SearchNearMatch[] }>) {
  const t = useT();
  return (
    <Panel className="search-panel">
      <div className="search-none">
        <span className="palette-tile">
          <Search aria-hidden />
        </span>
        <div>
          <p className="search-none-title">
            {t("search.empty", { q: echoedQuery(q) })}
          </p>
          <p className="t-caption">{t("search.emptyHint")}</p>
        </div>
      </div>
      <NearMatches matches={matches} />
      <AskRow q={q} />
    </Panel>
  );
}

// Names spelt close to the search, in the results' own row. Each is a plain
// link, so opening one in a new tab works; a lead shows its company.
export function NearMatches({
  matches,
}: Readonly<{ matches?: readonly SearchNearMatch[] }>) {
  const t = useT();
  if (!matches || matches.length === 0) {
    return null;
  }
  const heading = t("search.nearMatches");
  return (
    <section className="search-group">
      <Eyebrow as="h2" size="xxsmall" className="palette-group">
        {heading}
      </Eyebrow>
      <ul className="search-rows">
        {matches.map((match) => {
          const route = searchHitRoute(match.type, match.id);
          const command: Command = {
            id: `near:${match.type}:${match.id}`,
            label: match.title,
            subtitle: match.snippet,
            kind: match.type,
            group: heading,
            type: "record",
            mark:
              match.type === "contact" || match.type === "company"
                ? { identity: match.id, name: match.title }
                : undefined,
          };
          return (
            <li key={command.id} className="search-row">
              {route ? (
                <AppLink className="palette-row t-body" href={routeHash(route)}>
                  <PaletteRowParts command={command} />
                </AppLink>
              ) : (
                <div className="palette-row t-body">
                  <PaletteRowParts command={command} />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
