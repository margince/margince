/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { meFixture } from "../testing/mefixture";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import { AuthProbeError, type AuthProbeKind } from "./session";
import { useCreateAndApplyTag, useRecordCarriesTags } from "./tags.queries";

const tag = { tag_id: "t-1", name: "Champion" };

// The row folds only when every read it holds says the record has no tags.
function carries(
  carried: readonly unknown[] | undefined,
  cached?: { data: unknown[]; withheld: boolean },
  session?: ReturnType<typeof meFixture>,
): boolean {
  const client = new QueryClient();
  if (cached) client.setQueryData(["record-tags", "contact", "p-1"], cached);
  if (session) client.setQueryData(["me"], session);
  const wrapper = ({ children }: Readonly<{ children: ReactNode }>) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(
    () => useRecordCarriesTags("contact", "p-1", carried),
    { wrapper },
  );
  return result.current;
}

describe("useRecordCarriesTags", () => {
  it("folds when the page and the panel both hold none", () => {
    expect(carries([], { data: [], withheld: false })).toBe(false);
    expect(carries(undefined)).toBe(false);
  });

  it("shows tags the page's own read carries before any panel read", () => {
    expect(carries([tag])).toBe(true);
  });

  it("shows tags the panel's read holds", () => {
    expect(carries([], { data: [tag], withheld: false })).toBe(true);
  });

  it("lets newer carried tags win over an older empty panel read", () => {
    expect(carries([tag], { data: [], withheld: false })).toBe(true);
  });

  it("stays shown for the record once shown, after its last tag goes", () => {
    const client = new QueryClient();
    const wrapper = ({ children }: Readonly<{ children: ReactNode }>) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result, rerender } = renderHook(
      ({ id, carried }: { id: string; carried: unknown[] }) =>
        useRecordCarriesTags("contact", id, carried),
      { wrapper, initialProps: { id: "p-1", carried: [tag] } },
    );
    rerender({ id: "p-1", carried: [] });
    expect(result.current).toBe(true);
    rerender({ id: "p-2", carried: [] });
    expect(result.current).toBe(false);
  });

  it("shows a withheld read, so the panel can say why", () => {
    expect(carries([], { data: [], withheld: true })).toBe(true);
  });

  it("shows the row to a reader denied the vocabulary, whose page read is empty", () => {
    expect(
      carries(
        undefined,
        undefined,
        meFixture({ allow: { contact: ["read"] } }),
      ),
    ).toBe(true);
  });

  it("folds for a reader who may read tags, once every read holds none", () => {
    expect(
      carries(
        undefined,
        undefined,
        meFixture({ allow: { contact: ["read"], tag: ["read"] } }),
      ),
    ).toBe(false);
  });
});

describe("useCreateAndApplyTag, when /me changes before the create answers", () => {
  const seat = (id: string) => {
    const me = meFixture({ allow: { tag: ["read", "create"] } });
    return { ...me, user: { ...me.user, id } };
  };
  const refuseProbe = (client: QueryClient, kind: AuthProbeKind) =>
    client
      .getQueryCache()
      .find({ queryKey: ["me"] })
      ?.setState({ status: "error", error: new AuthProbeError(kind, kind) });

  async function createWhile(change: (client: QueryClient) => void) {
    let answer: (response: Response) => void = () => {};
    const applied: unknown[] = [];
    const asked = vi.fn();
    installFetchStub({
      "POST /tags": () => {
        asked();
        return new Promise<Response>((resolve) => {
          answer = resolve;
        });
      },
      "POST /tags/t-new/apply": (body) => {
        applied.push(body);
        return new Response(null, { status: 204 });
      },
    });
    const client = new QueryClient();
    client.setQueryData(["me"], seat("seat-a"));
    const wrapper = ({ children }: Readonly<{ children: ReactNode }>) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const onError = vi.fn();
    const { result } = renderHook(
      () => useCreateAndApplyTag("contact", "p-1", onError),
      { wrapper },
    );
    act(() => result.current.mutate("Spring campaign"));
    await waitFor(() => expect(asked).toHaveBeenCalled());
    act(() => change(client));
    answer(jsonResponse({ id: "t-new", name: "Spring campaign" }, 201));
    await waitFor(() => expect(result.current.isPending).toBe(false));
    return { applied, onError, result };
  }

  it.each<[string, (client: QueryClient) => void]>([
    ["someone else signed in", (c) => c.setQueryData(["me"], seat("seat-b"))],
    ["the reader signed out", (c) => c.removeQueries({ queryKey: ["me"] })],
    ["the session expired", (c) => refuseProbe(c, "unauthorized")],
  ])("applies nothing and reports nothing once %s", async (_, change) => {
    const { applied, onError, result } = await createWhile(change);
    expect(result.current.isError).toBe(true);
    expect(applied).toEqual([]);
    expect(onError).not.toHaveBeenCalled();
  });

  it("still applies when /me only could not be reached", async () => {
    const { applied, result } = await createWhile((c) =>
      refuseProbe(c, "connection"),
    );
    expect(result.current.isSuccess).toBe(true);
    expect(applied).toEqual([{ entity_type: "contact", entity_id: "p-1" }]);
  });
});
