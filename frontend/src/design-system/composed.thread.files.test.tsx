// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { isFilePlaceholder } from "./messagefiles";
import { GroupedTimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";

afterEach(cleanup);

// The newest message of a folded thread is the one in view, so each case files
// its message as the newest of two.
function thread(newest: Partial<TimelineEntry>) {
  const message = (overrides: Partial<TimelineEntry>): TimelineEntry => ({
    id: "m",
    kind: "message",
    title: "Zalo",
    atIso: "2026-12-11T08:45:00Z",
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "zalo_oa" },
    counterparts: "Lan",
    direction: "inbound",
    channelProvider: "zalo_oa",
    ...overrides,
  });
  const entries = [
    message({ id: "files", atIso: "2026-12-11T08:48:00Z", ...newest }),
    message({ id: "hello", body: "Chào bạn" }),
  ];
  render(
    <LocaleProvider initial="en">
      <GroupedTimelineList
        zone={browserZone()}
        groups={[{ id: "files", kind: "thread", entries, partial: false }]}
      />
    </LocaleProvider>,
  );
}

const photo = { id: "p1", filename: "photo.jpg", content_type: "image/jpeg" };
const voice = { id: "v1", filename: "voice.aac", content_type: "audio/aac" };
const offer = {
  id: "d1",
  filename: "bao-gia.pdf",
  content_type: "application/pdf",
  byte_size: 2048,
};

describe("the files of a chat message in a thread", () => {
  it("shows a photo, plays a voice note and offers any other file", () => {
    thread({
      subject: "Hỏi giá",
      body: "[file]",
      messageFiles: [photo, voice, offer],
    });
    const picture = screen.getByRole("img", { name: "photo.jpg" });
    expect(picture.getAttribute("src")).toBe("/v1/attachments/p1");
    const player = document.querySelector("audio");
    expect(player?.getAttribute("src")).toBe("/v1/attachments/v1");
    expect(player?.getAttribute("aria-label")).toBe("voice.aac");
    const chip = screen.getByRole("link", { name: /bao-gia\.pdf/ });
    expect(chip.getAttribute("href")).toBe("/v1/attachments/d1");
    expect(screen.queryByText("[file]")).toBeNull();
  });

  it("keeps a caption beside its photo", () => {
    thread({
      title: "Hỏi giá",
      body: "Ảnh sản phẩm",
      subject: "Hỏi giá",
      messageFiles: [photo],
    });
    expect(screen.getByText("Ảnh sản phẩm")).toBeTruthy();
    expect(screen.getByRole("img", { name: "photo.jpg" })).toBeTruthy();
  });

  it("keeps the placeholder of a message whose file was not kept", () => {
    thread({ title: "Hỏi giá", subject: "Hỏi giá", body: "[image]" });
    expect(screen.getByText("[image]")).toBeTruthy();
  });

  it("draws a picture type it cannot trust as a file, not an image", () => {
    thread({
      body: "[file]",
      messageFiles: [
        { id: "s1", filename: "logo.svg", content_type: "image/svg+xml" },
      ],
    });
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.getByRole("link", { name: /logo\.svg/ })).toBeTruthy();
  });

  it("keeps a bracketed caption that is not a kind", () => {
    thread({ subject: "Hỏi giá", body: "[urgent]", messageFiles: [photo] });
    expect(screen.getAllByText("[urgent]").length).toBeGreaterThan(0);
  });

  it("shows no file of a message the reader may not read", () => {
    thread({ withheld: true, messageFiles: [photo] });
    expect(screen.queryByRole("img", { name: "photo.jpg" })).toBeNull();
  });
});

describe("the files of a chat message outside any thread", () => {
  it("shows a captured chat's screenshot on its own row", () => {
    render(
      <LocaleProvider initial="en">
        <GroupedTimelineList
          zone={browserZone()}
          groups={[
            {
              id: "shot",
              kind: "single",
              partial: false,
              entries: [
                {
                  id: "shot",
                  kind: "message",
                  title: "Chat",
                  atIso: "2026-12-11T08:45:00Z",
                  atPrecision: "instant",
                  provenance: { kind: "human", self: true },
                  body: "[image]",
                  messageFiles: [photo],
                },
              ],
            },
          ]}
        />
      </LocaleProvider>,
    );
    expect(screen.getByRole("img", { name: "photo.jpg" })).toBeTruthy();
    expect(screen.queryByText("[image]")).toBeNull();
  });
});

describe("isFilePlaceholder", () => {
  it.each([
    ["[image]", true],
    ["[voice message]", true],
    [" [file] ", true],
    ["[image] see this", false],
    ["[urgent]", false],
    ["[sticker]", true],
    ["Chào bạn", false],
    ["", false],
  ])("%j → %s", (body, want) => {
    expect(isFilePlaceholder(body)).toBe(want);
  });
});

describe("the source of a chat thread", () => {
  it("reads Via Zalo, never the provider key", () => {
    thread({ subject: "Hỏi giá", body: "Còn hàng không?" });
    expect(screen.getAllByText("Via Zalo").length).toBeGreaterThan(0);
    expect(document.body.textContent).not.toContain("zalo_oa");
  });
});
