import { Check } from "lucide-react";
import {
  type KeyboardEvent as ReactKeyboardEvent,
  useEffect,
  useState,
  useSyncExternalStore,
} from "react";
import { useT } from "../i18n";
import { useCachedHealthScope } from "../lib/healthscope";
import { isImeCommit } from "../lib/imecommit";
import { problemMessageOf } from "../lib/problem";
import { SearchField } from "./atoms";
import { SEARCH_DEBOUNCE_MS } from "./debouncedsearch";
import { ErrorLine } from "./errorline";
import { ResultStatus, SuggestOption, useInlineListbox } from "./suggestlist";

// `detail` is the line under the name that tells two look-alike names apart
// (a contact's company and address, a company's domain).
export type RecordPickerCandidate = {
  id: string;
  name: string;
  detail?: string;
  // Whether this reader may change the row, as the list read reports it.
  // Callers whose write needs a writable row treat absent as not writable.
  writable?: boolean;
};

// Named once: by `label` standing alone, or by the `<label for>` a `Field`
// points at `id`. Not both: an aria-label overrides the visible label it repeats.
type RecordPickerName =
  | Readonly<{
      // The search field's placeholder and aria-label, already translated,
      // because only the caller knows WHICH records are being searched.
      label: string;
      id?: undefined;
    }>
  | Readonly<{ id: string; label?: undefined }>;

export type CandidateSearch<T> = Readonly<{
  candidates: readonly T[];
  /** The CURRENT term has an answer behind it. */
  answered: boolean;
  failure: Readonly<{ cause: unknown }> | null;
  /** A term is waiting on its answer: debouncing or in flight. */
  pending: boolean;
}>;

/**
 * The debounced search behind `RecordPicker` and `ListPopover`. A stale answer
 * is ignored, not aborted. Empty searches run only when the caller opts in.
 * An answer offers its rows only while the typed term is still the one it
 * answered, so no pick can land on a row the visible query never asked for.
 */
