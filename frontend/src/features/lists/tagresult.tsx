// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { skipToken, useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import type { LineIcon } from "../../design-system/icons";
import {
  Building2,
  Contact,
  Handshake,
  UserPlus,
} from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { isTagTone } from "../../design-system/tagpill";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useHealthScope } from "../../lib/healthscope";
import { unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useAddressWriters } from "../../lib/urlstate";
import "./tagresult.css";

/**
 * The page behind every tag pill: the records carrying this word, named.
 *
 * A RESULT LIST, which is what a reader arriving from a search hit is looking
 * for. It once drew three cards reporting counts — "1 carry this tag" — which
 * answered how many and never which, so the one question the page exists for
 * needed three more clicks to answer.
 *
 * The rows are the real records, read through the same `tag_id` filter the
 * three record lists offer, so this page and "View all" cannot disagree about
 * what carries the word. Each group shows the first few and hands the rest to
 * the list screen that already pages, sorts and filters them properly — the
 * page names records, it does not become a fourth table.
 */
const PREVIEW_ROWS = 5;

type MergedInto = components["schemas"]["RowTag"];

export function TagResultScreen({ tagID }: Readonly<{ tagID?: string }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { navigateReplacing } = useAddressWriters();
  const tag = useQuery({
    queryKey: ["tag", tagID],
    queryFn: tagID
      ? async () => {
          return unwrap(
            await api.GET("/tags/{id}", {
              params: { path: { id: tagID } },
            }),
          );
        }
      : skipToken,
  });

  // `#/tags` names no tag, and the tags a reader can find are listed in
  // Settings. A redirect, so Back never lands on the empty address again.
  useEffect(() => {
    if (!tagID) {
      navigateReplacing({ screen: "settings", id: "tags" });
    }
  }, [tagID, navigateReplacing]);
  if (!tagID || tag.isPending) {
    return null;
  }
  if (tag.isError) {
    // A merged-away or deleted tag: the pill that led here outlived the word.
    return <p className="wrap tagresult-note">{t("tagResult.gone")}</p>;
  }

  const usage = tag.data.usage;
  const total = usage.contacts + usage.companies + usage.deals + usage.leads;

  return (
    <div className="wrap tagresult">
      {/* The page heads ITSELF, with the word. The shell steps aside for this
          screen (SELF_HEADED_SCREENS) because it cannot know a tag's name, and
          "Tag" above a pill spelling the name is the page named twice.

          The name is heading TEXT rather than a pill: a pill carries its own
          small type, so a page title drawn as one renders chip-sized. The
          tag's colour still reads, as the pill's own dot. */}
      <header className="tagresult-head">
        <Heading size="xlarge" className="tagresult-title">
          {isTagTone(tag.data.color) && !tag.data.archived_at && (
            <span
              className={`tagpill-dot tagpill-dot-${tag.data.color}`}
              aria-hidden
            />
          )}
          {tag.data.name}
          {tag.data.archived_at && (
            <span className="tagresult-retired t-sub">
              {tag.data.merged_into
                ? t("tagAdmin.mergedInto", { name: tag.data.merged_into.name })
                : t("tagAdmin.retired")}
            </span>
          )}
        </Heading>
        {/* Not drawn for a RETIRED word. The usage total counts assignments
            that still exist, while every record list requires the tag to be
            live — so on a retired tag the sentence is the one line on the page
            still promising rows the groups below it correctly do not show. */}
        {!tag.data.archived_at && (
          <span className="t-caption">
            {plural("tagResult.tagged", total, {
              count: formatNumber(total, locale),
            })}
          </span>
        )}
      </header>
      {tag.data.description && (
        <p className="tagresult-note">{tag.data.description}</p>
      )}
      {tag.data.merged_into ? (
        <MergedAway kept={tag.data.merged_into} />
      ) : total === 0 ? (
        <Panel title={t("tagResult.resultsTitle")}>
          <PanelBody>
            <p className="tagresult-note">
              {t(
                tag.data.archived_at
                  ? "tagResult.retiredNothing"
                  : "tagResult.nothingCarries",
              )}
            </p>
          </PanelBody>
        </Panel>
      ) : (
        <div className="tagresult-groups">
          <ResultGroup
            kind="contact"
            title={t("tagResult.contacts")}
            icon={Contact}
            count={usage.contacts}
            tagID={tagID}
          />
          <ResultGroup
            kind="company"
            title={t("tagResult.companies")}
            icon={Building2}
            count={usage.companies}
            tagID={tagID}
          />
          <ResultGroup
            kind="deal"
            title={t("tagResult.deals")}
            icon={Handshake}
            count={usage.deals}
            tagID={tagID}
          />
          <ResultGroup
            kind="lead"
            title={t("tagResult.leads")}
            icon={UserPlus}
            count={usage.leads}
            tagID={tagID}
          />
        </div>
      )}
    </div>
  );
}

