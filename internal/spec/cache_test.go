package spec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// goldenHashes pin the golden files' contents to ProcessorVersion. When a
// golden file changes, bump ProcessorVersion and update these.
var goldenHashes = map[int]map[string]string{
	1: {
		goldenOperations: "0830efa4ac1a43e4691ae4a6e93f2895eb3f89cf436fb9a67880f0c39bdef4d4",
		goldenDTS:        "0256f4d94ec455c2af42c331448f9e099e9fbb6a91f314cdaf5893eb6dd6f78f",
	},
	// 2 drops Django's internal docstrings from operation descriptions.
	2: {
		goldenOperations: "7190292553cbad551b7dd27d5005c91fd158b70ec2061e9beecab821fbe418f3",
		goldenDTS:        "5ddcd578c6fa6adcf81f7b039b4225360b8d4ee93b777c9dd041238959e9a85e",
	},
	// 3 sends fields comma-joined and declares api.paginate.
	3: {
		goldenOperations: "b191e6fd85b80f019a8a15bfe8bf2fc25638063146a264cde825a0b07d53ce76",
		goldenDTS:        "4e4e9653e7ec5bb63d190ab95efde35418d39efdbeefbb0dc169ca41d37f49ee",
	},
	// 4 gives trash_list and trash_create their real responses.
	4: {
		goldenOperations: "9480a704819355a21fae0f600143b3a0dcc67d6b269bbf3ff72068b6417b57f6",
		goldenDTS:        "046c19b330ddf3bc197a81f845771019e2db0e398ce98fbc479233d4b5964af6",
	},
	// 5 records the model and declarations for paperless-ngx 3.6.3.
	5: {
		goldenOperations: "0c104a5fa74e4e9e788de5a9455eda7ac4bb4e23bfe8dcecadb51e3b0dfe17c7",
		goldenDTS:        "d06786592cc27678b1429421cca6e48b69b5fbe503d4bbb58b0320cc2a0c2eff",
	},
}

func TestProcessorVersion(t *testing.T) {
	want, ok := goldenHashes[ProcessorVersion]
	if !ok {
		t.Fatalf("goldenHashes has no entry for ProcessorVersion %d; add the golden files' sha256", ProcessorVersion)
	}
	for path, sum := range want {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := sha256.Sum256(b)
		if got := hex.EncodeToString(s[:]); got != sum {
			t.Errorf("%s has sha256 %s, but ProcessorVersion %d pins %s: what the cache holds changed, so bump ProcessorVersion and record the new hashes in goldenHashes", path, got, ProcessorVersion, sum)
		}
	}
}

func fixtureDocument(t *testing.T) *Document {
	t.Helper()
	raw := fixture(t)
	return &Document{Raw: raw, SHA256: hash(raw), OpenAPI: "3.0.3", InfoVersion: "6.0.0 (10)"}
}

