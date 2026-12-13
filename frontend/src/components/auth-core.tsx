import "./auth-core.css";
import { Fragment, type ReactNode, useEffect, useRef } from "react";
import { AmbientWaves } from "../design-system/ambient-waves";
import { Heading } from "../design-system/heading";
import {
  MarginceCoreScene,
  type MarginceCoreState,
} from "../design-system/margince-core";
import { useDocumentIntro } from "../design-system/motion";
import { OffsiteLink } from "../design-system/offsitelink";
import { ThemeToggle } from "../design-system/theme-toggle";
import { useT } from "../i18n";
import { LEGAL_LINKS } from "../lib/legallinks";

/**
 * The unauthenticated surface: two regions (ADR-0076 Decision 1).
 *
 * **The task region is first in the DOM**, and that is the whole reason this
 * component owns the frame rather than each screen writing its own grid.
 * Visually the identity region sits on the left at wide widths; in reading
 * order, keyboard order, and the narrow stack the task comes first. `order` on
 * the grid children buys that, and it is the kind of thing that gets "tidied
 * away" by someone reordering JSX to match the picture — `auth.test.tsx` asserts
 * the DOM order for exactly that reason.
 *
 * Every one of the surface's four outcomes renders in this frame (§4) — sign-in,
 * password reset, connection problem, installation unavailable — so a reviewer
 * sees the same screen shape whatever went wrong.
 *
 * **The card's title is the page's one h1** — see AuthCardTitle.
 */
export type AuthPhase =
  | "idle"
  | "signing-in"
  | "success"
  | "error"
  | "quiet"
  | "unavailable";

function coreState(phase: AuthPhase): MarginceCoreState {
  if (phase === "signing-in") {
    // Work in flight, and the only work this surface ever does.
    return "working";
  }
  if (phase === "success") {
    // A finished run settles back to idle: there is no state of its own for
    // "done".
    return "idle";
  }
  if (phase === "error") {
    return "error";
  }
  if (phase === "unavailable") {
    // The installation cannot be reached, which is the same shape of failure as
    // a source the agent cannot get to: nothing is wrong, nothing is reachable,
    // and that is a contact's problem to resolve, not the agent's.
    return "warning";
  }
  // idle and quiet both: nothing is running and nothing is staged. The surface
  // is waiting on a contact, and the Core does not claim to be listening for
  // them — the agent reads captured activity, it holds no conversation.
  return "idle";
}

export function AuthExperience({
  children,
  phase,
  notice = false,
  wide = false,
  core = true,
}: Readonly<{
  children: ReactNode;
  phase: AuthPhase;
  // A notice the signed-in reader is held at, not a sign-in. The system does
  // not introduce itself to someone already inside, and access is not the point.
  notice?: boolean;
  // A form with sections of its own, which the sign-in measure would wrap
  // line by line.
  wide?: boolean;
  // Off where a signed-in reader is asked for a decision rather than a sign-in.
  core?: boolean;
}>) {
  // The entry choreography belongs to the page load, not to this mount: every
  // animation below — the staggered rows, the typed statement — is gated on it,
  // so a remount renders the surface already arrived. See useDocumentIntro.
  const intro = useDocumentIntro();
  return (
    <div
      className={[
        "auth-surface",
        wide && "auth-surface-wide",
        !core && "auth-surface-coreless",
      ]
        .filter(Boolean)
        .join(" ")}
      data-auth-phase={phase}
      data-auth-intro={intro ? "play" : "done"}
    >
      {/* The ground, on EVERY sign-in and behind everything on it. Signing in
          is the one moment in the product that is a place rather than a task:
          there is nothing on this surface to get through, and the reader is
          arriving. It is `aria-hidden` and carries no copy, so the DOM order
          the task/identity split depends on is untouched by it standing
          first. */}
      <AmbientWaves />
      {/* A div, NOT a <main>. The frame that hosts this surface already opens a
          <main> (App.tsx's RaillessFrame), and a nested main is invalid HTML that
          puts two "main" entries in a screen reader's landmark rotor — so the
          user is asked to choose between two things claiming to be the one main
          region. The task region's own identity comes from being the first thing
          in the DOM (see the order note above), not from the tag. */}
      <div className="auth-task">
        <div className="auth-task-in">{children}</div>
        <LegalFooter notice={notice} />
      </div>
      {core && <IdentityRegion phase={phase} />}
    </div>
  );
}

