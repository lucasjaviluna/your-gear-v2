package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	chatGPTIssuer   = "https://auth.openai.com"
	chatGPTResource = "https://api.openai.com/v1"
	dynamicClient   = "dynamic_agent_client"
	requestedScopes = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
	planScope       = "chatgpt.tokens.use.direct"
	callbackPath    = "/auth/callback"
)

var issuedID = regexp.MustCompile(`^oaiapp_[A-Za-z0-9_-]{1,200}$`)

type tokens struct {
	Access   string          `json:"access_token"`
	Refresh  string          `json:"refresh_token"`
	ID       string          `json:"id_token"`
	Type     string          `json:"token_type"`
	Seconds  int64           `json:"expires_in"`
	Scope    string          `json:"scope"`
	Earliest json.RawMessage `json:"earliest_refresh_at,omitempty"`
}

func (t tokens) refreshAfter() time.Time {
	var seconds int64
	if json.Unmarshal(t.Earliest, &seconds) == nil && seconds > 0 {
		return time.Unix(seconds, 0)
	}
	var date time.Time
	_ = json.Unmarshal(t.Earliest, &date)
	return date
}

func (t tokens) allowsPlan() bool {
	var plan, invoke bool
	for _, scope := range strings.Fields(t.Scope) {
		plan = plan || scope == planScope
		invoke = invoke || scope == "resource.invoke"
	}
	return plan && invoke
}

func (t tokens) validate(requireID bool) error {
	if t.Access == "" || !strings.EqualFold(t.Type, "bearer") || t.Seconds <= 0 || t.Seconds > 86400 ||
		(requireID && t.ID == "") || (t.allowsPlan() && t.Refresh == "") {
		return errors.New("OpenAI devolvió una sesión de ChatGPT incompleta")
	}
	return nil
}

type chatGPTOAuth struct {
	issuer string
	http   *http.Client
}

type oauthFailure struct {
	status int
	code   string
}

func (e *oauthFailure) Error() string {
	if e.status == 0 {
		return "no se pudo conectar con la autenticación de OpenAI. Revisá la red y reintentá"
	}
	return fmt.Sprintf("OpenAI rechazó la operación de autenticación (HTTP %d). Revisá la conexión del perfil", e.status)
}

func (o chatGPTOAuth) request(ctx context.Context, endpoint string, form url.Values, target any) error {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("la ruta OAuth de OpenAI es inválida")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	res, err := o.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &oauthFailure{}
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		var fault struct {
			Error string `json:"error"`
		}
		_ = decoder.Decode(&fault)
		return &oauthFailure{status: res.StatusCode, code: fault.Error}
	}
	if target != nil && decoder.Decode(target) != nil {
		return errors.New("OpenAI devolvió una respuesta OAuth inválida")
	}
	return nil
}

func (o chatGPTOAuth) token(ctx context.Context, form url.Values) (tokens, error) {
	form.Set("resource", chatGPTResource)
	var tok tokens
	err := o.request(ctx, o.issuer+"/api/accounts/oauth/token", form, &tok)
	return tok, err
}

func (o chatGPTOAuth) verify(ctx context.Context, raw, clientID, nonce string) (string, string, error) {
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, o.http), o.issuer+"/.well-known/jwks.json")
	verifier := oidc.NewVerifier(o.issuer, keys, &oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}})
	id, err := verifier.Verify(ctx, raw)
	if err != nil || id.Subject == "" || (nonce != "" && id.Nonce != nonce) {
		return "", "", errors.New("no se pudo verificar la identidad de ChatGPT")
	}
	var claims struct {
		Email           string `json:"email"`
		AuthorizedParty string `json:"azp"`
	}
	if err := id.Claims(&claims); err != nil ||
		(claims.AuthorizedParty != "" && claims.AuthorizedParty != clientID) ||
		(len(id.Audience) > 1 && claims.AuthorizedParty != clientID) {
		return "", "", errors.New("la audiencia de la identidad de ChatGPT no corresponde al cliente")
	}
	return id.Subject, claims.Email, nil
}

