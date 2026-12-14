package scan

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/complytime/complytime-providers/cmd/ampel-provider/intoto"
	"github.com/complytime/complytime-providers/internal/evidence"
)

func makeTestAttestation(hash string) []byte {
	stmt := map[string]interface{}{
		"_type": "https://in-toto.io/Statement/v1",
		"subject": []map[string]interface{}{
			{
				"name": "test-subject",
				"digest": map[string]string{
					"sha256": hash,
				},
			},
		},
		"predicateType": "http://github.com/carabiner-dev/snappy/specs/branch-rules.yaml",
		"predicate":     map[string]interface{}{},
	}
	data, _ := json.Marshal(stmt)
	return data
}

func makeDSSEAttestation(hash string) []byte {
	stmt := map[string]interface{}{
		"_type": "https://in-toto.io/Statement/v1",
		"subject": []map[string]interface{}{
			{
				"name": "test-subject",
				"digest": map[string]string{
					"sha256": hash,
				},
			},
		},
		"predicateType": "http://github.com/carabiner-dev/snappy/specs/branch-rules.yaml",
		"predicate":     map[string]interface{}{},
	}
	payload, _ := json.Marshal(stmt)
	envelope := intoto.Envelope{
		PayloadType: "application/vnd.in-toto+json",
		Payload:     base64.RawURLEncoding.EncodeToString(payload),
	}
	data, _ := json.Marshal(envelope)
	return data
}

// mockRunner differentiates between snappy and ampel calls.
type mockRunner struct {
	snappyOutput []byte
	ampelOutput  []byte
	snappyErr    error
	ampelErr     error
	lastEnv      []string // captures env from RunWithEnv calls
}

func (m *mockRunner) Run(name string, args ...string) ([]byte, error) {
	return m.run(name, args...)
}

func (m *mockRunner) RunWithEnv(env []string, name string, args ...string) ([]byte, error) {
	m.lastEnv = env
	return m.run(name, args...)
}