/**
 * The title of whichever card the frame is carrying, and the page's one h1.
 *
 * Spelled HERE rather than at each of the cards, because independent decisions
 * about a level are how a view ends up with two h1s or none and nobody notices
 * until an audit runs. The identity region holds no words, so every card
 * names its own screen.
 *
 * It takes focus when it mounts. Switching forms removes the control that was
 * pressed, so focus would otherwise fall to the document body. A form that
 * wants a field focused (the sign-in email) does so in its own effect, which
 * runs after this one.
 */
export function AuthCardTitle({ children }: Readonly<{ children: ReactNode }>) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
  }, []);
  return (
    <Heading ref={heading} tabIndex={-1} size="xlarge" as="h1">
      {children}
    </Heading>
  );
}

/**
 * The legal line, in the task region and on every outcome (§6.7).
 *
 * It belongs to the task rather than to the identity region, and not by
 * convenience: the identity region's copy is a closed list of four sentence
 * kinds (ADR-0076 Decision 2), and a terms link is none of them.
 *
 * It is the SECOND footer in this region, and the two do not compete: the legal
 * line is region chrome and sits in the task grid's bottom `auto` row as a
 * sibling of `.auth-task-in`, while the locale switcher (`.auth-footer`, in
 * `auth.tsx`) is a control and stays the last child of the card column inside
 * `.auth-task-in`. Different grid rows, so neither can push the other around.
 *
 * **The links are off-site documents, from `lib/legallinks`.** Both have to be
 * readable BEFORE anyone authenticates, so they cannot sit behind the SPA
 * router. They open in a new tab so the form keeps what was typed, and a
 * document with no address draws no link.
 */
function LegalFooter({ notice }: Readonly<{ notice: boolean }>) {
  const t = useT();
  return (
    <div className="auth-legal">
      {/* Plain text, and the only sentence here. §6.7: it states that ACCESS is
          restricted and nothing about data being safe, encrypted or compliant —
          those are outcome claims the installation's own configuration can
          contradict (VOICE-RULE-7). It must also not read as a control, which is
          why it is not inside the links group. */}
      {!notice && <p>{t("auth.legalProtected")}</p>}
      {/* The bottom row is the surface's chrome row, and the theme control is
          chrome: it changes how this page looks and claims nothing about the
          company. It sits after the two links, behind a separator, so the
          legal sentence above still reads as a statement and not as a control.
          The row already wraps, so the extra item cannot widen the surface. */}
      <span className="auth-legal-links">
        {LEGAL_LINKS.map((link) => (
          <Fragment key={link.key}>
            <OffsiteLink href={link.href} className="">
              {t(link.labelKey)}
            </OffsiteLink>
            <span className="auth-legal-sep" aria-hidden />
          </Fragment>
        ))}
        <ThemeToggle />
      </span>
    </div>
  );
}

/**
 * The identity region: the Core, and nothing else.
 *
 * It holds no words, so the form's own title is the only name on the page and
 * the only h1. It has no controls either, which is what keeps it from competing
 * with the form beside it. The Core is decoration (WDS-CORE-4, `aria-hidden`)
 * and answers the sign-in phase.
 */
export function IdentityRegion({ phase }: Readonly<{ phase: AuthPhase }>) {
  return (
    <div className="auth-identity-col">
      <MarginceCoreScene state={coreState(phase)} />
    </div>
  );
}
