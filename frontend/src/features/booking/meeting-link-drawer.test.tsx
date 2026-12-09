/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import {
  bookingConnection,
  bookingHours,
  bookingProfile,
} from "../../testing/book.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { linkChanges, MeetingLinkDrawer, videoOf } from "./meeting-link-drawer";

type Profile = components["schemas"]["SchedulingProfile"];

// The fixture is a legacy profile: video_call never written, and a typed
// location kept beside the generated video link.
const legacy: Profile = bookingProfile;

function mount(profile: Profile, overrides: RouteMap = {}) {
  const writes: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create"] }),
    "GET /connectors": () => jsonResponse({ data: [bookingConnection] }),
    "GET /me/working-hours": () => jsonResponse(bookingHours),
    "GET /scheduling/profile": () => jsonResponse(profile),
    "PUT /scheduling/profile": (body) => {
      writes.push(body);
      return jsonResponse({ ...profile, ...(body as Partial<Profile>) });
    },
    ...overrides,
  });
  const onClose = vi.fn();
  render(
    <StoryProviders>
      <MeetingLinkDrawer
        open
        onClose={onClose}
        profile={profile}
        onChangeHours={vi.fn()}
      />
    </StoryProviders>,
  );
  return { writes, onClose };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("maps each video tile onto the video_call and location pair the profile keeps", () => {
  const draft = {
    title: legacy.title,
    length: "30" as const,
    minutes: "30",
    location: "",
  };
  const app = { ...legacy, video_call: true, location: "" };
  expect(
    linkChanges(app, { ...draft, video: "own", location: " Room 4 " }),
  ).toEqual({ video_call: false, location: "Room 4" });
  expect(linkChanges(app, { ...draft, video: "none" })).toEqual({
    video_call: false,
    location: "",
  });
  const own = { ...legacy, video_call: false, location: "Room 4" };
  expect(linkChanges(own, { ...draft, video: "app" })).toEqual({
    video_call: true,
    location: "",
  });
  expect(videoOf({ video_call: false, location: "  " })).toBe("none");
});

it("clears a legacy address when the video app is saved, and leaves it out of a title-only edit's video pair", () => {
  const draft = {
    title: "Intro call",
    length: "30" as const,
    minutes: "30",
    video: videoOf(legacy),
    location: legacy.location,
  };
  expect(linkChanges(legacy, draft)).toEqual({
    title: "Intro call",
    use_default_title: false,
    video_call: true,
    location: "",
  });
  const app = { ...legacy, video_call: true, location: "" };
  expect(linkChanges(app, { ...draft, location: "" })).toEqual({
    title: "Intro call",
    use_default_title: false,
  });
});

it("opens a legacy profile on the calendar's video app without showing the address it kept", async () => {
  mount(legacy);
  const meet = await screen.findByRole("radio", { name: /Google Meet/ });
  expect(meet).toHaveProperty("checked", true);
  expect(
    screen.getByRole("radio", { name: /Your own link or address/ }),
  ).toHaveProperty("checked", false);
  expect(screen.queryByText(/Saved address/)).toBeNull();
});

it("offers Teams only to a host whose bookings go to a Microsoft calendar", async () => {
  mount(legacy);
  const teams = await screen.findByRole("radio", { name: /Microsoft Teams/ });
  expect(teams).toHaveProperty("disabled", true);
  expect(screen.getByText(/Needs a Microsoft 365 calendar/)).toBeTruthy();
  expect(
    screen.getByRole("link", {
      name: englishCopy["scheduling.connectMicrosoft"],
    }),
  ).toBeTruthy();
  expect(screen.getByRole("radio", { name: /Google Meet/ })).toHaveProperty(
    "disabled",
    false,
  );
});

it("saves the host's own address over the latest profile", async () => {
  const user = userEvent.setup();
  const app = { ...legacy, video_call: true, location: "" };
  const { writes, onClose } = mount(app);
  await user.click(
    await screen.findByRole("radio", { name: /Your own link or address/ }),
  );
  const save = screen.getByRole("button", { name: "Save link" });
  await user.click(save);
  expect(writes).toHaveLength(0);
  expect(
    screen.getByText(englishCopy["scheduling.locationRequired"]),
  ).toBeTruthy();
  await user.type(
    screen.getByRole("textbox", {
      name: englishCopy["scheduling.locationLabel"],
    }),
    "https://zoom.example/ada",
  );
  await user.click(save);
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({
    video_call: false,
    location: "https://zoom.example/ada",
    title: app.title,
    slug: app.slug,
  });
  await waitFor(() => expect(onClose).toHaveBeenCalled());
});

