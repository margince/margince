/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { meFixture } from "../testing/mefixture";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import {
  TagNotAppliedError,
  useCreateAndApplyTag,
  useRecordCarriesTags,
} from "./tags.queries";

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

describe("useCreateAndApplyTag, asking who is signed in before the apply", () => {
  const seat = (id: string) => {
    const me = meFixture({ allow: { tag: ["read", "create"] } });
    return { ...me, user: { ...me.user, id } };
  };

  /** A create by seat-a, whose cached /me stays; `probe` is the server's answer. */
  async function createWith(probe: () => Response) {
    const applied: unknown[] = [];
    installFetchStub({
      "GET /me": probe,
      "POST /tags": () =>
        jsonResponse({ id: "t-new", name: "Spring campaign" }, 201),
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
    await waitFor(() => expect(result.current.isIdle).toBe(false));
    await waitFor(() => expect(result.current.isPending).toBe(false));
    return { applied, onError, result };
  }

  it("applies the tag while the same reader is signed in", async () => {
    const { applied } = await createWith(() => jsonResponse(seat("seat-a")));
    expect(applied).toEqual([{ entity_type: "contact", entity_id: "p-1" }]);
  });

  it.each<[string, () => Response]>([
    ["another reader is signed in", () => jsonResponse(seat("seat-b"))],
    ["no one is", () => jsonResponse({ code: "unauthorized" }, 401)],
  ])("applies nothing and reports nothing once %s", async (_, probe) => {
    const { applied, onError, result } = await createWith(probe);
    expect(result.current.isError).toBe(true);
    expect(applied).toEqual([]);
    expect(onError).not.toHaveBeenCalled();
  });

  it("applies nothing and says so when the server cannot tell who it is", async () => {
    const { applied, onError } = await createWith(() => jsonResponse({}, 502));
    expect(applied).toEqual([]);
    expect(onError.mock.calls[0]?.[0]).toBeInstanceOf(TagNotAppliedError);
  });
});
