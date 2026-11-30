/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { MessageSquare } from "lucide-react";
import { afterEach, describe, expect, it } from "vitest";
import { StoryProviders } from "../testing/story-utils";
import { RecordCard } from "./recordcard";

afterEach(cleanup);

describe("RecordCard", () => {
  it("tells a reader that an activity opens a dialog, not a page", () => {
    render(
      <StoryProviders>
        <RecordCard
          kind="activity"
          icon={MessageSquare}
          name="Follow up with the new lead"
          identity="a-1"
          onOpen={() => undefined}
          position="“Ask about the second site”"
        />
      </StoryProviders>,
    );

    const open = screen.getByRole("button", {
      name: /Follow up with the new lead/,
    });
    expect(open.getAttribute("aria-haspopup")).toBe("dialog");
  });
});
