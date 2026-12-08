// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { PaletteAskDocuments } from "../../components/palettechrome";
import { PaletteRowParts } from "../../components/paletterow";
import { AppLink } from "../../design-system/applink";
import { Badge, Button } from "../../design-system/atoms";
import { EmailEntry } from "../../design-system/emailentry";
import { Eyebrow } from "../../design-system/eyebrow";
import { Panel } from "../../design-system/panel";
import { formatActivityWhen } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { companyTabRoute } from "../../lib/companytab";
import { useCompanyZone } from "../../lib/companyzone";
import type { Command } from "../../lib/palettecommand";
import { useRecordKindDirectory } from "../../lib/recordkinds";
import { routeHash } from "../../lib/router";
import { searchHitCommands, withBestMatch } from "../../lib/searchcommands";
import {
  type SearchHitType,
  searchFilterLabel,
  searchGroupType,
  searchHitGroup,
} from "../../lib/searchkinds";
import { openAsk } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import type { OpenHit } from "./searchpanels";
import "./search.css";

type SearchResult = components["schemas"]["SearchResult"];

/** Which types hold more than is drawn, and how to narrow to one. */
export type MoreOf = Readonly<{
  types: readonly string[];
  onNarrow: (type: SearchHitType) => void;
}>;

type Run = { heading: string; group: Command["kind"]; rows: Command[] };

// Consecutive rows under one heading, in the order the rows arrive.
function runsOf(commands: readonly Command[]): Run[] {
  const runs: Run[] = [];
  for (const command of commands) {
    const heading = command.group ?? "";
    const last = runs.at(-1);
    if (last && last.heading === heading && last.group === command.kind) {
      last.rows.push(command);
    } else {
      runs.push({ heading, group: command.kind, rows: [command] });
    }
  }
  return runs;
}

/**
 * Every hit in one panel, grouped under quiet headings, in the row the ⌘K
 * palette draws: one search, one look, wherever the reader meets it. A
 * message keeps the product's one email row, which says who wrote, the
 * preview and its marks.
 */
