// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { FilePreviewProvider } from "./filepreview";
import { MessageFiles } from "./messagefiles";

afterEach(cleanup);

type MessageFile = components["schemas"]["EmailAttachmentSummary"];

function show(...files: MessageFile[]) {
  render(
    <LocaleProvider initial="en">
      <MessageFiles files={files} />
    </LocaleProvider>,
  );
}

describe("a chat message's files", () => {
  it("saves a photo under its own name when it is not previewed", () => {
    show({ id: "p1", filename: "Photo 1.jpg", content_type: "image/jpeg" });
    const link = screen.getByRole("link", { name: "Photo 1.jpg" });
    expect(link.getAttribute("download")).toBe("Photo 1.jpg");
  });

  it("previews a photo by its stored type, even with no extension", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider initial="en">
        <FilePreviewProvider>
          <MessageFiles
            files={[{ id: "p4", filename: "IMG", content_type: "image/png" }]}
          />
        </FilePreviewProvider>
      </LocaleProvider>,
    );
    await user.click(screen.getByRole("link", { name: "IMG" }));
    expect(await screen.findByRole("dialog", { name: "IMG" })).toBeTruthy();
  });

  it.each([["audio/ogg"], ["application/ogg"], ["audio/mp4"]])(
    "gives a %s voice note a player",
    (type) => {
      show({ id: "v1", filename: "Voice message.ogg", content_type: type });
      expect(document.querySelector("audio")?.getAttribute("src")).toBe(
        "/v1/attachments/v1",
      );
    },
  );

  it("shows no time on a voice note until the browser reads its length", () => {
    show({ id: "v9", filename: "voice.ogg", content_type: "application/ogg" });
    const player = document.querySelector("audio");
    if (!player) throw new Error("no player");
    expect(player.classList).toContain("message-file-audio-lengthless");
    const lengthOf = (seconds: number) => {
      Object.defineProperty(player, "duration", {
        value: seconds,
        configurable: true,
      });
    };
    lengthOf(Number.POSITIVE_INFINITY);
    fireEvent.loadedMetadata(player);
    expect(player.classList).toContain("message-file-audio-lengthless");
    lengthOf(4.2);
    fireEvent.durationChange(player);
    expect(player.classList).not.toContain("message-file-audio-lengthless");
  });

  it("offers a voice note no browser can start as a file to save", () => {
    show({ id: "v2", filename: "Voice.amr", content_type: "audio/amr" });
    expect(document.querySelector("audio")).toBeNull();
    expect(screen.getByRole("link", { name: /Voice\.amr/ })).toBeTruthy();
  });

  it("falls back to the card when a photo cannot load", () => {
    show({ id: "p2", filename: "Photo 2.jpg", content_type: "image/jpeg" });
    fireEvent.error(screen.getByRole("img", { name: "Photo 2.jpg" }));
    expect(screen.queryByRole("img")).toBeNull();
    const chip = screen.getByRole("link", { name: /Photo 2\.jpg/ });
    expect(chip.getAttribute("href")).toBe("/v1/attachments/p2");
  });

  it("falls back to the card when a voice note cannot load", () => {
    show({ id: "v3", filename: "Voice.aac", content_type: "audio/aac" });
    const player = document.querySelector("audio");
    expect(player).not.toBeNull();
    if (player) fireEvent.error(player);
    expect(document.querySelector("audio")).toBeNull();
    expect(screen.getByRole("link", { name: /Voice\.aac/ })).toBeTruthy();
  });

  it("names a file kept without its bytes and links nothing", () => {
    show({
      id: "p3",
      filename: "Photo 3.jpg",
      content_type: "image/jpeg",
      bytes_withheld: true,
      withheld_reason: "private",
    });
    expect(screen.getByText("Photo 3.jpg")).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
  });
});
