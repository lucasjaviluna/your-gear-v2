package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/natefinch/atomic"
)

const (
	OpenAIProvider = "openai"
	APIKeyMode     = "api-key"
	ChatGPTMode    = "chatgpt"
)

var (
	profileID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	modelID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$`)
	secretRef = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)
)

type Profile struct {
	ID            string `json:"id"`
	Provider      string `json:"provider"`
	Mode          string `json:"mode"`
	Model         string `json:"model"`
	CredentialRef string `json:"credential_ref"`
}

func (p Profile) validate() error {
	if !profileID.MatchString(p.ID) {
		return errors.New("el perfil debe empezar con una letra minúscula y usar hasta 32 letras minúsculas, dígitos o guiones")
	}
	if p.Provider != OpenAIProvider || (p.Mode != APIKeyMode && p.Mode != ChatGPTMode) {
		return errors.New("el proveedor o la modalidad del perfil no están disponibles")
	}
	if (p.Mode == APIKeyMode || p.Model != "") && !IsModelID(p.Model) {
		return errors.New("indicá un identificador de modelo de OpenAI válido con --model")
	}
	return nil
}

func IsModelID(model string) bool {
	return modelID.MatchString(model) && !strings.HasPrefix(model, "sk-")
}

type Profiles struct {
	Dir string
}

func UserProfiles() (Profiles, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Profiles{}, fmt.Errorf("no se pudo localizar el directorio de configuración: %w", err)
	}
	return Profiles{Dir: filepath.Join(dir, "your-gear", "profiles")}, nil
}

func (s Profiles) AddOpenAI(ctx context.Context, id, model string) (Profile, error) {
	return s.add(ctx, id, model, APIKeyMode)
}

func (s Profiles) AddChatGPT(ctx context.Context, id, model string) (Profile, error) {
	return s.add(ctx, id, model, ChatGPTMode)
}

func (s Profiles) add(ctx context.Context, id, model, mode string) (Profile, error) {
	p := Profile{ID: id, Provider: OpenAIProvider, Mode: mode, Model: model, CredentialRef: rand.Text()}
	if err := p.validate(); err != nil {
		return Profile{}, err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return Profile{}, err
	}
	unlock, err := lockFile(ctx, filepath.Join(s.Dir, ".lock"))
	if err != nil {
		return Profile{}, err
	}
	defer unlock()
	path := s.path(id)
	if _, err := os.Lstat(path); err == nil {
		return Profile{}, fmt.Errorf("el perfil %s ya existe", id)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Profile{}, err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return Profile{}, err
	}
	if err := atomic.WriteFile(path, bytes.NewReader(append(data, '\n'))); err != nil {
		return Profile{}, fmt.Errorf("no se pudo guardar el perfil: %w", err)
	}
	return p, nil
}

func lockFile(ctx context.Context, path string) (func(), error) {
	lock := flock.New(path)
	lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	locked, err := lock.TryLockContext(lockCtx, 50*time.Millisecond)
	if err != nil || !locked {
		_ = lock.Close()
		return nil, errors.New("la configuración o sesión está ocupada o no se pudo abrir. Reintentá")
	}
	return func() { _ = lock.Close() }, nil
}

func (s Profiles) Get(id string) (Profile, error) {
	if !profileID.MatchString(id) {
		return Profile{}, errors.New("identificador de perfil inválido")
	}
	data, err := os.ReadFile(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return Profile{}, fmt.Errorf("el perfil %s no existe. Crealo con gear profiles add", id)
	}
	if err != nil {
		return Profile{}, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil || p.ID != id ||
		p.validate() != nil || !secretRef.MatchString(p.CredentialRef) {
		return Profile{}, fmt.Errorf("la configuración del perfil %s es inválida", id)
	}
	return p, nil
}

func (s Profiles) List() ([]Profile, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Profile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "profile-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "profile-"), ".json")
		p, err := s.Get(id)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s Profiles) path(id string) string {
	return filepath.Join(s.Dir, "profile-"+id+".json")
}
