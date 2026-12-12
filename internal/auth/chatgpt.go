package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

type ChatGPT struct {
	dir   string
	keys  sessionKeys
	oauth chatGPTOAuth
}

func NewChatGPT(profiles Profiles) *ChatGPT {
	return &ChatGPT{
		dir: profiles.Dir, keys: Keyring{service: "your-gear.openai.chatgpt"},
		oauth: chatGPTOAuth{issuer: chatGPTIssuer, http: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}},
	}
}

type ChatGPTStatus struct {
	Account string
	State   string
	Expiry  time.Time
}

func (r chatGPTRecord) status() ChatGPTStatus {
	account := strings.Map(func(ch rune) rune {
		if unicode.IsControl(ch) || unicode.In(ch, unicode.Cf) {
			return -1
		}
		return ch
	}, r.Email)
	if account == "" {
		account = "cuenta verificada"
	}
	state := "conectado"
	switch {
	case r.Tokens.Access == "":
		state = "sesión cerrada"
	case !r.Tokens.allowsPlan():
		state = "permiso de plan deshabilitado"
	case !time.Now().Before(r.Expiry):
		state = "token vencido"
	}
	return ChatGPTStatus{Account: account, State: state, Expiry: r.Expiry}
}

func (c *ChatGPT) Status(ctx context.Context, p Profile) (ChatGPTStatus, error) {
	unlock, err := c.lock(ctx, p)
	if err != nil {
		return ChatGPTStatus{}, err
	}
	defer unlock()
	record, err := c.read(p)
	if errors.Is(err, errNoChatGPTRecord) {
		return ChatGPTStatus{State: "sin vincular"}, nil
	}
	if err != nil {
		return ChatGPTStatus{}, err
	}
	return record.status(), nil
}

func (c *ChatGPT) Login(ctx context.Context, p Profile, consent bool, launch func(string) error) (ChatGPTStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	unlock, err := c.lock(ctx, p)
	if err != nil {
		return ChatGPTStatus{}, err
	}
	defer unlock()
	record, err := c.read(p)
	create := errors.Is(err, errNoChatGPTRecord)
	if err != nil && !create {
		return ChatGPTStatus{}, err
	}
	if _, err := c.cipher(p, create); err != nil {
		return ChatGPTStatus{}, err
	}
	host, err := c.hostID(ctx)
	if err != nil {
		return ChatGPTStatus{}, err
	}
	if record.HostID != "" && record.HostID != host {
		return ChatGPTStatus{}, errors.New("la cuenta está vinculada a otro host. Creá otro perfil de ChatGPT para este host")
	}
	for attempt := range 2 {
		reply, redirect, verifier, nonce, err := c.oauth.authorize(ctx, host, record, consent, launch)
		if err != nil {
			return ChatGPTStatus{}, err
		}
		received, err := c.oauth.token(ctx, url.Values{
			"grant_type": {"authorization_code"}, "client_id": {reply.clientID},
			"code": {reply.code}, "code_verifier": {verifier}, "redirect_uri": {redirect},
		})
		var failure *oauthFailure
		if err != nil && attempt == 0 && errors.As(err, &failure) && failure.code == "invalid_grant" {
			record.ClientID = reply.clientID
			continue
		}
		if err != nil {
			return ChatGPTStatus{}, err
		}
		if err := received.validate(true); err != nil {
			return ChatGPTStatus{}, err
		}
		sub, email, err := c.oauth.verify(ctx, received.ID, reply.clientID, nonce)
		if err != nil {
			return ChatGPTStatus{}, err
		}
		if record.Subject != "" && record.Subject != sub {
			return ChatGPTStatus{}, errors.New("elegí la cuenta vinculada a este perfil o creá un perfil para la otra cuenta")
		}
		now := time.Now()
		record = chatGPTRecord{
			ClientID: reply.clientID, Subject: sub, Email: email, HostID: host,
			Tokens: received, Expiry: now.Add(time.Duration(received.Seconds) * time.Second),
		}
		if err := ctx.Err(); err != nil {
			return ChatGPTStatus{}, err
		}
		return record.status(), c.save(p, record, false)
	}
	return ChatGPTStatus{}, errors.New("OpenAI no aceptó el código de inicio de sesión")
}

