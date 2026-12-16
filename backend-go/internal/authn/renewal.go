package authn

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	oidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/k3rnl/cagnard/backend-go/internal/config"
	"golang.org/x/oauth2"
)

const (
	renewalPrefix   = "r1."
	maxRenewals     = 4096
	maxRefreshBytes = 16 << 10
)

// A renewable cookie only contains a protected random handle. Keeping it stable
// avoids competing Set-Cookie responses across tabs and keeps rotating refresh
// tokens out of browsers, request identities and background tasks.
type renewalStore struct {
	mu      sync.Mutex
	entries map[string]*renewal
}

type renewal struct {
	// One exchange per login at a time, including when a provider rotates tokens.
	gate                  chan struct{}
	timer                 *time.Timer
	runtime               *oidcRuntime
	client                *oauth2.Config
	nonce, refresh        string
	identity              oidcIdentity
	deadline, nextAttempt int64
}

func (s *renewalStore) get(id string) *renewal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entries[id]
}

func (s *renewalStore) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g := s.entries[id]; g != nil {
		delete(s.entries, id)
		g.timer.Stop()
	}
}

// ForgetSession drops local renewal authority on logout or replacement login.
func (r *UserResolver) ForgetSession(req *http.Request) {
	cookie, err := req.Cookie(r.sessions.CookieName())
	if err != nil {
		return
	}
	handle, ok := strings.CutPrefix(cookie.Value, renewalPrefix)
	var id string
	if ok && r.sessions.codec.Decode(r.sessions.CookieName(), handle, &id) == nil {
		r.renewals.remove(id)
	}
}

func (r *UserResolver) startRenewal(identity oidcIdentity, client *oauth2.Config, rt *oidcRuntime, refresh, nonce string, deadline int64) (string, error) {
	if len(refresh) > maxRefreshBytes {
		return "", oidcError("session", "refresh_token_too_large")
	}
	id := randomToken()
	handle, err := r.sessions.codec.Encode(r.sessions.CookieName(), id)
	if err != nil {
		return "", oidcError("session", "cookie_encode_failed")
	}
	now := r.clock()
	g := &renewal{gate: make(chan struct{}, 1), client: client, runtime: rt, nonce: nonce, refresh: refresh, deadline: deadline}
	g.install(identity, now.Unix())
	s := &r.renewals
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]*renewal)
	}
	if len(s.entries) >= maxRenewals {
		return "", oidcError("session", "renewal_capacity_reached")
	}
	g.timer = time.AfterFunc(time.Unix(deadline, 0).Sub(now), func() { s.remove(id) })
	s.entries[id] = g
	return renewalPrefix + handle, nil
}

func (g *renewal) install(identity oidcIdentity, now int64) {
	g.identity = identity
	exp := identity.evidence.ExpiresAt
	// Renew on demand in the last tenth of the token lifetime (at most
	// 30 seconds early). Never refresh the final, TTL-limited interval.
	g.nextAttempt = exp
	if exp < g.deadline {
		g.nextAttempt -= min(30, (exp-now)/10)
	}
}

func refreshUnavailable() *Failure {
	return &Failure{"provider_unavailable", "SSO is temporarily unavailable; please try again"}
}

func (r *UserResolver) renewedEvidence(ctx context.Context, handle string) (sessionEvidence, *Failure) {
	var id string
	if r.sessions.codec.Decode(r.sessions.CookieName(), handle, &id) != nil {
		return sessionEvidence{}, invalidSession()
	}
	g := r.renewals.get(id)
	if g == nil {
		return sessionEvidence{}, invalidSession()
	}
	select {
	case g.gate <- struct{}{}:
		defer func() { <-g.gate }()
	case <-ctx.Done():
		return sessionEvidence{}, refreshUnavailable()
	}
	// Recheck after waiting for another tab. Logout or expiry may have won.
	if r.renewals.get(id) != g {
		return sessionEvidence{}, invalidSession()
	}
	now := r.clock().Unix()
	e := g.identity.evidence
	p, ok := r.provider(e.ProviderID)
	if !ok || p.Type != "oidc" || !p.RefreshEnabled || p.Issuer != e.Issuer ||
		e.Revision != r.revision(p, "") || now >= g.deadline ||
		g.deadline-e.IssuedAt > r.cfg.Auth.Session.TTLSeconds {
		r.renewals.remove(id)
		return sessionEvidence{}, invalidSession()
	}
	if now >= g.nextAttempt {
		failure, retry := r.refreshOIDC(g, p)
		if failure != nil {
			slog.Warn("authentication", "provider", p.ID, "outcome", "refresh_failed", "failure", failure)
			if !retry {
				r.renewals.remove(id)
				return sessionEvidence{}, invalidSession()
			}
			// A temporary outage never extends the current ID token.
			g.nextAttempt = r.clock().Unix() + 5
		}
	}
	if r.renewals.get(id) != g || r.clock().Unix() >= g.deadline {
		return sessionEvidence{}, invalidSession()
	}
	if r.clock().Unix() >= g.identity.evidence.ExpiresAt {
		return sessionEvidence{}, refreshUnavailable()
	}
	return g.identity.evidence, nil
}

// Finish an in-flight rotation even if the initiating browser request goes
// away. Other requests may still need the replacement token.
func (r *UserResolver) refreshOIDC(g *renewal, p config.AuthProviderConfig) (*oidcFailure, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctx = oidc.ClientContext(ctx, g.runtime.client)
	token, err := g.client.TokenSource(ctx, &oauth2.Token{RefreshToken: g.refresh}).Token()
	if err != nil {
		failure := diagnoseOIDC("refresh", err)
		var network net.Error
		retry := errors.As(err, &network) || failure.HTTPStatus == http.StatusTooManyRequests ||
			failure.HTTPStatus >= 500 || failure.Reason == "temporarily_unavailable" || failure.Reason == "server_error"
		return failure, retry
	}
	identity, err := r.verifyOIDC(ctx, p, g.runtime, token, g.nonce, &g.identity)
	if err != nil {
		return diagnoseOIDC("refresh", err), false
	}
	// Enforce the same evidence size limit on every new snapshot as at login.
	if _, err := r.sessions.Issue(identity.evidence); err != nil {
		return oidcError("refresh", "evidence_too_large"), false
	}
	if len(token.RefreshToken) > maxRefreshBytes {
		return oidcError("refresh", "refresh_token_too_large"), false
	}
	if token.RefreshToken != "" {
		g.refresh = token.RefreshToken
	}
	g.install(identity, r.clock().Unix())
	return nil, false
}
