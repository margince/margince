// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { readStored, STORAGE_KEYS, writeStored } from "../lib/storage";

/**
 * The record's details pane: what stands AROUND the thing being read.
 *
 * It is a column of the RECORD's body, beside the work under the tab row
 * (DESIGN.md §6): one pane at 300px, drawn by `RecordView`'s aside slot, that
 * folds away to leave the work the whole width. The shell owns nothing of it
 * but the memory — whether this reader keeps it open is a statement about how
 * they want to work, not about the record they happened to be on, so it is
 * remembered across routes and reloads.
 *
 * A screen with such a pane claims it through `usePageAside`, which answers
 * whether the pane is open; the screen passes its content to `RecordView` only
 * then, so a closed pane leaves no empty column and no empty landmark behind.
 * `PageAsideToggle` is the switch, for the tab row to carry.
 */

type PageAsideState = {
  // Whether the screen on the page has a pane to show. The toggle draws only
  // then: a switch for a pane that does not exist is a control that does
  // nothing.
  filled: boolean;
  setFilled: (filled: boolean) => void;
  collapsed: boolean;
  toggle: () => void;
  focusField: string | null;
  setFocusField: (field: string | null) => void;
};

const PageAsideContext = createContext<PageAsideState | null>(null);

function readCollapsed(): boolean {
  // Open until folded: the pane holds the record's own facts, and a reader
  // who has never chosen came for the whole record.
  return readStored(STORAGE_KEYS.pageAsideCollapsed) === "1";
}

export function PageAsideProvider({
  children,
  open,
}: Readonly<{
  children: ReactNode;
  // Starts the pane open whatever is remembered — for a surface with no reader
  // whose choice there is to keep: the catalog, and a record suite reading the
  // pane's cards. The chrome passes nothing and reads the memory.
  open?: boolean;
}>) {
  const [filled, setFilled] = useState(false);
  const [focusField, setFocusField] = useState<string | null>(null);
  const [collapsed, setCollapsed] = useState(() =>
    open === undefined ? readCollapsed() : !open,
  );
  const toggle = useCallback(() => {
    setCollapsed((current) => {
      const next = !current;
      writeStored(STORAGE_KEYS.pageAsideCollapsed, next ? "1" : "0");
      return next;
    });
  }, []);
  return (
    <PageAsideContext.Provider
      value={{
        filled,
        setFilled,
        collapsed,
        toggle,
        focusField,
        setFocusField,
      }}
    >
      {children}
    </PageAsideContext.Provider>
  );
}

// A screen rendered with no shell around it — the catalog, a screen test, an
// embedded surface — has no memory to read the pane's state from. That is not
// an error to throw at a reader: the screen renders exactly as it would with
// the pane folded away, and the switch is simply absent. Throwing here would
// make mounting a screen anywhere but inside the chrome a crash.
const NO_SHELL: PageAsideState = {
  filled: false,
  setFilled: () => undefined,
  collapsed: true,
  toggle: () => undefined,
  focusField: null,
  setFocusField: () => undefined,
};

function usePageAsideState(): PageAsideState {
  return useContext(PageAsideContext) ?? NO_SHELL;
}

export function useShowDetails(field: string): (() => void) | undefined {
  const state = useContext(PageAsideContext);
  if (!state?.filled) return undefined;
  return () => {
    if (state.collapsed) state.toggle();
    state.setFocusField(field);
  };
}

export function useDetailsFieldTarget(field: string) {
  const state = useContext(PageAsideContext);
  const target = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (state?.focusField !== field || !target.current) return;
    target.current.scrollIntoView?.({ block: "center" });
    const control = target.current.querySelector<HTMLElement>(
      "input,textarea,button",
    );
    (control ?? target.current).focus();
    state.setFocusField(null);
  }, [state, field]);
  return target;
}

/**
 * Claims the details pane for the screen calling it, and says whether the
 * pane is open — the one answer a screen needs to decide whether to hand
 * `RecordView` its aside.
 *
 * Claiming it is mounting: a screen has a pane to offer for as long as it is
 * on the page, and nothing else takes the pane away from it. An overlay does
 * not — a drawer is portalled over a scrim and takes none of the page's
 * width, so folding the column beneath one would animate the record behind
 * its own backdrop and leave the pane shut once it closed.
 */
export function usePageAside(): { open: boolean } {
  const { filled, setFilled, collapsed } = usePageAsideState();
  useEffect(() => {
    setFilled(true);
    return () => setFilled(false);
  }, [setFilled]);
  return { open: filled && !collapsed };
}