func (m *mockRunner) run(name string, args ...string) ([]byte, error) {
	if name == "snappy" {
		if m.snappyErr != nil {
			return nil, m.snappyErr
		}
		return m.snappyOutput, nil
	}
	if name == "ampel" {
		// Write ampel output to the results path specified by --results-path
		if m.ampelOutput != nil {
			for i, arg := range args {
				if arg == "--results-path" && i+1 < len(args) {
					_ = os.WriteFile(args[i+1], m.ampelOutput, 0600)
					break
				}
			}
		}
		if m.ampelErr != nil {
			return nil, m.ampelErr
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unknown command: %s", name)
}

func TestConstructSnappyCommand(t *testing.T) {
	// Test GitHub branch-rules spec
	args := constructSnappyCommand("github", "github.com", "myorg", "myrepo", "main", "/specs/github/branch-rules.yaml")
	require.Equal(t, []string{
		"snappy", "snap",
		"--var", "ORG=myorg",
		"--var", "REPO=myrepo",
		"--var", "BRANCH=main",
		"/specs/github/branch-rules.yaml",
		"--attest",
	}, args)

	// Test GitLab branch-protection spec
	argsGitLab := constructSnappyCommand("gitlab", "gitlab.com", "mygroup", "myproject", "main", "builtin:gitlab/branch-protection.yaml")
	require.Equal(t, []string{
		"snappy", "snap",
		"--var", "HOST=gitlab.com",
		"--var", "GROUP=mygroup",
		"--var", "PROJECT=myproject",
		"--var", "BRANCH=main",
		"builtin:gitlab/branch-protection.yaml",
		"--attest",
	}, argsGitLab)
}

func TestConstructAmpelVerifyCommand(t *testing.T) {
	args := constructAmpelVerifyCommand("abc123", "/policy/path.json", "/attestation/data.json", "/results/output.json")
	require.Equal(t, []string{
		"ampel", "verify",
		"--subject-hash",
		"sha256:abc123",
		"-p", "/policy/path.json",
		"-a", "/attestation/data.json",
		"--allow-skip",
		"--attest-results",
		"--results-path", "/results/output.json",
	}, args)
}

func TestExtractSubjectHash_RawStatement(t *testing.T) {
	attestation := makeTestAttestation("deadbeef123456")
	hash, err := extractSubjectHash(attestation)
	require.NoError(t, err)
	require.Equal(t, "deadbeef123456", hash)
}

func TestExtractSubjectHash_DSSEEnvelope(t *testing.T) {
	attestation := makeDSSEAttestation("abc123def456")
	hash, err := extractSubjectHash(attestation)
	require.NoError(t, err)
	require.Equal(t, "abc123def456", hash)
}

func TestExtractSubjectHash_NoSubjects(t *testing.T) {
	stmt := map[string]interface{}{
		"_type":   "https://in-toto.io/Statement/v1",
		"subject": []map[string]interface{}{},
	}
	data, _ := json.Marshal(stmt)
	_, err := extractSubjectHash(data)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no subjects")
}

func TestExtractSubjectHash_NoSHA256(t *testing.T) {
	stmt := map[string]interface{}{
		"_type": "https://in-toto.io/Statement/v1",
		"subject": []map[string]interface{}{
			{
				"name":   "test",
				"digest": map[string]string{"sha512": "somehash"},
			},
		},
	}
	data, _ := json.Marshal(stmt)
	_, err := extractSubjectHash(data)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no sha256 digest")
}

func TestExtractSubjectHash_InvalidJSON(t *testing.T) {
	_, err := extractSubjectHash([]byte("not json"))
	require.Error(t, err)
}

func TestWriteSpecFiles(t *testing.T) {
	dir := t.TempDir()
	err := WriteSpecFiles(dir)
	require.NoError(t, err)

	// Test GitHub branch-rules spec file
	githubSpecPath := filepath.Join(dir, "github", "branch-rules.yaml")
	githubData, err := os.ReadFile(githubSpecPath)
	require.NoError(t, err)
	require.Contains(t, string(githubData), "branch-rules.yaml")
	require.Contains(t, string(githubData), "${ORG}")

	// Test GitLab branch-protection spec files
	gitlabBranchPath := filepath.Join(dir, "gitlab", "branch-protection.yaml")
	gitlabBranchData, err := os.ReadFile(gitlabBranchPath)
	require.NoError(t, err)
	require.Contains(t, string(gitlabBranchData), "branch-protection.yaml")
	require.Contains(t, string(gitlabBranchData), "${HOST}")
	require.Contains(t, string(gitlabBranchData), "${GROUP}")
	require.Contains(t, string(gitlabBranchData), "${PROJECT}")

	// Test GitLab project-approvals spec file
	gitlabApprovalsPath := filepath.Join(dir, "gitlab", "project-approvals.yaml")
	gitlabApprovalsData, err := os.ReadFile(gitlabApprovalsPath)
	require.NoError(t, err)
	require.Contains(t, string(gitlabApprovalsData), "project-approvals.yaml")
}

// specRelPaths returns every embedded spec file relative to the embedded
// "specs" root, mirroring the layout WriteSpecFiles materializes on disk.
// The list is derived by walking the embedded filesystem itself, so a spec
// added to the embedded tree is covered automatically instead of escaping
// a hardcoded list. The result is sorted for determinism.
func specRelPaths(t *testing.T) []string {
	t.Helper()
	var paths []string
	err := fs.WalkDir(embeddedSpecs, "specs", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip the walked root and intermediate directories: only spec
		// files map to materialized relative paths.
		if d.IsDir() {
			return nil
		}
		paths = append(paths, strings.TrimPrefix(path, "specs/"))
		return nil
	})
	require.NoError(t, err, "walking the embedded specs tree")
	sort.Strings(paths)
	return paths
}

// embeddedSpecBytes returns the embedded content for one of the relative
// paths reported by specRelPaths() so tests derive expected bytes from the
// embedded filesystem instead of hardcoding file contents.
func embeddedSpecBytes(t *testing.T, relPath string) []byte {
	t.Helper()
	data, err := embeddedSpecs.ReadFile("specs/" + relPath)
	require.NoError(t, err, "reading embedded spec %s", relPath)
	return data
}

// requireMaterializedSpecs asserts that every embedded spec file exists under
// dir with exactly the embedded bytes.
func requireMaterializedSpecs(t *testing.T, dir string) {
	t.Helper()
	for _, relPath := range specRelPaths(t) {
		path := filepath.Join(dir, filepath.FromSlash(relPath))
		data, err := os.ReadFile(path)
		require.NoError(t, err, "reading materialized spec %s", relPath)
		require.Equal(t, embeddedSpecBytes(t, relPath), data, "content of %s", relPath)
	}
}

// pinnedSpecMtime is the fixed old instant tests pin spec mtimes to so
// assertions are immune to filesystem mtime granularity: any rewrite would
// move the mtime to the current time.
const pinnedSpecMtime int64 = 1_000_000_000

// pinSpecMtime pins one materialized spec file's mtime to fixedTime and
// asserts the filesystem stored the pin, so any later rewrite moves it.
func pinSpecMtime(t *testing.T, path, relPath string, fixedTime time.Time) {
	t.Helper()
	require.NoError(t, os.Chtimes(path, fixedTime, fixedTime), "pinning mtime of %s", relPath)
	info, err := os.Stat(path)
	require.NoError(t, err, "stat %s after pinning its mtime", relPath)
	require.Equal(t, fixedTime, info.ModTime(),
		"filesystem must store the pinned mtime of %s", relPath)
}

// requirePinnedMtime asserts a spec file's mtime is still fixedTime. The
// message parameter keeps each test's failure diagnostic specific.
func requirePinnedMtime(t *testing.T, path, relPath string, fixedTime time.Time, msg string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err, "stat %s", relPath)
	require.Equal(t, fixedTime, info.ModTime(), msg, relPath)
}

