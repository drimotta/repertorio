// SPDX-License-Identifier: AGPL-3.0-or-later

// Command assetbuild invokes esbuild via internal/assetbuild to produce
// minified, content-hashed static assets and a manifest.json at make time.
package main

import (
	"flag"
	"log"

	"software.drimotta.dev/repertorio/internal/assetbuild"
)

func main() {
	inDir := flag.String("in", "cmd/repertorio/web", "Source directory containing web assets")
	outDir := flag.String("out", "cmd/repertorio/dist", "Output directory for minified, hashed assets")
	flag.Parse()

	manifest, err := assetbuild.Build(*inDir, *outDir)
	if err != nil {
		log.Fatalf("assetbuild: %v", err)
	}
	log.Printf("assetbuild: built %d fingerprinted assets in %s", len(manifest), *outDir)
}
