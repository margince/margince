// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Button, type ButtonVariant } from "./button";
import { useDialogClose } from "./modal";

/**
 * A dialog's Cancel, the explicit discard. Inside a `Modal` it calls `onClose`
 * without the discard question the X, Escape and the backdrop ask, and a held
 * write refuses it. Outside a dialog it calls `onClose` as given.
 */
export function DialogCancel({
  onClose,
  children,
  variant,
  type,
  disabled,
}: Readonly<{
  onClose: () => void;
  children: ReactNode;
  variant?: ButtonVariant;
  type?: "button";
  disabled?: boolean;
}>) {
  const closeThrough = useDialogClose();
  return (
    <Button
      variant={variant}
      type={type}
      disabled={disabled}
      onClick={() => (closeThrough ? closeThrough(onClose) : onClose())}
    >
      {children}
    </Button>
  );
}
