// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { MoveButton, type PerformableMove } from "./movebutton";

export const DEAL = "01a05500-0000-7000-8000-0000000000b1";

type Mount = Readonly<{
  /** The activity grants the reader holds. */
  allow?: readonly ("read" | "create" | "update")[];
  /** What a task write answers; every other read answers an empty page. */
  taskAnswer?: Response;
  client?: QueryClient;
}>;

/** A deal's move button over a stubbed API; returns the URL of each write. */
export function mountMove(
  move: PerformableMove,
  { allow = ["read"], taskAnswer, client = new QueryClient() }: Mount = {},
): string[] {
  const writes: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : null;
      const url = String(request ? request.url : input);
      if (request && request.method !== "GET") writes.push(url);
      if (url.endsWith("/v1/me")) {
        return Response.json(meFixture({ allow: { activity: [...allow] } }));
      }
      if (taskAnswer && url.endsWith("/v1/tasks")) return taskAnswer;
      return Response.json({ data: [] });
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <MoveButton dealId={DEAL} move={move} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return writes;
}
