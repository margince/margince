// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { holdsEveryWord, searchWords } from "../format/collate";
import { useT } from "../i18n";
import { problemMessageOf } from "../lib/problem";
import { type ButtonVariant, SearchField } from "./atoms";
import { ErrorLine } from "./errorline";
import { ResultStatus, useInlineListbox } from "./inlinelistbox";
import { PopoverSheet, type SheetOpener } from "./popover";
import { type CandidateSearch, useCandidateSearch } from "./recordpicker";
import { SuggestOption } from "./suggestlist";
import "./listpopover.css";

export type ListPopoverOption = Readonly<{
  id: string;
  /** What the row reads as, what a typed term matches, and what is announced. */
  name: string;
  /** Drawn in place of the name where the name has a mark of its own. */
  face?: ReactNode;
  hint?: string;
  /** Matched by a typed term as the name is, never drawn: an email, say. */
  keywords?: readonly string[];
  disabled?: boolean;
}>;

/** The rows come in hand, filtered here as the reader types (`undefined`
 *  while they load), or from the server, asked once per settled non-empty term.
 *  With `listOnOpen` the server is also asked for the empty term as the panel
 *  opens, so a short list is there to pick from before anything is typed. */
type ListSource =
  | Readonly<{
      options: readonly ListPopoverOption[] | undefined;
      search?: undefined;
      listOnOpen?: undefined;
    }>
  | Readonly<{
      search: (term: string) => Promise<readonly ListPopoverOption[]>;
      listOnOpen?: boolean;
      options?: undefined;
    }>;

/** Its own trigger, open or closed by the reader or held by the caller; or
 *  `opener="caller"`, opened from a control elsewhere and drawn as the sheet. */
export type ListOpener =
  | Readonly<{
      opener?: undefined;
      /** The trigger's face. */
      label: ReactNode;
      variant?: ButtonVariant;
      className?: string;
      reasonId?: string;
      open?: boolean;
      onOpenChange?: (open: boolean) => void;
      onClose?: undefined;
    }>
  | Extract<SheetOpener, { opener: "caller" }>;

type ListPopoverProps = Readonly<{
  /** The list's name, and the sheet's heading on a phone or opened by a caller. */
  title: string;
  searchLabel: string;
  /** The id of the option the record holds now, marked selected. */
  selected?: string;
  /**
   * Called with the picked option and `done`, which closes the panel. Call it
   * at once for a pick that writes nothing, or once the write lands, so a
   * refused write keeps the panel open over its `error`. A second pick is
   * refused until `pending` falls or the panel closes.
   */
  onPick: (option: ListPopoverOption, done: () => void) => void;
  /** The caller's write is in flight: every row refuses a second pick. */
  pending?: boolean;
  error?: ReactNode;
  /** What an empty list says, where "No match" is not the whole answer. */
  empty?: ReactNode;
  /** What a list with no rows says before a term is typed. */
  none?: ReactNode;
  /**
   * What the reader can do instead when a typed term matches nothing, given
   * that term and `done`. Drawn under the list, outside the live status, so
   * it can hold a control. Not drawn while the box is empty.
   */
  emptyAction?: (term: string, done: () => void) => ReactNode;
  footer?: ReactNode;
}> &
  ListOpener &
  ListSource;

/**
 * A trigger that opens a search over a list, anchored to it, where a pick is
 * the whole act: the panel is a non-modal dialog, so the page stays usable.
 * On a phone the same search and list fill a `Modal` sheet instead, because a
 * panel anchored to a thumb-sized trigger leaves no room for the keyboard.
 */
export function ListPopover(props: ListPopoverProps) {
  if (props.opener === "caller") {
    return (
      <PopoverSheet
        opener="caller"
        title={props.title}
        open={props.open}
        onClose={props.onClose}
      >
        <ListSearch
          title={props.title}
          searchLabel={props.searchLabel}
          list={props}
          done={props.onClose}
        />
      </PopoverSheet>
    );
  }
  return <TriggeredListPopover {...props} />;
}

function TriggeredListPopover({
  label,
  title,
  searchLabel,
  variant = "ghost",
  className,
  reasonId,
  open: openProp,
  onOpenChange,
  ...list
}: ListPopoverProps & Readonly<{ opener?: undefined }>) {
  const [ownOpen, setOwnOpen] = useState(false);
  const open = openProp ?? ownOpen;
  const setOpen = useCallback(
    (next: boolean) => {
      setOwnOpen(next);
      onOpenChange?.(next);
    },
    [onOpenChange],
  );
  return (
    <PopoverSheet
      label={label}
      title={title}
      variant={variant}
      className={className}
      reasonId={reasonId}
      panelClassName="listpopover-panel"
      open={open}
      onOpenChange={setOpen}
    >
      <ListSearch
        title={title}
        searchLabel={searchLabel}
        list={list}
        done={() => setOpen(false)}
      />
    </PopoverSheet>
  );
}

