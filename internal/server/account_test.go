// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/server"
)

// failingMailer stands for an SMTP relay that is down.
type failingMailer struct{}

func (failingMailer) Send(context.Context, mailer.Message) error { return errors.New("relay down") }

// newAccountFixture is the band fixture with a mailer that records messages.
func newAccountFixture(t *testing.T) (bandFixture, *spyMailer) {
	t.Helper()
	f, spy := newBandFixture(t), &spyMailer{}
	f.h = server.New(f.st, nil).WithAuthRequired(true).WithMailer(spy).WithBaseURL("https://repertorio.test").Handler()
	return f, spy
}

func TestServer_AccountRequiresSession(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)
	for path, method := range map[string]string{
		"/api/account/profile": "PUT", "/api/account/language": "PUT",
		"/api/account/password": "PUT", "/api/account/email": "POST",
	} {
		if rec := f.do(method, path, `{}`, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s signed out = %d, want 401", method, path, rec.Code)
		}
	}
}

func TestServer_UpdateProfileAndLanguage(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)

	rec := f.do("PUT", "/api/account/profile", `{"name":"Arnaldo Baptista","phone":"+5511911112222"}`, f.memberC)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Arnaldo Baptista"`) {
		t.Fatalf("update profile = %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("PUT", "/api/account/language", `{"locale":"es"}`, f.memberC); rec.Code != http.StatusOK {
		t.Fatalf("update language = %d %s", rec.Code, rec.Body)
	}
	me := f.do("GET", "/api/auth/me", "", f.memberC).Body.String()
	for _, want := range []string{`"name":"Arnaldo Baptista"`, `"phone":"+5511911112222"`, `"locale":"es"`} {
		if !strings.Contains(me, want) {
			t.Errorf("/api/auth/me is missing %s: %s", want, me)
		}
	}
	// The next device learns the language as soon as the user signs in there.
	login := f.do("POST", "/api/auth/login", `{"email":"member@example.com","password":"Str0ng!Pass"}`, nil)
	if !strings.Contains(login.Body.String(), `"locale":"es"`) {
		t.Errorf("login response is missing the language: %s", login.Body)
	}
}

func TestServer_AccountErrors(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)
	password := func(current, next, confirm string) string {
		return `{"currentPassword":"` + current + `","newPassword":"` + next + `","passwordConfirm":"` + confirm + `"}`
	}
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		field, key               string
	}{
		{"malformed profile", "PUT", "profile", `{`, 400, "", "http.bad_request"},
		{"blank name", "PUT", "profile", `{"name":" "}`, 400, "name", "signup.name_required"},
		{"bad phone", "PUT", "profile", `{"name":"A","phone":"abc"}`, 400, "phone", "signup.phone_invalid"},
		{"malformed language", "PUT", "language", `{`, 400, "", "http.bad_request"},
		{"unknown language", "PUT", "language", `{"locale":"fr"}`, 400, "locale", "settings.language_invalid"},
		{"malformed password", "PUT", "password", `{`, 400, "", "http.bad_request"},
		{"mismatch", "PUT", "password", password("Str0ng!Pass", "N3w!Password", "other"), 400, "passwordConfirm", "signup.password_mismatch"},
		{"weak password", "PUT", "password", password("Str0ng!Pass", "weak", "weak"), 400, "newPassword", "signup.password_weak"},
		{"wrong password", "PUT", "password", password("nope", "N3w!Password", "N3w!Password"), 403, "currentPassword", "settings.password_wrong"},
		{"malformed email", "POST", "email", `{`, 400, "", "http.bad_request"},
		{"bad email", "POST", "email", `{"email":"x","currentPassword":"Str0ng!Pass"}`, 400, "email", "signup.email_invalid"},
		{"same email", "POST", "email", `{"email":"member@example.com","currentPassword":"Str0ng!Pass"}`, 400, "email", "settings.email_same"},
		{"taken email", "POST", "email", `{"email":"owner@example.com","currentPassword":"Str0ng!Pass"}`, 409, "email", "signup.email_taken"},
		{"email with wrong password", "POST", "email", `{"email":"n@example.com","currentPassword":"nope"}`, 403, "currentPassword", "settings.password_wrong"},
	} {
		rec := f.do(tc.method, "/api/account/"+tc.path, tc.body, f.memberC)
		body := rec.Body.String()
		if rec.Code != tc.status || !strings.Contains(body, i18n.T("en", tc.key)) || !strings.Contains(body, `"field":"`+tc.field+`"`) {
			t.Errorf("%s = %d %s, want %d %q on %q", tc.name, rec.Code, body, tc.status, tc.key, tc.field)
		}
	}
}

