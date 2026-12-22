package memory

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const Version = "0.1.14"
const fingerprint = "9719f27be374283cbf64ab1c7d9ea0a0d17d95c1ed2993c9c88f71261c13b772"
const releaseURL = "https://github.com/lucasjaviluna/your-team-knowledge/releases/download/v" + Version + "/"
const maxBinary = 64 << 20

type packageInfo struct {
	hash                  string
	archiveID, manifestID int
}

var archives = map[string]packageInfo{
	"darwin_arm64.tar.gz": {"8c4c75ac98614856f8398e722f292c975aee7e07212f7590acac28f205444525", 851985409, 851985348},
	"linux_amd64.tar.gz":  {"211f6383da5af27c23eb48ef67ba9374bff46bc044700ac31fcd802b3ea48a91", 851985239, 851985231},
	"windows_amd64.zip":   {"f767366b3a5c9f151581ce82771c993d83b0871025dd8802047cbbb90a01b593", 851985336, 851985272},
}

var errIntegrity = errors.New("paquete YTK incompatible o verificación de integridad fallida")

// Field order and the empty signature are part of YTK's signed manifest v1.
type manifest struct {
	Artifact  string `json:"artifact"`
	Version   string `json:"version"`
	OS        string `json:"goos"`
	Arch      string `json:"goarch"`
	Format    string `json:"format"`
	Hash      string `json:"sha256"`
	Schema    string `json:"schemaVersion"`
	Protocol  string `json:"protocolVersion"`
	PublicKey string `json:"publicKey"`
	Signature string `json:"signature"`
	Ephemeral bool   `json:"ephemeralSignature"`
}

func target() (string, string) {
	if runtime.GOOS == "windows" {
		return "zip", "ytk-memory.exe"
	}
	return "tar.gz", "ytk-memory"
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func verify(raw, archive []byte, name, hash, trusted string) error {
	var m manifest
	if json.Unmarshal(raw, &m) != nil {
		return errIntegrity
	}
	format, _ := target()
	if m.Artifact != name || m.Version != Version || m.OS != runtime.GOOS || m.Arch != runtime.GOARCH ||
		m.Ephemeral || m.Format != format || m.Schema != "1" || m.Protocol != "1" || m.Hash != hash || digest(archive) != hash {
		return errIntegrity
	}
	key, err := hex.DecodeString(m.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize || digest(key) != trusted {
		return errIntegrity
	}
	sig, err := hex.DecodeString(m.Signature)
	m.Signature = ""
	signed, _ := json.MarshalIndent(m, "", "  ")
	if err != nil || !ed25519.Verify(key, append(signed, '\n'), sig) {
		return errIntegrity
	}
	return nil
}

func bounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, errIntegrity
	}
	return b, nil
}

func download(ctx context.Context, name string, assetID int, limit int64) ([]byte, error) {
	// Retry only idempotent GETs. The alternate URL addresses the same
	// immutable release asset and cannot change the trust policy.
	urls := []string{releaseURL + name, fmt.Sprintf("https://api.github.com/repos/lucasjaviluna/your-team-knowledge/releases/assets/%d", assetID), releaseURL + name}
	for attempt, url := range urls {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		b, err := fetchAsset(ctx, url, limit)
		if err == nil || errors.Is(err, errIntegrity) || attempt == len(urls)-1 {
			return b, err
		}
	}
	return nil, errIntegrity
}

func fetchAsset(ctx context.Context, url string, limit int64) ([]byte, error) {
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 4 || req.URL.Scheme != "https" || (host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
			return errIntegrity
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errIntegrity
	}
	req.Header.Set("Accept", "application/octet-stream")
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("no se pudo descargar YTK desde GitHub Releases")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("descarga YTK: HTTP %d", res.StatusCode)
	}
	return bounded(res.Body, limit)
}

// Extract a single regular file into memory, never an archive-supplied path.
func unpack(data []byte, name string) ([]byte, error) {
	if strings.HasSuffix(name, ".exe") {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(z.File) != 1 || z.File[0].Name != name || !z.File[0].Mode().IsRegular() {
			return nil, errIntegrity
		}
		f, err := z.File[0].Open()
		if err != nil {
			return nil, errIntegrity
		}
		defer f.Close()
		return bounded(f, maxBinary)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, errIntegrity
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != name || h.Typeflag != tar.TypeReg {
		return nil, errIntegrity
	}
	b, err := bounded(tr, maxBinary)
	if _, more := tr.Next(); err != nil || more != io.EOF {
		return nil, errIntegrity
	}
	return b, nil
}

func (p Project) Managed() string {
	_, exe := target()
	return filepath.Join(p.Root, "bin", Version, exe)
}

func (p Project) Install(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	format, exe := target()
	key := runtime.GOOS + "_" + runtime.GOARCH + "." + format
	pkg, ok := archives[key]
	if !ok {
		return errors.New("sin paquete aprobado para esta plataforma")
	}
	name := "ytk-memory_" + Version + "_" + key
	raw, err := download(ctx, name+".manifest.json", pkg.manifestID, 4096)
	if err != nil {
		return err
	}
	data, err := download(ctx, name, pkg.archiveID, 24<<20)
	if err != nil {
		return err
	}
	if err := verify(raw, data, name, pkg.hash, fingerprint); err != nil {
		return err
	}
	binary, err := unpack(data, exe)
	if err != nil {
		return err
	}
	path := p.Managed()
	if existing, err := fileHash(path); err == nil && existing == digest(binary) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".install-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(binary)
	if err = errors.Join(err, f.Chmod(0700), f.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := os.Link(f.Name(), path); err != nil {
		return errors.New("no se pudo publicar YTK sin reemplazar archivos existentes")
	}
	return nil
}
