package epub

import "testing"

func TestDocumentText(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"paragraphs": {
			`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Hidden</title><style>p{}</style></head><body><h1>One</h1><p>First
  <em>para</em>graph.</p><p>Second.</p></body></html>`,
			"One\nFirst paragraph.\nSecond.",
		},
		"empty XHTML tags": {
			`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title/><script src="x.js"/></head><body><p><a id="a"/>Kept.</p></body></html>`,
			"Kept.",
		},
		"tables, breaks, and images": {
			`<body>Loose<br/>line<table><tr><td>A</td><td>B</td></tr></table><img alt="A map" src="m.png"/><script>no()</script></body>`,
			"Loose\nline\nA B\n[Image: A map]",
		},
		"nothing": {`<body><img src="m.png"/></body>`, ""},
	} {
		got, err := DocumentText([]byte(tc.in))
		if err != nil || got != tc.want {
			t.Errorf("%s: DocumentText = %q, %v; want %q", name, got, err, tc.want)
		}
	}
}
