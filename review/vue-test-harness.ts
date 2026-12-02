import { readFileSync } from 'node:fs';
import { compileScript, parse } from '@vue/compiler-sfc';
import { transformSync } from 'esbuild';
import { createRenderer } from 'vue';

export function compileVueTestComponent(url: URL, id: string) {
  const { descriptor } = parse(readFileSync(url, 'utf8'));
  const compiled = compileScript(descriptor, { id, inlineTemplate: true });
  return transformSync(compiled.content, { loader: 'ts', format: 'cjs' }).code;
}

export type VueTestNode = {
  type: string;
  text: string;
  value?: unknown;
  props: Record<string, unknown>;
  children: VueTestNode[];
  parent: VueTestNode | null;
};

type VueTestHostOptions = {
  nodeProps?: (type: string) => Record<string, unknown>;
  parentNode?: (el: VueTestNode) => VueTestNode | null;
  nextSibling?: (el: VueTestNode) => VueTestNode | null;
  mirrorValue?: boolean;
};

export function createVueTestHost({
  nodeProps = () => ({}),
  parentNode = (el) => el.parent,
  nextSibling = (el) => {
    const siblings = parentNode(el)?.children ?? [];
    return siblings[siblings.indexOf(el) + 1] ?? null;
  },
  mirrorValue = true,
}: VueTestHostOptions = {}) {
  const node = (type: string, text = ''): VueTestNode => ({
    type,
    text,
    ...(mirrorValue ? { value: '' } : {}),
    props: {},
    children: [],
    parent: null,
    ...nodeProps(type),
  });
  const renderer = createRenderer<VueTestNode, VueTestNode>({
    createElement: node,
    createText: (text) => node('#text', text),
    createComment: (text) => node('#comment', text),
    setText(el, text) {
      el.text = text;
    },
    setElementText(el, text) {
      el.text = text;
      el.children = [];
    },
    parentNode,
    nextSibling,
    patchProp(el, key, _old, value) {
      el.props[key] = value;
      if (mirrorValue && key === 'value') el.value = value;
    },
    insert(child, parent, anchor) {
      if (child.parent)
        child.parent.children.splice(child.parent.children.indexOf(child), 1);
      child.parent = parent;
      const index = anchor ? parent.children.indexOf(anchor) : -1;
      parent.children.splice(
        index < 0 ? parent.children.length : index,
        0,
        child,
      );
    },
    remove(child) {
      child.parent?.children.splice(child.parent.children.indexOf(child), 1);
      child.parent = null;
    },
  });
  const container = node('container');
  const all = (parent = container): VueTestNode[] => [
    parent,
    ...parent.children.flatMap((child) => all(child)),
  ];
  return { renderer, container, node, all };
}