it("takes any other length from 15 minutes to 8 hours and nothing outside it", async () => {
  const user = userEvent.setup();
  const { writes } = mount(legacy);
  const length = await screen.findByRole("combobox", { name: "Length" });
  expect(length.textContent).toBe("30 min");
  await pickOption(user, length, "Other");
  const minutes = screen.getByRole("spinbutton", {
    name: englishCopy["scheduling.lengthMinutes"],
  });
  const save = screen.getByRole("button", { name: "Save link" });
  for (const outside of ["10", "481"]) {
    await user.clear(minutes);
    await user.type(minutes, outside);
    await user.click(save);
    expect(writes).toHaveLength(0);
    expect(
      screen.getByText(englishCopy["scheduling.lengthInvalid"]),
    ).toBeTruthy();
  }
  await user.clear(minutes);
  await user.type(minutes, "120");
  await user.click(save);
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({ duration_minutes: 120 });
  expect(writes[0]).toMatchObject({ location: "", video_call: true });
});

it("offers the presets and Other as one list under Length", async () => {
  const user = userEvent.setup();
  mount(legacy);
  const length = await screen.findByRole("combobox", { name: "Length" });
  await user.click(length);
  const list = await screen.findByRole("listbox");
  expect(within(list).getAllByRole("option")).toHaveLength(6);
  expect(length.getAttribute("aria-expanded")).toBe("true");
});

it("replaces the address only after the confirmation", async () => {
  const user = userEvent.setup();
  const { writes } = mount(legacy);
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["scheduling.replaceAddress"],
    }),
  );
  expect(writes).toHaveLength(0);
  const confirm = screen.getByRole("dialog", {
    name: englishCopy["scheduling.replaceConfirmTitle"],
  });
  await user.click(
    within(confirm).getByRole("button", {
      name: englishCopy["scheduling.replaceAddress"],
    }),
  );
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({ replace_link: true, slug: legacy.slug });
});

it("saves a removal from the existing additional meeting lengths", async () => {
  const user = userEvent.setup();
  const { writes, onClose } = mount({
    ...legacy,
    video_call: true,
    location: "",
    offered_lengths: [15, 30, 45, 60, 90],
  });
  const offered = await screen.findByRole("textbox", {
    name: englishCopy["scheduling.offeredLengths"],
  });
  await user.clear(offered);
  await user.type(offered, "15, 45, 60, 90");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({ offered_lengths: [15, 45, 60, 90] });
  await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
});

it("saves the visible additional lengths even when no change event reached React", async () => {
  const user = userEvent.setup();
  const { writes, onClose } = mount({
    ...legacy,
    video_call: true,
    location: "",
    offered_lengths: [15, 30, 45, 60, 90],
  });
  const offered = await screen.findByRole<HTMLInputElement>("textbox", {
    name: englishCopy["scheduling.offeredLengths"],
  });
  offered.value = "15, 45, 60, 90";
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({ offered_lengths: [15, 45, 60, 90] });
  expect(onClose).toHaveBeenCalledTimes(1);
});

