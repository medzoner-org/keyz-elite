package localprofile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"keyz-elite-400/internal/privatefile"
)

func skipWithoutPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no permission bits")
	}
}

func newTestHistory(t *testing.T) *History {
	t.Helper()
	// t.TempDir leaves the directory at 0777 &^ umask, so create the store
	// itself private as NewHistory requires.
	dir := filepath.Join(t.TempDir(), "magasin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("Mkdir : %v", err)
	}
	history, err := NewHistory(dir)
	if err != nil {
		t.Fatalf("NewHistory : %v", err)
	}
	return history
}

func TestNewHistoryChecksStoreDirectory(t *testing.T) {
	t.Parallel()

	t.Run("absent", func(t *testing.T) {
		_, err := NewHistory(filepath.Join(t.TempDir(), "manquant"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v, attendu fs.ErrNotExist", err)
		}
	})

	t.Run("fichier", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "profil.json")
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewHistory(path); err == nil {
			t.Fatal("NewHistory sur un fichier : erreur attendue")
		}
	})

	t.Run("public", func(t *testing.T) {
		skipWithoutPermissions(t)
		dir := filepath.Join(t.TempDir(), "public")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := NewHistory(dir); !errors.Is(err, ErrUnsafeStore) {
			t.Fatalf("err = %v, attendu ErrUnsafeStore", err)
		}
	})

	t.Run("lien symbolique", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "cible")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "lien")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := NewHistory(link); !errors.Is(err, ErrUnsafeStore) {
			t.Fatalf("err = %v, attendu ErrUnsafeStore", err)
		}
	})
}

func TestStoreInvariantsRecheckedOnEveryOperation(t *testing.T) {
	skipWithoutPermissions(t)
	t.Parallel()
	history := newTestHistory(t)
	id, err := history.Append(Profile{Name: "bureau", Effect: "static", Level: 80})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(history.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(Profile{Name: "soir", Effect: "breathe", Level: 40}); !errors.Is(err, ErrUnsafeStore) {
		t.Fatalf("Append = %v, attendu ErrUnsafeStore", err)
	}
	if _, err := history.Load(id); !errors.Is(err, ErrUnsafeStore) {
		t.Fatalf("Load = %v, attendu ErrUnsafeStore", err)
	}
	if _, err := history.List(); !errors.Is(err, ErrUnsafeStore) {
		t.Fatalf("List = %v, attendu ErrUnsafeStore", err)
	}
}

func TestAppendThenLoadAndList(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	first := Profile{Name: "bureau", Effect: "static", Level: 80}
	second := Profile{Name: "soir", Effect: "breathe", Level: 40}

	id, err := history.Append(first)
	if err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Fatalf("premier identifiant = %d, attendu 1", id)
	}
	secondID, err := history.Append(second)
	if err != nil {
		t.Fatal(err)
	}
	if secondID != 2 {
		t.Fatalf("second identifiant = %d, attendu 2", secondID)
	}

	got, err := history.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if got != first {
		t.Fatalf("Load = %+v, attendu %+v", got, first)
	}

	// The stored bytes are exactly the codec document, private and bounded.
	raw, err := os.ReadFile(filepath.Join(history.dir, id.fileName()))
	if err != nil {
		t.Fatal(err)
	}
	want, err := first.Export()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, want) {
		t.Fatalf("contenu = %s, attendu %s", raw, want)
	}
	info, err := os.Stat(filepath.Join(history.dir, id.fileName()))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %v, attendu 0600", info.Mode().Perm())
	}

	revisions, err := history.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != 2 || revisions[0].ID != secondID || revisions[0].Profile != second ||
		revisions[1].ID != id || revisions[1].Profile != first {
		t.Fatalf("List = %+v", revisions)
	}
}

func TestListEmptyStore(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	revisions, err := history.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != 0 {
		t.Fatalf("List = %+v, attendu vide", revisions)
	}
	if _, err := history.Load(1); !errors.Is(err, ErrUnknownRevision) {
		t.Fatalf("Load = %v, attendu ErrUnknownRevision", err)
	}
}