// tamperSpec overwrites one materialized spec file with a same-length copy
// of its embedded bytes whose first byte is flipped. Flipping a single byte
// keeps the file size identical, so an implementation that only compares
// sizes would skip the repair. It returns the tampered file's path together
// with the untampered embedded bytes for the test's post-repair assertions.
func tamperSpec(t *testing.T, dir, relPath string) (string, []byte) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(relPath))
	embedded := embeddedSpecBytes(t, relPath)
	require.NotEmpty(t, embedded, "embedded spec %s must not be empty", relPath)
	tampered := append([]byte(nil), embedded...)
	tampered[0] ^= 0xFF
	require.False(t, bytes.Equal(tampered, embedded),
		"the tampered copy must differ from the embedded bytes")
	require.NoError(t, os.WriteFile(path, tampered, 0600))
	info, err := os.Stat(path)
	require.NoError(t, err, "stat tampered spec %s", relPath)
	require.Equal(t, int64(len(embedded)), info.Size(),
		"the tampered file must keep the embedded length")
	return path, embedded
}

func TestWriteSpecFiles_Idempotent(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, WriteSpecFiles(dir))
	requireMaterializedSpecs(t, dir)

	// Drift one spec's mode to 0640 without touching its bytes: the second
	// call must leave the mode alone too, proving the content-match skip
	// preserves mode as well as content and mtime.
	modeRel := "github/branch-rules.yaml"
	modePath := filepath.Join(dir, filepath.FromSlash(modeRel))
	require.NoError(t, os.Chmod(modePath, 0640), "chmod %s to 0640", modeRel)

	// Pin every mtime to a fixed old instant so the final assertion is immune
	// to filesystem mtime granularity: any rewrite would move the mtime to
	// the current time.
	fixedTime := time.Unix(pinnedSpecMtime, 0)
	type specSnapshot struct {
		path    string
		relPath string
		content []byte
	}
	paths := specRelPaths(t)
	snapshots := make([]specSnapshot, 0, len(paths))
	for _, relPath := range paths {
		path := filepath.Join(dir, filepath.FromSlash(relPath))
		content, err := os.ReadFile(path)
		require.NoError(t, err, "reading %s before the second call", relPath)
		snapshots = append(snapshots, specSnapshot{path: path, relPath: relPath, content: content})
		pinSpecMtime(t, path, relPath, fixedTime)
	}

	require.NoError(t, WriteSpecFiles(dir))

	for _, snapshot := range snapshots {
		content, err := os.ReadFile(snapshot.path)
		require.NoError(t, err)
		require.Equal(t, snapshot.content, content, "content of %s must be unchanged", snapshot.path)
		requirePinnedMtime(t, snapshot.path, snapshot.relPath, fixedTime,
			"mtime of %s must be untouched, proving no rewrite")
	}

	// The loop above already proved the mode-drifted spec kept its content
	// and pinned mtime; its mode must survive as well, catching an
	// implementation that normalizes modes on the skip path without
	// rewriting content.
	modeInfo, err := os.Stat(modePath)
	require.NoError(t, err, "stat %s after the second call", modeRel)
	require.Equal(t, os.FileMode(0640), modeInfo.Mode().Perm(),
		"mode of %s must stay 0640, proving the skip path preserves mode", modeRel)
}

