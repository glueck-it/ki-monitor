package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Dateiendung und Teilnummer einer Modelldatei, z. B. "-00001-of-00002.gguf".
var modelSuffix = regexp.MustCompile(`(?i)(-\d{5}-of-\d{5})?\.gguf$`)

// modelLabel macht aus der Modellangabe einen lesbaren Namen. Ollama übergibt nur eine Prüfsumme
// (…/models/blobs/sha256-…); der Name steht in den Manifesten daneben.
func modelLabel(arg string) string {
	base := baseName(arg)
	digest, isBlob := strings.CutPrefix(base, "sha256-")
	if !isBlob {
		return modelSuffix.ReplaceAllString(base, "")
	}
	root := filepath.Join(filepath.Dir(filepath.Dir(arg)), "manifests")
	found := ""
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var manifest struct {
			Layers []struct{ MediaType, Digest string }
		}
		if json.Unmarshal(data, &manifest) != nil {
			return nil
		}
		for _, l := range manifest.Layers {
			if l.MediaType == "application/vnd.ollama.image.model" && l.Digest == "sha256:"+digest {
				found = baseName(filepath.Dir(p)) + ":" + filepath.Base(p)
				return fs.SkipAll
			}
		}
		return nil
	})
	if found == "" {
		return base[:min(len(base), 19)] + "…"
	}
	return found
}