it.each([
  "10",
  "481",
  "30, 30",
  "no",
  "15.5",
  Array.from({ length: 17 }, (_, i) => String(i + 15)).join(","),
])(
  "refuses visible invalid lengths %s and accepts a corrected edit",
  async (value) => {
    const user = userEvent.setup();
    const { writes, onClose } = mount({
      ...legacy,
      video_call: true,
      location: "",
      offered_lengths: [15, 30],
    });
    const offered = await screen.findByRole<HTMLInputElement>("textbox", {
      name: englishCopy["scheduling.offeredLengths"],
    });
    offered.value = value;
    await user.click(screen.getByRole("button", { name: "Save link" }));
    expect(writes).toHaveLength(0);
    expect(onClose).not.toHaveBeenCalled();
    expect(offered.getAttribute("aria-invalid")).toBe("true");
    expect(offered.value).toBe(value);
    offered.value = "15, 45";
    await user.click(screen.getByRole("button", { name: "Save link" }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toMatchObject({ offered_lengths: [15, 45] });
  },
);

it("clears every additional length when the visible field is empty", async () => {
  const user = userEvent.setup();
  const { writes } = mount({
    ...legacy,
    video_call: true,
    location: "",
    offered_lengths: [15, 45],
  });
  const offered = await screen.findByRole<HTMLInputElement>("textbox", {
    name: englishCopy["scheduling.offeredLengths"],
  });
  offered.value = "";
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({ offered_lengths: [] });
});

it("keeps live validation when additional lengths are typed", async () => {
  const user = userEvent.setup();
  mount({ ...legacy, video_call: true, location: "" });
  const offered = await screen.findByRole("textbox", {
    name: englishCopy["scheduling.offeredLengths"],
  });
  await user.type(offered, "10");
  expect(offered.getAttribute("aria-invalid")).toBe("true");
  await user.type(offered, "0");
  expect(offered.getAttribute("aria-invalid")).toBeNull();
  await user.type(offered, "0");
  expect(offered.getAttribute("aria-invalid")).toBe("true");
});

it("saves the visible title, custom minutes and location with the lengths", async () => {
  const user = userEvent.setup();
  const { writes } = mount({
    ...legacy,
    video_call: false,
    location: "Room 1",
    duration_minutes: 75,
  });
  const title = await screen.findByRole<HTMLInputElement>("textbox", {
    name: englishCopy["scheduling.meetingName"],
  });
  title.value = "Discovery";
  screen.getByRole<HTMLInputElement>("spinbutton", {
    name: englishCopy["scheduling.lengthMinutes"],
  }).value = "120";
  screen.getByRole<HTMLInputElement>("textbox", {
    name: englishCopy["scheduling.locationLabel"],
  }).value = "Room 2";
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toMatchObject({
    title: "Discovery",
    duration_minutes: 120,
    location: "Room 2",
    video_call: false,
  });
});

it.each([
  ["Meeting name", "textbox", "", "Discovery", { title: "Discovery" }],
  ["Length in minutes", "spinbutton", "10", "120", { duration_minutes: 120 }],
  ["Link or address", "textbox", " ", "Room 2", { location: "Room 2" }],
] as const)(
  "saves the visible correction of %s after a refused save",
  async (name, role, invalid, corrected, saved) => {
    const user = userEvent.setup();
    const { writes } = mount({
      ...legacy,
      video_call: false,
      location: "Room 1",
      duration_minutes: 75,
    });
    const field = await screen.findByRole<HTMLInputElement>(role, { name });
    field.value = invalid;
    await user.click(screen.getByRole("button", { name: "Save link" }));
    expect(writes).toHaveLength(0);
    field.value = corrected;
    await user.click(screen.getByRole("button", { name: "Save link" }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toMatchObject(saved);
  },
);

it("keeps corrected values and clears the old length error when the server refuses the save", async () => {
  const user = userEvent.setup();
  const request = vi.fn(() =>
    jsonResponse(
      {
        status: 422,
        code: "validation_error",
        title: "Invalid booking profile",
      },
      422,
    ),
  );
  const { onClose } = mount(
    { ...legacy, video_call: true, location: "" },
    { "PUT /scheduling/profile": request },
  );
  const offered = await screen.findByRole<HTMLInputElement>("textbox", {
    name: englishCopy["scheduling.offeredLengths"],
  });
  offered.value = "10";
  await user.click(screen.getByRole("button", { name: "Save link" }));
  expect(offered.getAttribute("aria-invalid")).toBe("true");
  offered.value = "15, 45";
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
  expect(await screen.findByText("Invalid booking profile")).toBeTruthy();
  expect(onClose).not.toHaveBeenCalled();
  expect(offered.value).toBe("15, 45");
  expect(offered.getAttribute("aria-invalid")).toBeNull();
});

// Records the alias and profile writes in the order they reach the server.
function mountWithAlias(profile: Profile, aliasReply?: RouteMap[string]) {
  const calls: string[] = [];
  const aliases: unknown[] = [];
  const profiles: unknown[] = [];
  const mounted = mount(profile, {
    "PUT /scheduling/profile": (body) => {
      calls.push("profile");
      profiles.push(body);
      return jsonResponse({ ...profile, ...(body as Partial<Profile>) });
    },
    "PUT /scheduling/profile/alias":
      aliasReply ??
      ((body) => {
        calls.push("alias");
        aliases.push(body);
        const alias = (body as { alias: string }).alias;
        return jsonResponse({ ...profile, alias: alias || undefined });
      }),
  });
  return { ...mounted, calls, aliases, profiles };
}

// A profile with nothing left to tidy, so Save link sends only what changed.
const settled: Profile = { ...legacy, video_call: true, location: "" };

const aliasField = () =>
  screen.getByRole("textbox", { name: englishCopy["scheduling.alias.label"] });

it("saves a typed short address with Save link, the drawer's one save", async () => {
  const user = userEvent.setup();
  const { aliases, calls, onClose } = mountWithAlias(settled);
  expect(screen.queryByRole("button", { name: "Save address" })).toBeNull();
  await user.type(aliasField(), " Demo-Sales ");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(aliases).toEqual([{ alias: "demo-sales" }]);
  expect(calls).toEqual(["alias"]);
});

it("saves the short address before the other changes, and closes after both", async () => {
  const user = userEvent.setup();
  const { calls, profiles, onClose } = mountWithAlias(settled);
  await user.type(aliasField(), "demo-sales");
  const title = screen.getByRole("textbox", {
    name: englishCopy["scheduling.meetingName"],
  });
  await user.clear(title);
  await user.type(title, "Intro call");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(calls).toEqual(["alias", "profile"]);
  expect(profiles[0]).toMatchObject({ title: "Intro call" });
});

it("keeps the drawer open and saves nothing else when the short address is refused", async () => {
  const user = userEvent.setup();
  const { calls, onClose } = mountWithAlias(settled, () =>
    jsonResponse(
      {
        status: 422,
        title: "Validation failed",
        code: "validation_error",
        details: {
          errors: [{ field: "alias", code: "taken", message: "taken" }],
        },
      },
      422,
    ),
  );
  await user.type(aliasField(), "sales");
  const title = screen.getByRole("textbox", {
    name: englishCopy["scheduling.meetingName"],
  });
  await user.type(title, " 2");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  expect(
    await screen.findByText(englishCopy["scheduling.alias.error.taken"]),
  ).toBeTruthy();
  expect(calls).toEqual([]);
  expect(onClose).not.toHaveBeenCalled();
  expect(aliasField()).toHaveProperty("value", "sales");
});

it("asks before Save link changes a short address, and Cancel keeps the old one", async () => {
  const user = userEvent.setup();
  const { aliases, onClose } = mountWithAlias({ ...settled, alias: "ada" });
  await user.clear(aliasField());
  await user.type(aliasField(), "ada-lovelace");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  const dialog = await screen.findByRole("dialog", {
    name: englishCopy["scheduling.alias.changeTitle"],
  });
  await user.click(
    within(dialog).getByRole("button", { name: englishCopy["create.cancel"] }),
  );
  expect(aliases).toEqual([]);
  expect(onClose).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Save link" }));
  const again = await screen.findByRole("dialog", {
    name: englishCopy["scheduling.alias.changeTitle"],
  });
  await user.click(
    within(again).getByRole("button", {
      name: englishCopy["scheduling.alias.confirmChange"],
    }),
  );
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(aliases).toEqual([{ alias: "ada-lovelace" }]);
});

it("removes a short address when the field is emptied, after asking", async () => {
  const user = userEvent.setup();
  const { aliases, onClose } = mountWithAlias({ ...settled, alias: "ada" });
  await user.clear(aliasField());
  await user.click(screen.getByRole("button", { name: "Save link" }));
  const dialog = await screen.findByRole("dialog", {
    name: englishCopy["scheduling.alias.clearTitle"],
  });
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["scheduling.alias.clear"],
    }),
  );
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(aliases).toEqual([{ alias: "" }]);
});

it("leaves an untouched short address alone when the saved one changed under the drawer", async () => {
  const user = userEvent.setup();
  const calls: string[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create"] }),
    "GET /connectors": () => jsonResponse({ data: [bookingConnection] }),
    "GET /me/working-hours": () => jsonResponse(bookingHours),
    "PUT /scheduling/profile": () => {
      calls.push("profile");
      return jsonResponse(settled);
    },
    "PUT /scheduling/profile/alias": () => {
      calls.push("alias");
      return jsonResponse(settled);
    },
  });
  const onClose = vi.fn();
  const drawer = (profile: Profile) => (
    <StoryProviders>
      <MeetingLinkDrawer
        open
        onClose={onClose}
        profile={profile}
        onChangeHours={vi.fn()}
      />
    </StoryProviders>
  );
  const { rerender } = render(drawer({ ...settled, alias: "ada" }));
  // Replace address retires the short address; the page hands in the new profile.
  rerender(drawer({ ...settled, alias: undefined }));
  expect(aliasField()).toHaveProperty("value", "");
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(calls).toEqual([]);
});

it("saves the other changes even when the drawer closes while the short address is saving", async () => {
  const user = userEvent.setup();
  let answer: (response: Response) => void = () => {};
  const reply = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  const asked = vi.fn(() => reply);
  const { calls, profiles } = mountWithAlias(settled, asked);
  await user.type(aliasField(), "demo-sales");
  await user.type(
    screen.getByRole("textbox", {
      name: englishCopy["scheduling.meetingName"],
    }),
    " 2",
  );
  await user.click(screen.getByRole("button", { name: "Save link" }));
  await waitFor(() => expect(asked).toHaveBeenCalled());
  cleanup();
  answer(jsonResponse({ ...settled, alias: "demo-sales" }));
  await waitFor(() => expect(calls).toEqual(["profile"]));
  expect(profiles[0]).toMatchObject({ title: `${settled.title} 2` });
});
