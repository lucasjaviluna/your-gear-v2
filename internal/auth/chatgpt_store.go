package auth

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/natefinch/atomic"
)

var (
	errNoChatGPTRecord = errors.New("este perfil todavía no tiene una cuenta de ChatGPT vinculada")
	hostIDPattern      = regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

type sessionKeys interface {
	Get(string) (string, error)
	Set(string, string) error
}

type chatGPTRecord struct {
	ClientID string    `json:"client_id"`
	Subject  string    `json:"subject"`
	Email    string    `json:"email,omitempty"`
	HostID   string    `json:"host_id"`
	Tokens   tokens    `json:"tokens"`
	Expiry   time.Time `json:"expiry"`
}

func (c *ChatGPT) hostID(ctx context.Context) (string, error) {
	unlock, err := lockFile(ctx, filepath.Join(c.dir, ".lock"))
	if err != nil {
		return "", err
	}
	defer unlock()
	path := filepath.Join(c.dir, ".chatgpt-host")
	value, err := os.ReadFile(path)
	if err == nil {
		if !hostIDPattern.Match(value) {
			return "", errors.New("la identidad local del host de ChatGPT es inválida")
		}
		return string(value), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	host := fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	return host, atomic.WriteFile(path, bytes.NewBufferString(host))
}

func (c *ChatGPT) lock(ctx context.Context, profile Profile) (func(), error) {
	if profile.Mode != ChatGPTMode || profile.Provider != OpenAIProvider || !secretRef.MatchString(profile.CredentialRef) {
		return nil, errors.New("seleccioná un perfil de ChatGPT válido")
	}
	return lockFile(ctx, filepath.Join(c.dir, ".chatgpt-"+profile.CredentialRef+".lock"))
}

func (c *ChatGPT) recordPath(p Profile) string {
	return filepath.Join(c.dir, ".chatgpt-"+p.CredentialRef+".enc")
}

func (c *ChatGPT) read(p Profile) (chatGPTRecord, error) {
	var record chatGPTRecord
	data, err := os.ReadFile(c.recordPath(p))
	if errors.Is(err, os.ErrNotExist) {
		return record, errNoChatGPTRecord
	}
	if err != nil {
		return record, errors.New("no se pudo leer la sesión protegida de ChatGPT")
	}
	box, err := c.cipher(p, false)
	if err != nil {
		return record, err
	}
	decoded, err := box.Open(nil, nil, data, []byte(p.CredentialRef))
	if err != nil || json.Unmarshal(decoded, &record) != nil ||
		!issuedID.MatchString(record.ClientID) || record.Subject == "" || !hostIDPattern.MatchString(record.HostID) {
		return chatGPTRecord{}, errors.New("la sesión protegida de ChatGPT no se pudo verificar")
	}
	return record, nil
}

func (c *ChatGPT) save(p Profile, record chatGPTRecord, create bool) error {
	box, err := c.cipher(p, create)
	if err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return errors.New("no se pudo codificar la sesión de ChatGPT")
	}
	sealed := box.Seal(nil, nil, data, []byte(p.CredentialRef))
	if err := atomic.WriteFile(c.recordPath(p), bytes.NewReader(sealed)); err != nil {
		return errors.New("no se pudo guardar la sesión protegida de ChatGPT. Reintentá el inicio de sesión")
	}
	return nil
}

func (c *ChatGPT) cipher(p Profile, create bool) (cipher.AEAD, error) {
	value, err := c.keys.Get(p.CredentialRef)
	if errors.Is(err, ErrKeyMissing) && create {
		var key [32]byte
		rand.Read(key[:])
		value = base64.RawStdEncoding.EncodeToString(key[:])
		err = c.keys.Set(p.CredentialRef, value)
	}
	if err != nil {
		return nil, errors.New("no se pudo obtener la clave de la sesión de ChatGPT del keyring. Desbloquealo y reintentá")
	}
	key, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil || len(key) != 32 {
		return nil, errors.New("la clave del keyring para la sesión de ChatGPT es inválida")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
