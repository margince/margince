// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { translate, useLocale, useT } from "../i18n";
import { problemFieldErrorsOf, problemFieldSentencesOf } from "../lib/problem";
import { ActionRow } from "./actionrow";
import { Button } from "./atoms";
import { ErrorLine } from "./errorline";
import { SaveBar } from "./savebar";
import { useToast } from "./toast";

/** One card's draft, as the page's save bar sees it. */
export type SaveDraft = Readonly<{
  /** True while the card's fields differ from what was last saved. */
  dirty: boolean;
  /** True while a field says why its value cannot be sent. */
  invalid?: boolean;
  /** A default shown as the answer: saveable, yet leaving asks nothing. */
  offered?: boolean;
  /** Names the offered value, so a Discard sets aside that value and no other. */
  offer?: string;
  /** Writes the draft; a rejection keeps it and is shown on the bar. */
  save: () => Promise<unknown>;
  /**
   * The fields this card shows a refused save beside. A refusal naming only
   * these leaves the bar short, so it never covers the sentence it repeats.
   */
  placed?: readonly string[];
  /** Puts the card back to what was last saved. */
  discard: () => void;
}>;

/** The page's drafts taken together: what the bar and the leave guard read. */
export type SavePage = Readonly<{
  /** Some card holds an edit: what the leave guard asks about. */
  dirty: boolean;
  /** Some card holds an edit or an offered default: what the bar is drawn for. */
  open: boolean;
  invalid: boolean;
  pending: boolean;
  error: unknown;
  /** The refusal is shown at the fields it names. */
  errorPlaced: boolean;
  /** Resolves true once every waiting draft is written. */
  save: () => Promise<boolean>;
  /** The bar's Save, for the Enter of a field: a refusal moves focus to its field. */
  commit: () => void;
  discard: () => void;
}>;

type Mark = Readonly<{ dirty: boolean; invalid: boolean; offered: boolean }>;

const waiting = (draft: SaveDraft | Mark) =>
  draft.dirty || (draft.offered ?? false);

type Registry = Readonly<{
  page: SavePage;
  register: (token: string, draft: SaveDraft) => void;
  mark: (token: string, next: Mark) => void;
  release: (token: string) => void;
}>;

const SavePageContext = createContext<Registry | null>(null);

// Whether every field a refusal names is one its card shows it beside.
function placedAt(reason: unknown, placed: readonly string[] = []): boolean {
  const faults = problemFieldErrorsOf(reason);
  return (
    faults.length > 0 && faults.every((fault) => placed.includes(fault.field))
  );
}

/**
 * Collects every card's draft on one page so a single bar saves them together.
 * The drafts' callbacks live in a ref. Inline closures change on every render,
 * so holding them in state would re-render the page in a loop.
 */
export function SavePageProvider({
  children,
}: Readonly<{ children: ReactNode }>) {
  // The locale, not a translator: `useT` answers a new function every render,
  // and a `save` that changed with it would re-register every draft in a loop.
  const { locale } = useLocale();
  const toast = useToast();
  const drafts = useRef(new Map<string, SaveDraft>());
  const [marks, setMarks] = useState<ReadonlyMap<string, Mark>>(new Map());
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [errorPlaced, setErrorPlaced] = useState(false);

  const register = useCallback((token: string, draft: SaveDraft) => {
    drafts.current.set(token, draft);
  }, []);
  const mark = useCallback((token: string, next: Mark) => {
    setMarks((held) => {
      const was = held.get(token);
      if (
        was?.dirty === next.dirty &&
        was.invalid === next.invalid &&
        was.offered === next.offered
      ) {
        return held;
      }
      return new Map(held).set(token, next);
    });
  }, []);
  const release = useCallback((token: string) => {
    drafts.current.delete(token);
    setMarks((held) => {
      if (!held.has(token)) return held;
      const shrunk = new Map(held);
      shrunk.delete(token);
      return shrunk;
    });
  }, []);

  const save = useCallback(async () => {
    const due = [...drafts.current.values()].filter(waiting);
    if (due.some((draft) => draft.invalid)) return false;
    setPending(true);
    setError(null);
    // Settled rather than all: one refused card must not stop the others.
    const results = await Promise.allSettled(due.map((draft) => draft.save()));
    setPending(false);
    const at = results.findIndex((result) => result.status === "rejected");
    const refused = results[at];
    if (refused?.status === "rejected") {
      setError(refused.reason);
      setErrorPlaced(placedAt(refused.reason, due[at]?.placed));
      return false;
    }
    // The page answers once for every card, so no card has to say it itself.
    toast.show(translate(locale, "settings.saved"));
    return true;
  }, [toast, locale]);
  const commit = useCallback(() => {
    // Read from the drafts: `open` trails a key pressed right after the typing.
    if (![...drafts.current.values()].some(waiting)) return;
    void save().then((saved) => {
      if (!saved) {
        globalThis.requestAnimationFrame(() => focusFirstRefused(document));
      }
    });
  }, [save]);
  const discard = useCallback(() => {
    for (const draft of drafts.current.values()) {
      if (waiting(draft)) draft.discard();
    }
    setError(null);
  }, []);

  const states = [...marks.values()];
  const dirty = states.some((state) => state.dirty);
  const open = states.some(waiting);
  const invalid = states.some((state) => waiting(state) && state.invalid);
  // A refusal belongs to the drafts it failed for; once none is left, nor is it.
  if (!open && error !== null) {
    setError(null);
  }

  const registry = useMemo<Registry>(
    () => ({
      page: {
        dirty,
        open,
        invalid,
        pending,
        error,
        errorPlaced: error !== null && errorPlaced,
        save,
        commit: () => {
          if (!pending) commit();
        },
        discard,
      },
      register,
      mark,
      release,
    }),
    [
      dirty,
      open,
      invalid,
      pending,
      error,
      errorPlaced,
      save,
      commit,
      discard,
      register,
      mark,
      release,
    ],
  );
  return (
    <SavePageContext.Provider value={registry}>
      {children}
    </SavePageContext.Provider>
  );
}