export function useCandidateSearch<T>(
  searchTargets: ((q: string) => Promise<readonly T[]>) | undefined,
  term: string,
  searchEmpty = false,
): CandidateSearch<T> {
  // The failure is held, not its sentence, so it is translated where it renders
  // and follows the locale. Wrapped, because a promise may reject with `null`.
  const [answer, setAnswer] = useState<Readonly<{
    query: string;
    readerScope: string | undefined;
    candidates: readonly T[];
    failure: Readonly<{ cause: unknown }> | null;
  }> | null>(null);

  const query = term.trim();
  const emptySearch = searchEmpty && query === "";
  // Candidates are records the reader's row scope narrows, so an answer holds
  // only under the scope it was read for.
  const readerScope = useCachedHealthScope();

  // New targets or a changed empty-search mode must never show the old answer.
  const [searchSpace, setSearchSpace] = useState(() => ({
    searchTargets,
    emptySearch,
  }));
  if (
    searchSpace.searchTargets !== searchTargets ||
    searchSpace.emptySearch !== emptySearch
  ) {
    setSearchSpace({ searchTargets, emptySearch });
    setAnswer(null);
  }

  const asking = searchTargets !== undefined && (query !== "" || searchEmpty);
  useEffect(() => {
    if (!asking || !searchTargets) {
      return;
    }
    let cancelled = false;
    const timer = setTimeout(async () => {
      try {
        const candidates = await searchTargets(query);
        if (!cancelled) {
          setAnswer({ query, readerScope, candidates, failure: null });
        }
      } catch (error) {
        if (!cancelled) {
          setAnswer({
            query,
            readerScope,
            candidates: [],
            failure: { cause: error },
          });
        }
      }
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [query, searchTargets, asking, readerScope]);
  const current =
    asking && answer?.query === query && answer.readerScope === readerScope
      ? answer
      : null;
  return {
    candidates: current?.candidates ?? [],
    answered: current !== null && current.failure === null,
    failure: current?.failure ?? null,
    pending: asking && current === null,
  };
}

// A listbox cannot take its name from the field: `aria-labelledby` would read
// the typed text.
function labelTextOf(fieldId: string | undefined): string | undefined {
  const field = fieldId ? document.getElementById(fieldId) : null;
  if (!(field instanceof HTMLInputElement)) {
    return undefined;
  }
  const words = [...(field.labels?.[0]?.childNodes ?? [])]
    .filter(
      (node) =>
        !(
          node instanceof Element && node.getAttribute("aria-hidden") === "true"
        ),
    )
    .map((node) => node.textContent)
    .join("")
    .trim();
  return words || undefined;
}

const neverNotifies = () => () => undefined;

/** A late answer is ignored, but its request still reaches the server. */
export function RecordPicker<
  T extends RecordPickerCandidate = RecordPickerCandidate,
>({
  label,
  searchTargets,
  onPick,
  selected,
  disabled = false,
  initialTerm = "",
  searchOnFocus = false,
  onSearchChange,
  unavailableReason,
  noMatch,
  id,
  placeholder = label,
  required,
  "aria-describedby": describedBy,
  "aria-invalid": invalid,
}: Readonly<{
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
  // The hint inside a field a `Field` names; a `label` is its own hint.
  placeholder?: string;
  // Announced, not native: the field empties once a candidate is picked.
  required?: boolean;
  searchTargets: (q: string) => Promise<T[]>;
  onPick: (candidate: T) => void;
  selected?: RecordPickerCandidate | null;
  // Inert while the caller's own write for this pick is still in flight, so a
  // second choice cannot race the first. Disabled rather than unmounted: the
  // list and the typed query stay on screen, which is what the user needs to
  // see if the write comes back refused.
  disabled?: boolean;
  // The search the picker opens with, when the caller already knows the
  // likely name. Read once: the user's typing owns the term after that.
  initialTerm?: string;
  searchOnFocus?: boolean;
  onSearchChange?: (term: string) => void;
  // A sentence for a row that is listed but cannot be picked. A function read
  // at render, not part of the search, so a new translator never restarts it.
  unavailableReason?: (candidate: T) => string | undefined;
  // The sentence for a search that finds nothing, when the caller can say why
  // and what to do next.
  noMatch?: string;
}> &
  RecordPickerName) {
  const t = useT();
  const [term, setTerm] = useState(initialTerm);
  // Held back until the reader asks, and again after a pick or an Escape.
  const [open, setOpen] = useState(initialTerm.trim() !== "");
  const {
    candidates,
    answered,
    failure: searchFailure,
  } = useCandidateSearch(
    searchTargets,
    term,
    searchOnFocus && open && !disabled,
  );
  const rows = candidates.map((candidate) => {
    const unavailable = unavailableReason?.(candidate);
    return {
      candidate,
      captions: [candidate.detail, unavailable].flatMap((line) =>
        line ? [line] : [],
      ),
      disabled: disabled || !!unavailable,
    };
  });
  const pick = (row: (typeof rows)[number]) => {
    if (row.disabled) {
      return;
    }
    onPick(row.candidate);
    setOpen(false);
    setTerm("");
  };
  const listbox = useInlineListbox({
    rows,
    open,
    onOpen: () => setOpen(true),
    onPick: pick,
  });
  const fieldLabel = useSyncExternalStore(neverNotifies, () => labelTextOf(id));

  const onKeyDown = (event: ReactKeyboardEvent) => {
    listbox.onKeyDown(event);
    if (isImeCommit(event)) {
      return;
    }
    if (event.key === "Enter") {
      // Inside a form, Enter would submit the record picked before this search.
      event.preventDefault();
    }
    if (event.key === "Escape" && listbox.listed) {
      // Stopped for the layer around it, and prevented because the browser
      // empties a search field on Escape.
      event.preventDefault();
      event.stopPropagation();
      setOpen(false);
    }
  };

  return (
    // A named wrapper, because the search field inside it has to FILL it: the
    // `.input-icon` shell is an inline-flex, so it sizes to the input's
    // intrinsic width — about twenty characters — and a placeholder that says
    // what to search truncated mid-word ("Search your Zalo cor…") while every
    // sibling on the card ran full width. Fixed here rather than on `.input-icon`
    // itself, which sits in toolbar rows where shrink-to-fit is what is wanted.
    <div className="recordpicker">
      <SearchField
        id={id}
        aria-describedby={describedBy}
        aria-invalid={invalid}
        placeholder={placeholder}
        aria-label={label}
        aria-required={required || undefined}
        autoComplete="off"
        {...listbox.fieldAria}
        value={term}
        // Not closed on blur: the page would shift under the press that blurs.
        onFocus={() => setOpen(true)}
        onClick={() => setOpen(true)}
        disabled={disabled}
        onChange={(event) => {
          setTerm(event.target.value);
          setOpen(true);
          listbox.setActive(-1);
          onSearchChange?.(event.target.value);
        }}
        onKeyDown={onKeyDown}
      />
      {searchFailure !== null && (
        <ErrorLine>{problemMessageOf(searchFailure.cause, t)}</ErrorLine>
      )}
      {/* The current selection stays visible on its own line, independent of
          the search results — a picked record used to vanish the moment its
          candidate list closed, so nothing on screen said what was chosen. */}
      {selected && (
        <p className="recordpicker-selected" aria-live="polite">
          <Check className="recordpicker-selected-check" aria-hidden />
          <span className="recordpicker-selected-text">
            <span>{selected.name}</span>
            {selected.detail && (
              <span className="t-caption">{selected.detail}</span>
            )}
          </span>
        </p>
      )}
      <ResultStatus
        status={
          answered && candidates.length === 0 && term.trim() !== ""
            ? (noMatch ?? t("picker.noMatch"))
            : null
        }
        count={listbox.listed ? rows.length : 0}
      />
      {listbox.listed && (
        <div className="recordpicker-options">
          <div
            role="listbox"
            id={listbox.listboxId}
            aria-label={label ?? fieldLabel}
          >
            {rows.map((row, index) => (
              <SuggestOption
                key={row.candidate.id}
                id={listbox.optionDomId(index)}
                active={index === listbox.active}
                selected={selected?.id === row.candidate.id}
                disabled={row.disabled}
                captions={row.captions}
                onPick={() => pick(row)}
                onHover={() => listbox.setActive(index)}
              >
                {row.candidate.name}
              </SuggestOption>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