func testCache(t *testing.T) Cache {
	t.Helper()
	u, err := url.Parse("https://paperless.example")
	if err != nil {
		t.Fatal(err)
	}
	c, err := OpenCache(t.TempDir(), u)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func modelJSON(t *testing.T, m *Model) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOpenCache(t *testing.T) {
	base := t.TempDir()
	a, _ := url.Parse("https://a.example/paperless")
	b, _ := url.Parse("https://b.example/paperless")
	ca, err := OpenCache(base, a)
	if err != nil {
		t.Fatal(err)
	}
	cb, err := OpenCache(base, b)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(ca.Dir()) != base || len(filepath.Base(ca.Dir())) != 12 {
		t.Errorf("Dir() = %q, want a 12-character folder under %q", ca.Dir(), base)
	}
	if ca.Dir() == cb.Dir() {
		t.Errorf("two instances share %q", ca.Dir())
	}
	if again, _ := OpenCache(base, a); again != ca {
		t.Errorf("OpenCache isn't stable: %q, then %q", ca.Dir(), again.Dir())
	}
	if _, err := os.Stat(ca.Dir()); !os.IsNotExist(err) {
		t.Errorf("OpenCache created %q", ca.Dir())
	}
	if _, err := OpenCache(base, nil); err == nil {
		t.Error("OpenCache(nil URL) succeeded")
	}
}

func TestProcess(t *testing.T) {
	c := testCache(t)
	doc := fixtureDocument(t)

	cold, out, err := Process(t.Context(), c, doc)
	if err != nil {
		t.Fatal(err)
	}
	if out.Hit || out.Miss == nil || out.StoreErr != nil || len(out.Warnings) != 3 {
		t.Fatalf("cold start: %+v, want a miss with 3 warnings and no store error", out)
	}

	start := time.Now()
	warm, out, err := Process(t.Context(), c, doc)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("warm start took %v", time.Since(start))
	if !out.Hit || out.Miss != nil || len(out.Warnings) != 0 {
		t.Fatalf("warm start: %+v, want a hit without warnings", out)
	}
	if !bytes.Equal(modelJSON(t, warm.Model), modelJSON(t, cold.Model)) {
		t.Error("the cached model differs from the built one")
	}
	if !bytes.Equal(warm.DTS, cold.DTS) {
		t.Error("the cached declarations differ from the generated ones")
	}

	// A new schema gets a new entry, and the old one goes.
	changed := *doc
	changed.Raw = bytes.Replace(doc.Raw, []byte(`"title"`), []byte(`"title" `), 1)
	changed.SHA256 = hash(changed.Raw)
	if _, out, err := Process(t.Context(), c, &changed); err != nil || out.Hit || out.StoreErr != nil {
		t.Fatalf("changed schema: %+v, %v; want a clean miss", out, err)
	}
	entries, err := os.ReadDir(c.Dir())
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) != 1 || dirs[0] != entryName(Key(&changed)) {
		t.Errorf("entries = %v, want only %s", entries, entryName(Key(&changed)))
	}
}

func TestProcessWithoutCache(t *testing.T) {
	doc := fixtureDocument(t)
	for range 2 {
		a, out, err := Process(t.Context(), Cache{}, doc)
		if err != nil {
			t.Fatal(err)
		}
		if a == nil || out.Hit || out.StoreErr != nil {
			t.Fatalf("Process(zero Cache) = %+v", out)
		}
	}
}

func TestProcessUnwritableCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions differ on Windows")
	}
	base := t.TempDir()
	u, _ := url.Parse("https://paperless.example")
	c, err := OpenCache(filepath.Join(base, "ro", "cache"), u)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(base, "ro"), 0o500); err != nil {
		t.Fatal(err)
	}
	a, out, err := Process(t.Context(), c, fixtureDocument(t))
	if err != nil {
		t.Fatal(err)
	}
	if a == nil || out.StoreErr == nil {
		t.Errorf("Process() = %+v, want artifacts and a store error", out)
	}
}

// stored writes the fixture's artifacts to a fresh cache and returns the
// cache, the key and the entry's folder.
func stored(t *testing.T) (Cache, string, string) {
	t.Helper()
	c := testCache(t)
	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	dts, err := DTS(m)
	if err != nil {
		t.Fatal(err)
	}
	key := Key(doc)
	if err := c.Store(key, doc, &Artifacts{Model: m, DTS: dts}); err != nil {
		t.Fatal(err)
	}
	return c, key, filepath.Join(c.Dir(), entryName(key))
}

func TestCacheStore(t *testing.T) {
	c, key, dir := stored(t)
	for _, name := range []string{manifestFile, operationsFile, dtsFile} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v, want 0600", name, info.Mode().Perm())
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Key != key || m.ProcessorVersion != ProcessorVersion || m.InfoVersion != "6.0.0 (10)" || len(m.Files) != 2 {
		t.Errorf("manifest = %+v", m)
	}
	if _, err := c.Load(key); err != nil {
		t.Errorf("Load() = %v", err)
	}
}