func TestWriteSpecFiles_RepairsModifiedDrift(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, WriteSpecFiles(dir))

	// Tamper with a same-length copy of one spec, so an implementation that
	// only compares sizes would skip the repair. The pinned sibling mtimes
	// below catch an implementation that rewrites every file whenever any
	// one of them differs.
	driftedRel := "gitlab/branch-protection.yaml"
	driftedPath, embedded := tamperSpec(t, dir, driftedRel)

	// Pin the mtimes of the two untouched siblings to a fixed old instant:
	// when the repair skips matching files individually, their mtimes must
	// stay exactly at the pinned time.
	fixedTime := time.Unix(pinnedSpecMtime, 0)
	siblings := []string{
		"github/branch-rules.yaml",
		"gitlab/project-approvals.yaml",
	}
	for _, relPath := range siblings {
		path := filepath.Join(dir, filepath.FromSlash(relPath))
		pinSpecMtime(t, path, relPath, fixedTime)
	}

	require.NoError(t, WriteSpecFiles(dir))
	requireMaterializedSpecs(t, dir)

	repaired, err := os.ReadFile(driftedPath)
	require.NoError(t, err, "reading the tampered file after the repair call")
	require.Equal(t, embedded, repaired,
		"the tampered file must be restored to the embedded bytes")

	for _, relPath := range siblings {
		path := filepath.Join(dir, filepath.FromSlash(relPath))
		requirePinnedMtime(t, path, relPath, fixedTime,
			"mtime of untouched sibling %s must stay pinned, proving per-file skip")
	}
}

func TestWriteSpecFiles_RepairsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		// Root bypasses file permission checks. The two cases reach the
		// caller's error-to-write fall-through through different helper
		// branches: TestWriteSpecFiles_RecreatesDeleted hits the os.Stat
		// ENOENT branch, while the 0200 target below passes stat and fails
		// at os.Open with EACCES. Only the caller-level fall-through is shared.
		t.Skip("requires non-root: root bypasses file permission checks")
	}

	dir := t.TempDir()
	require.NoError(t, WriteSpecFiles(dir))

	// Drift the file and make it write-only (0200): reading it back fails
	// with EACCES, so WriteSpecFiles cannot take the content-match skip, while
	// the owner can still open the file for writing. The drift makes the
	// repair observable: an implementation that silently skips unreadable
	// targets would leave the tampered bytes in place.
	unreadableRel := "github/branch-rules.yaml"
	unreadablePath, embedded := tamperSpec(t, dir, unreadableRel)
	require.NoError(t, os.Chmod(unreadablePath, 0200))

	require.NoError(t, WriteSpecFiles(dir))

	// Restore the read bit to inspect the result. The mode itself is
	// deliberately not asserted: the requirement is only that a write
	// happened on the unreadable target.
	require.NoError(t, os.Chmod(unreadablePath, 0600))
	repaired, err := os.ReadFile(unreadablePath)
	require.NoError(t, err, "reading the repaired file")
	require.Equal(t, embedded, repaired,
		"an unreadable spec file must be rewritten with the embedded bytes")
}

func TestWriteSpecFiles_RecreatesDeleted(t *testing.T) {
	// Each subtest owns its destination directory and materializes its own
	// baseline, so the cases share no state and can run in any order
	// (including -shuffle).
	t.Run("deleted file is recreated", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, WriteSpecFiles(dir))

		require.NoError(t, os.Remove(filepath.Join(dir, "github", "branch-rules.yaml")))
		require.NoError(t, WriteSpecFiles(dir))
		requireMaterializedSpecs(t, dir)
	})

	t.Run("deleted directory subtree is recreated", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, WriteSpecFiles(dir))

		require.NoError(t, os.RemoveAll(filepath.Join(dir, "gitlab")))
		require.NoError(t, WriteSpecFiles(dir))
		requireMaterializedSpecs(t, dir)
	})
}

