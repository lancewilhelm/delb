package epub

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"os"
	"path/filepath"
	"testing"
)

// writeTestEpub writes a zip with the given entries and returns its path.
func writeTestEpub(t *testing.T, entries map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mw.Write([]byte(epubMimetype))
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "book.epub")
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

const testContainer = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

func TestOpenPublicationReadsSpineAndNavTOC(t *testing.T) {
	file := writeTestEpub(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:00000000-0000-4000-8000-000000000001</dc:identifier>
    <dc:title>Synthetic Harbor</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="c1" href="text/one.xhtml" media-type="application/xhtml+xml"/>
    <item id="c2" href="text/two%20part.html" media-type="application/xhtml+xml"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
    <item id="css" href="style.css" media-type="text/css"/>
  </manifest>
  <spine page-progression-direction="ltr">
    <itemref idref="c1"/>
    <itemref idref="c2" properties="page-spread-right"/>
    <itemref idref="notes" linear="no"/>
  </spine>
</package>`,
		"OEBPS/nav.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body>
  <nav epub:type="landmarks"><ol><li><a href="text/notes.xhtml">Notes</a></li></ol></nav>
  <nav epub:type="toc"><ol>
    <li><a href="text/one.xhtml">Chapter
      One</a><ol><li><a href="text/one.xhtml#s2">Part <em>two</em></a></li></ol></li>
    <li><span>Unlinked heading</span></li>
    <li><a href="text/two%20part.html">Chapter Two</a></li>
  </ol></nav>
</body></html>`,
		"OEBPS/text/one.xhtml":       `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>One</p></body></html>`,
		"OEBPS/text/two part.html":   `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Two</p></body></html>`,
		"OEBPS/text/notes.xhtml":     `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Notes</p></body></html>`,
		"OEBPS/style.css":            `p { margin: 0 }`,
		"OEBPS/images/untracked.png": `png`,
	})

	pub, err := OpenPublication(file)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Title != "Synthetic Harbor" || pub.Language != "en" || pub.Direction != "ltr" || pub.Layout != "reflowable" {
		t.Fatalf("metadata = %+v", pub)
	}
	if pub.SpineStep != 6 {
		t.Fatalf("SpineStep = %d, want 6", pub.SpineStep)
	}
	if len(pub.Sections) != 3 {
		t.Fatalf("sections = %+v", pub.Sections)
	}
	if s := pub.Sections[1]; s.Path != "OEBPS/text/two part.html" || s.IDRef != "c2" || s.Spread != "right" || !s.Linear {
		t.Fatalf("section 1 = %+v", s)
	}
	if pub.Sections[2].Linear {
		t.Fatal("notes should be non-linear")
	}
	if pub.Sections[0].Size == 0 {
		t.Fatal("section size should be the uncompressed entry size")
	}
	if len(pub.TOC) != 3 {
		t.Fatalf("toc = %+v", pub.TOC)
	}
	first := pub.TOC[0]
	if first.Label != "Chapter One" || first.Section != 0 || len(first.Children) != 1 {
		t.Fatalf("first toc entry = %+v", first)
	}
	if child := first.Children[0]; child.Label != "Part two" || child.Fragment != "s2" || child.Section != 0 {
		t.Fatalf("child toc entry = %+v", child)
	}
	if un := pub.TOC[1]; un.Label != "Unlinked heading" || un.Section != -1 {
		t.Fatalf("unlinked entry = %+v", un)
	}
	if pub.TOC[2].Section != 1 {
		t.Fatalf("encoded href entry = %+v", pub.TOC[2])
	}
	if got := pub.MediaType("OEBPS/text/two part.html"); got != "application/xhtml+xml" {
		t.Fatalf("manifest media type = %q", got)
	}
	if got := pub.MediaType("OEBPS/images/untracked.png"); got != "image/png" {
		t.Fatalf("guessed media type = %q", got)
	}

	data, err := pub.ReadResource(file, "OEBPS/style.css")
	if err != nil || string(data) != "p { margin: 0 }" {
		t.Fatalf("ReadResource = %q, %v", data, err)
	}
	for _, bad := range []string{"OEBPS/../OEBPS/style.css", "../etc/passwd", "/OEBPS/style.css", "OEBPS/missing.css", "OEBPS"} {
		if _, err := pub.ReadResource(file, bad); err != ErrResourceNotFound {
			t.Fatalf("ReadResource(%q) err = %v, want ErrResourceNotFound", bad, err)
		}
	}
}

