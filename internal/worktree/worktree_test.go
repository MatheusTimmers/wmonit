package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newRepo cria um repositório git com um commit inicial para os testes.
func newRepo(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "t@t"},
		{"config", "user.name", "t"},
	} {
		if _, err := git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(dir, "add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := git(dir, "commit", "-m", "init"); err != nil {
		t.Fatal(err)
	}
}

func TestDetectServices(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "hades")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	newRepo(t, repo)
	// Pastas sem .git e ocultas não contam.
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.MkdirAll(filepath.Join(root, ".worktrees"), 0o755)

	names, err := DetectServices(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "hades" {
		t.Fatalf("DetectServices = %v, esperado [hades]", names)
	}
}

func TestAddListRemove(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)

	wt := filepath.Join(root, ".worktrees", "ABC-123")
	if err := Add(repo, wt, "feature/ABC-123", true); err != nil {
		t.Fatal(err)
	}
	wts, err := List(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(wts) != 2 {
		t.Fatalf("List = %d worktrees, esperado 2", len(wts))
	}
	found := false
	for _, w := range wts {
		if w.Branch == "feature/ABC-123" {
			found = true
		}
	}
	if !found {
		t.Fatalf("branch feature/ABC-123 não encontrada em %v", wts)
	}

	// Com mudanças não commitadas, Remove sem force deve recusar.
	if err := os.WriteFile(filepath.Join(wt, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirty, err := HasChanges(wt)
	if err != nil || !dirty {
		t.Fatalf("HasChanges = %v, %v; esperado true", dirty, err)
	}
	if err := Remove(repo, wt, false); err == nil {
		t.Fatal("Remove sem force deveria recusar worktree sujo")
	}
	if err := Remove(repo, wt, true); err != nil {
		t.Fatal(err)
	}
}

// Pedir create para uma branch que já existe (sessão anterior da mesma
// issue) deve reaproveitá-la em vez de falhar no -b.
func TestAddCreateReusesExistingBranch(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)
	if _, err := git(repo, "branch", "feature/ABC-1"); err != nil {
		t.Fatal(err)
	}

	wt := filepath.Join(root, ".worktrees", "ABC-1")
	if err := Add(repo, wt, "feature/ABC-1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, "a.txt")); err != nil {
		t.Fatal("worktree sem os arquivos do repo:", err)
	}
}

func TestAddExistingBranch(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)
	if _, err := git(repo, "branch", "feature/X-1"); err != nil {
		t.Fatal(err)
	}

	wt := filepath.Join(root, ".worktrees", "X-1")
	if err := Add(repo, wt, "feature/X-1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, "a.txt")); err != nil {
		t.Fatal("worktree sem os arquivos do repo:", err)
	}
}

// Restaurar arquivado: o hook de fim de sessão recriou a .remember na pasta
// do worktree removido; o add tem que ocupar a pasta e manter a .remember.
func TestAddOverLeftoverRemember(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)
	if _, err := git(repo, "branch", "ROT-2"); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "ROT-2")
	if err := os.MkdirAll(filepath.Join(wt, ".remember"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".remember", "now.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Add(repo, wt, "ROT-2", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, "a.txt")); err != nil {
		t.Fatal("worktree sem os arquivos do repo:", err)
	}
	if b, err := os.ReadFile(filepath.Join(wt, ".remember", "now.md")); err != nil || string(b) != "x" {
		t.Fatalf(".remember não voltou para o worktree: %q %v", b, err)
	}
}

// Pasta ocupada com outra coisa: o erro tem que ser o do add, não o
// "already exists" do -b.
func TestAddExistingReportsRealError(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)
	if _, err := git(repo, "branch", "ROT-3"); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "ROT-3")
	os.MkdirAll(wt, 0o755)
	os.WriteFile(filepath.Join(wt, "lixo.txt"), []byte("x"), 0o644)

	err := Add(repo, wt, "ROT-3", false)
	if err == nil {
		t.Fatal("add em pasta ocupada não falhou")
	}
	if strings.Contains(err.Error(), "already exists") && strings.Contains(err.Error(), "branch named") {
		t.Fatalf("erro escondido pelo -b: %v", err)
	}
}

