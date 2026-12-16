// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { BLOCKS } from "./richtext-html";

// A word processor marks bold and italic with inline styles on spans, and
// wraps a whole copy in a `<b style="font-weight:normal">`. Both are turned
// into the elements they mean before the allowlist reads the tree.
export function markStyledRuns(root: HTMLElement): void {
  const styled = Array.from(root.querySelectorAll<HTMLElement>("[style]"));
  for (const element of styled) {
    const weight = element.style.fontWeight;
    const bold = isBoldWeight(weight);
    const italic = element.style.fontStyle === "italic";
    if (
      (element.tagName === "B" || element.tagName === "STRONG") &&
      isPlainWeight(weight)
    ) {
      element.replaceWith(...Array.from(element.childNodes));
      continue;
    }
    if (element.tagName !== "SPAN") continue;
    let inner = element;
    if (bold) inner = wrapChildren(inner, "strong");
    if (italic) wrapChildren(inner, "em");
  }
  for (const element of styled) endMarksAtPlainRun(root, element);
}

// A plain run inside a bold or italic one ends that mark for its words.
function endMarksAtPlainRun(root: HTMLElement, element: HTMLElement): void {
  if (!root.contains(element) || element.tagName !== "SPAN") return;
  const weight = element.style.fontWeight;
  if (isPlainWeight(weight)) {
    liftOutOfMarks(root, element, "b, strong");
  }
  if (element.style.fontStyle === "normal") {
    liftOutOfMarks(root, element, "i, em");
  }
}

function isBoldWeight(weight: string): boolean {
  return weight === "bold" || weight === "bolder" || Number(weight) >= 600;
}

// Only a weight that names a plain face; `inherit`, `unset` and the like keep
// what the run sits in.
function isPlainWeight(weight: string): boolean {
  if (weight === "normal" || weight === "lighter") return true;
  return weight !== "" && Number(weight) < 600;
}

// Splits each enclosing mark around the run, so the words before and after
// keep the mark and the run itself does not.
function liftOutOfMarks(
  root: HTMLElement,
  run: HTMLElement,
  marks: string,
): void {
  for (
    let mark = run.parentElement?.closest<HTMLElement>(marks);
    mark && root.contains(mark) && mark !== root;
    mark = run.parentElement?.closest<HTMLElement>(marks)
  ) {
    if (holdsBlock(mark)) spreadMark(mark);
    else splitUpTo(run, mark);
  }
}

// One test for both steps: spreadMark leaves no copy of a mark that holds a
// block, so the next pass splits it, and the loop ends.
function holdsBlock(node: Node): boolean {
  return node instanceof Element && node.querySelector(BLOCKS) !== null;
}

function isBlock(node: Node): boolean {
  return node instanceof Element && node.matches(BLOCKS);
}

// A mark around blocks moves inside them, so a split never cuts a block.
// Each stretch of inline content gets its own copy of the mark.
function spreadMark(mark: HTMLElement): void {
  const children = Array.from(mark.childNodes);
  mark.replaceWith(...children);
  markInline(children, mark);
}

function markInline(nodes: readonly Node[], mark: HTMLElement): void {
  let stretch: ChildNode[] = [];
  const close = () => {
    if (stretch.some((node) => (node.textContent ?? "").trim() !== "")) {
      const copy = mark.cloneNode(false);
      stretch[0]?.before(copy);
      for (const node of stretch) copy.appendChild(node);
    }
    stretch = [];
  };
  for (const node of nodes) {
    if (isBlock(node) || holdsBlock(node)) {
      close();
      markInline(Array.from(node.childNodes), mark);
    } else if (node instanceof Element || node instanceof Text) {
      stretch.push(node);
    }
  }
  close();
}

// Leaves `node` outside `mark`, with the mark's other content on each side.
function splitUpTo(node: HTMLElement, mark: HTMLElement): void {
  let child = node;
  for (let up = node.parentElement; up && child !== mark; ) {
    splitAround(up, child);
    child = up;
    up = up.parentElement;
  }
  mark.replaceWith(...Array.from(mark.childNodes));
}

// Moves the siblings of a child into shallow copies of its parent, one on
// each side. Moved nodes, later runs among them, stay in the live tree.
function splitAround(parent: HTMLElement, child: HTMLElement): void {
  const before = parent.cloneNode(false);
  const after = parent.cloneNode(false);
  while (child.previousSibling) {
    before.insertBefore(child.previousSibling, before.firstChild);
  }
  while (child.nextSibling) after.appendChild(child.nextSibling);
  if (before.hasChildNodes()) parent.before(before);
  if (after.hasChildNodes()) parent.after(after);
}

function wrapChildren(element: HTMLElement, tag: "strong" | "em"): HTMLElement {
  const mark = element.ownerDocument.createElement(tag);
  mark.append(...Array.from(element.childNodes));
  element.append(mark);
  return mark;
}
