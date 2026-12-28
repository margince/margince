// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { mailbox } from "../format/contacturi";
import { useT } from "../i18n";
import type { CallRecord } from "../lib/callstart";
import { useWriteTo, type WriteToRecord } from "../lib/writeto";
import { AppLink } from "./applink";
import { Button } from "./button";
import { CallAction, linkVerb } from "./callaction";
import { CopyAction } from "./clipboardcopy";
import { Mail } from "./icons";
import { useActionGlyph } from "./menurows";
import "./contactlink.css";

// An address or a number a reader can ACT on — an address opens the product's
// composer to the record it belongs to, a number is the `tel:` link its scheme
// gives it — and plain text when the value is not one.
//
// It exists because every record page printed these as text. A reader who sees
// an address expects to click it, and a page that shows one and does nothing
// on the click teaches them the record is a read-only printout.
//
// An address is a BUTTON into the composer, because writing on the product's
// behalf is the composer's: its consent gate, its filing of the message under
// the record, its thread. A `mailto:` handed the address to the reader's own
// client and the product never saw the message — the same address, pressed on
// a header and on a card, then led to two different places. Which record the
// message is filed under is the caller's to say, because the surface showing
// the address is the one that knows. With no connected mailbox the composer
// still opens and says so itself. The `mailto:` remains only where nothing
// hosts a composer, such as a story or a surface mounted on its own.
//
// The decision about whether a string may become an action is `contacturi`'s,
// for the reason `webUrl` owns the same decision for web addresses: a value
// handed on from record data is an injection surface, and it is decided once.
// A refused value keeps the fact and loses only the action, exactly as
// `OffsiteLink` does.
type ContactValue = {
  appearance?: "value";
  value: string;
  // What the reader sees. Defaults to the value itself, a number spaced for
  // reading; a caller that leads with an icon, or shortens an address, passes its own.
  children?: ReactNode;
  // The affordance this control wears. The product's secondary text
  // affordance by default; a surface that styles its own passes its class.
  className?: string;
  // What a REFUSED value wears instead. Never the control's class: a pointer
  // and an underline on text that opens nothing promise an action the reader
  // cannot take. A caller whose layout the text must keep (a truncation, a
  // wrapping width) names that here; by default the text is plain.
  textClassName?: string;
} & (
  | {
      kind: "phone";
      // The contact a call to this number is logged on.
      record: CallRecord;
    }
  | {
      kind: "email";
      // The record a message to this address is filed under.
      record: WriteToRecord;
      // The record takes no writes (archived, closed), so the address is a
      // fact to keep and not a door to open. The verb beside it carries the
      // reason; a second control saying the same thing would say it twice.
      readOnly?: boolean;
    }
);

// The labelled verb, parallel to `CallAction appearance="button"`: nothing at
// all for a refused address or a read-only record, whose caller says why.
type ContactVerb = {
  kind: "email";
  appearance: "button";
  address: string | undefined;
  label: string;
  record: WriteToRecord;
  readOnly?: boolean;
  // The AI verb in place of the plain one: the composer drafts on arrival.
  // Without a composer the reader's own client gets the plain `label`, since
  // nothing would draft there.
  // `filled` where drafting is the panel's one main step.
  draft?: Readonly<{ label: string; intent: string; filled?: boolean }>;
  // A line in a menu: its glyph follows the menu's `glyphs`, as `CallAction`'s `bare`.
  bare?: boolean;
};

type Contact = Readonly<ContactValue | ContactVerb>;

/** The labelled Email verb: the composer where one is hosted, else `mailto:`. */
function EmailButton(props: ContactVerb) {
  const writeTo = useWriteTo();
  const rowGlyph = useActionGlyph("writeEmail");
  const address = mailbox(props.address ?? "");
  if (!address || props.readOnly) {
    return null;
  }
  const glyph = props.bare ? rowGlyph : <Mail aria-hidden="true" />;
  if (!writeTo) {
    return linkVerb(`mailto:${address}`, glyph, props.label);
  }
  const { draft } = props;
  if (draft) {
    return (
      <Button
        variant={draft.filled ? "ai" : "aiQuiet"}
        onClick={() =>
          writeTo({ ...props.record, address, draftIntent: draft.intent })
        }
      >
        {draft.label}
      </Button>
    );
  }
  return (
    <Button
      variant="ghost"
      onClick={() => writeTo({ ...props.record, address })}
    >
      {glyph}
      {props.label}
    </Button>
  );
}

export function ContactLink(props: Contact) {
  const writeTo = useWriteTo();
  if (props.appearance === "button") {
    return <EmailButton {...props} />;
  }
  const { value, children, className = "link-button", textClassName } = props;
  const body = children ?? value;
  if (props.kind === "phone") {
    return (
      <CallAction
        appearance="value"
        number={value}
        record={props.record}
        className={className}
        textClassName={textClassName}
      >
        {children}
      </CallAction>
    );
  }
  const address = mailbox(value);
  // A record that takes no writes is the same case as a refused value: text,
  // because a control that opens nothing is a promise the reader cannot
  // collect on.
  if (!address || props.readOnly) {
    return <span className={textClassName}>{body}</span>;
  }
  if (!writeTo) {
    // Nothing hosts a composer here, so the reader's own client does.
    // The address was admitted above, so this carries nothing but it. No
    // `target="_blank"`, for the reason `CallAction` gives for a `tel:`.
    return (
      <AppLink className={className} href={`mailto:${address}`}>
        {body}
      </AppLink>
    );
  }
  return (
    <button
      type="button"
      className={className}
      onClick={() => writeTo({ ...props.record, address })}
    >
      {body}
    </button>
  );
}

/**
 * An address on one line while it fits, else broken at its `@` so the mailbox
 * name and the domain each read whole. Pass it as `children`.
 */
export function EmailFace({ address }: Readonly<{ address: string }>) {
  const at = address.lastIndexOf("@");
  if (at <= 0) {
    return address;
  }
  // A name built from flex items puts a space between them. So the halves
  // are hidden from it, and a reader hears the whole address once.
  return (
    <>
      <span className="contactlink-email" aria-hidden="true">
        <span className="contactlink-email-local">{address.slice(0, at)}</span>
        <span className="contactlink-email-domain">{address.slice(at)}</span>
      </span>
      <span className="sr-only">{address}</span>
    </>
  );
}

/** The copy glyph for an address, worded once for every record that shows one. */
export function CopyEmail({ address }: Readonly<{ address: string }>) {
  const t = useT();
  return (
    <CopyAction
      text={address}
      labels={{
        copy: t("contactLink.copyEmail"),
        copied: t("contactLink.emailCopied"),
        remedy: t("contactLink.copyEmailRemedy"),
      }}
    />
  );
}