func TestOpenPublicationFallsBackToNCX(t *testing.T) {
	file := writeTestEpub(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Old Format</dc:title></metadata>
  <guide/>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx"><itemref idref="c1"/></spine>
</package>`,
		"OEBPS/toc.ncx": `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/"><navMap>
  <navPoint id="p1"><navLabel><text>Opening</text></navLabel><content src="c1.xhtml#start"/>
    <navPoint id="p2"><navLabel><text>Inner</text></navLabel><content src="c1.xhtml#inner"/></navPoint>
  </navPoint>
</navMap></ncx>`,
		"OEBPS/c1.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`,
	})
	pub, err := OpenPublication(file)
	if err != nil {
		t.Fatal(err)
	}
	// The guide element comes before the spine, so the spine is the fourth child.
	if pub.SpineStep != 8 {
		t.Fatalf("SpineStep = %d, want 8", pub.SpineStep)
	}
	if len(pub.TOC) != 1 || pub.TOC[0].Label != "Opening" || pub.TOC[0].Fragment != "start" ||
		len(pub.TOC[0].Children) != 1 || pub.TOC[0].Children[0].Fragment != "inner" {
		t.Fatalf("toc = %+v", pub.TOC)
	}
}

func TestReadResourceDeobfuscatesIDPFFonts(t *testing.T) {
	uid := "urn:uuid:12345678-1234-4234-8234-123456789abc"
	font := bytes.Repeat([]byte("FONTDATA"), 200)
	key := sha1.Sum([]byte(uid))
	obfuscated := append([]byte(nil), font...)
	for i := 0; i < 1040; i++ {
		obfuscated[i] ^= key[i%len(key)]
	}
	file := writeTestEpub(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"META-INF/encryption.xml": `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
  <enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/>
    <enc:CipherData><enc:CipherReference URI="OEBPS/fonts/body.otf"/></enc:CipherData></enc:EncryptedData>
</encryption>`,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="uid"> ` + uid + ` </dc:identifier></metadata>
  <manifest>
    <item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
    <item id="f" href="fonts/body.otf" media-type="font/otf"/>
  </manifest>
  <spine><itemref idref="c1"/></spine>
</package>`,
		"OEBPS/c1.xhtml":       `<html xmlns="http://www.w3.org/1999/xhtml"><body/></html>`,
		"OEBPS/fonts/body.otf": string(obfuscated),
	})
	pub, err := OpenPublication(file)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Encrypted {
		t.Fatal("font obfuscation alone is not DRM")
	}
	got, err := pub.ReadResource(file, "OEBPS/fonts/body.otf")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, font) {
		t.Fatal("font was not deobfuscated")
	}
}

func TestOpenPublicationReportsDRM(t *testing.T) {
	file := writeTestEpub(t, map[string]string{
		"META-INF/container.xml": testContainer,
		"META-INF/encryption.xml": `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
  <enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.w3.org/2001/04/xmlenc#aes128-cbc"/>
    <enc:CipherData><enc:CipherReference URI="OEBPS/c1.xhtml"/></enc:CipherData></enc:EncryptedData>
</encryption>`,
		"OEBPS/content.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata/>
  <manifest><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="c1"/></spine>
</package>`,
		"OEBPS/c1.xhtml": `encrypted`,
	})
	pub, err := OpenPublication(file)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.Encrypted {
		t.Fatal("Encrypted = false, want true")
	}
}

func TestIsReferenceSection(t *testing.T) {
	for name, tc := range map[string]struct {
		head string
		want bool
	}{
		"type on the body":          {`<body epub:type="backmatter endnotes"><p>1</p>`, true},
		"type on an inner section":  {`<body epub:type="backmatter"><section id="i" epub:type="index">`, true},
		"chapter":                   {`<body epub:type="bodymatter"><section epub:type="chapter">`, false},
		"afterword is read through": {`<body epub:type="backmatter"><section epub:type="afterword">`, false},
		"notes at a chapter's end":  {`<body epub:type="bodymatter"><section epub:type="chapter"><p>x</p></section><section epub:type="footnotes">`, false},
		"no types":                  {`<body><h1>Index</h1>`, false},
	} {
		if got := isReferenceSection([]byte(tc.head)); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
