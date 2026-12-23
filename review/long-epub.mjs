/**
 * A synthetic EPUB for reader checks. It has long chapters, nested contents
 * entries with fragments, a non-linear notes section, endnotes that are not
 * marked as notes, an SVG figure, an
 * external link, a chapter whose file ends in .html, and publisher styles
 * that set text colors. All text is invented.
 */

const WORDS = [
  'harbor',
  'lantern',
  'meadow',
  'quiet',
  'river',
  'stone',
  'window',
  'orchard',
  'compass',
  'evening',
  'ferry',
  'garden',
  'hollow',
  'island',
  'journey',
  'kettle',
  'ladder',
  'market',
  'needle',
  'oak',
  'pebble',
  'quill',
  'ribbon',
  'saddle',
];

function sentence(seed, length) {
  const words = [];
  for (let i = 0; i < length; i++) {
    words.push(WORDS[(seed * 7 + i * 13) % WORDS.length]);
  }
  const text = words.join(' ');
  return text[0].toUpperCase() + text.slice(1) + '.';
}

function paragraph(chapter, index) {
  const parts = [`Paragraph ${chapter}.${index}.`];
  for (let s = 0; s < 4; s++)
    parts.push(
      sentence(chapter * 1000 + index * 10 + s, 9 + ((index + s) % 7)),
    );
  return parts.join(' ');
}

function xhtml(title, body) {
  return `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>${title}</title><link rel="stylesheet" type="text/css" href="../styles/book.css"/></head>
<body>${body}</body>
</html>`;
}

function chapterBody(number) {
  const paras = [];
  for (let i = 1; i <= 120; i++) {
    if (number === 1 && i === 61) paras.push('<h2 id="part-b">Part B</h2>');
    let text = paragraph(number, i);
    if (number === 1 && i === 5) {
      text +=
        ' A note follows.<a epub:type="noteref" id="ref1" href="notes.xhtml#n1"><sup>1</sup></a>';
    }
    if (number === 1 && i === 6) {
      // A note that the book does not mark, as in many older EPUBs.
      text +=
        ' An unmarked note follows.<a id="ref2" href="endnotes.xhtml#en2"><sup>2</sup></a>';
    }
    if (number === 1 && i === 8) {
      text +=
        ' Read more at <a href="https://example.invalid/synthetic">an external page</a>.';
    }
    if (number === 3 && i === 20) {
      paras.push(
        '<figure><img src="../images/figure.svg" alt="Synthetic figure"/><figcaption>Figure 1. A synthetic diagram.</figcaption></figure>',
      );
    }
    if (number === 4 && i === 77) text += ' The lighthousekeeper waved.';
    if (number === 5 && i === 33) text += ' Measured in Ångström units.';
    paras.push(`<p>${text}</p>`);
  }
  const heading =
    number === 1
      ? `<h1>Chapter ${number}</h1><h2 id="part-a">Part A</h2>`
      : `<h1 id="top">Chapter ${number}</h1>`;
  return heading + paras.join('');
}

export function longEpubEntries(container) {
  const chapters = [1, 2, 3, 4, 5, 6];
  const file = (n) => (n === 2 ? `chapter${n}.html` : `chapter${n}.xhtml`);
  const manifest = [
    '<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>',
    '<item id="css" href="styles/book.css" media-type="text/css"/>',
    '<item id="figure" href="images/figure.svg" media-type="image/svg+xml"/>',
    '<item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>',
    '<item id="endnotes" href="text/endnotes.xhtml" media-type="application/xhtml+xml"/>',
    ...chapters.map(
      (n) =>
        `<item id="c${n}" href="text/${file(n)}" media-type="application/xhtml+xml"/>`,
    ),
  ].join('');
  const spine = [
    ...chapters.map((n) => `<itemref idref="c${n}"/>`),
    '<itemref idref="endnotes"/>',
    '<itemref idref="notes" linear="no"/>',
  ].join('');
  const toc = chapters
    .map((n) =>
      n === 1
        ? `<li><a href="text/${file(n)}">Chapter 1</a><ol><li><a href="text/${file(n)}#part-a">Part A</a></li><li><a href="text/${file(n)}#part-b">Part B</a></li></ol></li>`
        : `<li><a href="text/${file(n)}">Chapter ${n}</a></li>`,
    )
    .concat('<li><a href="text/endnotes.xhtml">Endnotes</a></li>')
    .join('');

  return [
    ['mimetype', 'application/epub+zip'],
    ['META-INF/container.xml', container],
    [
      'OEBPS/content.opf',
      `<?xml version="1.0"?><package version="3.0" unique-identifier="id" xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">urn:uuid:00000000-0000-4000-8000-00000000d31b</dc:identifier><dc:title>Synthetic long book</dc:title><dc:creator>Synthetic Author</dc:creator><dc:language>en</dc:language><meta property="dcterms:modified">2026-12-14T00:00:00Z</meta></metadata><manifest>${manifest}</manifest><spine>${spine}</spine></package>`,
    ],
    [
      'OEBPS/nav.xhtml',
      `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body><nav epub:type="toc"><ol>${toc}</ol></nav></body></html>`,
    ],
    [
      'OEBPS/styles/book.css',
      'p { color: #222222; text-indent: 1.5em; margin: 0; } h1 { font-size: 1.6em; } figure { margin: 1em 0; text-align: center; } figcaption { font-style: italic; }',
    ],
    [
      'OEBPS/images/figure.svg',
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><rect width="400" height="300" fill="#7aa0c4"/><circle cx="200" cy="150" r="90" fill="#f2d16b"/></svg>',
    ],
    [
      'OEBPS/text/notes.xhtml',
      xhtml(
        'Notes',
        '<h1>Notes</h1><aside epub:type="footnote" id="n1"><p>1. A synthetic footnote. <a href="chapter1.xhtml#ref1">Back</a></p></aside>',
      ),
    ],
    [
      'OEBPS/text/endnotes.xhtml',
      xhtml(
        'Endnotes',
        '<h1>Endnotes</h1><p><a id="en2" href="chapter1.xhtml#ref2">2</a>. An <em>unmarked</em> endnote.</p><p>Continue with <a id="to-chapter" href="chapter2.html#top">2</a>.</p>',
      ),
    ],
    ...chapters.map((n) => [
      `OEBPS/text/${file(n)}`,
      xhtml(`Chapter ${n}`, chapterBody(n)),
    ]),
  ];
}
