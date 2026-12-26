package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/durablefile"
)

type BrowserCacheMetrics struct {
	Status                              string
	Probes, Links, Verifications, Bytes int
}

const browserCacheLimit = 32 << 20

type browserCache struct {
	root *os.Root
	name string
	key  [32]byte
}

func (p BrowserPlan) browserKey(version string, sdk [32]byte) ([32]byte, error) {
	body, err := p.loaderSpec().body()
	if err != nil {
		return [32]byte{}, err
	}
	h := sha256.New()
	err = json.NewEncoder(h).Encode([]any{"fairyc.wasm-cache/v1", p, p.library.HeaderName(), p.library.Header, p.library.Source, p.library.Browser, p.library.BrowserFunctions, p.runtimeSource, p.bindings, body, p.loaderAPI, checkedAPI, version, sdk})
	if err == nil && p.bindings && p.library.Browser.Options.BrowserFramesV2 {
		err = json.NewEncoder(h).Encode([]any{frameBindingsV2, p.declarations()})
	}
	var key [32]byte
	copy(key[:], h.Sum(nil))
	return key, err
}

func (p BrowserPlan) openBrowserCache(ctx context.Context, version string) *browserCache {
	base, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(base) {
		return nil
	}
	sdk, ok := p.browserSDK(ctx)
	if !ok {
		return nil
	}
	key, err := p.browserKey(version, sdk)
	if err != nil {
		return nil
	}
	dir := filepath.Join(base, "fairyc", "wasm-v1")
	if os.MkdirAll(dir, 0700) != nil {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	info, err := root.Stat(".")
	if err != nil || info.Mode().Perm()&0077 != 0 {
		root.Close()
		return nil
	}
	// One replaceable slot per profile and binding mode bounds local growth.
	name := fmt.Sprintf("%x.cache", sha256.Sum256([]byte(fmt.Sprintf("%s/%t", p.Profile, p.bindings))))
	return &browserCache{root, name, key}
}

func (c *browserCache) current(ctx context.Context, p BrowserPlan, version string) bool {
	sdk, ok := p.browserSDK(ctx)
	if !ok {
		return false
	}
	key, err := p.browserKey(version, sdk)
	return err == nil && key == c.key
}

func (c *browserCache) read() (map[string][]byte, int) {
	f, err := durablefile.OpenRegular(c.root, c.name)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, browserCacheLimit+1))
	if err != nil || len(data) <= 64 || len(data) > browserCacheLimit || !bytes.Equal(data[:32], c.key[:]) {
		return nil, 0
	}
	digest := sha256.Sum256(data[64:])
	var files map[string][]byte
	if !bytes.Equal(digest[:], data[32:64]) || json.Unmarshal(data[64:], &files) != nil || len(files["fairyc.wasm"]) == 0 {
		return nil, 0
	}
	return files, len(data)
}

func (c *browserCache) store(files map[string][]byte) int {
	data, err := json.Marshal(files)
	if err != nil || len(data)+64 > browserCacheLimit {
		return 0
	}
	digest := sha256.Sum256(data)
	record := append(append(c.key[:], digest[:]...), data...)
	f, tmp, err := durablefile.CreateTemporary(c.root, ".")
	if err != nil {
		return 0
	}
	defer c.root.Remove(tmp)
	_, err = f.Write(record)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return 0
	}
	if durablefile.PublishImmutable(c.root, tmp, c.name, record) != nil {
		return 0
	}
	return len(record)
}