/**
 * Hands a card's draft to the page's save bar. Returns whether a page holds it:
 * outside a `SavePageProvider` nothing collects the draft, and the caller keeps
 * whatever commit it had of its own.
 */
export function useSaveDraft(draft: SaveDraft): boolean {
  const registry = useContext(SavePageContext);
  const token = useId();
  const register = registry?.register;
  const mark = registry?.mark;
  const release = registry?.release;
  const invalid = draft.invalid ?? false;
  // Discard puts an offer aside until it ends, or the card offers another value.
  const offer = draft.offer ?? "";
  const [declined, setDeclined] = useState<string | null>(null);
  if (declined !== null && !draft.offered) {
    setDeclined(null);
  }
  const offered = (draft.offered ?? false) && declined !== offer;

  // Every render, so the bar's Save always calls the latest closure.
  useEffect(() => {
    register?.(token, {
      ...draft,
      offered,
      discard: () => {
        if (offered) setDeclined(offer);
        draft.discard();
      },
    });
  });
  useEffect(() => {
    mark?.(token, { dirty: draft.dirty, invalid, offered });
  }, [mark, token, draft.dirty, invalid, offered]);
  useEffect(() => () => release?.(token), [release, token]);
  return registry !== null;
}

/** The page's drafts taken together, or null outside a `SavePageProvider`. */
export function useSavePage(): SavePage | null {
  return useContext(SavePageContext)?.page ?? null;
}

// Focus the first refused field under `root`: `aria-invalid` is the mark every
// control shares. Centred, so a pinned bar or dialog foot does not cover it.
export function focusFirstRefused(root: ParentNode | null): void {
  const field = root?.querySelector<HTMLElement>('[aria-invalid="true"]');
  field?.scrollIntoView?.({ block: "center" });
  field?.focus({ preventScroll: true });
}

const NO_FAULTS: ReadonlyMap<string, string> = new Map();

type Resettable = Readonly<{ reset: () => void }>;

/** An edit makes the error of a write that refused the old value stale. */
export function retireErrors(...writes: readonly Resettable[]): void {
  for (const write of writes) write.reset();
}

export type FieldFaults = Readonly<{
  of: (field: string) => string | undefined;
  // The reader changed the field, so its refusal no longer describes it, and
  // nor does the error of any write given here.
  edited: (field: string, ...stale: readonly Resettable[]) => void;
  // Puts each sentence on its field and focuses the first; true when any.
  show: (faults: ReadonlyMap<string, string>) => boolean;
}>;

// A form's refused fields, each until edited, and the ref focus searches.
// A tuple: the React Compiler reads an object holding a ref as a ref.
export function useFieldFaults<
  E extends HTMLElement = HTMLFormElement,
>(): readonly [FieldFaults, (element: E | null) => void] {
  const [root, setRoot] = useState<E | null>(null);
  const [faults, setFaults] = useState(NO_FAULTS);
  // Counts the refusals shown, so focus moves once the fields carry them.
  const [shown, setShown] = useState(0);
  useEffect(() => {
    if (shown > 0) focusFirstRefused(root);
  }, [shown, root]);
  const fieldFaults: FieldFaults = {
    of: (field) => faults.get(field),
    edited: (field, ...stale) => {
      retireErrors(...stale);
      setFaults((current) => {
        if (!current.has(field)) return current;
        const next = new Map(current);
        next.delete(field);
        return next;
      });
    },
    show: (next) => {
      setFaults(next);
      if (next.size === 0) return false;
      setShown((count) => count + 1);
      return true;
    },
  };
  return [fieldFaults, setRoot];
}

// A refusal naming fields reads as sentences of its own, opening in capitals,
// not as the server's lower-case fragment.
function RefusedLine({ error }: Readonly<{ error: unknown }>) {
  const { locale } = useLocale();
  const sentences = [...problemFieldSentencesOf(error, locale).values()];
  return sentences.length > 0 ? (
    <ErrorLine>{sentences.join(" ")}</ErrorLine>
  ) : (
    <ErrorLine error={error} />
  );
}

/**
 * The one Save of a settings page, pinned to the foot of the view. It is drawn
 * only while some card on the page holds a draft.
 */
export function PageSaveBar() {
  const t = useT();
  const page = useSavePage();
  if (!page?.open) return null;
  // A default shown as the answer is not an edit: it asks to be kept.
  const caption = page.dirty ? t("saveBar.unsaved") : t("saveBar.offered");
  return (
    <SaveBar label={caption}>
      <ActionRow
        primary={
          <Button
            variant="primary"
            pending={page.pending}
            reason={page.invalid ? t("saveBar.invalid") : undefined}
            onClick={page.commit}
          >
            {t("saveBar.save")}
          </Button>
        }
      >
        <p className="t-caption save-bar-caption">{caption}</p>
        {/* A discard that lands while the save runs would race it. */}
        <Button variant="ghost" disabled={page.pending} onClick={page.discard}>
          {t("saveBar.discard")}
        </Button>
      </ActionRow>
      {page.errorPlaced ? (
        <ErrorLine>{t("saveBar.invalid")}</ErrorLine>
      ) : (
        <RefusedLine error={page.error} />
      )}
    </SaveBar>
  );
}
