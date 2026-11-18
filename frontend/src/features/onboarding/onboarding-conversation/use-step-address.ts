import type { Dispatch } from "react";
import { useEffect, useRef } from "react";
import { navigate } from "../../../lib/router";
import { useAddressWriters } from "../../../lib/urlstate";
import { isLegal } from "./conversation-legality";
import type {
  ConversationAct,
  ConversationEvent,
  ConversationState,
} from "./conversation-types";

// The two steps a reader walks between, each at an address of its own. The
// browser's Back key then returns from connect to voice as the Back button does.
// Every other act keeps whatever address it was reached by.
const STEP_ADDRESSES: Partial<Record<ConversationAct, string>> = {
  voice: "voice",
  connect: "connect",
};

/** Keeps `#/onboarding/<step>` and the act on screen in step. The act is the
 *  truth: an address that disagrees is rewritten, except the browser's own
 *  move back to the voice step, which takes the act back with it. */
export function useStepAddress(
  state: ConversationState,
  dispatch: Dispatch<ConversationEvent>,
  routeId: string | undefined,
) {
  const seen = useRef({ act: state.act, routeId });
  const { navigateReplacing } = useAddressWriters();
  useEffect(() => {
    const prev = seen.current;
    seen.current = { act: state.act, routeId };
    const address = STEP_ADDRESSES[state.act];
    if (address === undefined || routeId === address) {
      return;
    }
    if (
      routeId !== prev.routeId &&
      routeId === STEP_ADDRESSES.voice &&
      isLegal(state, { type: "CONNECT_BACK" })
    ) {
      dispatch({ type: "CONNECT_BACK" });
      return;
    }
    const next = { screen: "onboarding", id: address } as const;
    // Only a step forward is a history entry, so Back has one to return to;
    // any other disagreement is corrected in place.
    if (prev.act === "voice" && state.act === "connect") {
      navigate(next);
    } else {
      navigateReplacing(next);
    }
  }, [state, dispatch, routeId, navigateReplacing]);
}