func TestWriteSpecFiles_PreservesModes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, WriteSpecFiles(dir))

	// Files are created with 0600 and directories with 0750 before the
	// process umask is applied. Probe the umask with a 0777 directory first
	// so both expected modes can be asserted exactly: the previous checks,
	// exact 0600 for files and owner-rwx/no-world for directories, would
	// also pass for a umask-stripped file mode or a 0700 implementation.
	ref := t.TempDir()
	probe := filepath.Join(ref, "probe")
	require.NoError(t, os.Mkdir(probe, 0777), "creating the umask probe directory")
	refInfo, err := os.Stat(probe)
	require.NoError(t, err, "stat the umask probe directory")
	umask := os.FileMode(0777) &^ refInfo.Mode().Perm()

	wantFile := os.FileMode(0600) &^ umask
	for _, relPath := range specRelPaths(t) {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(relPath)))
		require.NoError(t, err, "stat %s", relPath)
		require.True(t, info.Mode().IsRegular(), "%s must be a regular file", relPath)
		require.Equal(t, wantFile, info.Mode().Perm(),
			"mode of %s must be 0600 masked by the umask", relPath)
	}

	wantDir := os.FileMode(0750) &^ umask
	dirSet := make(map[string]struct{})
	for _, relPath := range specRelPaths(t) {
		for dir := path.Dir(relPath); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
			dirSet[dir] = struct{}{}
		}
	}
	dirNames := make([]string, 0, len(dirSet))
	for dirName := range dirSet {
		dirNames = append(dirNames, dirName)
	}
	sort.Strings(dirNames)
	for _, dirName := range dirNames {
		info, err := os.Stat(filepath.Join(dir, dirName))
		require.NoError(t, err, "stat %s directory", dirName)
		require.True(t, info.IsDir(), "%s must be a directory", dirName)
		require.Equal(t, wantDir, info.Mode().Perm(),
			"mode of the %s directory must be 0750 masked by the umask", dirName)
	}
}

func TestWriteSpecFiles_PreservesModeOnDrift(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, WriteSpecFiles(dir))

	// A rewrite must preserve the mode an existing file already carries:
	// os.WriteFile applies its permission argument only when it creates the
	// file. 0640 stays readable, so this assertion holds for any uid,
	// including root.
	driftedRel := "github/branch-rules.yaml"
	driftedPath, embedded := tamperSpec(t, dir, driftedRel)
	require.NoError(t, os.Chmod(driftedPath, 0640))

	require.NoError(t, WriteSpecFiles(dir))

	repaired, err := os.ReadFile(driftedPath)
	require.NoError(t, err, "reading the repaired file")
	require.Equal(t, embedded, repaired,
		"the drifted file must be restored to the embedded bytes")
	info, err := os.Stat(driftedPath)
	require.NoError(t, err, "stat the repaired file")
	require.Equal(t, os.FileMode(0640), info.Mode().Perm(),
		"rewriting an existing spec must preserve its 0640 mode")
}

func TestWriteSpecFiles_RepairsSizeMismatch(t *testing.T) {
	// A size mismatch short-circuits fileContentEqual before its read. Each
	// subtest materializes its own baseline and leaves the target a regular
	// file so only the size check stands between it and the repair.
	cases := []struct {
		name   string
		mutate func(embedded []byte) []byte
	}{
		{
			name: "grown file",
			mutate: func(embedded []byte) []byte {
				return append(append([]byte(nil), embedded...), 'x')
			},
		},
		{
			name: "shrunk file",
			mutate: func(embedded []byte) []byte {
				return append([]byte(nil), embedded[:len(embedded)-1]...)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, WriteSpecFiles(dir))

			relPath := "github/branch-rules.yaml"
			path := filepath.Join(dir, filepath.FromSlash(relPath))
			embedded := embeddedSpecBytes(t, relPath)
			require.NotEmpty(t, embedded, "embedded spec %s must not be empty", relPath)
			require.NoError(t, os.WriteFile(path, tc.mutate(embedded), 0600))

			require.NoError(t, WriteSpecFiles(dir))
			requireMaterializedSpecs(t, dir)
		})
	}
}

func TestWriteSpecFiles_MultipleDestinations(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()

	require.NoError(t, WriteSpecFiles(first))
	requireMaterializedSpecs(t, first)

	// Pin every first-destination mtime to a fixed old instant so the
	// final assertion can prove the second call did not rewrite those files:
	// any rewrite would move the mtime to the current time.
	fixedTime := time.Unix(pinnedSpecMtime, 0)
	for _, relPath := range specRelPaths(t) {
		path := filepath.Join(first, filepath.FromSlash(relPath))
		pinSpecMtime(t, path, relPath, fixedTime)
	}

	require.NoError(t, WriteSpecFiles(second))
	requireMaterializedSpecs(t, second)

	// The second call must not disturb or depend on the first destination.
	for _, relPath := range specRelPaths(t) {
		path := filepath.Join(first, filepath.FromSlash(relPath))
		requirePinnedMtime(t, path, relPath, fixedTime,
			"mtime of %s in first destination must stay pinned, proving no cross-destination rewrite")
	}
	requireMaterializedSpecs(t, first)
}

