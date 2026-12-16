package authn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Simulate a 5-minute IdP token inside a 15-minute application session.
type refreshFixture struct {
	*UserResolver
	idp     *fakeIDP
	start   time.Time
	elapsed int64
	req     *http.Request
	nonce   string
}

const firstRefresh = "refresh-one"

func renewableLogin(t *testing.T, f *fakeIDP, enabled bool, refresh string) *refreshFixture {
	t.Helper()
	r := oidcResolver(f)
	r.cfg.Auth.Session.TTLSeconds = 900
	r.cfg.Auth.Providers[1].RefreshEnabled = enabled
	fx := &refreshFixture{UserResolver: r, idp: f, start: time.Now().Truncate(time.Second), req: httptest.NewRequest("GET", "/api/session", nil)}
	r.clock = func() time.Time { return fx.start.Add(time.Duration(fx.elapsed) * time.Second) }
	r.sessions = NewSessionServiceWithClock(r.cfg, r.clock)
	callback := oidcAttempt(t, f, r, map[string]any{"exp": fx.start.Unix() + 300}, false)
	code := callback.URL.Query().Get("code")
	f.mu.Lock()
	login := f.codes[code]
	fx.nonce = login.nonce
	login.refresh = refresh
	f.codes[code] = login
	f.mu.Unlock()
	value, _, err := r.CompleteOIDC(callback, "company")
	if err != nil {
		t.Fatal(err)
	}
	cookie := (&http.Response{Header: http.Header{"Set-Cookie": []string{r.SessionCookie(value)}}}).Cookies()[0]
	if !cookie.HttpOnly || cookie.MaxAge != 900 || strings.Contains(value, firstRefresh) {
		t.Fatal("unexpected session cookie")
	}
	fx.req.AddCookie(cookie)
	t.Cleanup(func() { r.ForgetSession(fx.req) })
	return fx
}

func (fx *refreshFixture) provide(key string, login fakeLogin) {
	fx.idp.mu.Lock()
	defer fx.idp.mu.Unlock()
	fx.idp.codes[key] = login
}

func (fx *refreshFixture) authenticate(t *testing.T) RequestIdentity {
	t.Helper()
	i, f := fx.Authenticate(fx.req)
	if f != nil {
		t.Fatal(f)
	}
	return i
}

func (fx *refreshFixture) expectFailure(t *testing.T, code string) {
	t.Helper()
	i, f := fx.Authenticate(fx.req)
	if i.evidence != nil || f == nil || f.Code != code {
		t.Fatalf("expected %s, got %v", code, f)
	}
}

func TestOIDCRenewalRotatesRefreshesGroupsAndCapsLifetime(t *testing.T) {
	f := newIDP(t)
	fx := renewableLogin(t, f, true, firstRefresh)
	now := fx.start.Unix()
	fx.elapsed = 269
	first := fx.authenticate(t)
	if first.evidence.ExpiresAt != now+300 || len(first.evidence.Claims["/groups"]) != 1 {
		t.Fatal("unexpected initial evidence")
	}
	fx.provide(firstRefresh, fakeLogin{changes: map[string]any{"exp": now + 570, "groups": nil, "nonce": nil, "name": "New name"}, refresh: "refresh-two"})
	fx.elapsed = 270
	// Concurrent API requests and tabs must consume a rotating grant once.
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			i, failure := fx.Authenticate(fx.req.Clone(context.Background()))
			if failure != nil {
				t.Errorf("concurrent renewal: %v", failure)
				return
			}
			user, failure := fx.Resolve(i)
			if failure != nil || len(user.Profile.Groups) != 0 || user.Profile.DisplayName != "New name" || user.ExpiresAt != now+570 || i.evidence.IssuedAt != now {
				t.Error("identity was not renewed from fresh claims")
			}
			data, _ := json.Marshal(i.evidence)
			if strings.Contains(string(data), "refresh-") || strings.Contains(string(data), "must-not-reach-browser") {
				t.Error("grant leaked into task evidence")
			}
		})
	}
	wg.Wait()
	if !slices.Equal(f.refreshes, []string{firstRefresh}) {
		t.Fatalf("got %d refresh grants", len(f.refreshes))
	}
	if first.evidence.ExpiresAt != now+300 || len(first.evidence.Claims["/groups"]) != 1 {
		t.Fatal("existing task evidence mutated")
	}
	// Activity can resume after the previous ID token expired. An omitted
	// replacement refresh token means that the current one is still valid.
	fx.elapsed = 599
	fx.provide("refresh-two", fakeLogin{nonce: fx.nonce, changes: map[string]any{"exp": now + 800}})
	second := fx.authenticate(t)
	if second.evidence.ExpiresAt != now+800 || len(second.evidence.Claims["/groups"]) != 1 {
		t.Fatal("second renewal failed")
	}
	fx.elapsed = 790
	fx.provide("refresh-two", fakeLogin{nonce: fx.nonce, changes: map[string]any{"exp": now + 2000}})
	last := fx.authenticate(t)
	if last.evidence.ExpiresAt != now+900 || last.evidence.IssuedAt != now {
		t.Fatal("renewal extended absolute lifetime")
	}
	fx.elapsed = 899
	fx.authenticate(t)
	fx.elapsed = 900
	fx.expectFailure(t, "invalid_session")
	if !slices.Equal(f.refreshes, []string{firstRefresh, "refresh-two", "refresh-two"}) {
		t.Fatal("unexpected grant reuse or rotation")
	}
}

