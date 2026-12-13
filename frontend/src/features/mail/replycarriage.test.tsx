/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useReplyCarriage } from "./replycarriage";

afterEach(() => {
  vi.unstubAllGlobals();
});

const DIRECTORY = {
  data: [
    {
      provider: "telegram",
      label: "Telegram",
      credential_model: "workspace_bot",
      supplies_transport: true,
      attachments: {
        carries: true,
        max_files: 10,
        max_bytes_per_file: 0,
        max_total_bytes: 0,
        max_body_with_files: 0,
      },
    },
  ],
};

function carriageOf(
  isChannelReply: boolean,
  provider: string | undefined,
  enabled = true,
) {
  const fetchStub = vi.fn(
    async () =>
      new Response(JSON.stringify(DIRECTORY), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
  );
  vi.stubGlobal("fetch", fetchStub);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const hook = renderHook(
    () => useReplyCarriage(isChannelReply, provider, [], "", enabled),
    { wrapper },
  );
  const settled = () =>
    client.getQueryState(["channel-providers"])?.status === "success";
  return { hook, fetchStub, settled };
}

describe("whether a reply offers files", () => {
  it("offers files on mail without asking the channel directory", async () => {
    const { hook, fetchStub } = carriageOf(false, undefined);
    await act(async () => undefined);
    expect(hook.result.current.takesFiles).toBe(true);
    expect(fetchStub).not.toHaveBeenCalled();
  });

  it("offers none on a channel reply until the directory names its channel", async () => {
    const { hook } = carriageOf(true, "telegram");
    expect(hook.result.current.takesFiles).toBe(false);
    await waitFor(() => expect(hook.result.current.takesFiles).toBe(true));
  });

  it("offers none on a channel reply whose channel the directory does not name", async () => {
    const { hook, settled } = carriageOf(true, "whatsapp");
    await waitFor(() => expect(settled()).toBe(true));
    expect(hook.result.current.takesFiles).toBe(false);
  });

  it("reads no directory for a composer that is not open", () => {
    const { fetchStub } = carriageOf(true, "telegram", false);
    expect(fetchStub).not.toHaveBeenCalled();
  });
});
