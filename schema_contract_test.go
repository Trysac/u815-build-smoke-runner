package buildsmokerunner

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// The embedded contracts are byte-for-byte copies of the originals; these are the hashes of the originals.
func TestEmbeddedContractsAreTheOriginals(t *testing.T) {
	want := map[string]string{
		"internal/schemas/c5-tool-report.v1.schema.json":    "f02112787ac614e62a795cd60e159a6399c6a4866e74eb1d4458455fc00cd3a2",
		"internal/schemas/c7-build-manifest.v1.schema.json": "e2c2abc828782f5343f575c3a096f2567b7658047168634535de769cab2190cf",
	}
	for name, sum := range want {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("%s is not the original contract", name)
		}
	}
}

func TestPathPatternWithLookahead(t *testing.T) {
	const pattern = `^(?![/\\])(?!.*\.\.)[^\\:]+$`
	cases := map[string]bool{
		"game.exe": true, "Data/level0": true, "a.b/c.d": true,
		"/abs": false, `\abs`: false, "../up": false, "a/../b": false, `a\b`: false, "C:x": false, "": false,
	}
	for val, want := range cases {
		got, err := matchPattern(pattern, val)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", val, got, err, want)
		}
	}
	for _, bad := range []string{"^(?!abc", "^(?![)x", "^(?!a)["} {
		if _, err := matchPattern(bad, "x"); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}
