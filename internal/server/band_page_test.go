// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"strings"
	"testing"
)

func TestServer_BandPageRoute(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	rec := f.do("GET", "/band", "", f.memberC)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `id="band-members"`) {
		t.Fatalf("GET /band = %d", rec.Code)
	}
}
