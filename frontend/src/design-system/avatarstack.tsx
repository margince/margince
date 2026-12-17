// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { BADGE_MAX, formatBadgeCount } from "../format/badgecount";
import { formatNumber } from "../format/format";
import { type Locale, useLocale } from "../i18n";
import { Avatar } from "./atoms";
import "./avatarstack.css";

// AvatarStack draws a group as overlapping monograms, coverage as faces
// rather than a count. Past `max` the rest fold into a "+N" chip, and past 99
// that chip reads "99+", so any group keeps one compact shape. The remainder
// is digits and a `+`, not prose, so like a currency figure it needs no
// translated sentence.
export function AvatarStack({
  contacts,
  max = 5,
}: Readonly<{
  // `identity` is each face's own id, keying its chip as everywhere else.
  // `photo` is a seat's own picture; a contact has none.
  contacts: readonly {
    name: string;
    identity: string;
    photo?: string | null;
  }[];
  max?: number;
}>) {
  const { locale } = useLocale();
  const shown = contacts.slice(0, max);
  const rest = contacts.length - shown.length;
  return (
    <span className="avatar-stack">
      {shown.map((contact) => (
        <span className="avatar-stack-item" key={contact.identity}>
          <Avatar
            name={contact.name}
            identity={contact.identity}
            photo={contact.photo}
          />
        </span>
      ))}
      {rest > 0 && <MoreCount rest={rest} locale={locale} />}
    </span>
  );
}

// A screen reader hears the whole remainder; the drawn chip stops at "99+".
function MoreCount({
  rest,
  locale,
}: Readonly<{ rest: number; locale: Locale }>) {
  const whole = `+${formatNumber(rest, locale)}`;
  if (rest <= BADGE_MAX) {
    return <span className="avatar-stack-more">{whole}</span>;
  }
  return (
    <span className="avatar-stack-more">
      <span aria-hidden="true">{formatBadgeCount(rest, locale)}</span>
      <span className="sr-only">{whole}</span>
    </span>
  );
}