func TestAppendRefusesInvalidProfile(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	if _, err := history.Append(Profile{Name: "", Effect: "static", Level: 80}); err == nil {
		t.Fatal("Append d’un profil invalide : erreur attendue")
	}
	// Export runs before the store is touched: nothing is created.
	entries, err := os.ReadDir(history.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("entrées = %d, attendu 0", len(entries))
	}
}

func TestAppendPrunesOldestAtLimit(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	total := MaxRevisions + 5
	for i := 0; i < total; i++ {
		profile := Profile{Name: Name(fmt.Sprintf("p%02d", i)), Effect: "static", Level: 20}
		id, err := history.Append(profile)
		if err != nil {
			t.Fatalf("Append %d : %v", i, err)
		}
		if id != RevisionID(i+1) {
			t.Fatalf("identifiant = %d, attendu %d", id, i+1)
		}
	}

	entries, err := os.ReadDir(history.dir)
	if err != nil {
		t.Fatal(err)
	}
	stored := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			stored++
		}
	}
	if stored != MaxRevisions {
		t.Fatalf("fichiers de révision = %d, attendu %d", stored, MaxRevisions)
	}
	for _, id := range []RevisionID{1, 5} {
		if _, err := history.Load(id); !errors.Is(err, ErrUnknownRevision) {
			t.Fatalf("Load(%d) = %v, attendu ErrUnknownRevision", id, err)
		}
	}
	if _, err := history.Load(6); err != nil {
		t.Fatalf("Load(6) : %v", err)
	}
	if _, err := history.Load(RevisionID(total)); err != nil {
		t.Fatalf("Load(%d) : %v", total, err)
	}

	revisions, err := history.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != MaxRevisions {
		t.Fatalf("List = %d révisions, attendu %d", len(revisions), MaxRevisions)
	}
	if revisions[0].ID != RevisionID(total) || revisions[len(revisions)-1].ID != 6 {
		t.Fatalf("bornes de List = %d…%d, attendu %d…6", revisions[0].ID, revisions[len(revisions)-1].ID, total)
	}
}

