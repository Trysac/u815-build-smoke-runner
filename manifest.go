package buildsmokerunner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxManifestFiles = 100000

var commitRe = regexp.MustCompile(`^[a-fA-F0-9]{7,40}$`)

// ManifestFile is one file of a build with its SHA-256.
type ManifestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Manifest is the build-manifest.v1 document (contract C7).
type Manifest struct {
	Version     string         `json:"version"`
	Commit      string         `json:"commit"`
	Engine      string         `json:"engine"`
	Platform    string         `json:"platform"`
	Date        string         `json:"date"`
	Files       []ManifestFile `json:"files"`
	BootMarkers []string       `json:"boot_markers"`
}

// ManifestOptions are the descriptive fields of a manifest.
type ManifestOptions struct {
	Version     string
	Commit      string
	Engine      string
	Platform    string
	BootMarkers []string
}

// BuildManifest describes the regular files of a build folder. Links are skipped.
// An empty folder is an [Error] with code empty-input (exit 3). The result is
// validated against build-manifest.v1 before it is returned.
func BuildManifest(root string, o ManifestOptions, now time.Time) (*Manifest, error) {
	if o.Version == "" || len(o.Version) > 60 {
		return nil, newErr(CodeManifestInvalid, "version must be 1 to 60 characters")
	}
	if !commitRe.MatchString(o.Commit) {
		return nil, newErr(CodeManifestInvalid, "commit must be 7 to 40 hexadecimal characters")
	}
	if o.Engine != EngineUnity && o.Engine != EngineUnreal {
		return nil, newErr(CodeManifestInvalid, "engine must be unity or unreal")
	}
	if o.Platform == "" || len(o.Platform) > 60 {
		return nil, newErr(CodeManifestInvalid, "platform must be 1 to 60 characters")
	}
	if len(o.BootMarkers) > 50 {
		return nil, newErr(CodeManifestInvalid, "more than 50 boot markers")
	}
	for _, b := range o.BootMarkers {
		if b == "" || len(b) > 200 || strings.ContainsAny(b, "\r\n") {
			return nil, newErr(CodeManifestInvalid, "a boot marker is empty, too long or has a line break")
		}
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, newErr(CodeManifestInvalid, "build folder not found")
	}
	files := []ManifestFile{}
	err = filepath.WalkDir(root, func(p string, de fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if !de.Type().IsRegular() {
			return nil
		}
		if len(files) >= maxManifestFiles {
			return newErr(CodeLimit, "more than %d files", maxManifestFiles)
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		sum, herr := hashFile(p)
		if herr != nil {
			return herr
		}
		files = append(files, ManifestFile{Path: filepath.ToSlash(rel), SHA256: sum})
		return nil
	})
	if err != nil {
		var le *Error
		if errors.As(err, &le) {
			return nil, le
		}
		return nil, newErr(CodeIO, "the build folder could not be read")
	}
	if len(files) == 0 {
		return nil, newErr(CodeEmptyInput, "the build folder has no files; nothing to describe")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	m := &Manifest{Version: o.Version, Commit: strings.ToLower(o.Commit), Engine: o.Engine, Platform: o.Platform}
	m.Date = now.UTC().Format(time.RFC3339)
	m.Files = files
	m.BootMarkers = append([]string{}, o.BootMarkers...)
	data, _ := json.Marshal(m)
	if err := ValidateBuildManifest(data); err != nil {
		return nil, newErr(CodeManifestInvalid, "the manifest does not validate against build-manifest.v1: %s", err)
	}
	return m, nil
}
