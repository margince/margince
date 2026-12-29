/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { SettingList } from "../../design-system/settingrow";
import { en as englishCopy } from "../../i18n/en";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { NameSettingRows, useAccountNames } from "./settings-names";

function Rows() {
  const names = useAccountNames();
  return (
    <SettingList bleed="settings">
      <NameSettingRows names={names} />
    </SettingList>
  );
}

function mount(answer: () => Response, displayName?: string) {
  const sent: unknown[] = [];
  const me = meFixture({});
  if (displayName !== undefined) me.user.display_name = displayName;
  installFetchStub({
    "GET /me": () => jsonResponse(me),
    "PUT /me/greeting-name": (body) => {
      sent.push(body);
      return answer();
    },
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <Rows />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
  return sent;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("offers no save until a name moves", async () => {
  mount(() => jsonResponse({ greeting_name: "Ada" }));
  await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

it("keeps an unchanged earlier long name while saving the greeting", async () => {
  const user = userEvent.setup();
  const name = "界".repeat(TEXT_LIMITS.label + 1);
  const sent = mount(() => jsonResponse({ greeting_name: "Ada" }), name);
  const greeting = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", {
        name: englishCopy["settings.displayName"],
      }),
    ).toHaveValue(name),
  );
  await user.type(greeting, "Ada");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(sent).toEqual([{ greeting_name: "Ada" }]));
});

it("refuses a newly typed name beyond the shared label bound", async () => {
  mount(() => jsonResponse({}));
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  fireEvent.change(display, {
    target: { value: "界".repeat(TEXT_LIMITS.label + 1) },
  });
  expect(screen.getByRole("button", { name: "Save" })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
});

it("writes the greeting name from the page's save bar", async () => {
  const user = userEvent.setup();
  const sent = mount(() => jsonResponse({ greeting_name: "Ada" }));
  await user.type(
    await screen.findByRole("textbox", {
      name: englishCopy["settings.greetingName"],
    }),
    "Ada",
  );
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(sent).toEqual([{ greeting_name: "Ada" }]));
});

it("says a refused save on the bar and under the refused field, and keeps what was typed", async () => {
  const user = userEvent.setup();
  mount(
    () =>
      new Response(
        JSON.stringify({ status: 503, code: "service_unavailable" }),
        {
          status: 503,
          headers: { "content-type": "application/problem+json" },
        },
      ),
  );
  const field = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await user.type(field, "Ada");
  await user.click(screen.getByRole("button", { name: "Save" }));
  const alerts = await screen.findAllByRole("alert");
  expect(field).toHaveValue("Ada");
  // The bar carries the summary; the refused field carries the same sentence by
  // its own id, so a screen reader hears which field was refused.
  const named = (field.getAttribute("aria-describedby") ?? "").split(" ");
  expect(alerts.some((alert) => named.includes(alert.id))).toBe(true);
  const other = screen.getByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  expect(other.getAttribute("aria-describedby") ?? "").not.toContain(
    alerts.find((alert) => named.includes(alert.id))?.id ?? "none",
  );
});

it("does not save on the Enter that ends an IME composition", async () => {
  const user = userEvent.setup();
  const sent = mount(() => jsonResponse({ greeting_name: "Việt" }));
  const field = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await user.type(field, "Việt");
  fireEvent.keyDown(field, { key: "Enter", isComposing: true });
  fireEvent.keyDown(field, { key: "Enter", keyCode: 229 });
  expect(sent).toHaveLength(0);
  fireEvent.keyDown(field, { key: "Enter" });
  await waitFor(() => expect(sent).toHaveLength(1));
});
