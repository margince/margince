import { Fragment } from "react";
import { Kbd } from "./atoms";

/**
 * One cap per key of a binding. A sequence puts `then` between its caps, which
 * the caller words in the reader's language; a chord's caps are pressed together.
 * Caps are keyed by place, because a sequence may press one key twice.
 */
export function KeyCaps({
  caps,
  sequence,
  then,
}: Readonly<{ caps: readonly string[]; sequence: boolean; then: string }>) {
  return caps.map((cap, place) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: a repeated key has no other identity
    <Fragment key={place}>
      {place > 0 &&
        (sequence ? <span className="t-caption"> {then} </span> : " ")}
      <Kbd>{cap}</Kbd>
    </Fragment>
  ));
}
