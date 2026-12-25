/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Transport } from "../../lib/contacttransports";
import { useAnswerTarget, useTransportDial } from "./composetarget";

const MAIL: Transport = { id: "email", label: "Email" };
const CHAT: Transport = { id: "chat", label: "Chat", anchorId: "a-chat" };

describe("the message a composer answers", () => {
  it("follows the opener again on the opening after a pick", () => {
    const { result, rerender } = renderHook(
      ({ open }: { open: boolean }) =>
        useAnswerTarget({
          open,
          channelAnchorId: undefined,
          activityId: "a-opener",
        }),
      { initialProps: { open: true } },
    );
    act(() => result.current.choose("a-picked"));
    expect(result.current.answering).toBe("a-picked");

    rerender({ open: false });
    rerender({ open: true });

    expect(result.current.answering).toBe("a-opener");
  });
});

describe("the transport a composer opened on", () => {
  const openWith = (transports: readonly Transport[], open = true) =>
    renderHook(
      (props: { transports: readonly Transport[]; open: boolean }) =>
        useTransportDial(props),
      { initialProps: { transports, open } },
    );

  it("shapes the drawer once the transports arrive, and not again", () => {
    const { result, rerender } = openWith([]);
    expect(result.current.asDrawer).toBe(true);

    rerender({ transports: [CHAT], open: true });
    expect(result.current.asDrawer).toBe(false);

    rerender({ transports: [MAIL, CHAT], open: true });
    act(() => result.current.turn("email"));
    expect(result.current.transport?.id).toBe("email");
    expect(result.current.asDrawer).toBe(false);
  });

  it("follows the record's lead while the composer is shut", () => {
    const { result, rerender } = openWith([CHAT], false);

    rerender({ transports: [MAIL, CHAT], open: false });
    rerender({ transports: [MAIL, CHAT], open: true });

    expect(result.current.transport?.id).toBe("email");
    expect(result.current.asDrawer).toBe(true);
  });
});
