// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { ExistingContactLink } from "./newcontact.existing";

const CAROL_ID = "01930000-0000-7000-8000-0000000000c7";

function link(read: RouteMap[string]) {
  return () => {
    installFetchStub({ [`GET /contacts/${CAROL_ID}`]: read });
    return (
      <StoryProviders>
        <ExistingContactLink id={CAROL_ID} />
      </StoryProviders>
    );
  };
}

const meta: Meta = {
  title: "Records/Contact create/Existing contact link",
};
export default meta;

type Story = StoryObj;

export const Named: Story = {
  render: link(() =>
    jsonResponse({ id: CAROL_ID, full_name: "Carol Wagner", version: 1 }),
  ),
};

// The read is still out, so the link names nobody yet.
export const WhileReading: Story = {
  render: link(() => new Promise<Response>(() => {})),
};

// A contact the reader may not open keeps the plain words.
export const ReadRefused: Story = {
  render: link(() =>
    jsonResponse({ title: "Not found", status: 404, code: "not_found" }, 404),
  ),
};

export const NamedDark: Story = { ...Named, globals: { theme: "dark" } };
