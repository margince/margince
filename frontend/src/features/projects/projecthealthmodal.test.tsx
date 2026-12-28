/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ProjectHealthModal } from "./projecthealthmodal";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("says the note is required for an at-risk reading on Save, and sends nothing", async () => {
  const fetched = vi.fn();
  vi.stubGlobal("fetch", fetched);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ProjectHealthModal open onClose={() => {}} projectId="p1" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const user = userEvent.setup();
  await user.click(screen.getByText("At risk"));
  await user.click(
    screen.getByRole("button", {
      name: englishCopy["projectHealth.saveReading"],
    }),
  );
  expect(screen.getByText("Note is required.")).toBeTruthy();
  expect(document.activeElement).toBe(
    screen.getByRole("textbox", { name: /^Note/ }),
  );
  expect(fetched).not.toHaveBeenCalled();
});

const READING = { id: "h1", state: "at_risk", note: "Slipping" } as const;

function modal(
  client: QueryClient,
  props: Partial<Parameters<typeof ProjectHealthModal>[0]>,
) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ProjectHealthModal open onClose={() => {}} projectId="p1" {...props} />
      </LocaleProvider>
    </QueryClientProvider>
  );
}

it("keeps the note being typed when the same reading arrives as a new object", async () => {
  const client = new QueryClient();
  const { rerender } = render(modal(client, { correcting: { ...READING } }));
  const note = screen.getByRole("textbox", { name: /^Note/ });
  await userEvent.setup().type(note, " by a week");

  rerender(modal(client, { correcting: { ...READING } }));

  expect(note).toHaveProperty("value", "Slipping by a week");
});

it("leaves a new opening open when the save of an earlier one lands", async () => {
  const landed: (() => void)[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          landed.push(() => resolve(Response.json({ id: "h2" })));
        }),
    ),
  );
  const client = new QueryClient();
  const onClose = vi.fn();
  const { rerender } = render(modal(client, { onClose }));
  await userEvent.setup().click(
    screen.getByRole("button", {
      name: englishCopy["projectHealth.saveReading"],
    }),
  );
  await vi.waitFor(() => expect(landed).toHaveLength(1));

  rerender(modal(client, { onClose, open: false }));
  rerender(modal(client, { onClose, correcting: READING }));
  landed[0]?.();
  await vi.waitFor(() =>
    expect(client.getMutationCache().getAll()[0]?.state.status).toBe("success"),
  );

  expect(onClose).not.toHaveBeenCalled();
});