func TestExcludeFiles(t *testing.T) {
	repo := t.TempDir()
	newRepo(t, repo)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := Add(repo, wt, "feature/x", true); err != nil {
		t.Fatal(err)
	}
	if err := ExcludeFiles(wt, "WMONIT_PLAN.md"); err != nil {
		t.Fatal(err)
	}
	// Idempotente: segunda chamada não duplica.
	if err := ExcludeFiles(wt, "WMONIT_PLAN.md"); err != nil {
		t.Fatal(err)
	}
	// O arquivo excluído não suja o status do worktree.
	if err := os.WriteFile(filepath.Join(wt, "WMONIT_PLAN.md"), []byte("plano\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirty, err := HasChanges(wt)
	if err != nil {
		t.Fatal(err)
	}
	if dirty {
		t.Errorf("worktree sujo: o arquivo de plano deveria estar excluído do status")
	}
	// E um arquivo normal continua contando como mudança.
	if err := os.WriteFile(filepath.Join(wt, "novo.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if dirty, _ = HasChanges(wt); !dirty {
		t.Errorf("mudança real não detectada após o exclude")
	}
}

// O diff mostra o que a branch traz desde a base — commits e o que ainda não
// foi commitado —, não só o que está fora do último commit.
func TestDiffAgainstBase(t *testing.T) {
	repo := t.TempDir()
	newRepo(t, repo)
	for _, args := range [][]string{{"checkout", "-q", "-b", "ROT-1"}} {
		if _, err := git(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("commitado\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "commit", "-q", "-m", "adiciona b"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\nnao commitado\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d, err := Diff(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Comparando com main", "adiciona b", "+commitado", "+nao commitado"} {
		if !strings.Contains(d, want) {
			t.Errorf("diff sem %q:\n%s", want, d)
		}
	}
}

func TestInspect(t *testing.T) {
	repo := t.TempDir()
	newRepo(t, repo)
	if _, err := git(repo, "checkout", "-q", "-b", "ROT-2"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "c.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "commit", "-q", "-m", "adiciona c"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "d.txt"), []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Inspect(repo)
	if err != nil {
		t.Fatal(err)
	}
	if info.Branch != "ROT-2" || info.Base != "main" {
		t.Fatalf("branch/base = %q/%q", info.Branch, info.Base)
	}
	if len(info.Commits) != 1 || !strings.Contains(info.Commits[0], "adiciona c") {
		t.Errorf("commits = %v", info.Commits)
	}
	if len(info.Dirty) != 1 || !strings.Contains(info.Dirty[0], "d.txt") {
		t.Errorf("dirty = %v", info.Dirty)
	}
}

func TestInspectNeedsPath(t *testing.T) {
	if _, err := Inspect(""); err == nil {
		t.Fatal("Inspect sem pasta não deveria olhar o diretório atual")
	}
}

func TestInspectUpstream(t *testing.T) {
	root := t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	remote := filepath.Join(root, "r.git")
	run(root, "init", "-q", "--bare", "-b", "main", remote)
	repo := filepath.Join(root, "w")
	run(root, "clone", "-q", remote, repo)
	run(repo, "config", "user.email", "t@t")
	run(repo, "config", "user.name", "t")
	run(repo, "commit", "-q", "--allow-empty", "-m", "base")
	run(repo, "push", "-q", "-u", "origin", "main")
	run(repo, "commit", "-q", "--allow-empty", "-m", "local um")
	run(repo, "commit", "-q", "--allow-empty", "-m", "local dois")
	info, err := Inspect(repo)
	if err != nil {
		t.Fatal(err)
	}
	if info.Upstream != "origin/main" || info.Ahead != 2 || info.Behind != 0 {
		t.Fatalf("upstream = %+v", info)
	}
	if info.Remote != "origin/main" || info.ToPush != 2 || info.ToPull != 0 {
		t.Fatalf("remoto = %q ↑%d ↓%d", info.Remote, info.ToPush, info.ToPull)
	}
	if !strings.HasSuffix(info.LastCommit, "local dois") || info.LastAt.IsZero() {
		t.Fatalf("último commit = %q %v", info.LastCommit, info.LastAt)
	}
}

// Branch da tarefa contra a base: commits de cada lado e linhas do working tree.
func TestInspectBaseAndLines(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "develop")
	run("config", "user.email", "t@t")
	run("config", "user.name", "t")
	f := filepath.Join(repo, "a.txt")
	if err := os.WriteFile(f, []byte("um\ndois\ntres\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "ROT-1")
	run("commit", "-q", "--allow-empty", "-m", "tarefa")
	run("checkout", "-q", "develop")
	run("commit", "-q", "--allow-empty", "-m", "develop um")
	run("commit", "-q", "--allow-empty", "-m", "develop dois")
	run("checkout", "-q", "ROT-1")
	if err := os.WriteFile(f, []byte("um\nDOIS\ntres\nquatro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := Inspect(repo)
	if err != nil {
		t.Fatal(err)
	}
	// nunca enviada: o commit da tarefa falta enviar; o develop novo não conta
	if info.Base != "develop" || info.Remote != "" || info.ToPush != 1 || info.ToPull != 0 {
		t.Errorf("base = %s remoto = %q ↑%d ↓%d", info.Base, info.Remote, info.ToPush, info.ToPull)
	}
	if info.Added != 2 || info.Deleted != 1 {
		t.Errorf("linhas = +%d -%d", info.Added, info.Deleted)
	}
}

// Pasta que o git já não reconhece como worktree (sem .git): só com a
// .remember sai sem force; com outros arquivos exige force.
func TestRemoveOrphan(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	newRepo(t, repo)

	onlyRemember := filepath.Join(root, ".worktrees", "A-1")
	os.MkdirAll(filepath.Join(onlyRemember, ".remember"), 0o755)
	if err := Remove(repo, onlyRemember, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(onlyRemember); !os.IsNotExist(err) {
		t.Fatalf("pasta só com .remember deveria sumir: %v", err)
	}

	leftover := filepath.Join(root, ".worktrees", "A-2")
	os.MkdirAll(filepath.Join(leftover, "source"), 0o755)
	os.WriteFile(filepath.Join(leftover, "source", "x.pas"), []byte("x\n"), 0o644)
	if err := Remove(repo, leftover, false); err == nil {
		t.Fatal("Remove sem force deveria recusar pasta órfã com arquivos")
	}
	if err := Remove(repo, leftover, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatalf("pasta órfã deveria sumir com force: %v", err)
	}
}

// MR de terceiro: a branch só existe no fork — EnsureRemote adiciona o
// remote do fork (ou reaproveita um que já aponte para ele) e AddFrom
// cria o worktree rastreando a branch de lá.
func TestAddFromFork(t *testing.T) {
	root := t.TempDir()
	fork := filepath.Join(root, "fork")
	repo := filepath.Join(root, "repo")
	os.MkdirAll(fork, 0o755)
	newRepo(t, fork)
	if _, err := git(fork, "branch", "ROT-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(root, "clone", "-q", "fork", "repo"); err != nil {
		t.Fatal(err)
	}
	// O clone aponta origin para o fork; renomeia para simular o fork
	// sendo de outra pessoa (origin = fork próprio, sem a branch).
	if _, err := git(repo, "remote", "rename", "origin", "outro"); err != nil {
		t.Fatal(err)
	}
	forkURL := "file://" + filepath.ToSlash(fork)
	if _, err := git(repo, "remote", "set-url", "outro", forkURL); err != nil {
		t.Fatal(err)
	}

	name, err := EnsureRemote(repo, "autor", forkURL)
	if err != nil || name != "outro" {
		t.Fatalf("EnsureRemote = %q, %v; esperado reaproveitar \"outro\"", name, err)
	}
	if _, err := git(repo, "remote", "remove", "outro"); err != nil {
		t.Fatal(err)
	}
	name, err = EnsureRemote(repo, "autor", forkURL)
	if err != nil || name != "autor" {
		t.Fatalf("EnsureRemote = %q, %v; esperado adicionar \"autor\"", name, err)
	}

	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := AddFrom(repo, wt, "ROT-1", name); err != nil {
		t.Fatal(err)
	}
	out, _ := git(wt, "rev-parse", "--abbrev-ref", "@{u}")
	if strings.TrimSpace(out) != "autor/ROT-1" {
		t.Fatalf("upstream = %q, esperado autor/ROT-1", strings.TrimSpace(out))
	}
}

func TestProjectPath(t *testing.T) {
	for in, want := range map[string]string{
		"git@gitlab.nelogica.com.br:gretamal/hades.git": "gretamal/hades",
		"https://gitlab.nelogica.com.br/gretamal/hades": "gretamal/hades",
		"ssh://git@host:22/a/b.git":                     "a/b",
	} {
		if got := projectPath(in); got != want {
			t.Errorf("projectPath(%q) = %q, esperado %q", in, got, want)
		}
	}
}

// remoteWithAuthor monta um remoto bare, um clone "autor" que publica a
// branch ROT-1 e o repo local que já buscou a branch uma vez.
func remoteWithAuthor(t *testing.T) (root, author, repo string) {
	t.Helper()
	root = t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		if _, err := git(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	remote := filepath.Join(root, "r.git")
	run(root, "init", "-q", "--bare", "-b", "main", remote)
	author = filepath.Join(root, "author")
	run(root, "clone", "-q", remote, author)
	run(author, "config", "user.email", "t@t")
	run(author, "config", "user.name", "t")
	run(author, "commit", "-q", "--allow-empty", "-m", "base")
	run(author, "push", "-q", "-u", "origin", "main")
	run(author, "checkout", "-q", "-b", "ROT-1")
	run(author, "commit", "-q", "--allow-empty", "-m", "v1")
	run(author, "push", "-q", "-u", "origin", "ROT-1")
	repo = filepath.Join(root, "repo")
	run(root, "clone", "-q", remote, repo)
	run(repo, "config", "user.email", "t@t")
	run(repo, "config", "user.name", "t")
	return root, author, repo
}

func head(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := git(dir, "rev-parse", rev)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

// Re-review: a branch local ficou no commit antigo; reaproveitá-la tem que
// trazer o que o autor subiu depois.
func TestAddExistingFastForwardsStaleBranch(t *testing.T) {
	root, author, repo := remoteWithAuthor(t)
	if _, err := git(repo, "branch", "--track", "ROT-1", "origin/ROT-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "commit", "-q", "--allow-empty", "-m", "v2"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "push", "-q"); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := Add(repo, wt, "ROT-1", false); err != nil {
		t.Fatal(err)
	}
	if got, want := Head(wt), head(t, author, "HEAD"); got != want {
		t.Fatalf("worktree em %s, esperado o commit novo do autor %s", got, want)
	}
}

// Branch local com commit próprio não é atropelada.
func TestAddExistingKeepsDivergedBranch(t *testing.T) {
	root, _, repo := remoteWithAuthor(t)
	if _, err := git(repo, "checkout", "-q", "-b", "ROT-1", "origin/ROT-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(repo, "commit", "-q", "--allow-empty", "-m", "meu"); err != nil {
		t.Fatal(err)
	}
	mine := head(t, repo, "HEAD")
	if _, err := git(repo, "checkout", "-q", "main"); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := Add(repo, wt, "ROT-1", false); err != nil {
		t.Fatal(err)
	}
	if Head(wt) != mine {
		t.Fatal("a branch local com commit próprio deveria ser mantida")
	}
}

// Issue já entregue: a branch só existe no remoto; criar o workspace a partir
// da issue tem que usá-la, não abrir uma vazia do default.
func TestAddCreateUsesRemoteBranch(t *testing.T) {
	root, author, repo := remoteWithAuthor(t)
	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := Add(repo, wt, "ROT-1", true); err != nil {
		t.Fatal(err)
	}
	if got, want := Head(wt), head(t, author, "HEAD"); got != want {
		t.Fatalf("worktree em %s, esperado a branch do remoto %s", got, want)
	}
}

func TestSync(t *testing.T) {
	root, author, repo := remoteWithAuthor(t)
	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := Add(repo, wt, "ROT-1", false); err != nil {
		t.Fatal(err)
	}
	if changed, err := Sync(wt); err != nil || changed {
		t.Fatalf("sem novidade: changed=%v err=%v", changed, err)
	}
	if _, err := git(author, "commit", "-q", "--allow-empty", "-m", "v2"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "push", "-q"); err != nil {
		t.Fatal(err)
	}
	if changed, err := Sync(wt); err != nil || !changed || Head(wt) != head(t, author, "HEAD") {
		t.Fatalf("deveria avançar: changed=%v err=%v", changed, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "commit", "-q", "--allow-empty", "-m", "v3"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "push", "-q"); err != nil {
		t.Fatal(err)
	}
	before := Head(wt)
	if changed, err := Sync(wt); err != nil || changed || Head(wt) != before {
		t.Fatalf("com mudança local não mexe: changed=%v err=%v", changed, err)
	}
}

// Revisão: o autor refaz o commit e força o push; o worktree segue o remoto.
// Com mudança local, não mexe e avisa.
func TestSyncReviewAmend(t *testing.T) {
	root, author, repo := remoteWithAuthor(t)
	wt := filepath.Join(root, ".worktrees", "ROT-1")
	if err := Add(repo, wt, "ROT-1", false); err != nil {
		t.Fatal(err)
	}
	if changed, err := SyncReview(wt); err != nil || changed {
		t.Fatalf("sem novidade: changed=%v err=%v", changed, err)
	}
	if _, err := git(author, "commit", "-q", "--amend", "--allow-empty", "-m", "refeito"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "push", "-q", "--force"); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(wt); err == nil {
		t.Fatal("o fast-forward deveria falhar depois do amend")
	}
	if changed, err := SyncReview(wt); err != nil || !changed || Head(wt) != head(t, author, "HEAD") {
		t.Fatalf("deveria seguir o amend: changed=%v err=%v", changed, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "commit", "-q", "--amend", "--allow-empty", "-m", "refeito de novo"); err != nil {
		t.Fatal(err)
	}
	if _, err := git(author, "push", "-q", "--force"); err != nil {
		t.Fatal(err)
	}
	before := Head(wt)
	if changed, err := SyncReview(wt); err == nil || changed || Head(wt) != before {
		t.Fatalf("com mudança local não mexe e avisa: changed=%v err=%v", changed, err)
	}
}

// Worktree que já buildou tem os submodules inicializados: o git recusa o
// remove sem --force mesmo limpo. Limpo e sem commit local nos submodules,
// o Remove tem que passar; com commit só local num submodule, recusa.
func TestRemoveWithSubmodules(t *testing.T) {
	root := t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		full := append([]string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "protocol.file.allow=always"}, args...)
		if _, err := git(dir, full...); err != nil {
			t.Fatal(err)
		}
	}
	sub := filepath.Join(root, "sub")
	repo := filepath.Join(root, "repo")
	run(root, "init", "-q", "-b", "main", sub)
	run(sub, "commit", "-q", "--allow-empty", "-m", "s")
	run(root, "init", "-q", "-b", "main", repo)
	run(repo, "submodule", "-q", "add", sub, "dep/sub")
	run(repo, "commit", "-q", "-m", "add")

	add := func(name string) string {
		wt := filepath.Join(root, ".worktrees", name)
		run(repo, "worktree", "add", "-q", "-b", name, wt)
		run(wt, "submodule", "-q", "update", "--init")
		return wt
	}

	clean := add("limpo")
	if err := Remove(repo, clean, false); err != nil {
		t.Fatalf("worktree limpo com submodule deveria sair: %v", err)
	}
	if _, err := os.Stat(clean); !os.IsNotExist(err) {
		t.Fatalf("pasta deveria sumir: %v", err)
	}

	local := add("local")
	run(filepath.Join(local, "dep", "sub"), "commit", "-q", "--allow-empty", "-m", "só aqui")
	// sem commitar o ponteiro o status já acusa (e recusa); commitado, o
	// worktree fica limpo e só o commit do submodule está fora dos remotos.
	if err := Remove(repo, local, false); err == nil {
		t.Fatal("ponteiro do submodule mudado deveria contar como mudança")
	}
	run(local, "commit", "-qam", "bump")
	if err := Remove(repo, local, false); err == nil || !strings.Contains(err.Error(), "dep/sub") {
		t.Fatalf("commit só local no submodule deveria recusar: %v", err)
	}
	if err := Remove(repo, local, true); err != nil {
		t.Fatalf("com force sai: %v", err)
	}
}