type callback struct {
	code, clientID string
	err            error
}

func (o chatGPTOAuth) authorize(ctx context.Context, hostID string, record chatGPTRecord, consent bool, launch func(string) error) (callback, string, string, string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return callback{}, "", "", "", errors.New("no se pudo abrir el callback local de ChatGPT")
	}
	defer listener.Close()
	state, nonce := rand.Text(), rand.Text()
	var random [32]byte
	rand.Read(random[:])
	verifier := base64.RawURLEncoding.EncodeToString(random[:])
	hash := sha256.Sum256([]byte(verifier))
	host := listener.Addr().String()
	loopback := "http://" + host
	redirect := loopback + callbackPath
	clientID := record.ClientID
	if clientID == "" {
		clientID = dynamicClient
	}
	values := url.Values{
		"client_id": {clientID}, "ext_agent_host_id": {hostID}, "redirect_uri": {redirect},
		"response_type": {"code"}, "scope": {requestedScopes}, "resource": {chatGPTResource},
		"state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])},
	}
	if clientID == dynamicClient {
		values.Set("agent_name_hint", "Your Gear V2")
	}
	if record.Tokens.ID != "" {
		values.Set("id_token_hint", record.Tokens.ID)
	}
	if consent {
		values.Set("prompt", "consent")
	}
	start := "/auth/start/" + rand.Text()
	result := make(chan callback, 1)
	var consumed atomic.Bool
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Security-Policy", "default-src 'none'")
			if r.Host != host || r.Method != http.MethodGet {
				http.NotFound(w, r)
				return
			}
			switch r.URL.Path {
			case start:
				w.Header().Set("Location", o.issuer+"/api/accounts/authorize?"+values.Encode())
				w.WriteHeader(http.StatusFound)
			case callbackPath:
				q, err := url.ParseQuery(r.URL.RawQuery)
				if err != nil || len(q["state"]) != 1 || len(q["code"]) > 1 || len(q["client_id"]) > 1 ||
					len(q["error"]) > 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
					http.Error(w, "Callback de ChatGPT inválido.", http.StatusBadRequest)
					return
				}
				if !consumed.CompareAndSwap(false, true) {
					http.Error(w, "Esta autorización ya se recibió.", http.StatusConflict)
					return
				}
				reply := parseCallback(q, clientID)
				if reply.err != nil {
					http.Error(w, "La autorización no se completó. Volvé a Your Gear.", http.StatusBadRequest)
				} else {
					fmt.Fprintln(w, "Autorización recibida. Volvé a Your Gear.")
				}
				result <- reply
			default:
				http.NotFound(w, r)
			}
		}),
	}
	defer server.Close()
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	if err := launch(loopback + start); err != nil {
		return callback{}, "", "", "", err
	}
	select {
	case <-ctx.Done():
		return callback{}, "", "", "", errors.New("el inicio de sesión de ChatGPT fue cancelado o venció")
	case <-failed:
		return callback{}, "", "", "", errors.New("el callback local de ChatGPT dejó de escuchar")
	case reply := <-result:
		// Let the final browser page flush before tearing down the listener.
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = server.Shutdown(shutdown)
		cancel()
		return reply, redirect, verifier, nonce, reply.err
	}
}

func parseCallback(q url.Values, requested string) callback {
	if q.Get("error") != "" {
		return callback{err: errors.New("ChatGPT no concedió la autorización. Podés volver a iniciar sesión")}
	}
	id := q.Get("client_id")
	if requested != dynamicClient {
		if id != "" && id != requested {
			return callback{err: errors.New("la autorización corresponde a otra conexión de ChatGPT")}
		}
		id = requested
	}
	if !issuedID.MatchString(id) || q.Get("code") == "" {
		return callback{err: errors.New("OpenAI no completó el registro o no devolvió el código de autorización")}
	}
	return callback{code: q.Get("code"), clientID: id}
}
