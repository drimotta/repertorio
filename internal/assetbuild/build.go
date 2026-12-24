// SPDX-License-Identifier: AGPL-3.0-or-later

// Package assetbuild minifies and content-hashes frontend CSS and JS assets
// using esbuild, emits a manifest.json mapping logical URLs to fingerprinted
// filenames, and copies non-compiled static files (such as fonts) to the
// output directory.
package assetbuild

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

// metafile mirrors the subset of esbuild's metafile JSON needed to map
// logical source entrypoints to their content-hashed output filenames.
type metafile struct {
	Outputs map[string]struct {
		EntryPoint string `json:"entryPoint"`
	} `json:"outputs"`
}

// Build cleans outDir, minifies and fingerprints all top-level .css and .js
// files from srcDir using esbuild, copies remaining static files (such as
// fonts), and writes manifest.json into outDir.
//
// Using esbuild's Go API avoids introducing Node.js or npm into the build
// while providing full JS identifier mangling, syntax/whitespace minification,
// CSS compression, and deterministic content hashes in output filenames.
func Build(srcDir, outDir string) (map[string]string, error) {
	absSrc, err := filepath.Abs(srcDir)
	if err != nil {
		return nil, fmt.Errorf("resolve srcDir: %w", err)
	}
	// esbuild reports entry points by their real path, so resolve symlinks
	// (e.g. macOS /var -> /private/var) to keep manifest keys relative to
	// srcDir. WalkDir also does not descend into a root that is a symlink.
	absSrc, err = filepath.EvalSymlinks(absSrc)
	if err != nil {
		return nil, fmt.Errorf("resolve srcDir symlinks: %w", err)
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return nil, fmt.Errorf("resolve outDir: %w", err)
	}

	if err := os.RemoveAll(absOut); err != nil {
		return nil, fmt.Errorf("clean outDir: %w", err)
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		return nil, fmt.Errorf("create outDir: %w", err)
	}

	var entryPoints []string
	var copyFiles []string

	err = filepath.WalkDir(absSrc, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".js" || ext == ".css" {
			entryPoints = append(entryPoints, p)
		} else {
			copyFiles = append(copyFiles, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan srcDir: %w", err)
	}

	manifest := make(map[string]string)

	if len(entryPoints) > 0 {
		// Bundle is intentionally false: the app uses classic deferred scripts
		// sharing globals on window and relative @font-face URLs in styles.css,
		// so each file is minified and hashed independently without bundling.
		res := api.Build(api.BuildOptions{
			EntryPoints:       entryPoints,
			Outdir:            absOut,
			Outbase:           absSrc,
			EntryNames:        "[name]-[hash]",
			Bundle:            false,
			MinifyWhitespace:  true,
			MinifyIdentifiers: true,
			MinifySyntax:      true,
			Metafile:          true,
			Write:             true,
		})
		if len(res.Errors) > 0 {
			return nil, fmt.Errorf("esbuild failed: %s", res.Errors[0].Text)
		}

		var meta metafile
		if err := json.Unmarshal([]byte(res.Metafile), &meta); err != nil {
			return nil, fmt.Errorf("parse esbuild metafile: %w", err)
		}

		for outPath, info := range meta.Outputs {
			if info.EntryPoint == "" {
				continue
			}
			absOutFile, err := filepath.Abs(outPath)
			if err != nil {
				return nil, err
			}
			absEntryFile, err := filepath.Abs(info.EntryPoint)
			if err != nil {
				return nil, err
			}
			relOut, err := filepath.Rel(absOut, absOutFile)
			if err != nil {
				return nil, err
			}
			relSrc, err := filepath.Rel(absSrc, absEntryFile)
			if err != nil {
				return nil, err
			}
			manifest["/"+filepath.ToSlash(relSrc)] = "/" + filepath.ToSlash(relOut)
		}
	}

	for _, srcFile := range copyFiles {
		rel, err := filepath.Rel(absSrc, srcFile)
		if err != nil {
			return nil, err
		}
		dstFile := filepath.Join(absOut, rel)
		if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(srcFile)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(dstFile, data, 0o644); err != nil {
			return nil, err
		}
	}

	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	manifestJSON = append(manifestJSON, '\n')
	if err := os.WriteFile(filepath.Join(absOut, "manifest.json"), manifestJSON, 0o644); err != nil {
		return nil, fmt.Errorf("write manifest.json: %w", err)
	}

	return manifest, nil
}