func TestServer_ChangePasswordKeepsThisSession(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)
	elsewhere := loginAs(t, f.h, f.member.Email, "Str0ng!Pass")

	rec := f.do("PUT", "/api/account/password",
		`{"currentPassword":"Str0ng!Pass","newPassword":"N3w!Password","passwordConfirm":"N3w!Password"}`, f.memberC)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password = %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("GET", "/api/auth/me", "", f.memberC); rec.Code != http.StatusOK {
		t.Errorf("this session = %d, want it kept", rec.Code)
	}
	if rec := f.do("GET", "/api/auth/me", "", elsewhere); rec.Code != http.StatusUnauthorized {
		t.Errorf("other session = %d, want 401", rec.Code)
	}
	loginAs(t, f.h, f.member.Email, "N3w!Password")
}

func TestServer_EmailChangeFlow(t *testing.T) {
	t.Parallel()
	f, spy := newAccountFixture(t)

	rec := f.do("POST", "/api/account/email", `{"email":"New@Example.com","currentPassword":"Str0ng!Pass"}`, f.memberC)
	if rec.Code != http.StatusOK {
		t.Fatalf("request email change = %d %s", rec.Code, rec.Body)
	}
	msgs := spy.messages()
	if len(msgs) != 1 || msgs[0].To != "new@example.com" || msgs[0].Subject != i18n.T("en", "settings.confirm_email_subject") {
		t.Fatalf("sent messages = %+v, want one to the new address", msgs)
	}
	link := regexp.MustCompile(`https://repertorio\.test(/confirm-email/([0-9a-f]+))`).FindStringSubmatch(msgs[0].Body)
	if link == nil {
		t.Fatalf("message has no confirmation link:\n%s", msgs[0].Body)
	}
	confirm := `{"token":"` + link[2] + `"}`

	// Mail scanners open links, so viewing the page must not confirm anything.
	page := f.do("GET", link[1], "", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="confirm-email-form"`) || !strings.Contains(page.Body.String(), "new@example.com") {
		t.Fatalf("confirmation page = %d %s", page.Code, page.Body)
	}
	if page.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("the page address holds a secret and must not be sent as a referrer")
	}
	loginAs(t, f.h, "member@example.com", "Str0ng!Pass")

	// The link may be opened on a device that is not signed in.
	if rec := f.do("POST", "/api/auth/confirm-email", confirm, nil); rec.Code != http.StatusOK {
		t.Fatalf("confirm = %d %s", rec.Code, rec.Body)
	}
	loginAs(t, f.h, "new@example.com", "Str0ng!Pass")

	if rec := f.do("POST", "/api/auth/confirm-email", confirm, nil); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), i18n.T("en", "settings.confirm_invalid")) {
		t.Errorf("second confirm = %d %s", rec.Code, rec.Body)
	}
	if page := f.do("GET", link[1], "", nil); strings.Contains(page.Body.String(), `id="confirm-email-form"`) {
		t.Error("a used link still offers the confirmation form")
	}
}

func TestServer_EmailChangeNeedsWorkingMailer(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)
	body := `{"email":"new@example.com","currentPassword":"Str0ng!Pass"}`

	f.h = server.New(f.st, nil).WithAuthRequired(true).Handler()
	if rec := f.do("POST", "/api/account/email", body, f.memberC); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), i18n.T("en", "settings.email_unavailable")) {
		t.Errorf("without a mailer = %d %s", rec.Code, rec.Body)
	}
	f.h = server.New(f.st, nil).WithAuthRequired(true).WithMailer(failingMailer{}).Handler()
	if rec := f.do("POST", "/api/account/email", body, f.memberC); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), i18n.T("en", "settings.email_send_failed")) {
		t.Errorf("with a failing mailer = %d %s", rec.Code, rec.Body)
	}
}

// TestServer_AccountPasswordGuessesAreLimited checks that a borrowed session
// cannot be used to guess the password, one user at a time.
func TestServer_AccountPasswordGuessesAreLimited(t *testing.T) {
	t.Parallel()
	f, _ := newAccountFixture(t)
	guess := `{"currentPassword":"nope","newPassword":"N3w!Password","passwordConfirm":"N3w!Password"}`
	for i := range 5 {
		if rec := f.do("PUT", "/api/account/password", guess, f.memberC); rec.Code != http.StatusForbidden {
			t.Fatalf("guess %d = %d, want 403", i+1, rec.Code)
		}
	}
	if rec := f.do("PUT", "/api/account/password", guess, f.memberC); rec.Code != http.StatusTooManyRequests {
		t.Errorf("sixth guess = %d, want 429", rec.Code)
	}
	if rec := f.do("POST", "/api/account/email", `{"email":"n@example.com","currentPassword":"nope"}`, f.memberC); rec.Code != http.StatusTooManyRequests {
		t.Errorf("guess through the email form = %d, want 429", rec.Code)
	}
	if rec := f.do("PUT", "/api/account/password", guess, f.ownerC); rec.Code != http.StatusForbidden {
		t.Errorf("another user = %d, want 403", rec.Code)
	}
}
