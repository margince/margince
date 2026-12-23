// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { isImeCommit } from "../lib/imecommit";
import { labelFor } from "../lib/labelfor";
import {
  isMessengerProvider,
  MESSENGER_PROVIDERS,
} from "../lib/messagingproviders";
import { SearchField } from "./atoms";
import { DateInput } from "./dateinput";
import { useSettledValue } from "./debouncedsearch";
import {
  ACTIVITY_KINDS,
  type ActivityKind,
  type TimelineFilters,
} from "./recordtimeline";
import { Select } from "./select";
import { Switch } from "./switch";
import "./timelinefilterbar.css";

const KIND_LABEL: Readonly<Record<ActivityKind, MessageKey>> = {
  email: "timeline.filters.kind.email",
  message: "timeline.filters.kind.message",
  call: "timeline.filters.kind.call",
  meeting: "timeline.filters.kind.meeting",
  note: "timeline.filters.kind.note",
  task: "timeline.filters.kind.task",
};

function isActivityKind(value: string): value is ActivityKind {
  return ACTIVITY_KINDS.some((kind) => kind === value);
}

function useSearchDraft(
  value: TimelineFilters,
  onChange: (next: TimelineFilters) => void,
) {
  const [draft, setDraft] = useState(value.q ?? "");
  // Follows an outside reset, not this box's own trimmed commit coming back,
  // which would drop the space before the next word.
  const [draftFor, setDraftFor] = useState(value.q ?? "");
  if ((value.q ?? "") !== draftFor) {
    setDraftFor(value.q ?? "");
    if ((value.q ?? "") !== draft.trim()) {
      setDraft(value.q ?? "");
    }
  }
  const [composing, setComposing] = useState(false);
  const settled = useSettledValue(draft);
  const lastCommitted = useRef(value.q ?? "");
  useEffect(() => {
    lastCommitted.current = value.q ?? "";
  }, [value.q]);
  const commitSearch = (text: string) => {
    const q = text.trim();
    if (q !== lastCommitted.current) {
      lastCommitted.current = q;
      onChange({ ...value, q });
    }
  };
  // Only a pause on the text still in the box commits. A pause that ended
  // before an outside reset must not write the old word back.
  useEffect(() => {
    if (!composing && settled === draft) {
      commitSearch(settled);
    }
  });
  return { draft, setDraft, setComposing, commitSearch };
}

/**
 * TimelineFilterBar is the ONE row of dials every record timeline narrows
 * by: a kind, a search, and a date range. Every dial is a server parameter
 * (`kind`, `q`, `occurred_after` / `occurred_before`); the bar owns no list
 * and filters nothing itself, which is what keeps "tasks on this contact"
 * from meaning "tasks among the twenty newest rows".
 *
 * The search commits once typing has paused, or at once on Enter or blur.
 * Each commit is a request, so a reader typing a word must not fire one per
 * letter on a phone link.
 *
 * A search answers from a content-gated read (a limited conversation the
 * reader may not open is simply absent from a text match), and the bar says
 * so under the row while a search is active — silence would present the
 * matches as all there are.
 */
export function TimelineFilterBar({
  value,
  kinds = ACTIVITY_KINDS,
  onChange,
}: Readonly<{
  value: TimelineFilters;
  // Which kinds this surface can actually draw. Every kind, unless the cut
  // under the bar is narrower than the list is: the Conversations cut keeps
  // only mail and messages, and a dial that offered Meetings there would name
  // a value whose only possible answer is an empty list.
  kinds?: readonly ActivityKind[];
  onChange: (next: TimelineFilters) => void;
}>) {
  const t = useT();
  const fromId = useId();
  const toId = useId();
  const { draft, setDraft, setComposing, commitSearch } = useSearchDraft(
    value,
    onChange,
  );
  const kindOptions = [
    { value: "", label: t("timeline.filters.kind.all") },
    ...kinds.map((kind) => ({
      value: kind,
      label: t(labelFor(KIND_LABEL, kind)),
    })),
  ];
  // Hidden mail is mail, so the switch stands only where mail can show.
  const offersHidden =
    kinds.includes("email") && (!value.kind || value.kind === "email");
  return (
    <div className="timeline-filters">
      <div className="timeline-filters-row">
        <Select
          aria-label={t("timeline.filters.kind")}
          options={kindOptions}
          value={value.kind ?? ""}
          onChange={(next) =>
            onChange({
              ...value,
              kind: isActivityKind(next) ? next : undefined,
              chat_provider:
                next && next !== "note" ? undefined : value.chat_provider,
            })
          }
        />
        {kinds.includes("note") && (!value.kind || value.kind === "note") && (
          <Select
            aria-label={t("timeline.filters.chatProvider")}
            options={[
              { value: "", label: t("timeline.filters.allProviders") },
              ...MESSENGER_PROVIDERS,
            ]}
            value={value.chat_provider ?? ""}
            onChange={(next) =>
              onChange({
                ...value,
                chat_provider: isMessengerProvider(next) ? next : undefined,
              })
            }
          />
        )}
        <SearchField
          value={draft}
          aria-label={t("timeline.filters.search")}
          placeholder={t("timeline.filters.search")}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={() => {
            setComposing(false);
            commitSearch(draft);
          }}
          onCompositionStart={() => setComposing(true)}
          onCompositionEnd={() => setComposing(false)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !isImeCommit(event)) {
              event.preventDefault();
              commitSearch(draft);
            }
          }}
        />
        {/* The words sit before each box on its line, not above it: a label
            over the box would stand it taller than the dials beside it. */}
        <span className="timeline-filters-range">
          <DateBound label={t("timeline.filters.from")} htmlFor={fromId}>
            <DateInput
              id={fromId}
              calendarLabel={t("timeline.filters.pickFrom")}
              value={value.after ?? ""}
              max={value.before || undefined}
              onChange={(event) =>
                onChange({ ...value, after: event.target.value })
              }
            />
          </DateBound>
          <DateBound label={t("timeline.filters.to")} htmlFor={toId}>
            <DateInput
              id={toId}
              calendarLabel={t("timeline.filters.pickTo")}
              value={value.before ?? ""}
              min={value.after || undefined}
              onChange={(event) =>
                onChange({ ...value, before: event.target.value })
              }
            />
          </DateBound>
        </span>
        {offersHidden && (
          <Switch
            label={t("timeline.filters.showHidden")}
            checked={Boolean(value.include_hidden)}
            onChange={(next) =>
              onChange({ ...value, include_hidden: next || undefined })
            }
          />
        )}
      </div>
      {(value.q || value.chat_provider) && (
        <p className="t-caption">
          {t(
            value.q
              ? "timeline.filters.searchOmitsLimited"
              : "timeline.filters.providerOmitsLimited",
          )}
        </p>
      )}
    </div>
  );
}

// One end of the range: its word, then its box, with the box's refusal on a
// line of its own below them.
function DateBound({
  label,
  htmlFor,
  children,
}: Readonly<{ label: string; htmlFor: string; children: ReactNode }>) {
  return (
    <span className="timeline-filters-bound">
      <label className="timeline-filters-label" htmlFor={htmlFor}>
        {label}
      </label>
      {children}
    </span>
  );
}