func TestCacheLoadMisses(t *testing.T) {
	tests := map[string]struct {
		change func(t *testing.T, dir string) // breaks the stored entry
		key    func(key string) string
		want   string
	}{
		"another schema": {key: func(string) string { return strings.Repeat("0", 64) + ":1" }, want: "no entry"},
		"another processor version": {
			change: func(t *testing.T, dir string) {
				rewriteManifest(t, dir, func(m *manifest) { m.Key = m.SchemaSHA256 + ":0" })
			},
			want: "key",
		},
		"corrupt manifest": {change: func(t *testing.T, dir string) { writeFile(t, filepath.Join(dir, manifestFile), "{") }, want: manifestFile},
		"missing file":     {change: func(t *testing.T, dir string) { remove(t, filepath.Join(dir, dtsFile)) }, want: dtsFile},
		"edited file":      {change: func(t *testing.T, dir string) { writeFile(t, filepath.Join(dir, operationsFile), "{}") }, want: "sha256"},
		"unlisted file": {
			change: func(t *testing.T, dir string) {
				rewriteManifest(t, dir, func(m *manifest) { delete(m.Files, operationsFile) })
			},
			want: "doesn't list",
		},
		"undecodable model": {
			change: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, operationsFile), "[]")
				rewriteManifest(t, dir, func(m *manifest) { m.Files[operationsFile] = hash([]byte("[]")) })
			},
			want: operationsFile,
		},
		"no manifest": {change: func(t *testing.T, dir string) { remove(t, filepath.Join(dir, manifestFile)) }, want: "no entry"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, key, dir := stored(t)
			if tt.change != nil {
				tt.change(t, dir)
			}
			if tt.key != nil {
				key = tt.key(key)
			}
			_, err := c.Load(key)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load() = %v, want a miss mentioning %q", err, tt.want)
			}
		})
	}
	if _, err := (Cache{}).Load("k"); err == nil {
		t.Error("the zero Cache loaded something")
	}
}

func TestCacheReplacesCorruptEntry(t *testing.T) {
	c, key, dir := stored(t)
	writeFile(t, filepath.Join(dir, dtsFile), "broken")
	a, out, err := Process(t.Context(), c, fixtureDocument(t))
	if err != nil || out.Hit || out.StoreErr != nil {
		t.Fatalf("Process() = %+v, %v; want a clean rebuild", out, err)
	}
	if _, err := c.Load(key); err != nil {
		t.Errorf("the corrupt entry wasn't replaced: %v", err)
	}
	if a == nil {
		t.Fatal("no artifacts")
	}
}

func TestCacheConcurrentStore(t *testing.T) {
	c := testCache(t)
	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	a := &Artifacts{Model: m, DTS: []byte("declare const api: unknown;\n")}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() { errs[i] = c.Store(Key(doc), doc, a) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("Store() = %v", err)
		}
	}
	entries, err := os.ReadDir(c.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if countDirs(entries) != 1 {
		t.Errorf("entries = %v, want one folder", entries)
	}
	if _, err := c.Load(Key(doc)); err != nil {
		t.Errorf("Load() = %v", err)
	}
}

func TestCachePrune(t *testing.T) {
	c, _, dir := stored(t)
	other := filepath.Join(c.Dir(), "0123456789abcdef-v"+strconv.Itoa(ProcessorVersion))
	otherVersion := filepath.Join(c.Dir(), "0123456789abcdef-v"+strconv.Itoa(ProcessorVersion+1))
	fresh := filepath.Join(c.Dir(), tmpPrefix+"fresh")
	stale := filepath.Join(c.Dir(), tmpPrefix+"stale")
	keep := filepath.Join(c.Dir(), "not-ours")
	for _, d := range []string{other, otherVersion, fresh, stale, keep} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * staleTmp)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := c.prune(filepath.Base(dir)); err != nil {
		t.Fatal(err)
	}
	for d, want := range map[string]bool{dir: true, other: false, otherVersion: true, fresh: true, stale: false, keep: true} {
		_, err := os.Stat(d)
		if got := err == nil; got != want {
			t.Errorf("%s exists: %v, want %v", filepath.Base(d), got, want)
		}
	}
}

