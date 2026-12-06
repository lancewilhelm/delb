package kosync

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPartialMD5(t *testing.T) {
	medium := bytes.Repeat([]byte{'_'}, 5100)
	copy(medium, bytes.Repeat([]byte{'a'}, 1024))
	copy(medium[1024:], bytes.Repeat([]byte{'b'}, 1024))
	copy(medium[4096:], bytes.Repeat([]byte{'c'}, 1024))
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"short", []byte("abc"), "900150983cd24fb0d6963f7d28e17f72"},
		{"multiple offsets and short tail", medium, "525d22db48700e19840bffb1186d8b95"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := partialMD5(bytes.NewReader(tc.data), int64(len(tc.data)))
			if err != nil || got != tc.want {
				t.Fatalf("partialMD5 = %q, %v; want %s", got, err, tc.want)
			}
		})
	}

	t.Run("sparse through final offset", func(t *testing.T) {
		f, err := os.Create(filepath.Join(t.TempDir(), "large.epub"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for offset, data := range map[int64]string{0: "intro", 1 << 14: "chapter", 1 << 20: "ending", 1 << 30: "last"} {
			if _, err := f.WriteAt([]byte(data), offset); err != nil {
				t.Fatal(err)
			}
		}
		got, err := partialMD5(f, 1<<30+4)
		if err != nil || got != "fe840bc94b5c752472e2cdb08c33ff85" {
			t.Fatalf("partialMD5 = %q, %v", got, err)
		}
	})
}
