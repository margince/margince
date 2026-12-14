// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";

/**
 * The record's details pane always stands open. The shell holds one thing for
 * it: a field named to take focus, which that field takes when it draws.
 */

type PageAsideState = {
  focusField: string | null;
  setFocusField: (field: string | null) => void;
};

const PageAsideContext = createContext<PageAsideState | null>(null);

export function PageAsideProvider({
  children,
}: Readonly<{ children: ReactNode }>) {
  const [focusField, setFocusField] = useState<string | null>(null);
  return (
    <PageAsideContext.Provider value={{ focusField, setFocusField }}>
      {children}
    </PageAsideContext.Provider>
  );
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
