/** The EPUB description that `GET .../publication` returns. */
export type PublicationSection = {
  path: string;
  idref: string;
  linear: boolean;
  size: number;
  /** The book marks it as something to look up, such as notes or an index. */
  reference?: boolean;
  layout?: 'reflowable' | 'pre-paginated';
  spread?: 'left' | 'right' | 'center';
};

export type TocEntry = {
  label: string;
  path: string;
  fragment?: string;
  /** Spine position, or -1 when the entry points outside the spine. */
  section: number;
  children?: TocEntry[];
};

export type Publication = {
  title: string;
  language: string;
  direction: string;
  layout: 'reflowable' | 'pre-paginated';
  sections: PublicationSection[];
  toc: TocEntry[] | null;
  encrypted: boolean;
  spineStep: number;
};

export type FlatTocEntry = {
  key: string;
  label: string;
  section: number;
  fragment?: string;
  depth: number;
};

export function flattenToc(
  entries: TocEntry[] | null | undefined,
  depth = 0,
  prefix = '',
): FlatTocEntry[] {
  const out: FlatTocEntry[] = [];
  (entries ?? []).forEach((entry, i) => {
    const key = `${prefix}${i}`;
    out.push({
      key,
      label: entry.label || entry.path || 'Untitled',
      section: entry.section,
      ...(entry.fragment ? { fragment: entry.fragment } : {}),
      depth,
    });
    out.push(...flattenToc(entry.children, depth + 1, `${key}.`));
  });
  return out;
}

// Contents labels of sections after the text, for books that do not mark them.
const AFTER_TEXT =
  /^(?:(?:end|foot)?notes(?: (?:to|on) .*)?|notes and references|(?:select(?:ed)? )?bibliography|references|works cited|further reading|index|glossary|(?:picture|photo|illustration|image) credits|credits|acknowledge?ments|about the (?:authors?|publisher|translator|type)|a note (?:on|about) the (?:type|authors?)|(?:also|other (?:books|titles)|books|more) (?:by|from) .*|copyright(?: page| notice)?|colophon|(?:an )?(?:excerpt|extract|preview) (?:from|of) .*|newsletters?(?: sign[- ]?up)?)$/i;

/**
 * The section where the text of the book ends: the last one before the notes,
 * index, and other sections that few people read through.
 */
export function lastTextSection(
  sections: PublicationSection[],
  toc: FlatTocEntry[],
): number {
  const { nextReadable } = createProgressModel(sections);
  const last = nextReadable(sections.length, -1);
  if (last == null) return -1;
  // The first contents entry of a section names it. A section without one
  // continues the section before, such as an index in several files.
  const labels = new Map<number, string>();
  for (const { section, label } of toc) {
    if (section >= 0 && !labels.has(section)) labels.set(section, label);
  }
  const labelOf = (section: number) => {
    while (section > 0 && !labels.has(section)) section -= 1;
    return (labels.get(section) ?? '').replace(/\s+/g, ' ').trim();
  };
  let end: number | null = last;
  while (
    end != null &&
    (sections[end]!.reference || AFTER_TEXT.test(labelOf(end)))
  ) {
    end = nextReadable(end, -1);
  }
  // A book of nothing but notes still ends at its last section.
  return end ?? last;
}

/** The URL of an archive entry under the publication's base URL. */
export function entryUrl(baseUrl: string, path: string): string {
  return baseUrl + path.split('/').map(encodeURIComponent).join('/');
}

/**
 * Map a link inside a section document to an archive path and fragment.
 * Returns null for links that leave the book.
 */
export function resolveBookLink(
  baseUrl: string,
  href: string,
): { path: string; fragment: string } | null {
  let url: URL;
  try {
    url = new URL(href);
  } catch {
    return null;
  }
  const base = new URL(baseUrl, url);
  if (url.origin !== base.origin || !url.pathname.startsWith(base.pathname)) {
    return null;
  }
  const path = url.pathname
    .slice(base.pathname.length)
    .split('/')
    .map((part) => {
      try {
        return decodeURIComponent(part);
      } catch {
        return part;
      }
    })
    .join('/');
  return { path, fragment: decodeURIComponent(url.hash.slice(1)) };
}

/**
 * Book progress weighs each linear section by its size, so it is known as
 * soon as the book opens. Non-linear sections, such as pop-up notes, do not
 * count.
 */
export function createProgressModel(sections: PublicationSection[]) {
  const counted = sections.some((s) => s.linear)
    ? sections.map((s) => s.linear)
    : sections.map(() => true);
  const weights = sections.map((s, i) =>
    counted[i] ? Math.max(1, s.size) : 0,
  );
  const starts: number[] = [];
  let total = 0;
  for (const weight of weights) {
    starts.push(total);
    total += weight;
  }

  /** Book fraction (0 to 1) of a position inside a section. */
  function fractionOf(section: number, sectionFraction: number): number {
    if (!total || section < 0 || section >= sections.length) return 0;
    const within = Math.min(Math.max(sectionFraction, 0), 1);
    return Math.min(1, (starts[section]! + within * weights[section]!) / total);
  }

  /** The linear section and the fraction inside it for a book fraction. */
  function locate(fraction: number): {
    section: number;
    sectionFraction: number;
  } {
    const target = Math.min(Math.max(fraction, 0), 1) * total;
    let last = 0;
    for (let i = 0; i < sections.length; i++) {
      if (!weights[i]) continue;
      last = i;
      if (target < starts[i]! + weights[i]!) {
        return {
          section: i,
          sectionFraction: (target - starts[i]!) / weights[i]!,
        };
      }
    }
    return { section: last, sectionFraction: 1 };
  }

  function nextReadable(section: number, step: 1 | -1): number | null {
    for (let i = section + step; i >= 0 && i < sections.length; i += step) {
      if (counted[i]) return i;
    }
    return null;
  }

  return { fractionOf, locate, nextReadable };
}

export type ProgressModel = ReturnType<typeof createProgressModel>;
