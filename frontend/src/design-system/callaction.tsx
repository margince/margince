// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Phone } from "lucide-react";
import type { MouseEvent, ReactNode } from "react";
import {
  groupedPhone,
  type MessengerUris,
  messengerUris,
  telUri,
} from "../format/contacturi";
import { useT } from "../i18n";
import { MESSENGER_NAME, useCallMessengers } from "../lib/callmessengers";
import { type CallRecord, useCallStart } from "../lib/callstart";
import { opensElsewhere } from "../lib/linkclick";
import { AppLink } from "./applink";
import { useActionGlyph } from "./button";
import "./callaction.css";
import { IconAction } from "./iconaction";
import { ProviderMark } from "./provider-mark";
import { useQuietVerbs } from "./verbvolume";

type CallActionProps = { record: CallRecord } & (
  | {
      appearance: "value";
      number: string;
      /** Defaults to the number spaced for reading; the `tel:` keeps its digits. */
      children?: ReactNode;
      className?: string;
      /** What a refused number wears instead of the link's class. */
      textClassName?: string;
      /** `false` draws the number alone, for a list cell with no room for the
       *  chat marks. The record page keeps them. */
      chats?: boolean;
    }
  | {
      appearance: "button";
      number: string | undefined;
      label: string;
      /** The card's one filled verb, where calling is the work. */
      filled?: boolean;
      /** A line in a menu: its glyph follows the menu's `glyphs`. */
      bare?: boolean;
    }
  | {
      appearance: "icon";
      number: string | undefined;
      label: string;
      /** Why there is nothing to dial, for a missing or refused number. */
      reason: string;
      word?: string;
      /** The id of a sentence on the page that refuses the call, number or not. */
      reasonId?: string;
    }
);

/** The one control that dials a number: the number itself (`value`), a labelled
 *  verb (`button`) or the square glyph (`icon`), each `tel:` from `telUri`.
 *  `value` adds a chat link per messenger the installation turns on. */
export function CallAction(props: Readonly<CallActionProps>) {
  const start = useCallStart();
  const rowGlyph = useActionGlyph("call");
  // Never `preventDefault`: the operating system still places the call. Safari
  // leaves a pressed link unfocused, and the log form hands focus back to it.
  const onClick = start
    ? (event: MouseEvent<HTMLAnchorElement>) => {
        if (opensElsewhere(event)) return;
        event.currentTarget.focus({ preventScroll: true });
        start(props.record);
      }
    : undefined;
  // No `target="_blank"`: the operating system takes a `tel:`, and a blank
  // target leaves an empty tab behind in some browsers.
  const href = props.number === undefined ? null : telUri(props.number);
  if (props.appearance === "value") {
    return numberValue(props, href, onClick);
  }
  if (props.appearance === "button") {
    return (
      href &&
      callVerb(
        href,
        props.label,
        props.filled,
        onClick,
        props.bare ? rowGlyph : <Phone aria-hidden="true" />,
      )
    );
  }
  const icon = <Phone aria-hidden="true" />;
  if (props.reasonId !== undefined || !href) {
    return (
      <IconAction
        label={props.label}
        word={props.word}
        icon={icon}
        reason={props.reasonId === undefined ? props.reason : undefined}
        reasonId={props.reasonId}
      />
    );
  }
  return (
    <IconAction
      label={props.label}
      word={props.word}
      icon={icon}
      href={href}
      onClick={onClick}
    />
  );
}

type ValueProps = Extract<CallActionProps, { appearance: "value" }>;

function numberValue(
  props: Readonly<ValueProps>,
  href: string | null,
  onClick: ((event: MouseEvent<HTMLAnchorElement>) => void) | undefined,
) {
  const body = props.children ?? groupedPhone(props.number);
  if (!href) {
    return <span className={props.textClassName}>{body}</span>;
  }
  const dial = (
    <a
      className={`${props.className ?? "link-button"} callaction-number`}
      href={href}
      onClick={onClick}
    >
      {body}
    </a>
  );
  return props.chats === false ? dial : withChats(props.number, dial);
}

function callVerb(
  href: string,
  label: string,
  filled: boolean | undefined,
  onClick: ((event: MouseEvent<HTMLAnchorElement>) => void) | undefined,
  glyph: ReactNode,
) {
  return linkVerb(href, glyph, label, onClick, filled);
}

// A labelled verb that goes somewhere: `Button`'s look on an anchor, which
// `Button` cannot render.
export function linkVerb(
  href: string,
  glyph: ReactNode,
  label: string,
  onClick?: (event: MouseEvent<HTMLAnchorElement>) => void,
  filled = false,
) {
  return (
    <VerbLink href={href} filled={filled} onClick={onClick}>
      {glyph}
      {label}
    </VerbLink>
  );
}

// Its own component, so a quiet region takes the fill as it does a Button's.
function VerbLink({
  href,
  filled,
  onClick,
  children,
}: Readonly<{
  href: string;
  filled: boolean;
  onClick?: (event: MouseEvent<HTMLAnchorElement>) => void;
  children: ReactNode;
}>) {
  const quiet = useQuietVerbs();
  return (
    <AppLink
      className={filled && !quiet ? "btn btn-primary" : "btn btn-ghost"}
      href={href}
      onClick={onClick}
    >
      {children}
    </AppLink>
  );
}

function withChats(number: string, dial: ReactNode) {
  const chats = messengerUris(number);
  return chats ? <WithMessengers dial={dial} chats={chats} /> : dial;
}

// Its own component so only a number with a country code reads the settings.
// A fragment, so the number is the first child a host's layout measures. Each
// messenger is its own mark, so the reader sees where the chat opens before
// pressing. The marks also take less room than the app names would.
function WithMessengers({
  dial,
  chats,
}: Readonly<{ dial: ReactNode; chats: MessengerUris }>) {
  const t = useT();
  const messengers = useCallMessengers();
  return (
    <>
      {dial}
      {messengers.length > 0 && (
        <span className="callaction-chats">
          {messengers.map((messenger) => (
            <IconAction
              key={messenger}
              inline
              offsite
              href={chats[messenger]}
              icon={<ProviderMark providerKey={messenger} />}
              label={t("callAction.openChat", {
                app: MESSENGER_NAME[messenger],
              })}
            />
          ))}
        </span>
      )}
    </>
  );
}
