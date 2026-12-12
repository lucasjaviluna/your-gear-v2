package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

type memoryKeys map[string]string

func (m memoryKeys) Get(ref string) (string, error) {
	if value := m[ref]; value != "" {
		return value, nil
	}
	return "", ErrKeyMissing
}

func (m memoryKeys) Set(ref, value string) error {
	m[ref] = value
	return nil
}

func TestChatGPTAccountLifecycle(t *testing.T) {
	profiles := Profiles{Dir: t.TempDir()}
	profile, err := profiles.AddChatGPT(t.Context(), "work", "")
	if err != nil {
		t.Fatal(err)
	}
	const clientID = "oaiapp_test"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwk := jose.JSONWebKey{Key: &key.PublicKey, KeyID: "fixture", Algorithm: "RS256", Use: "sig"}
	signer, err := jose.NewSigner(jose.SigningKey{
		Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: jwk.KeyID},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	attempts := make(chan url.Values, 1)
	var refreshments, revocations atomic.Int32
	var wrongSubject, wrongNonce, disableConsent, invalidRefresh atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer := "https://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/jwks.json":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer": issuer, "revocation_endpoint": issuer + "/api/accounts/oauth/revoke",
			})
		case "/api/accounts/oauth/revoke":
			revocations.Add(1)
			if r.FormValue("token") != "rotated-refresh" || r.FormValue("client_id") != clientID || r.FormValue("token_type_hint") != "refresh_token" {
				t.Error("unexpected revocation grant")
				w.WriteHeader(http.StatusBadRequest)
			}
		case "/api/accounts/oauth/token":
			if r.FormValue("client_id") != clientID || r.FormValue("resource") != chatGPTResource {
				t.Error("unexpected client or resource")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch r.FormValue("grant_type") {
			case "authorization_code":
				a := <-attempts
				hash := sha256.Sum256([]byte(r.FormValue("code_verifier")))
				if r.FormValue("redirect_uri") != a.Get("redirect_uri") ||
					base64.RawURLEncoding.EncodeToString(hash[:]) != a.Get("code_challenge") {
					t.Error("PKCE or callback URI changed on exchange")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				sub := "synthetic-account"
				if wrongSubject.Load() {
					sub = "different-account"
				}
				nonce := a.Get("nonce")
				if wrongNonce.Load() {
					nonce = "other-attempt"
				}
				claims, _ := json.Marshal(map[string]any{
					"iss": issuer, "aud": clientID, "sub": sub, "exp": time.Now().Add(time.Hour).Unix(),
					"iat": time.Now().Unix(), "nonce": nonce, "email": "user@example.invalid",
				})
				signed, err := signer.Sign(claims)
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				id, err := signed.CompactSerialize()
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				scope := requestedScopes
				if disableConsent.Load() {
					scope = "openid email"
				}
				_ = json.NewEncoder(w).Encode(tokens{
					Access: "synthetic-access", Refresh: "initial-refresh", ID: id, Seconds: 3600, Type: "Bearer", Scope: scope,
				})
			case "refresh_token":
				if r.FormValue("scope") != "" {
					t.Error("refresh should retain the existing grant")
				}
				if invalidRefresh.Load() {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				refreshments.Add(1)
				if r.FormValue("refresh_token") != "initial-refresh" {
					t.Error("refresh used the wrong grant")
				}
				_ = json.NewEncoder(w).Encode(tokens{Access: "rotated-access", Refresh: "rotated-refresh", Seconds: 3600, Type: "Bearer"})
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := &ChatGPT{dir: profiles.Dir, keys: memoryKeys{}, oauth: chatGPTOAuth{issuer: server.URL, http: server.Client()}}
	browser := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	var registeredHost, previousState string
	login := func(expectedID string, consent bool) (ChatGPTStatus, error) {
		t.Helper()
		return c.Login(t.Context(), profile, consent, func(local string) error {
			r, err := browser.Get(local)
			if err != nil {
				return err
			}
			r.Body.Close()
			authorization, err := r.Location()
			if err != nil {
				return err
			}
			params := authorization.Query()
			if params.Get("client_id") != expectedID || params.Get("resource") != chatGPTResource ||
				params.Get("code_challenge_method") != "S256" || params.Get("nonce") == "" ||
				params.Get("state") == "" || previousState == params.Get("state") {
				return errors.New("unexpected OAuth authorization parameters")
			}
			previousState = params.Get("state")
			if registeredHost == "" {
				registeredHost = params.Get("ext_agent_host_id")
			}
			if params.Get("ext_agent_host_id") != registeredHost || !hostIDPattern.MatchString(registeredHost) ||
				(expectedID == dynamicClient) != (params.Get("agent_name_hint") == "Your Gear V2") ||
				consent != (params.Get("prompt") == "consent") {
				return errors.New("host, agent name or consent mismatch")
			}
			if strings.Contains(local, "id_token") {
				return errors.New("the browser launcher received a token hint")
			}
			redirect := params.Get("redirect_uri")
			invalid, err := browser.Get(redirect + "?state=wrong&code=fake")
			if err != nil {
				return err
			}
			invalid.Body.Close()
			if invalid.StatusCode != http.StatusBadRequest {
				return errors.New("invalid callback state was accepted")
			}
			attempts <- params
			query := url.Values{"state": {params.Get("state")}, "code": {"synthetic-code"}}
			if expectedID == dynamicClient {
				query.Set("client_id", clientID)
			}
			callback, err := browser.Get(redirect + "?" + query.Encode())
			if err != nil {
				return err
			}
			defer callback.Body.Close()
			if callback.StatusCode != http.StatusOK {
				return errors.New("valid callback was rejected")
			}
			return nil
		})
	}

	if status, err := login(dynamicClient, false); err != nil || status.State != "conectado" || status.Account != "user@example.invalid" {
		t.Fatalf("first login: %+v, %v", status, err)
	}
	ciphertext, err := os.ReadFile(c.recordPath(profile))
	if err != nil || bytes.Contains(ciphertext, []byte("synthetic-access")) {
		t.Fatal("session was not stored in protected form")
	}
	wrongSubject.Store(true)
	if _, err := login(clientID, false); err == nil {
		t.Fatal("a different signed-in account replaced the saved identity")
	}
	wrongSubject.Store(false)
	wrongNonce.Store(true)
	if _, err := login(clientID, false); err == nil {
		t.Fatal("a signed token with the wrong nonce was accepted")
	}
	wrongNonce.Store(false)

	current, err := c.read(profile)
	if err != nil || current.Subject != "synthetic-account" {
		t.Fatalf("saved identity was lost: %v", err)
	}
	current.Expiry = time.Now().Add(-time.Minute)
	if err := c.save(profile, current, false); err != nil {
		t.Fatal(err)
	}
	restarted := &ChatGPT{dir: c.dir, keys: c.keys, oauth: c.oauth}
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			token, _, err := restarted.Access(t.Context(), profile)
			if err != nil || token != "rotated-access" {
				t.Errorf("refresh through restarted process: %v", err)
			}
		})
	}
	workers.Wait()
	if refreshments.Load() != 1 {
		t.Fatalf("rotating grant refreshed %d times", refreshments.Load())
	}
	if revoked, err := restarted.Logout(t.Context(), profile); err != nil || !revoked || revocations.Load() != 1 {
		t.Fatalf("logout: %v, %v", revoked, err)
	}
	if _, _, err := c.Access(t.Context(), profile); err == nil {
		t.Fatal("logged out account still permits access")
	}
	disableConsent.Store(true)
	if status, err := login(clientID, true); err != nil || status.State != "permiso de plan deshabilitado" {
		t.Fatalf("declined scope: %+v, %v", status, err)
	}
	if _, _, err := c.Access(t.Context(), profile); err == nil {
		t.Fatal("missing plan permission still permits access")
	}

	disableConsent.Store(false)
	if _, err := login(clientID, true); err != nil {
		t.Fatal(err)
	}
	current, err = c.read(profile)
	if err != nil {
		t.Fatal(err)
	}
	current.Expiry = time.Now().Add(-time.Minute)
	if err := c.save(profile, current, false); err != nil {
		t.Fatal(err)
	}
	invalidRefresh.Store(true)
	if _, _, err := c.Access(t.Context(), profile); err == nil {
		t.Fatal("invalid rotating grant permitted access")
	}
	current, err = c.read(profile)
	if err != nil || current.Tokens.Access != "" || current.ClientID != clientID {
		t.Fatal("revoked credential should be cleared while retaining registration")
	}
}

func TestChatGPTCallbackRejectsSwappedOrMissingClient(t *testing.T) {
	if got := parseCallback(url.Values{"code": {"a"}}, dynamicClient); got.err == nil {
		t.Fatal("new login requires the issued client ID")
	}
	if got := parseCallback(url.Values{"code": {"a"}, "client_id": {"oaiapp_other"}}, "oaiapp_saved"); got.err == nil {
		t.Fatal("returning login must retain its client")
	}
	if got := parseCallback(url.Values{"error": {"access_denied"}, "code": {"a"}}, "oaiapp_saved"); got.err == nil {
		t.Fatal("login exchanged a code despite denied consent")
	}
}

func TestChatGPTLoginCancelsLoopback(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	o := chatGPTOAuth{}
	reply, _, _, _, err := o.authorize(ctx, "", chatGPTRecord{}, false, func(string) error {
		cancel()
		return nil
	})
	if err == nil || reply.code != "" {
		t.Fatal("cancelled OAuth attempt returned a code")
	}
}