/** A merge moved every record onto the kept word, so the page sends the reader there. */
function MergedAway({ kept }: Readonly<{ kept: MergedInto }>) {
  const t = useT();
  return (
    <Panel title={t("tagResult.resultsTitle")}>
      <PanelBody>
        <p className="tagresult-note">
          {t("tagResult.mergedBody", { name: kept.name })}
        </p>
        <AppLink
          className="btn btn-ghost"
          href={`#/tags/${encodeURIComponent(kept.tag_id)}`}
        >
          {t("tagResult.openKept", { name: kept.name })}
        </AppLink>
      </PanelBody>
    </Panel>
  );
}

/** What each record type is called on the wire, and where its rows live. */
const GROUPS = {
  contact: { path: "/contacts", screen: "contacts" },
  company: { path: "/companies", screen: "companies" },
  deal: { path: "/deals", screen: "deals" },
  lead: { path: "/leads", screen: "leads" },
} as const;

// "View all" carries a FILTER, and a filter is not part of a Route — the type
// deliberately holds screen and ids only, and the list screens read `tag_id`
// off the address. So the whole-list link is written as an address rather than
// navigated as a route; `tagfilter.ts` owns the parameter's spelling.
function allRecordsHref(screen: string, tagID: string): string {
  return `#/${screen}?tag_id=${encodeURIComponent(tagID)}`;
}

type GroupKind = keyof typeof GROUPS;

/**
 * One record type's rows: the records themselves, by name, each opening its
 * own page.
 *
 * A group the tag is not on draws nothing at all rather than a card reporting
 * zero. The count came from the tag read, so an absent group costs no request —
 * and three cards, two of them saying "none", is the shape this page had when
 * it told a reader nothing.
 */
function ResultGroup({
  kind,
  title,
  icon: Icon,
  count,
  tagID,
}: Readonly<{
  kind: GroupKind;
  title: string;
  icon: LineIcon;
  count: number;
  tagID: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const group = GROUPS[kind];
  const readerScope = useHealthScope();
  const rows = useQuery({
    queryKey: ["tag-records", kind, tagID, readerScope ?? ""],
    // The tag read already said this type carries none, so asking for its rows
    // is a round trip whose answer is known. The hook still RUNS — a group that
    // called it conditionally would change the hook order as counts arrive.
    enabled: count > 0 && readerScope !== undefined,
    queryFn: async () => {
      const data = unwrap(
        await api.GET(group.path, {
          params: { query: { tag_id: [tagID], limit: PREVIEW_ROWS } },
        }),
      );
      return data.data ?? [];
    },
  });

  if (count === 0) {
    return null;
  }

  const listed = rows.data ?? [];
  // The HEADER counts the rows, not the tag's usage. The two are answers to
  // different questions and they disagree in a state a reader can reach: the
  // usage count admits a retired tag, while the list filter every record screen
  // uses requires the tag to be live. A retired word would head "Contacts (2)"
  // over an empty group. Once more rows exist than the preview shows, the total
  // is the honest ceiling and the footer says so.
  const shown = formatNumber(
    listed.length < PREVIEW_ROWS ? listed.length : count,
    locale,
  );
  return (
    <Panel title={rows.isSuccess ? `${title} (${shown})` : title}>
      <PanelBody>
        <SurfaceState
          label={undefined}
          state={
            rows.isPending
              ? "loading"
              : rows.isError
                ? "unavailable"
                : listed.length > 0
                  ? "ready"
                  : "empty"
          }
          loadingLabel={t("tagResult.loadingRows", { kind: title })}
          loadingLines={Math.min(count, PREVIEW_ROWS)}
          emptyLabel={t("tagResult.noneLeft")}
        >
          <ul className="tagresult-rows">
            {listed.map((row) => (
              <li key={row.id}>
                <button
                  type="button"
                  className="tagresult-row"
                  data-icons-still
                  onClick={() => navigate({ screen: group.screen, id: row.id })}
                >
                  <Icon aria-hidden />
                  <span className="tagresult-name">{recordName(row, t)}</span>
                </button>
              </li>
            ))}
          </ul>
        </SurfaceState>
        {/* Offered only when the preview is FULL: a group showing every row it
            has needs no way to see more, and the tag's own count cannot be the
            test here for the same reason it is not the header. */}
        {listed.length >= PREVIEW_ROWS && (
          <AppLink
            className="btn btn-ghost"
            href={allRecordsHref(group.screen, tagID)}
          >
            {t("tagResult.viewAll", { count: shown, kind: title })}
          </AppLink>
        )}
      </PanelBody>
    </Panel>
  );
}

/**
 * What to call one record.
 *
 * The types name themselves differently on the wire — a contact or lead carries
 * `full_name`, a company `display_name`, a deal `name` — and a row whose name
 * is empty is named as unnamed rather than rendered as a blank line nobody can
 * press with confidence.
 */
function recordName(
  row: Readonly<Record<string, unknown>>,
  t: ReturnType<typeof useT>,
): string {
  for (const field of ["full_name", "display_name", "name"]) {
    const value = row[field];
    if (typeof value === "string" && value.trim() !== "") {
      return value;
    }
  }
  return t("tagResult.unnamed");
}
