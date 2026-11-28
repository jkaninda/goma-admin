package services

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/jkaninda/logger"
	"github.com/jkaninda/okapi"
)

// BundleSigner signs provider bundles so gateways with
// providers.signing.publicKey accept them.
//
// The gateway verifies an Ed25519 signature over a checksum of the bundle as
// its own Go types serialize it: defaults filled in, fields in struct order.
// Admin stores config as free-form JSON and cannot reproduce that byte for
// byte, so it hands the bundle to the gateway's CLI (`goma config sign`),
// which parses and signs it exactly as the gateway will verify it. Use a goma
// binary of the same release as the gateways.
type BundleSigner struct {
	binary string
	key    string

	mu    sync.Mutex
	cache map[string][]byte // checksum -> signed bundle
}

func NewBundleSigner(binary, key string) *BundleSigner {
	return &BundleSigner{binary: binary, key: strings.TrimSpace(key), cache: make(map[string][]byte)}
}

// Enabled reports whether a signing key is configured.
func (s *BundleSigner) Enabled() bool { return s != nil && s.key != "" }

// PublicKey returns the base64 public key that goes in the gateway's
// providers.signing.publicKey.
func (s *BundleSigner) PublicKey() (string, error) {
	raw, err := base64.StdEncoding.DecodeString(s.key)
	if err != nil {
		return "", fmt.Errorf("GOMA_BUNDLE_SIGNING_KEY is not base64: %w", err)
	}
	if len(raw) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("GOMA_BUNDLE_SIGNING_KEY is %d bytes, expected an Ed25519 private key (%d); create one with `goma config keygen`", len(raw), ed25519.PrivateKeySize)
	}
	return base64.StdEncoding.EncodeToString(ed25519.PrivateKey(raw).Public().(ed25519.PublicKey)), nil
}

// Sign returns the bundle with its signature. Bundles are cached by checksum,
// since a gateway polls the same bundle every interval.
func (s *BundleSigner) Sign(ctx context.Context, checksum string, bundle []byte) ([]byte, error) {
	s.mu.Lock()
	if signed, ok := s.cache[checksum]; ok {
		s.mu.Unlock()
		return signed, nil
	}
	s.mu.Unlock()

	f, err := os.CreateTemp("", "goma-bundle-*.yaml")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	defer func() { _ = os.Remove(path) }()
	if _, err := f.Write(bundle); err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.binary, "config", "sign", path)
	// The key goes through the environment, not argv, so it never shows in ps.
	cmd.Env = append(os.Environ(), "GOMA_BUNDLE_SIGNING_KEY="+s.key)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("goma config sign failed: %v: %s", err, strings.TrimSpace(out.String()))
	}
	signed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(signed, []byte("signature:")) {
		return nil, fmt.Errorf("goma config sign produced no signature: %s", strings.TrimSpace(out.String()))
	}

	s.mu.Lock()
	if len(s.cache) > 256 {
		s.cache = make(map[string][]byte)
	}
	s.cache[checksum] = signed
	s.mu.Unlock()
	return signed, nil
}

// SigningStatus is GET /provider-signing.
type SigningStatus struct {
	Enabled       bool   `json:"enabled"`
	PublicKey     string `json:"publicKey,omitempty"`
	Binary        string `json:"binary"`
	BinaryVersion string `json:"binaryVersion,omitempty"`
	Error         string `json:"error,omitempty"`
}

// Status reports whether signing works, with the public key to configure on
// the gateways.
func (s *BundleSigner) Status(c *okapi.Context) error {
	status := SigningStatus{Enabled: s.Enabled(), Binary: s.binary}
	if !status.Enabled {
		return c.OK(status)
	}
	pub, err := s.PublicKey()
	if err != nil {
		status.Error = err.Error()
		return c.OK(status)
	}
	status.PublicKey = pub
	ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.binary, "version").CombinedOutput()
	if err != nil {
		status.Error = fmt.Sprintf("cannot run %s: %v; install the goma CLI or set GOMA_GATEWAY_BINARY", s.binary, err)
		logger.Warn("Bundle signing is configured but the goma CLI is unavailable", "binary", s.binary, "error", err)
	} else {
		status.BinaryVersion = strings.TrimSpace(string(out))
	}
	return c.OK(status)
}
