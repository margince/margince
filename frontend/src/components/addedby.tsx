// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Popover } from "../design-system/popover";
import { useT } from "../i18n";
import {
  type AddedByRecord,
  addedByActor,
  addedByReading,
} from "../lib/addedby";
import { useMemberName } from "../lib/membernames";
import { useViewerId } from "../lib/session";

/**
 * A record's "Added by" value: who or what put it in Margince, and how. The
 * value opens an aside only when there is more to say than it does, such as
 * the import it came from or the system it was read out of.
 */
export function AddedBy({ record }: Readonly<{ record: AddedByRecord }>) {
  const t = useT();
  const viewerId = useViewerId();
  const actor = addedByActor(record, viewerId);
  const colleague =
    actor.kind === "human" && !actor.self ? actor.userId : undefined;
  const memberName = useMemberName(colleague).data ?? undefined;
  const { value, details } = addedByReading(
    record,
    { viewerId, memberName },
    t,
  );
  if (details.length === 0) {
    return <>{value}</>;
  }
  return (
    <Popover label={value}>
      {details.map((line) => (
        <p key={line} className="t-body">
          {line}
        </p>
      ))}
    </Popover>
  );
}
