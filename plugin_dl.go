package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"sync"
)

// Plugin embedded in the binary: a reader (or a person in the reader's browser)
// downloads it from the server with a single link -- no cable and no MTP on Android.
// "all:" -- without it embed skips files starting with "_", i.e. _meta.lua.
//
//go:embed all:plugin/koligilo.koplugin
var pluginFS embed.FS

// We build the plugin zip once per process: the sha256 that the server gives the reader
// during sync (self-update, TASK-39) must match, byte for byte, what
// /koligilo.koplugin.zip serves afterwards.
var (
	pluginZipOnce sync.Once
	pluginZipData []byte
	pluginZipSHA  string
	pluginZipErr  error
)

func buildPluginZip() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := fs.WalkDir(pluginFS, "plugin", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := p[len("plugin/"):] // koligilo.koplugin/…
		f, err := zw.Create(path.Clean(rel))
		if err != nil {
			return err
		}
		b, err := pluginFS.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func pluginZip() ([]byte, string, error) {
	pluginZipOnce.Do(func() {
		pluginZipData, pluginZipErr = buildPluginZip()
		if pluginZipErr == nil {
			sum := sha256.Sum256(pluginZipData)
			pluginZipSHA = hex.EncodeToString(sum[:])
		}
	})
	return pluginZipData, pluginZipSHA, pluginZipErr
}

// selfUpdateInfo is the pointer for a reader that itself reported consent to updating
// koligilo (?self_update=1). The version comes from _meta.lua of the embedded plugin -- from the
// same file the reader will see after installation -- and not from the server's Version constant.
func selfUpdateInfo() map[string]any {
	b, sha, err := pluginZip()
	if err != nil {
		return nil
	}
	ver := embeddedVersion()
	if ver == "" {
		return nil
	}
	return map[string]any{"version": ver, "sha256": sha, "size": len(b), "url": "/koligilo.koplugin.zip"}
}

// embeddedVersion: version of the embedded plugin that the server offers to readers. It is a variable only so
// that tests of the "stable / beta channel" behaviour do not depend on the number we happen to be building under.
var embeddedVersion = embeddedPluginVersion

// embeddedPluginVersion is the version from _meta.lua of the embedded plugin ("" when unreadable).
// The panel compares plugin versions on readers against it (TASK-49).
func embeddedPluginVersion() string {
	meta, err := pluginFS.ReadFile("plugin/koligilo.koplugin/_meta.lua")
	if err != nil {
		return ""
	}
	return parsePluginMeta(string(meta)).Version
}

func servePluginZip(w http.ResponseWriter, r *http.Request) {
	b, _, err := pluginZip()
	if err != nil {
		http.Error(w, "nie udało się spakować pluginu", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="koligilo.koplugin-`+Version+`.zip"`)
	w.Write(b)
}