func TestCacheConcurrentCorruptReplace(t *testing.T) {
	c, key, dir := stored(t)
	writeFile(t, filepath.Join(dir, dtsFile), "broken")
	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	a := &Artifacts{Model: m, DTS: []byte("declare const api: unknown;\n")}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { errs[i] = c.Store(key, doc, a) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("Store() = %v", err)
		}
	}
	got, err := c.Load(key)
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	if !bytes.Equal(got.DTS, a.DTS) {
		t.Error("the corrupt entry is still there")
	}
	entries, err := os.ReadDir(c.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if n := countDirs(entries); n != 1 {
		t.Errorf("%d folders left, want 1: %v", n, entries)
	}
}

func TestCacheConcurrentSchemas(t *testing.T) {
	c := testCache(t)
	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	a := &Artifacts{Model: m, DTS: []byte("declare const api: unknown;\n")}
	keys := make([]string, 6)
	for i := range keys {
		keys[i] = strings.Repeat(string(rune('a'+i)), 64) + ":1"
	}
	var wg sync.WaitGroup
	errs := make([]error, len(keys))
	for i, key := range keys {
		wg.Go(func() { errs[i] = c.Store(key, doc, a) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Errorf("Store() = %v", err)
		}
	}
	entries, err := os.ReadDir(c.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if n := countDirs(entries); n != 1 {
		t.Fatalf("%d folders left, want the latest entry only: %v", n, entries)
	}
	loaded := 0
	for _, key := range keys {
		if _, err := c.Load(key); err == nil {
			loaded++
		}
	}
	if loaded != 1 {
		t.Errorf("%d entries load, want 1", loaded)
	}
}

func TestCacheKeepsOtherVersions(t *testing.T) {
	c := testCache(t)
	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	a := &Artifacts{Model: m, DTS: []byte("declare const api: unknown;\n")}
	// Another build of the server, with another processor version, cached
	// the same schema.
	older := doc.SHA256 + ":0"
	if err := c.Store(older, doc, a); err != nil {
		t.Fatal(err)
	}
	if err := c.Store(Key(doc), doc, a); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{older, Key(doc)} {
		if _, err := c.Load(key); err != nil {
			t.Errorf("Load(%s) = %v", key, err)
		}
	}
}

func TestCacheLockTimeout(t *testing.T) {
	c, key, _ := stored(t)
	release, err := c.lock(strconv.Itoa(ProcessorVersion))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	old := lockWait
	lockWait = 100 * time.Millisecond
	defer func() { lockWait = old }()

	doc := fixtureDocument(t)
	m, _ := buildFixture(t)
	err = c.Store(key, doc, &Artifacts{Model: m})
	if err == nil || !strings.Contains(err.Error(), "another server held it") {
		t.Errorf("Store() = %v, want a lock timeout", err)
	}
	if _, err := c.Load(key); err != nil {
		t.Errorf("the entry was disturbed: %v", err)
	}
}

func countDirs(entries []os.DirEntry) int {
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			n++
		}
	}
	return n
}

func TestStoreNothing(t *testing.T) {
	if err := testCache(t).Store("k", &Document{}, nil); err == nil {
		t.Error("Store(nil) succeeded")
	}
	if err := (Cache{}).Store("k", &Document{}, nil); err != nil {
		t.Errorf("the zero Cache's Store() = %v, want nil", err)
	}
}

func rewriteManifest(t *testing.T, dir string, change func(*manifest)) {
	t.Helper()
	path := filepath.Join(dir, manifestFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	change(&m)
	raw, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw))
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}
