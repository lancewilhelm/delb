/**
 * Reading positions as EPUB CFI strings, in the dialect that epub.js 0.3
 * wrote. Positions saved by the earlier reader keep resolving, and positions
 * saved now still open in that reader.
 *
 * The dialect differs from the EPUB CFI specification in two ways:
 * - A text step counts only the text-node siblings (`1 + 2 * i`), not the
 *   element boundaries between them.
 * - The terminal offset counts characters in that one text node.
 */

const ELEMENT_NODE = 1;
const TEXT_NODE = 3;
const DOCUMENT_NODE = 9;

/** The subset of DOM nodes that CFI generation and resolution read. */
export type CfiNode = {
  nodeType: number;
  parentNode: CfiNode | null;
  childNodes: ArrayLike<CfiNode>;
  id?: string;
  textContent?: string | null;
};

export type CfiDocument = {
  documentElement: CfiNode | null;
  getElementById(id: string): CfiNode | null;
};

type Step = { index: number; id?: string };

export type CfiPoint = {
  /** Spine position of the section. */
  section: number;
  /** The section's idref assertion, when the CFI has one. */
  idref?: string;
  steps: Step[];
  offset: number | null;
};

/** The section part of a CFI, such as `/6/4[chapter-2]`. */
export function sectionBase(
  spineStep: number,
  section: number,
  idref?: string,
): string {
  return `/${spineStep}/${(section + 1) * 2}${idref ? `[${escapeAssertion(idref)}]` : ''}`;
}

function escapeAssertion(value: string) {
  return value.replace(/[\^[\](),;=]/g, '^$&');
}

function elementChildren(node: CfiNode): CfiNode[] {
  return Array.prototype.filter.call(
    node.childNodes,
    (child: CfiNode) => child.nodeType === ELEMENT_NODE,
  ) as CfiNode[];
}

function textChildren(node: CfiNode): CfiNode[] {
  return Array.prototype.filter.call(
    node.childNodes,
    (child: CfiNode) => child.nodeType === TEXT_NODE,
  ) as CfiNode[];
}

/** Build the CFI of a text offset or an element inside a section document. */
export function cfiFromPoint(base: string, node: CfiNode, offset = 0): string {
  const steps: string[] = [];
  let current: CfiNode | null = node;
  while (current?.parentNode && current.parentNode.nodeType !== DOCUMENT_NODE) {
    const parent: CfiNode = current.parentNode;
    if (current.nodeType === TEXT_NODE) {
      steps.unshift(`/${1 + 2 * textChildren(parent).indexOf(current)}`);
    } else {
      const index = elementChildren(parent).indexOf(current);
      const id = current.id ? `[${escapeAssertion(current.id)}]` : '';
      steps.unshift(`/${(index + 1) * 2}${id}`);
    }
    current = parent;
  }
  const terminal = node.nodeType === TEXT_NODE ? `:${Math.max(0, offset)}` : '';
  return `epubcfi(${base}!${steps.join('')}${terminal})`;
}

/** Read an assertion that starts at `[`. Returns its value and the next index. */
function readAssertion(input: string, start: number): [string, number] {
  let value = '';
  let inParameters = false;
  let i = start + 1;
  while (i < input.length && input[i] !== ']') {
    if (input[i] === '^' && i + 1 < input.length) {
      if (!inParameters) value += input[i + 1];
      i += 2;
      continue;
    }
    // Parameters such as `;s=b` follow the value.
    if (input[i] === ',' || input[i] === ';') inParameters = true;
    if (!inParameters) value += input[i];
    i += 1;
  }
  return [value, i + 1];
}

function parsePath(input: string): { steps: Step[]; offset: number | null } {
  const steps: Step[] = [];
  let offset: number | null = null;
  let i = 0;
  const readNumber = () => {
    let digits = '';
    while (i < input.length && /\d/.test(input[i]!)) digits += input[i++];
    return digits;
  };
  while (i < input.length) {
    const ch = input[i];
    if (ch === '/') {
      i += 1;
      const digits = readNumber();
      if (!digits) break;
      const step: Step = { index: Number(digits) };
      if (input[i] === '[') {
        const [id, next] = readAssertion(input, i);
        if (id) step.id = id;
        i = next;
      }
      steps.push(step);
    } else if (ch === ':') {
      i += 1;
      const digits = readNumber();
      if (digits) offset = Number(digits);
      if (input[i] === '[') i = readAssertion(input, i)[1];
    } else if (ch === '[') {
      i = readAssertion(input, i)[1];
    } else {
      // Temporal (~) and spatial (@) offsets do not apply to text.
      i += 1;
    }
  }
  return { steps, offset };
}

/** Parse a CFI string. A range CFI resolves to its start. */
export function parseCfi(cfi: string | null | undefined): CfiPoint | null {
  const match = /^epubcfi\((.*)\)$/s.exec(cfi?.trim() ?? '');
  if (!match) return null;
  const body = match[1]!;
  const bang = body.indexOf('!');
  if (bang < 0) return null;
  const base = parsePath(body.slice(0, bang));
  const spineItem = base.steps[base.steps.length - 1];
  if (!spineItem || spineItem.index < 2 || spineItem.index % 2) return null;

  let content = body.slice(bang + 1);
  // A range is `parent,start,end`; its start is `parent` + `start`.
  const parts = splitUnescaped(content, ',');
  if (parts.length === 3) content = parts[0]! + parts[1]!;
  const { steps, offset } = parsePath(content);
  return {
    section: spineItem.index / 2 - 1,
    ...(spineItem.id ? { idref: spineItem.id } : {}),
    steps,
    offset,
  };
}

function splitUnescaped(input: string, separator: string): string[] {
  const parts: string[] = [];
  let current = '';
  let inAssertion = false;
  for (let i = 0; i < input.length; i++) {
    const ch = input[i]!;
    if (ch === '^' && i + 1 < input.length) {
      current += ch + input[i + 1];
      i += 1;
    } else if (ch === '[') {
      inAssertion = true;
      current += ch;
    } else if (ch === ']') {
      inAssertion = false;
      current += ch;
    } else if (ch === separator && !inAssertion) {
      parts.push(current);
      current = '';
    } else {
      current += ch;
    }
  }
  parts.push(current);
  return parts;
}

/**
 * Find the node and offset that a parsed CFI points at. When a step no longer
 * matches the document, the deepest node that did match is returned, so a
 * position in an edited book still lands nearby.
 */
export function resolveCfi(
  doc: CfiDocument,
  point: CfiPoint,
): { node: CfiNode; offset: number } | null {
  const root = doc.documentElement;
  if (!root) return null;
  let node: CfiNode = root;
  for (const step of point.steps) {
    if (step.index % 2 === 0) {
      let next: CfiNode | null = null;
      if (step.id) next = doc.getElementById(step.id);
      next ??= elementChildren(node)[step.index / 2 - 1] ?? null;
      if (!next) return { node, offset: 0 };
      node = next;
    } else {
      const text: CfiNode | undefined =
        textChildren(node)[(step.index - 1) / 2];
      if (!text) return { node, offset: 0 };
      node = text;
    }
  }
  if (node.nodeType === TEXT_NODE) {
    const length = node.textContent?.length ?? 0;
    return { node, offset: Math.min(Math.max(point.offset ?? 0, 0), length) };
  }
  return { node, offset: 0 };
}
