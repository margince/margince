/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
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
    edit: "Edit",
    editLabel: "Edit profile picture",
    upload: "Upload picture",
    remove: "Remove picture",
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
