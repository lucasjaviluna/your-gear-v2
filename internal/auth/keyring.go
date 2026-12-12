package auth

import (
	"errors"
	"strings"

	"github.com/go-keyring/keyring"
)

const keyringService = "your-gear.openai.api-key"

var (
	ErrKeyMissing = errors.New("este perfil no tiene API key. Usá gear login o iniciá con --ephemeral")
	ErrKeyring    = errors.New("no se pudo acceder al keyring del sistema. Desbloquealo y reintentá, o iniciá con --ephemeral")
)

type Keyring struct{}

func (Keyring) Get(id string) (string, error) {
	key, err := keyring.Get(keyringService, id)
	switch {
	case errors.Is(err, keyring.ErrNotFound):
		return "", ErrKeyMissing
	case err != nil:
		return "", ErrKeyring
	default:
		return ValidateAPIKey(string(key))
	}
}

func (Keyring) Set(id, key string) error {
	if err := keyring.Set(keyringService, id, []byte(key)); err != nil {
		return ErrKeyring
	}
	return nil
}

func (Keyring) Delete(id string) error {
	if err := keyring.Delete(keyringService, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return ErrKeyring
	}
	return nil
}

func ValidateAPIKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 2048 || strings.ContainsFunc(key, func(r rune) bool {
		return r < '!' || r > '~'
	}) {
		return "", errors.New("la API key está vacía o tiene caracteres inválidos")
	}
	return key, nil
}
