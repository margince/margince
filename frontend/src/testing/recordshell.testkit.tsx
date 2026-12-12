import type { ReactNode } from "react";
import { PageAsideProvider } from "../components/pageaside";

// A record page's details fields read the shell's provider in
// components/pageaside.tsx, so a record suite mounts the real one.
//
// The answer is the real provider rather than a stand-in — a test that supplied
// its own column would prove nothing about the one the product draws. It lives
// here rather than being written out in each record suite because six of them
// need exactly this, and a copy per suite is six places to fix when the pane
// changes shape.
//
// Named `.testkit.` rather than `.test.`: the design-system and lint gates skip
// test files, and a helper the real chrome is mounted through answers to the
// app's rules. The suffix is also what tells fe-uat this is not a component
// owing a story — it renders no surface, only the provider a record screen
// needs around it, and a story of it would picture nothing.

/**
 * A record screen with the shell's details provider around it. Wrap the `ui` a
 * suite renders, inside whatever providers that suite already carries; this
 * adds the provider and nothing else.
 */
export function RecordShell({ children }: Readonly<{ children: ReactNode }>) {
  return <PageAsideProvider>{children}</PageAsideProvider>;
}