export function SearchPanel({
  hits,
  q,
  onOpen,
  more,
}: Readonly<{
  hits: readonly SearchResult[];
  q: string;
  onOpen: OpenHit;
  // Absent on a narrowed page, where the rest arrives by loading more.
  more?: MoreOf;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const now = new Date(useNow(60_000));
  const directory = useRecordKindDirectory().data?.data ?? [];
  const reading = { t, plural, locale, zone, now, companyZone };
  const commands = searchHitCommands(hits, q, reading, directory);
  withBestMatch(commands, hits, t);
  const byId = new Map(hits.map((hit) => [`${hit.type}:${hit.id}`, hit]));
  const hitOf = (command: Command) =>
    byId.get(command.id.replace(/^(best:)?record:/, ""));
  const runs = runsOf(commands);
  return (
    <Panel className="search-panel">
      {runs.map((run, index) => (
        <section key={run.heading} className="search-group">
          <Eyebrow
            as="h2"
            size="xxsmall"
            className="palette-group"
            action={showAll(run, index, runs, more, t, directory)}
          >
            {run.heading}
          </Eyebrow>
          <ul className="search-rows">
            {run.rows.map((command) => {
              const hit = hitOf(command);
              return hit ? (
                <SearchRow
                  key={command.id}
                  command={command}
                  hit={hit}
                  q={q}
                  onOpen={onOpen}
                />
              ) : null;
            })}
          </ul>
        </section>
      ))}
      <AskRow q={q} />
    </Panel>
  );
}

// "Show all" heads a group whose type holds more, once per type. Emails and
// activities narrow to one list, and the server counts them as one type.
function showAll(
  run: Run,
  index: number,
  runs: readonly Run[],
  more: MoreOf | undefined,
  t: Translator,
  directory: Parameters<typeof searchFilterLabel>[2],
): ReactNode {
  const group = run.group;
  if (!more || !group || run.rows[0]?.id.startsWith("best:")) return null;
  const type = searchGroupType(group);
  const first = runs.findIndex(
    (other) =>
      !other.rows[0]?.id.startsWith("best:") &&
      other.group !== undefined &&
      searchGroupType(other.group) === type,
  );
  if (!more.types.includes(type) || first !== index) return null;
  return (
    <Button variant="link" onClick={() => more.onNarrow(type)}>
      {t("search.group.showAllNamed", {
        group: searchFilterLabel(type, t, directory),
      })}
    </Button>
  );
}

/** The palette's way into Ask Margince, carrying the words searched. */
export function AskRow({ q }: Readonly<{ q: string }>) {
  return (
    <div className="search-ask">
      <PaletteAskDocuments heading={null} onAsk={() => openAsk(q)} />
    </div>
  );
}

function SearchRow({
  command,
  hit,
  q,
  onOpen,
}: Readonly<{
  command: Command;
  hit: SearchResult;
  q: string;
  onOpen: OpenHit;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (hit.email_summary) {
    const summary = hit.email_summary;
    return (
      <li className="search-row search-row-email">
        <EmailEntry
          summary={summary}
          timestamp={formatActivityWhen(
            summary.occurred_at,
            summary.occurred_precision,
            locale,
            zone,
          )}
          onOpen={() => onOpen(summary.activity_id, "email")}
        />
      </li>
    );
  }
  const shown = withHitFacts(command, hit, (count) =>
    plural("search.tag.carriedBy", count, {
      count: formatNumber(count, locale),
    }),
  );
  const parts = (
    <PaletteRowParts command={shown} emphasis={q} marks={tierMarks(hit, t)} />
  );
  return (
    <li className="search-row">
      {searchHitGroup(hit) === "activity" ? (
        <button
          type="button"
          className="palette-row t-body"
          aria-haspopup="dialog"
          onClick={() => onOpen(hit.id, "activity")}
        >
          {parts}
        </button>
      ) : command.route ? (
        <AppLink className="palette-row t-body" href={routeHash(command.route)}>
          {parts}
        </AppLink>
      ) : (
        <div className="palette-row t-body">{parts}</div>
      )}
      {hit.type === "company" && hit.is_partner === true && (
        // Beside the row and not in it: a link inside a link is no link. The
        // route rides with the row, or Partners is reachable only by knowing it.
        <AppLink
          className="entity-link search-row-partner t-caption"
          href={routeHash(companyTabRoute(hit.id, "partner"))}
          aria-label={t("search.partner.openNamed", { name: shown.label })}
        >
          {t("search.partner.open")}
        </AppLink>
      )}
    </li>
  );
}

// What the page says that the palette's short row leaves out: the passage an
// activity matched on, and how many records a tag is on. A count the server
// did not send stays absent rather than reading as none.
function withHitFacts(
  command: Command,
  hit: SearchResult,
  carriedBy: (count: number) => string,
): Command {
  if (searchHitGroup(hit) === "activity" && hit.snippet) {
    const passage = `“${hit.snippet}”`;
    return {
      ...command,
      subtitle:
        command.subtitle && command.subtitle !== hit.snippet
          ? `${command.subtitle} · ${passage}`
          : passage,
    };
  }
  if (hit.type === "tag" && hit.carried_by != null) {
    return { ...command, aside: carriedBy(hit.carried_by) };
  }
  return command;
}

// A tier the reader would not assume. Nearly every stored record is
// `authoritative`, and a mark that never varies marks nothing; neither badge
// names the system, because the hit carries no provider.
function tierMarks(hit: SearchResult, t: Translator): ReactNode {
  if (hit.trust_tier === "external") {
    return (
      <Badge job="category" tone="accent">
        {t("search.tier.mirrored")}
      </Badge>
    );
  }
  if (hit.trust_tier === "unverified") {
    return (
      <Badge job="category" tone="warning">
        {t("search.tier.unverified")}
      </Badge>
    );
  }
  return null;
}
