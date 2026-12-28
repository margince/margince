/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithQueryClient } from "../testing/queryrender";
import { AccountAttention, useAccountAttention } from "./accountattention";

afterEach(cleanup);

function Row({
  name,
  attention,
  check,
}: Readonly<{
  name: string;
  attention: boolean;
  check?: () => Promise<void>;
}>) {
  const id = useAccountAttention(name, attention, check);
  return (
    <div id={id} tabIndex={-1}>
      {name}
    </div>
  );
}

it("links the accounts needing attention and checks all eligible rows once", async () => {
  const first = vi.fn().mockResolvedValue(undefined);
  const other = vi.fn().mockResolvedValue(undefined);
  const user = userEvent.setup();
  renderWithQueryClient(
    <AccountAttention>
      <Row name="North" attention check={first} />
      <Row name="South" attention />
      <Row name="East" attention={false} check={other} />
    </AccountAttention>,
  );
  expect(await screen.findByText("2 accounts need attention")).toBeVisible();
  expect(screen.queryByRole("button", { name: "East" })).toBeNull();
  await user.click(screen.getByRole("button", { name: "North" }));
  expect(screen.getByText("North", { selector: "div" })).toHaveFocus();
  await user.click(screen.getByRole("button", { name: "Check all" }));
  await waitFor(() => expect(first).toHaveBeenCalledTimes(1));
  expect(other).toHaveBeenCalledTimes(1);
});
it("stays hidden when every account is healthy", () => {
  renderWithQueryClient(
    <AccountAttention>
      <Row name="North" attention={false} />
    </AccountAttention>,
  );
  expect(screen.queryByText(/needs attention/)).toBeNull();
});