func TestOIDCRenewalRejectsUntrustedResponses(t *testing.T) {
	f := newIDP(t)
	for _, tc := range []struct {
		name  string
		login fakeLogin
	}{
		{"missing ID token", fakeLogin{omitID: true}},
		{"signature", fakeLogin{wrongKey: true}},
		{"subject", fakeLogin{changes: map[string]any{"sub": "bob"}}},
		{"issuer", fakeLogin{changes: map[string]any{"iss": "https://other.invalid"}}},
		{"audience", fakeLogin{changes: map[string]any{"aud": "other"}}},
		{"audience expanded", fakeLogin{changes: map[string]any{"aud": []string{"app", "other"}, "azp": "app"}}},
		{"azp", fakeLogin{changes: map[string]any{"azp": "other"}}},
		{"nonce", fakeLogin{nonce: "different"}},
		{"expired", fakeLogin{changes: map[string]any{"exp": time.Now().Unix()}}},
		{"malformed groups", fakeLogin{changes: map[string]any{"groups": []any{7}}}},
		{"oversize evidence", fakeLogin{changes: map[string]any{"groups": strings.Split(strings.Repeat(strings.Repeat("x", 230)+",", 15), ",")}}},
		{"oversize rotation", fakeLogin{refresh: strings.Repeat("x", maxRefreshBytes+1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := renewableLogin(t, f, true, firstRefresh)
			login := tc.login
			if login.nonce == "" {
				login.nonce = fx.nonce
			}
			fx.provide(firstRefresh, login)
			fx.elapsed = 275
			fx.expectFailure(t, "invalid_session")
			fx.expectFailure(t, "invalid_session")
		})
	}
}

func TestOIDCRenewalUnavailableAndRevoked(t *testing.T) {
	f := newIDP(t)
	fx := renewableLogin(t, f, true, firstRefresh)
	f.mu.Lock()
	f.outage = true
	f.mu.Unlock()
	fx.elapsed = 298
	fx.authenticate(t)
	fx.elapsed = 300
	fx.expectFailure(t, "provider_unavailable")
	f.mu.Lock()
	f.outage = false
	f.mu.Unlock()
	fx.provide(firstRefresh, fakeLogin{nonce: fx.nonce, changes: map[string]any{"exp": fx.start.Unix() + 600}})
	fx.elapsed = 304
	fx.authenticate(t)
	fx.elapsed = 600
	// The provider no longer accepts this grant.
	fx.expectFailure(t, "invalid_session")
	fx.expectFailure(t, "invalid_session")
	if len(f.refreshes) != 2 {
		t.Fatal("replayed a rejected grant")
	}
}

func TestLogoutDuringOIDCRenewal(t *testing.T) {
	f := newIDP(t)
	fx := renewableLogin(t, f, true, firstRefresh)
	fx.elapsed = 300
	fx.provide(firstRefresh, fakeLogin{nonce: fx.nonce, refresh: "rotated"})
	// Drop the local handle while the exchange is in flight. Its successful
	// response must neither authorize the waiting request nor restore the login.
	f.mu.Lock()
	f.onRefresh = func() { fx.ForgetSession(fx.req) }
	f.mu.Unlock()
	fx.expectFailure(t, "invalid_session")
	fx.expectFailure(t, "invalid_session")
}

func TestOIDCRenewalLifecycle(t *testing.T) {
	f := newIDP(t)
	for _, tc := range []struct {
		name    string
		enabled bool
		token   string
	}{
		{"disabled", false, firstRefresh}, {"no refresh token", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := renewableLogin(t, f, tc.enabled, tc.token)
			fx.authenticate(t)
			fx.elapsed = 300
			fx.expectFailure(t, "invalid_session")
		})
	}
	fx := renewableLogin(t, f, true, firstRefresh)
	fx.authenticate(t)
	if _, failure := NewUserResolver(fx.cfg).Authenticate(fx.req); failure == nil {
		t.Fatal("accepted handle without server state")
	}
	bad := fx.req.Clone(context.Background())
	bad.Header.Set("Cookie", bad.Header.Get("Cookie")+"tampered")
	if _, failure := fx.Authenticate(bad); failure == nil {
		t.Fatal("accepted altered handle")
	}
	fx.ForgetSession(fx.req)
	fx.expectFailure(t, "invalid_session")
	fx = renewableLogin(t, f, true, firstRefresh)
	fx.cfg.Auth.Providers[1].ClientID = "changed"
	fx.elapsed = 301
	fx.expectFailure(t, "invalid_session")
	if len(f.refreshes) != 0 {
		t.Fatal("unexpected token exchange")
	}
}
