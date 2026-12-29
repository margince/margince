/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { rulesIn } from "../testing/css";
import { Avatar } from "./atoms";
import { ImageSlot } from "./imageslot";

afterEach(cleanup);

const props = (
  over: Partial<ComponentProps<typeof ImageSlot>> = {},
): ComponentProps<typeof ImageSlot> => ({
  shape: "round",
  filled: true,
  preview: <Avatar identity="seat-1" name="Lena Hoffmann" />,
  editable: true,
  name: "Profile picture",
  emptyLabel: "Drop picture here, or choose a file",
  accept: "image/png",
  verbs: {
    edit: englishCopy["settings.imageEdit"],
    editLabel: englishCopy["account.pictureEdit"],
    upload: englishCopy["account.pictureAdd"],
    remove: englishCopy["account.pictureRemove"],
  },
  uploading: false,
  removing: false,
  onPick: vi.fn(),
  onRemove: vi.fn(),
  ...over,
});

it.each([
  { flight: "an upload", over: { uploading: true } },
  { flight: "a removal", over: { removing: true } },
])(
  "takes no second write from its open menu while $flight is out",
  async ({ over }) => {
    const user = userEvent.setup();
    const onRemove = vi.fn();
    const { rerender } = render(<ImageSlot {...props({ onRemove })} />);
    await user.click(
      screen.getByRole("button", { name: englishCopy["account.pictureEdit"] }),
    );

    rerender(<ImageSlot {...props({ onRemove, ...over })} />);

    expect(
      screen.getByRole("button", { name: englishCopy["account.pictureAdd"] }),
    ).toBeDisabled();
    const remove = screen.getByRole("button", {
      name: englishCopy["account.pictureRemove"],
    });
    expect(remove).toBeDisabled();
    await user.click(remove);
    expect(onRemove).not.toHaveBeenCalled();
  },
);

it("offers Upload alone from an empty slot", async () => {
  const user = userEvent.setup();
  render(<ImageSlot {...props({ filled: false })} />);
  await user.click(
    screen.getByRole("button", { name: englishCopy["account.pictureEdit"] }),
  );

  expect(
    screen.getByRole("button", { name: englishCopy["account.pictureAdd"] }),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["account.pictureRemove"],
    }),
  ).toBeNull();
});

it("offers Remove beside Upload from a filled slot", async () => {
  const user = userEvent.setup();
  render(<ImageSlot {...props({ filled: true })} />);
  await user.click(
    screen.getByRole("button", { name: englishCopy["account.pictureEdit"] }),
  );

  expect(
    screen.getByRole("button", { name: englishCopy["account.pictureRemove"] }),
  ).toBeVisible();
});

const upload = () =>
  screen.getByRole("button", { name: englishCopy["account.pictureAdd"] });
const edit = () =>
  screen.getByRole("button", { name: englishCopy["account.pictureEdit"] });

describe("the compact layout", () => {
  it("opens the chooser straight from its button while nothing is stored", async () => {
    const user = userEvent.setup();
    const opened = vi
      .spyOn(HTMLInputElement.prototype, "click")
      .mockImplementation(() => undefined);
    render(<ImageSlot {...props({ layout: "compact", filled: false })} />);
    await user.click(upload());

    expect(opened).toHaveBeenCalledOnce();
    expect(screen.queryByText(englishCopy["account.pictureEdit"])).toBeNull();
    opened.mockRestore();
  });

  it("keeps focus on the verb while an upload or a removal swaps it", () => {
    const { rerender } = render(
      <ImageSlot {...props({ layout: "compact", filled: false })} />,
    );
    upload().focus();
    rerender(<ImageSlot {...props({ layout: "compact", filled: true })} />);
    expect(edit()).toHaveFocus();

    rerender(<ImageSlot {...props({ layout: "compact", filled: false })} />);
    expect(upload()).toHaveFocus();
  });

  it("leaves focus alone when the picture changes while it is elsewhere", () => {
    const { rerender } = render(
      <ImageSlot {...props({ layout: "compact", filled: false })} />,
    );
    rerender(<ImageSlot {...props({ layout: "compact", filled: true })} />);
    expect(document.body).toHaveFocus();
  });

  it.each([
    { state: "empty", filled: false, verb: upload },
    { state: "filled", filled: true, verb: edit },
  ])("ties a refusal to the verb of an $state slot", ({ filled, verb }) => {
    const refusal = "Picture not uploaded. Use a file up to 5 MB.";
    render(
      <ImageSlot {...props({ layout: "compact", filled, refusal })}>
        <p>Lena Hoffmann</p>
      </ImageSlot>,
    );
    expect(verb()).toHaveAccessibleDescription(refusal);
  });

  it("is a group with the slot's name around what stands beside it", () => {
    render(
      <ImageSlot {...props({ layout: "compact" })}>
        <p>Lena Hoffmann</p>
      </ImageSlot>,
    );
    expect(
      screen.getByRole("group", { name: "Profile picture" }),
    ).toHaveTextContent("Lena Hoffmann");
  });
});

it.each([{ layout: "hero" as const }, { layout: "compact" as const }])(
  "keeps the file input of a $layout slot out of the accessibility tree",
  ({ layout }) => {
    const { container } = render(<ImageSlot {...props({ layout })} />);
    const input = container.querySelector("input[type=file]");
    expect(input?.closest("[aria-hidden=true]")).not.toBeNull();
    expect(input).toHaveAttribute("tabindex", "-1");
  },
);

it.each([
  { slot: "a hero", over: { layout: "hero" as const }, verb: edit },
  {
    slot: "an empty compact slot",
    over: { layout: "compact" as const, filled: false },
    verb: upload,
  },
  {
    slot: "a filled compact slot",
    over: { layout: "compact" as const },
    verb: edit,
  },
])("reads the caller's own sentence on the verb of $slot", ({ over, verb }) => {
  render(
    <>
      <ImageSlot {...props({ ...over, describedBy: "format" })} />
      <p id="format">SVG or PNG under 5 MB.</p>
    </>,
  );
  expect(verb()).toHaveAccessibleDescription("SVG or PNG under 5 MB.");
});

it("reads the caller's sentence on each row of the menu, before a refusal", async () => {
  const user = userEvent.setup();
  render(
    <>
      <ImageSlot {...props({ describedBy: "format", refusalId: "refusal" })} />
      <p id="format">SVG or PNG under 5 MB.</p>
      <p id="refusal">File not uploaded.</p>
    </>,
  );
  await user.click(edit());
  for (const row of ["account.pictureAdd", "account.pictureRemove"] as const) {
    expect(
      screen.getByRole("button", { name: englishCopy[row] }),
    ).toHaveAccessibleDescription("SVG or PNG under 5 MB. File not uploaded.");
  }
});

it("opens the menu from the start edge at the width its sheet stacks the verb at", () => {
  const asked = new Set<string>();
  vi.stubGlobal("matchMedia", (media: string) => {
    asked.add(`@media ${media}`);
    return {
      matches: false,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    };
  });
  render(<ImageSlot {...props({ layout: "compact" })} />);
  vi.unstubAllGlobals();

  const [stack] = rulesIn(
    readFileSync(join(import.meta.dirname, "imageslot.css"), "utf8"),
  ).filter((rule) => rule.selector === ".image-slot-verb");
  expect(stack?.conditions).toHaveLength(1);
  expect([...asked]).toContain(stack?.conditions[0]);
});
