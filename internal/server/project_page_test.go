// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"strings"
	"testing"
)

func TestServer_ProjectsPageRoute(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	rec := f.do("GET", "/projects", "", f.memberC)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `id="projects-content"`) {
		t.Fatalf("GET /projects = %d", rec.Code)
	}
}