function ListSearch({
  title,
  searchLabel,
  list,
  done,
}: Readonly<{
  title: string;
  searchLabel: string;
  list: Pick<
    ListPopoverProps,
    | "options"
    | "search"
    | "listOnOpen"
    | "selected"
    | "onPick"
    | "pending"
    | "error"
    | "empty"
    | "emptyAction"
    | "footer"
  >;
  done: () => void;
}>) {
  const t = useT();
  const [term, setTerm] = useState("");
  const found = useCandidateSearch(list.search, term, list.listOnOpen === true);
  const rows = list.search
    ? found.candidates
    : matchingTerm(list.options ?? [], term);

  // `pending` arrives a render after the pick, so a double press lands in
  // between; the latch holds from the press until the write has answered.
  const picked = useRef(false);
  useEffect(() => {
    if (list.pending !== true) {
      picked.current = false;
    }
  }, [list.pending]);
  const pick = (row: ListPopoverOption) => {
    if (row.disabled !== true && list.pending !== true && !picked.current) {
      picked.current = true;
      list.onPick(row, done);
    }
  };
  // Escape is not here: the panel and the sheet each close on it and hand
  // focus back to the trigger, and a second handler would close twice.
  const listbox = useInlineListbox({ rows, onPick: pick });

  const status = statusOf({
    t,
    list,
    found,
    empty: rows.length === 0,
    typed: term.trim() !== "",
  });
  return (
    <div className="listpopover">
      <SearchField
        {...listbox.fieldAria}
        type="search"
        aria-label={searchLabel}
        placeholder={searchLabel}
        value={term}
        onChange={(event) => {
          setTerm(event.target.value);
          listbox.setActive(-1);
        }}
        onKeyDown={listbox.onKeyDown}
      />
      {found.failure !== null && (
        <ErrorLine>{problemMessageOf(found.failure.cause, t)}</ErrorLine>
      )}
      <ResultStatus
        className="listpopover-status"
        status={status}
        count={rows.length}
      />
      <div className="listpopover-list">
        <div
          role="listbox"
          id={listbox.listboxId}
          aria-label={title}
          aria-busy={list.pending === true || undefined}
        >
          {rows.map((row, index) => (
            <SuggestOption
              key={row.id}
              id={listbox.optionDomId(index)}
              active={index === listbox.active}
              selected={row.id === list.selected}
              disabled={row.disabled === true || list.pending === true}
              hint={row.hint}
              onPick={() => pick(row)}
              onHover={() => listbox.setActive(index)}
            >
              {row.face ?? row.name}
            </SuggestOption>
          ))}
        </div>
      </div>
      {list.emptyAction &&
        term.trim() !== "" &&
        nothingMatched(list, found, rows.length) &&
        list.emptyAction(term.trim(), done)}
      {list.error && <ErrorLine>{list.error}</ErrorLine>}
      {list.footer}
    </div>
  );
}

// Not `matchingSuggestions`: it matches the value too, and a value here is an
// id, so every uuid would match the letters a to f.
function matchingTerm(
  options: readonly ListPopoverOption[],
  term: string,
): readonly ListPopoverOption[] {
  const words = searchWords(term);
  if (words.length === 0) {
    return options;
  }
  return options.filter((option) =>
    holdsEveryWord(words, [option.name, ...(option.keywords ?? [])]),
  );
}

// The list has answered and holds no row: not still loading, not still
// asking the server.
function nothingMatched(
  list: Pick<ListPopoverProps, "options" | "search">,
  found: CandidateSearch<ListPopoverOption>,
  rows: number,
): boolean {
  if (rows > 0) {
    return false;
  }
  return list.search
    ? found.answered && !found.pending
    : list.options !== undefined;
}

function statusOf({
  t,
  list,
  found,
  empty,
  typed,
}: Readonly<{
  t: ReturnType<typeof useT>;
  list: Pick<ListPopoverProps, "options" | "search" | "empty" | "none">;
  found: CandidateSearch<ListPopoverOption>;
  empty: boolean;
  typed: boolean;
}>): ReactNode {
  const noMatch = list.empty ?? t("picker.noMatch");
  const unlisted = typed ? noMatch : (list.none ?? noMatch);
  if (list.search) {
    if (found.pending) {
      return t("search.pending");
    }
    return found.answered && empty ? unlisted : null;
  }
  if (list.options === undefined) {
    return t("common.loading");
  }
  if (!empty) {
    return null;
  }
  return unlisted;
}