func TestWriteSpecFiles_ErrorAndRetry(t *testing.T) {
	dir := t.TempDir()

	// A directory occupying a spec file path makes the write fail
	// deterministically without permission tricks, which would not fail
	// when tests run as root.
	blocker := filepath.Join(dir, "github", "branch-rules.yaml")
	require.NoError(t, os.MkdirAll(blocker, 0750))

	err := WriteSpecFiles(dir)
	require.Error(t, err, "writing a spec under a path occupied by a directory must return an error")
	require.Contains(t, err.Error(), "writing spec file")

	// A failed call must not latch state: once the blocker is gone, the
	// next call succeeds and writes the correct bytes.
	require.NoError(t, os.RemoveAll(blocker))
	require.NoError(t, WriteSpecFiles(dir))
	requireMaterializedSpecs(t, dir)
}

func TestWriteSpecFiles_MkdirFailureAndRetry(t *testing.T) {
	dir := t.TempDir()

	// A regular file occupying the "github" directory path makes the
	// directory creation inside WriteSpecFiles fail with ENOTDIR
	// deterministically, without permission tricks that would not fail
	// when tests run as root.
	blocker := filepath.Join(dir, "github")
	require.NoError(t, os.WriteFile(blocker, []byte("not a directory"), 0600))

	err := WriteSpecFiles(dir)
	require.Error(t, err,
		"creating a spec directory under a path occupied by a regular file must return an error")
	require.Contains(t, err.Error(), "creating spec directory")

	// A failed call must not latch state: once the blocker is gone, the
	// next call succeeds and writes the correct bytes.
	require.NoError(t, os.Remove(blocker))
	require.NoError(t, WriteSpecFiles(dir))
	requireMaterializedSpecs(t, dir)
}

func TestResolveSpecPath(t *testing.T) {
	tests := []struct {
		specRef  string
		specDir  string
		expected string
	}{
		{"/opt/specs/custom.yaml", "/tmp/specs", "/opt/specs/custom.yaml"},
		{"github/branch-rules.yaml", "/tmp/specs", "/tmp/specs/github/branch-rules.yaml"},
		{"custom-check.yaml", "/tmp/specs", "/tmp/specs/custom-check.yaml"},
		{"custom-check.yml", "/tmp/specs", "/tmp/specs/custom-check.yml"},
		{"builtin-name", "/tmp/specs", "builtin-name"},
		{"builtin:github/branch-rules.yaml", "/tmp/specs", "builtin:github/branch-rules.yaml"},
	}
	for _, tc := range tests {
		got := ResolveSpecPath(tc.specRef, tc.specDir)
		require.Equal(t, tc.expected, got, "specRef=%s specDir=%s", tc.specRef, tc.specDir)
	}
}

func TestSanitizeSpecName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"github/branch-rules.yaml", "github--branch-rules"},
		{"/opt/specs/custom-check.yaml", "--opt--specs--custom-check"},
		{"branch-rules.yml", "branch-rules"},
		{"builtin-name", "builtin-name"},
		{"builtin:github/branch-rules.yaml", "github--branch-rules"},
	}
	for _, tc := range tests {
		got := SanitizeSpecName(tc.input)
		require.Equal(t, tc.expected, got, "input: %s", tc.input)
	}
}

func TestSanitizeSpecName_SameBasenameDifferentDirs(t *testing.T) {
	// Specs with the same basename in different directories must
	// produce distinct labels (prevents evidence ID collisions).
	a := SanitizeSpecName("team-a/check.yaml")
	b := SanitizeSpecName("team-b/check.yaml")
	require.NotEqual(t, a, b,
		"same-basename specs in different dirs must produce distinct labels")
	require.Equal(t, "team-a--check", a)
	require.Equal(t, "team-b--check", b)
}

func TestSanitizeSpecName_DeepNestedPaths(t *testing.T) {
	// Specs sharing the same immediate parent and basename but
	// differing in ancestry must produce distinct labels.
	a := SanitizeSpecName("dept-a/team/check.yaml")
	b := SanitizeSpecName("dept-b/team/check.yaml")
	require.NotEqual(t, a, b,
		"deep-nested specs with same parent/base must produce distinct labels")
	require.Equal(t, "dept-a--team--check", a)
	require.Equal(t, "dept-b--team--check", b)
}