func (c *ChatGPT) Access(ctx context.Context, p Profile) (token, account string, err error) {
	unlock, err := c.lock(ctx, p)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	record, err := c.read(p)
	if errors.Is(err, errNoChatGPTRecord) || (err == nil && record.Tokens.Access == "") {
		return "", "", errors.New("iniciá sesión con gear login --profile para vincular ChatGPT")
	}
	if err != nil {
		return "", "", err
	}
	if !record.Tokens.allowsPlan() {
		return "", "", errors.New("este perfil requiere el permiso del plan de ChatGPT. Usá gear login --profile con --consent")
	}
	if time.Until(record.Expiry) <= time.Minute && !time.Now().Before(record.Tokens.refreshAfter()) {
		if err := c.refresh(ctx, p, &record); err != nil {
			return "", "", err
		}
	}
	if !time.Now().Before(record.Expiry) {
		return "", "", errors.New("la sesión de ChatGPT venció y todavía no se puede renovar. Reintentá o volvé a iniciar sesión")
	}
	if !record.Tokens.allowsPlan() {
		return "", "", errors.New("el permiso del plan de ChatGPT cambió. Usá gear login --profile con --consent")
	}
	return record.Tokens.Access, record.status().Account, nil
}

func (c *ChatGPT) refresh(ctx context.Context, p Profile, record *chatGPTRecord) error {
	received, err := c.oauth.token(ctx, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {record.ClientID}, "refresh_token": {record.Tokens.Refresh},
	})
	if err != nil {
		var failure *oauthFailure
		if errors.As(err, &failure) {
			switch failure.code {
			case "invalid_grant", "invalid_refresh_token", "token_expired",
				"refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
				record.Tokens, record.Expiry = tokens{}, time.Time{}
				if err := c.save(p, *record, false); err != nil {
					return err
				}
				return errors.New("la sesión de ChatGPT ya no se puede renovar. Ejecutá gear login --profile otra vez")
			case "invalid_client":
				return errors.New("OpenAI rechazó el registro OAuth de este perfil. Revisá la conexión de la app")
			}
		}
		return err
	}
	if received.Scope == "" {
		received.Scope = record.Tokens.Scope
	}
	if err := received.validate(false); err != nil {
		return err
	}
	if received.Refresh == "" {
		return errors.New("OpenAI no devolvió el reemplazo del refresh token. Volvé a iniciar sesión")
	}
	if received.ID != "" {
		sub, _, err := c.oauth.verify(ctx, received.ID, record.ClientID, "")
		if err != nil || sub != record.Subject {
			return errors.New("OpenAI devolvió otra identidad durante la renovación. Volvé a iniciar sesión")
		}
	} else {
		received.ID = record.Tokens.ID
	}
	record.Tokens = received
	record.Expiry = time.Now().Add(time.Duration(received.Seconds) * time.Second)
	return c.save(p, *record, false)
}

func (c *ChatGPT) Logout(ctx context.Context, p Profile) (revoked bool, err error) {
	unlock, err := c.lock(ctx, p)
	if err != nil {
		return false, err
	}
	defer unlock()
	record, err := c.read(p)
	if errors.Is(err, errNoChatGPTRecord) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if record.Tokens.Access == "" {
		return true, nil
	}
	revoked = record.Tokens.Refresh != "" && c.oauth.revoke(ctx, record) == nil
	record.Tokens, record.Expiry = tokens{}, time.Time{}
	return revoked, c.save(p, record, false)
}

func (o chatGPTOAuth) revoke(ctx context.Context, record chatGPTRecord) error {
	var discovery struct {
		Issuer string `json:"issuer"`
		Revoke string `json:"revocation_endpoint"`
	}
	if err := o.request(ctx, o.issuer+"/.well-known/openid-configuration", nil, &discovery); err != nil {
		return err
	}
	endpoint, err := url.Parse(discovery.Revoke)
	if err != nil || discovery.Issuer != o.issuer || endpoint.Scheme+"://"+endpoint.Host != o.issuer ||
		endpoint.User != nil || endpoint.Fragment != "" || endpoint.RawQuery != "" {
		return errors.New("el endpoint de revocación de OpenAI es inválido")
	}
	form := url.Values{
		"client_id": {record.ClientID}, "token": {record.Tokens.Refresh}, "token_type_hint": {"refresh_token"},
	}
	err = o.request(ctx, endpoint.String(), form, nil)
	var failure *oauthFailure
	if errors.As(err, &failure) && (failure.status == 0 || failure.status >= 500) {
		timer := time.NewTimer(300 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return o.request(ctx, endpoint.String(), form, nil)
		}
	}
	return err
}