func TestRetentionPreservesRevisionsOnFailedPublishAndRecoversOverflow(t *testing.T) {
	t.Parallel()
	h := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	raw, err := profile.Export()
	if err != nil {
		t.Fatal(err)
	}
	root, err := openStore(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	prior := make([]RevisionID, MaxRevisions)
	for i := range prior {
		prior[i] = RevisionID(i + 1)
		if err := root.WriteFile(prior[i].fileName(), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if id, err := commitRevision(root, prior, prior[len(prior)-1], raw); err == nil || id != 0 {
		t.Fatalf("publication avec collision : id %v, erreur %v", id, err)
	}
	if _, err := h.Load(prior[0]); err != nil {
		t.Fatalf("ancienne révision perdue après collision : %v", err)
	}

	// Simulate a process interrupted after publishing but before pruning.
	if err := publishRevision(root, MaxRevisions+1, raw); err != nil {
		t.Fatal(err)
	}
	list, err := h.List()
	if err != nil || len(list) != MaxRevisions || list[0].ID != MaxRevisions+1 {
		t.Fatalf("liste en attente de purge : longueur %d, erreur %v", len(list), err)
	}
	if id, err := h.Append(profile); err != nil || id != MaxRevisions+2 {
		t.Fatalf("reprise : id %v, erreur %v", id, err)
	}
	if _, err := h.Load(2); !errors.Is(err, ErrUnknownRevision) {
		t.Fatalf("rétention après reprise : %v", err)
	}
	if _, err := h.Load(3); err != nil {
		t.Fatalf("révision encore dans la période de rétention : %v", err)
	}
}

func TestAppendOnlyCleansRecognizedTempFiles(t *testing.T) {
	t.Parallel()
	h := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	valid := filepath.Join(h.dir, ".tmp-0000000001")
	foreign := filepath.Join(h.dir, ".tmp-notes")
	for _, path := range []string{valid, foreign} {
		if err := os.WriteFile(path, []byte("à conserver si non reconnu"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Append(profile); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("fichier étranger accepté : %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Append(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(valid); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("fichier temporaire non retiré : %v", err)
	}
}

func TestLoadRejectsInvalidIdentifiers(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	for _, id := range []RevisionID{0, maxRevisionID + 1, 42} {
		if _, err := history.Load(id); !errors.Is(err, ErrUnknownRevision) {
			t.Fatalf("Load(%d) = %v, attendu ErrUnknownRevision", id, err)
		}
	}
}

func TestLoadRejectsUnsafeRevisionFiles(t *testing.T) {
	t.Parallel()
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	raw, err := profile.Export()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("lien symbolique", func(t *testing.T) {
		history := newTestHistory(t)
		outside := filepath.Join(t.TempDir(), "exterieur.json")
		if err := os.WriteFile(outside, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(history.dir, RevisionID(1).fileName())); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Load(1); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Load = %v, attendu ErrStoreIntegrity", err)
		}
		if _, err := history.Append(profile); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Append = %v, attendu ErrStoreIntegrity", err)
		}
	})

	t.Run("répertoire", func(t *testing.T) {
		history := newTestHistory(t)
		if err := os.Mkdir(filepath.Join(history.dir, RevisionID(1).fileName()), 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Load(1); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Load = %v, attendu ErrStoreIntegrity", err)
		}
	})

	t.Run("non privé", func(t *testing.T) {
		skipWithoutPermissions(t)
		history := newTestHistory(t)
		if _, err := history.Append(profile); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(history.dir, RevisionID(1).fileName()), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Load(1); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Load = %v, attendu ErrStoreIntegrity", err)
		}
	})

	t.Run("trop gros", func(t *testing.T) {
		history := newTestHistory(t)
		oversized := bytes.Repeat([]byte("x"), MaxBytes+1)
		if err := os.WriteFile(filepath.Join(history.dir, RevisionID(7).fileName()), oversized, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Load(7); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Load = %v, attendu ErrStoreIntegrity", err)
		}
	})

	t.Run("document illisible", func(t *testing.T) {
		history := newTestHistory(t)
		if _, err := history.Append(profile); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(history.dir, RevisionID(1).fileName()), []byte("pas un document"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Load(1); !errors.Is(err, ErrStoreIntegrity) {
			t.Fatalf("Load = %v, attendu ErrStoreIntegrity", err)
		}
	})
}

func TestAppendRefusesUnexpectedEntry(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	id, err := history.Append(profile)
	if err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(history.dir, "notes.txt")
	if err := os.WriteFile(notes, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(profile); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("Append = %v, attendu ErrStoreIntegrity", err)
	}
	if _, err := history.List(); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("List = %v, attendu ErrStoreIntegrity", err)
	}
	// Reads of an existing revision stay available while the store is intact.
	if _, err := history.Load(id); err != nil {
		t.Fatalf("Load = %v", err)
	}
	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(profile); err != nil {
		t.Fatalf("Append après nettoyage : %v", err)
	}
}

func TestAppendBoundsDirectoryScan(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	raw, err := profile.Export()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= maxStoreEntries+1; i++ {
		path := filepath.Join(history.dir, RevisionID(i).fileName())
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := history.Append(profile); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("Append = %v, attendu ErrStoreIntegrity", err)
	}
}

func TestAppendNeverReplacesExistingRevision(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	tampered := []byte("ceci n’est pas un document")
	path := filepath.Join(history.dir, RevisionID(1).fileName())
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	id, err := history.Append(profile)
	if !errors.Is(err, ErrStoreIntegrity) || id != 0 {
		t.Fatalf("magasin corrompu : id %d, erreur %v", id, err)
	}
	// Append-only: the existing file keeps its bytes, good or bad.
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, tampered) {
		t.Fatalf("contenu remplacé : %s", stored)
	}
	// The damaged entry stays visible instead of being silently skipped.
	if _, err := history.List(); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("List = %v, attendu ErrStoreIntegrity", err)
	}
}

func TestAppendRefusesIdentifierExhaustion(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}
	raw, err := profile.Export()
	if err != nil {
		t.Fatal(err)
	}
	last := RevisionID(maxRevisionID)
	if err := os.WriteFile(filepath.Join(history.dir, last.fileName()), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(profile); err == nil {
		t.Fatal("Append après épuisement : erreur attendue")
	}
	entries, err := os.ReadDir(history.dir)
	if err != nil {
		t.Fatal(err)
	}
	// The lock file and the last revision only: nothing was published.
	if len(entries) != 2 {
		t.Fatalf("entrées = %d, attendu 2", len(entries))
	}
}

func TestConcurrentOperationsRefused(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	profile := Profile{Name: "bureau", Effect: "static", Level: 80}

	// Simulate a running writer by holding the store lock elsewhere.
	root, err := os.OpenRoot(history.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	held, err := lockStore(root, privatefile.Exclusive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(profile); !errors.Is(err, ErrBusy) {
		t.Fatalf("Append = %v, attendu ErrBusy", err)
	}
	if _, err := history.List(); !errors.Is(err, ErrBusy) {
		t.Fatalf("List = %v, attendu ErrBusy", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := history.Append(profile); err != nil {
		t.Fatalf("Append après libération : %v", err)
	}
	revisions, err := history.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != 1 {
		t.Fatalf("List = %d révisions, attendu 1", len(revisions))
	}
}

func TestConcurrentAppendsAndListsStayConsistent(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	profile := Profile{Name: "essai", Effect: "static", Level: 60}

	// Readers may keep every concurrent Append busy, so only this first one is
	// certain. Each accepted revision must then be listed.
	if _, err := history.Append(profile); err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int64
	accepted.Store(1)

	const writers, readers, rounds = 8, 4, 6
	failures := make(chan error, (writers+readers)*rounds)
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range rounds {
				id, err := history.Append(profile)
				if err != nil {
					if !errors.Is(err, ErrBusy) {
						failures <- err
					}
					continue
				}
				accepted.Add(1)
				if id == 0 {
					failures <- errors.New("identifiant nul retourné sans erreur")
				}
			}
		}()
	}
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range rounds {
				if _, err := history.List(); err != nil && !errors.Is(err, ErrBusy) {
					failures <- err
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}

	revisions, err := history.List()
	if err != nil {
		t.Fatal(err)
	}
	if want := int(accepted.Load()); len(revisions) != want {
		t.Fatalf("List = %d révisions, attendu %d", len(revisions), want)
	}
	for i, revision := range revisions {
		if revision.Profile != profile {
			t.Errorf("révision %d = %+v, attendu %+v", revision.ID, revision.Profile, profile)
		}
		if i > 0 && revision.ID >= revisions[i-1].ID {
			t.Errorf("identifiants hors ordre : %d puis %d", revisions[i-1].ID, revision.ID)
		}
	}
	// Every remaining file is a revision: List would have refused otherwise.
	entries, err := os.ReadDir(history.dir)
	if err != nil {
		t.Fatal(err)
	}
	revisionFiles := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			revisionFiles++
		}
	}
	if revisionFiles != len(revisions) {
		t.Fatalf("fichiers = %d, List = %d", revisionFiles, len(revisions))
	}
}

func TestRevisionIDFileNames(t *testing.T) {
	t.Parallel()
	valid := map[RevisionID]string{
		1:             "rev-0000000001.json",
		maxRevisionID: "rev-9999999999.json",
	}
	for id, name := range valid {
		if got := id.fileName(); got != name {
			t.Errorf("fileName(%d) = %q, attendu %q", id, got, name)
		}
		parsed, ok := parseRevisionName(name)
		if !ok || parsed != id {
			t.Errorf("parseRevisionName(%q) = %d, %v, attendu %d, true", name, parsed, ok, id)
		}
	}
	if got := RevisionID(1).String(); got != "0000000001" {
		t.Errorf("String = %q", got)
	}
	for _, name := range []string{
		"",
		"rev-1.json",
		"rev-0000000000.json",
		"rev-000000000A.json",
		"rev-00000000001.json",
		"rev-0000000001.json.bak",
		"../rev-0000000001.json",
		"REV-0000000001.json",
		"bureau.json",
	} {
		if id, ok := parseRevisionName(name); ok {
			t.Errorf("parseRevisionName(%q) = %d, true, attendu refus", name, id)
		}
	}
}

func TestLockLinkRefused(t *testing.T) {
	t.Parallel()
	history := newTestHistory(t)
	if _, err := history.Append(Profile{Name: "bureau", Effect: "static", Level: 80}); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(history.dir, lockName)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(RevisionID(1).fileName(), lock); err != nil {
		t.Fatal(err)
	}
	if _, err := history.List(); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("lock link accepted: %v", err)
	}
}