func writeTempPolicy(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "policy.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"policies":[]}`), 0600))
	return path
}

func testEvaluation(t *testing.T, root string) *evidence.Evaluation {
	t.Helper()
	identity, err := evidence.ExecutionIdentity()
	require.NoError(t, err)
	evaluation, err := evidence.Allocate(evidence.StorageOptions{WorkspaceRoot: root,
		ResultsRoot: filepath.Join(root, "results"), Identity: identity}, "repo", "main", "spec")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, evaluation.Close()) })
	return evaluation
}

func TestValidatePolicyFile(t *testing.T) {
	t.Run("existing file", func(t *testing.T) {
		tmpDir := t.TempDir()
		path := writeTempPolicy(t, tmpDir)
		require.NoError(t, validatePolicyFile(path))
	})
	t.Run("missing file", func(t *testing.T) {
		err := validatePolicyFile(filepath.Join(t.TempDir(), "nonexistent.json"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "policy file not found")
		require.Contains(t, err.Error(), "was Generate called?")
	})
}

func TestScanRepository_MockSuccess(t *testing.T) {
	tmpDir := t.TempDir()
	attestation := makeTestAttestation("abc123def456")
	ampelOutput := []byte(`{"predicate":{"status":"PASS","results":[]}}`)

	runner := &mockRunner{
		snappyOutput: attestation,
		ampelOutput:  ampelOutput,
	}
	repo := RepoTarget{
		URL:      "https://github.com/myorg/myrepo",
		Platform: "github",
	}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    filepath.Join(tmpDir, "specs"),
	}

	specPath := ResolveSpecPath("github/branch-rules.yaml", cfg.SpecDir)
	result, err := ScanRepository(repo, "main", specPath, cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, ampelOutput, result.Output)

	// Both tool outputs belong to the explicitly supplied evaluation.
	attestationFile := cfg.Evaluation.Path(evidence.SnappyFile)
	saved, err := os.ReadFile(attestationFile)
	require.NoError(t, err)
	require.Equal(t, attestation, saved)

	ampelResultFile := cfg.Evaluation.Path(evidence.AmpelFile)
	savedAmpel, err := os.ReadFile(ampelResultFile)
	require.NoError(t, err)
	require.Equal(t, ampelOutput, savedAmpel)
}

func TestScanRepository_GitLabSupported(t *testing.T) {
	tmpDir := t.TempDir()
	attestation := makeTestAttestation("gitlab123")
	ampelOutput := []byte(`{"predicate":{"status":"PASS","results":[]}}`)

	runner := &mockRunner{
		snappyOutput: attestation,
		ampelOutput:  ampelOutput,
	}
	repo := RepoTarget{
		URL:      "https://gitlab.com/myorg/myrepo",
		Platform: "gitlab",
	}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	result, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, ampelOutput, result.Output)
}

func TestScanRepository_SnappyError(t *testing.T) {
	tmpDir := t.TempDir()
	runner := &mockRunner{
		snappyErr: fmt.Errorf("exec: \"snappy\": executable file not found in $PATH"),
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	_, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "snappy failed")
}

func TestScanRepository_AmpelExitError_SavesResult(t *testing.T) {
	// ampel verify exits non-zero when policy checks fail, but output is valid
	tmpDir := t.TempDir()
	ampelOutput := []byte(`{"predicate":{"status":"FAIL","results":[]}}`)
	runner := &mockRunner{
		snappyOutput: makeTestAttestation("abc123"),
		ampelOutput:  ampelOutput,
		ampelErr:     &exec.ExitError{ProcessState: nil},
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	specPath := ResolveSpecPath("github/branch-rules.yaml", cfg.SpecDir)
	result, err := ScanRepository(repo, "main", specPath, cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, ampelOutput, result.Output)

	// Verify ampel intoto file was saved despite non-zero exit
	ampelResultFile := cfg.Evaluation.Path(evidence.AmpelFile)
	saved, err := os.ReadFile(ampelResultFile)
	require.NoError(t, err)
	require.Equal(t, ampelOutput, saved)
}

func TestScanRepository_AmpelNonExecError(t *testing.T) {
	// Non-exec errors (e.g., command not found) are fatal
	tmpDir := t.TempDir()
	runner := &mockRunner{
		snappyOutput: makeTestAttestation("abc123"),
		ampelErr:     fmt.Errorf("exec: \"ampel\": executable file not found in $PATH"),
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	_, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "ampel verify failed")
}

func TestScanRepository_InvalidAttestationHash(t *testing.T) {
	// Snappy returns data that can't be parsed for a hash
	tmpDir := t.TempDir()
	runner := &mockRunner{
		snappyOutput: []byte(`{"_type":"statement","subject":[]}`),
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	_, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "extracting subject hash")
}

func TestScanRepository_WithAccessToken_GitHub(t *testing.T) {
	tmpDir := t.TempDir()
	attestation := makeTestAttestation("abc123def456")
	ampelOutput := []byte(`{"predicate":{"status":"PASS","results":[]}}`)

	runner := &mockRunner{
		snappyOutput: attestation,
		ampelOutput:  ampelOutput,
	}
	repo := RepoTarget{
		URL:         "https://github.com/myorg/myrepo",
		AccessToken: "ghp_testtoken123",
		Platform:    "github",
	}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	result, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify RunWithEnv was called with GITHUB_TOKEN set
	require.NotNil(t, runner.lastEnv)
	var foundToken bool
	for _, e := range runner.lastEnv {
		if e == "GITHUB_TOKEN=ghp_testtoken123" {
			foundToken = true
			break
		}
	}
	require.True(t, foundToken, "GITHUB_TOKEN should be set in env")
}

func TestScanRepository_WithAccessToken_GitLab(t *testing.T) {
	tmpDir := t.TempDir()
	attestation := makeTestAttestation("gitlab123")
	ampelOutput := []byte(`{"predicate":{"status":"PASS","results":[]}}`)

	runner := &mockRunner{
		snappyOutput: attestation,
		ampelOutput:  ampelOutput,
	}
	repo := RepoTarget{
		URL:         "https://gitlab.com/myorg/myrepo",
		AccessToken: "glpat-testtoken",
		Platform:    "gitlab",
	}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	result, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify RunWithEnv was called with GITLAB_TOKEN set
	require.NotNil(t, runner.lastEnv)
	var foundToken bool
	for _, e := range runner.lastEnv {
		if e == "GITLAB_TOKEN=glpat-testtoken" {
			foundToken = true
			break
		}
	}
	require.True(t, foundToken, "GITLAB_TOKEN should be set in env")
}

func TestScanRepository_NoAccessToken_UsesRun(t *testing.T) {
	tmpDir := t.TempDir()
	attestation := makeTestAttestation("abc123")
	ampelOutput := []byte(`{"predicate":{"status":"PASS","results":[]}}`)

	runner := &mockRunner{
		snappyOutput: attestation,
		ampelOutput:  ampelOutput,
	}
	repo := RepoTarget{
		URL:      "https://github.com/myorg/myrepo",
		Platform: "github",
	}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	result, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify RunWithEnv was NOT called (no custom env)
	require.Nil(t, runner.lastEnv, "RunWithEnv should not be called when no token is set")
}

func TestScanRepository_MissingPolicyFile(t *testing.T) {
	tmpDir := t.TempDir()
	runner := &mockRunner{
		snappyOutput: makeTestAttestation("abc123"),
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: filepath.Join(tmpDir, "nonexistent-policy.json"),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	_, err := ScanRepository(repo, "main", "/specs/test.yaml", cfg, runner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "policy file not found")
	require.Contains(t, err.Error(), "was Generate called?")
}

func TestScanRepository_AmpelExitError_NoResultFile(t *testing.T) {
	// ampel verify exits non-zero and doesn't write a result file
	tmpDir := t.TempDir()
	runner := &mockRunner{
		snappyOutput: makeTestAttestation("abc123"),
		ampelOutput:  nil, // no output written to file
		ampelErr:     &exec.ExitError{ProcessState: nil},
	}
	repo := RepoTarget{URL: "https://github.com/myorg/myrepo", Platform: "github"}
	cfg := ScanConfig{
		PolicyPath: writeTempPolicy(t, tmpDir),
		Evaluation: testEvaluation(t, tmpDir),
		SpecDir:    t.TempDir(),
	}

	specPath := ResolveSpecPath("github/branch-rules.yaml", cfg.SpecDir)
	_, err := ScanRepository(repo, "main", specPath, cfg, runner)
	require.Error(t, err)
	require.Contains(t, err.Error(), "reading ampel results")
	require.Contains(t, err.Error(), "ampel output:")
}
