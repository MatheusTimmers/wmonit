// Package worktree encapsula as operações de git worktree usadas pelas
// sessões de trabalho: criar (em branch nova ou existente), listar e
// remover com guarda de mudanças não commitadas, além de detectar os
// serviços (repositórios git) na pasta de fontes.
package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Worktree é uma entrada de `git worktree list`.
type Worktree struct {
	Path   string
	Branch string // vazio em detached HEAD
}

// git roda um comando git em dir e devolve a saída; em erro, inclui o
// stderr na mensagem para o usuário entender o que o git reclamou.
func git(dir string, args ...string) (string, error) {
	// --no-optional-locks: o status não regrava o índice, então não deixa
	// index.lock para trás se o processo for interrompido no meio.
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return string(out), nil
}

// DetectServices lista os repositórios git diretamente dentro de
// sourcesDir (cada subpasta com .git é um serviço), em ordem alfabética.
func DetectServices(sourcesDir string) ([]string, error) {
	entries, err := os.ReadDir(sourcesDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(sourcesDir, e.Name(), ".git")); err == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// Add cria um worktree de repo em path. Com create=true cria a branch a
// partir do default do remoto (origin/HEAD) atualizado — não do HEAD
// local, que pode estar em qualquer branch/estado; se a branch já existir
// (ex.: sessão anterior da mesma issue), ela é reaproveitada. Senão usa a
// branch existente (local ou de origin, após um fetch).
func Add(repo, path, branch string, create bool) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	restore, err := setAsideLeftover(path)
	if err != nil {
		return err
	}
	defer func() { err = joinRestore(err, restore()) }()
	if create {
		if _, err := git(repo, "rev-parse", "--verify", "refs/heads/"+branch); err == nil {
			create = false // branch já existe — reaproveita em vez de falhar no -b
		}
	}
	if create {
		base := "HEAD" // repo sem remoto (ou offline): cria do HEAD mesmo
		if _, err := git(repo, "fetch", "origin"); err == nil {
			if _, err := git(repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch); err == nil {
				// branch só no remoto (issue já entregue): usa ela em vez de
				// criar uma vazia a partir do default.
				return addExisting(repo, path, branch, "origin")
			}
			out, err := git(repo, "rev-parse", "--abbrev-ref", "origin/HEAD")
			if err != nil {
				// origin/HEAD não definido localmente: pergunta ao remoto.
				_, _ = git(repo, "remote", "set-head", "origin", "--auto")
				out, err = git(repo, "rev-parse", "--abbrev-ref", "origin/HEAD")
			}
			if err == nil {
				base = strings.TrimSpace(out)
			}
		}
		_, err := git(repo, "worktree", "add", "-b", branch, path, base)
		return err
	}
	return addExisting(repo, path, branch, "origin")
}

// AddFrom cria um worktree de repo em path para uma branch que já existe
// em remote — usado no MR de terceiro, cuja branch está no fork do autor
// e não em origin.
func AddFrom(repo, path, branch, remote string) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	restore, err := setAsideLeftover(path)
	if err != nil {
		return err
	}
	defer func() { err = joinRestore(err, restore()) }()
	return addExisting(repo, path, branch, remote)
}

// setAsideLeftover tira do caminho a pasta de um worktree removido onde só
// sobrou a .remember (o hook de fim de sessão a recria depois da remoção) —
// o git recusa worktree em pasta não vazia. A .remember vai para uma pasta
// irmã e restore a devolve para dentro do worktree novo (ou da pasta
// recriada, se o add falhar). Pasta com qualquer outra coisa fica como está.
func setAsideLeftover(path string) (restore func() error, err error) {
	noop := func() error { return nil }
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		return noop, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 1 || entries[0].Name() != ".remember" {
		return noop, nil
	}
	parked := path + ".remember-" + time.Now().Format("20060102150405")
	if err := os.Rename(filepath.Join(path, ".remember"), parked); err != nil {
		return noop, fmt.Errorf("tirando a .remember de %s: %w", path, err)
	}
	if err := os.Remove(path); err != nil {
		_ = os.Rename(parked, filepath.Join(path, ".remember"))
		return noop, fmt.Errorf("liberando %s: %w", path, err)
	}
	return func() error {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
		return os.Rename(parked, filepath.Join(path, ".remember"))
	}, nil
}

// joinRestore soma ao erro do add a falha ao devolver a .remember, que
// ficaria esquecida na pasta irmã.
func joinRestore(addErr, restoreErr error) error {
	if restoreErr == nil {
		return addErr
	}
	if addErr == nil {
		return fmt.Errorf("devolvendo a .remember: %w", restoreErr)
	}
	return fmt.Errorf("%w (e devolvendo a .remember: %v)", addErr, restoreErr)
}

// addExisting usa a branch local se houver; senão cria a local rastreando
// remote/branch.
func addExisting(repo, path, branch, remote string) error {
	// Tenta atualizar do remoto, mas não falha se não der (repo sem
	// remoto, offline…) — a branch local pode bastar.
	_, fetchErr := git(repo, "fetch", remote, branch)
	if fetchErr == nil {
		fastForward(repo, branch, remote+"/"+branch)
	}
	_, addErr := git(repo, "worktree", "add", path, branch)
	if addErr == nil {
		return nil
	}
	// Branch local existe: o erro é do add (pasta ocupada, branch em outro
	// worktree…) — o -b abaixo só esconderia com "already exists".
	if _, err := git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return addErr
	}
	// Branch só existe no remoto: cria a local rastreando remote/branch.
	_, err := git(repo, "worktree", "add", "--track", "-b", branch, path, remote+"/"+branch)
	if err != nil && fetchErr != nil {
		return fmt.Errorf("%w (%v)", err, fetchErr)
	}
	return err
}

// fastForward avança a branch local até upstream quando ela é ancestral dele
// — senão a branch reaproveitada mostraria o código antigo (re-review depois
// do autor subir ajustes). Branch local com commits próprios fica como está.
func fastForward(repo, branch, upstream string) {
	local := "refs/heads/" + branch
	if _, err := git(repo, "rev-parse", "--verify", "--quiet", local); err != nil {
		return
	}
	if _, err := git(repo, "merge-base", "--is-ancestor", local, upstream); err != nil {
		return
	}
	_, _ = git(repo, "branch", "-f", branch, upstream)
}

// Head devolve o commit atual do worktree (vazio se não der para ler).
func Head(path string) string {
	out, err := git(path, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Sync busca o upstream da branch do worktree e avança por fast-forward se
// não houver mudanças locais. Devolve se o HEAD mudou.
func Sync(path string) (bool, error) {
	up, err := git(path, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return false, nil // sem upstream: nada a sincronizar
	}
	up = strings.TrimSpace(up)
	remote, branch, ok := strings.Cut(up, "/")
	if !ok {
		return false, nil
	}
	if _, err := git(path, "fetch", remote, branch); err != nil {
		return false, err
	}
	if dirty, err := HasChanges(path); err != nil || dirty {
		return false, err
	}
	before := Head(path)
	if _, err := git(path, "merge", "--ff-only", up); err != nil {
		return false, err
	}
	return Head(path) != before, nil
}

// SyncReview deixa o worktree de revisão igual à branch do autor no remoto.
// O autor costuma refazer o commit (amend + push --force), e aí o
// fast-forward do Sync não serve. O commit antigo continua no reflog;
// mudança local (teste, mock) nunca é descartada: com ela, devolve erro.
func SyncReview(path string) (bool, error) {
	up, err := git(path, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return false, nil // sem upstream: nada a sincronizar
	}
	up = strings.TrimSpace(up)
	remote, branch, ok := strings.Cut(up, "/")
	if !ok {
		return false, nil
	}
	if _, err := git(path, "fetch", remote, branch); err != nil {
		return false, err
	}
	want, err := git(path, "rev-parse", up)
	if err != nil {
		return false, err
	}
	if Head(path) == strings.TrimSpace(want) {
		return false, nil
	}
	if dirty, err := HasChanges(path); err != nil {
		return false, err
	} else if dirty {
		return false, fmt.Errorf("tem mudanças locais e %s mudou", up)
	}
	if _, err := git(path, "reset", "-q", "--hard", up); err != nil {
		return false, err
	}
	return true, nil
}

// EnsureRemote devolve o nome do remote de repo que aponta para o projeto
// de url (compara o caminho "namespace/projeto", ignorando ssh × https e
// caixa); se nenhum aponta, adiciona um chamado name.
func EnsureRemote(repo, name, url string) (string, error) {
	want := strings.ToLower(projectPath(url))
	if want == "" {
		return "", fmt.Errorf("URL de remoto inválida: %q", url)
	}
	out, err := git(repo, "remote", "-v")
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		taken[f[0]] = true
		if strings.ToLower(projectPath(f[1])) == want {
			return f[0], nil
		}
	}
	// Nome ocupado por outro projeto (ex.: outro repo do mesmo autor):
	// sufixa até achar um livre.
	base := name
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	if _, err := git(repo, "remote", "add", name, url); err != nil {
		return "", err
	}
	return name, nil
}

// projectPath extrai "namespace/projeto" de uma URL git ssh
// (git@host:ns/proj.git) ou http(s) (https://host/ns/proj.git).
func projectPath(remote string) string {
	r := strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	if i := strings.Index(r, "://"); i >= 0 {
		r = r[i+3:]
		if j := strings.Index(r, "/"); j >= 0 {
			return strings.Trim(r[j+1:], "/")
		}
		return ""
	}
	if i := strings.Index(r, ":"); i >= 0 && !strings.Contains(r[:i], "/") {
		return strings.Trim(r[i+1:], "/")
	}
	return ""
}

// ExcludeFiles adiciona nomes ao info/exclude do worktree (ignore local,
// não versionado) — usado para o arquivo de plano do pipeline não sujar o
// status nem ir parar num commit.
func ExcludeFiles(path string, names ...string) error {
	out, err := git(path, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	exclude := strings.TrimSpace(out)
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(path, exclude)
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return err
	}
	existing, _ := os.ReadFile(exclude)
	lines := map[string]bool{}
	for _, l := range strings.Split(string(existing), "\n") {
		lines[strings.TrimSpace(l)] = true
	}
	var add []string
	for _, n := range names {
		if !lines[n] {
			add = append(add, n)
		}
	}
	if len(add) == 0 {
		return nil
	}
	f, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(strings.Join(add, "\n") + "\n")
	return err
}

// List devolve os worktrees de repo (inclui o principal).
func List(repo string) ([]Worktree, error) {
	out, err := git(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var wts []Worktree
	var cur Worktree
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			cur = Worktree{Path: strings.TrimPrefix(line, "worktree ")}
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "":
			if cur.Path != "" {
				wts = append(wts, cur)
				cur = Worktree{}
			}
		}
	}
	if cur.Path != "" {
		wts = append(wts, cur)
	}
	return wts, nil
}

// HasChanges informa se o worktree tem mudanças não commitadas
// (staged, unstaged ou arquivos novos).
func HasChanges(path string) (bool, error) {
	out, err := git(path, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// Remove apaga o worktree em path. Sem force, recusa se houver mudanças
// não commitadas — a guarda para não perder trabalho.
func Remove(repo, path string, force bool) error {
	if _, err := os.Stat(filepath.Join(path, ".git")); os.IsNotExist(err) {
		return removeOrphan(repo, path, force)
	}
	if !force {
		dirty, err := HasChanges(path)
		if err != nil {
			return err
		}
		if dirty {
			return fmt.Errorf("worktree %s tem mudanças não commitadas — confirme para forçar", path)
		}
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	_, err := git(repo, args...)
	if err == nil || force || !strings.Contains(err.Error(), "containing submodules") {
		return err
	}
	// O git recusa sem --force qualquer worktree com submodule inicializado
	// (todo worktree que já buildou), mesmo limpo. O status acima já cobre
	// mudança dentro dos submodules; falta só commit feito neles que não
	// está em nenhum remoto — o único trabalho que o --force perderia.
	if local, err := unpushedSubmoduleCommits(path); err != nil || local != "" {
		if err != nil {
			return err
		}
		return fmt.Errorf("submodule com commit que não está em nenhum remoto nem tag (%s) — confirme para forçar", local)
	}
	_, err = git(repo, "worktree", "remove", "--force", path)
	return err
}

// unpushedSubmoduleCommits lista os submodules cujo HEAD ou branches têm
// commits fora de todos os remotos e tags; vazio se não houver nenhum. As
// tags contam porque submodule de terceiro costuma estar fixo num commit que
// só uma tag alcança.
func unpushedSubmoduleCommits(path string) (string, error) {
	out, err := git(path, "submodule", "foreach", "--quiet", "--recursive",
		`if [ -n "$(git rev-list -n 1 HEAD --branches --not --remotes --tags)" ]; then echo "$displaypath"; fi`)
	if err != nil {
		return "", err
	}
	return strings.Join(nonEmptyLines(out), ", "), nil
}

// removeOrphan apaga uma pasta de worktree que o git já não reconhece (sem
// .git — remoção anterior interrompida por arquivo travado, ou só a .remember
// recriada por hook). Sem como checar mudanças pelo git, só apaga sem force
// quando não sobrou nada além da .remember.
func removeOrphan(repo, path string, force bool) error {
	if !force {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name() != ".remember" {
				return fmt.Errorf("%s não é mais worktree do git mas ainda tem arquivos — confirme para forçar", path)
			}
		}
	}
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	_, err := git(repo, "worktree", "prune")
	return err
}

// Diff devolve tudo o que a branch do worktree traz: os commits desde que
// saiu da branch base e o diff dela até o estado atual (commitado ou não),
// mais os arquivos novos ainda fora do git. Sem base conhecida, cai no diff
// contra o HEAD (só o que não foi commitado).
func Diff(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("sem pasta")
	}
	from := "HEAD"
	base := baseBranch(path)
	if base != "" {
		if mb, err := git(path, "merge-base", "HEAD", base); err == nil {
			from = strings.TrimSpace(mb)
		}
	}
	stat, err := git(path, "diff", from, "--stat")
	if err != nil {
		return "", err
	}
	patch, err := git(path, "diff", from)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if from != "HEAD" {
		b.WriteString("Comparando com " + base + "\n\n")
		if log, _ := git(path, "log", "--oneline", from+"..HEAD"); strings.TrimSpace(log) != "" {
			b.WriteString("Commits da branch:\n")
			for _, l := range strings.Split(strings.TrimSpace(log), "\n") {
				b.WriteString("  " + l + "\n")
			}
			b.WriteString("\n")
		}
	}
	untracked, _ := git(path, "ls-files", "--others", "--exclude-standard")
	if u := strings.TrimSpace(untracked); u != "" {
		b.WriteString("Arquivos novos (untracked):\n")
		for _, f := range strings.Split(u, "\n") {
			b.WriteString("  " + f + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(stat)
	b.WriteString("\n")
	b.WriteString(patch)
	return b.String(), nil
}

// baseTTL é por quanto tempo a base de um worktree fica em cache: achá-la
// custa um rev-list por candidata, e ela quase nunca muda.
const baseTTL = 5 * time.Minute

type cachedBase struct {
	branch string
	at     time.Time
}

var baseCache sync.Map // path → cachedBase

// baseBranch devolve a base do worktree, do cache enquanto valer baseTTL.
func baseBranch(path string) string {
	if c, ok := baseCache.Load(path); ok && time.Since(c.(cachedBase).at) < baseTTL {
		return c.(cachedBase).branch
	}
	b := findBaseBranch(path)
	baseCache.Store(path, cachedBase{branch: b, at: time.Now()})
	return b
}

// findBaseBranch acha a branch de onde o worktree saiu: entre as de integração
// (upstream, origin e locais), a que deixa menos commits até HEAD. O origin
// costuma ser o fork defasado; contar a partir dele inflaria a branch com o
// que o upstream já tem. A própria branch do worktree não serve de base.
func findBaseBranch(path string) string {
	current, _ := git(path, "branch", "--show-current")
	current = strings.TrimSpace(current)
	best, bestN := "", -1
	for _, b := range []string{"upstream/develop", "upstream/master", "upstream/main", "origin/develop", "origin/master", "origin/main", "develop", "master", "main"} {
		if b == current || strings.HasSuffix(b, "/"+current) {
			continue
		}
		out, err := git(path, "rev-list", "--count", b+"..HEAD")
		if err != nil {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(out), "%d", &n); err == nil && (bestN < 0 || n < bestN) {
			best, bestN = b, n
		}
	}
	return best
}

type Info struct {
	Branch     string
	Base       string
	Commits    []string
	Dirty      []string
	Upstream   string
	Ahead      int
	Behind     int
	Remote     string // a mesma branch no remoto; "" = nunca enviada
	ToPush     int    // commits locais que o remoto não tem
	ToPull     int    // commits do remoto que a branch local não tem
	Added      int    // linhas incluídas no working tree (rastreados)
	Deleted    int    // linhas removidas no working tree (rastreados)
	LastCommit string
	LastAt     time.Time
}

func Inspect(path string) (Info, error) {
	if path == "" {
		return Info{}, fmt.Errorf("sem pasta")
	}
	// Um status v2 com --branch traz branch, upstream, ahead/behind e os
	// arquivos sujos de uma vez: quatro processos git a menos por worktree.
	// --ignore-submodules=dirty: sem isso o git abre um processo por
	// submódulo para olhar o working tree dele; ponteiro alterado ainda aparece
	status, err := git(path, "status", "--porcelain=v2", "--branch", "--ignore-submodules=dirty")
	if err != nil {
		return Info{}, err
	}
	info := parseStatusV2(status)
	info.Base = baseBranch(path)
	if info.Base != "" {
		if log, err := git(path, "log", "--oneline", "-n", "20", info.Base+"..HEAD"); err == nil {
			info.Commits = nonEmptyLines(log)
		}
	}
	if stat, err := git(path, "diff", "--numstat", "--ignore-submodules=dirty", "HEAD"); err == nil {
		// binário vem como "-\t-\tarquivo" e não soma
		for _, l := range nonEmptyLines(stat) {
			var add, del int
			if n, _ := fmt.Sscanf(l, "%d\t%d", &add, &del); n == 2 {
				info.Added += add
				info.Deleted += del
			}
		}
	}
	info.Remote = remoteBranch(path, info.Branch, info.Upstream)
	switch {
	case info.Remote != "" && info.Remote == info.Upstream:
		info.ToPull, info.ToPush = info.Behind, info.Ahead
	case info.Remote != "":
		if counts, err := git(path, "rev-list", "--left-right", "--count", info.Remote+"...HEAD"); err == nil {
			_, _ = fmt.Sscanf(strings.TrimSpace(counts), "%d %d", &info.ToPull, &info.ToPush)
		}
	case info.Base != "":
		// nunca enviada: tudo que a branch tem além da base falta enviar
		if n, err := git(path, "rev-list", "--count", info.Base+"..HEAD"); err == nil {
			_, _ = fmt.Sscanf(strings.TrimSpace(n), "%d", &info.ToPush)
		}
	}
	if last, err := git(path, "log", "-1", "--format=%ct %h %s"); err == nil {
		var ts int64
		var rest string
		if n, _ := fmt.Sscanf(strings.TrimSpace(last), "%d", &ts); n == 1 {
			info.LastAt = time.Unix(ts, 0)
			if _, after, ok := strings.Cut(strings.TrimSpace(last), " "); ok {
				rest = after
			}
			info.LastCommit = rest
		}
	}
	return info, nil
}

// remoteBranch acha a mesma branch no remoto: o @{u} quando tem o mesmo nome
// (branch de colega em review rastreia o remoto dele), senão origin/<branch>.
// Upstream de outro nome (ex.: origin/develop) não é a branch da tarefa.
// parseStatusV2 lê a saída de `git status --porcelain=v2 --branch`: branch,
// upstream com ahead/behind e os arquivos sujos no formato curto do v1
// ("XY caminho"), que é o que Dirty sempre guardou.
func parseStatusV2(out string) Info {
	var info Info
	var upstream string
	for _, l := range nonEmptyLines(out) {
		var dirty string
		switch {
		case strings.HasPrefix(l, "# branch.head "):
			if head := strings.TrimPrefix(l, "# branch.head "); head != "(detached)" {
				info.Branch = head
			}
		case strings.HasPrefix(l, "# branch.upstream "):
			upstream = strings.TrimPrefix(l, "# branch.upstream ")
		case strings.HasPrefix(l, "# branch.ab "):
			// sem esta linha o upstream configurado sumiu do remoto: conta como sem upstream
			info.Upstream = upstream
			_, _ = fmt.Sscanf(strings.TrimPrefix(l, "# branch.ab "), "+%d -%d", &info.Ahead, &info.Behind)
		case strings.HasPrefix(l, "? "):
			dirty = "?? " + l[2:]
		case strings.HasPrefix(l, "1 "):
			if f := strings.SplitN(l, " ", 9); len(f) == 9 {
				dirty = statusXY(f[1]) + " " + f[8]
			}
		case strings.HasPrefix(l, "2 "):
			if f := strings.SplitN(l, " ", 10); len(f) == 10 {
				to, from, _ := strings.Cut(f[9], "	")
				dirty = statusXY(f[1]) + " " + from + " -> " + to
			}
		case strings.HasPrefix(l, "u "):
			if f := strings.SplitN(l, " ", 11); len(f) == 11 {
				dirty = statusXY(f[1]) + " " + f[10]
			}
		}
		// despejo de crash do bash do Git for Windows não é trabalho
		if dirty != "" && !strings.HasSuffix(strings.Trim(dirty, `"`), ".stackdump") {
			info.Dirty = append(info.Dirty, dirty)
		}
	}
	return info
}

// statusXY converte o XY do v2 ('.' = sem mudança) para o do v1 (' ').
func statusXY(xy string) string {
	return strings.ReplaceAll(xy, ".", " ")
}

func remoteBranch(path, branch, upstream string) string {
	if branch == "" {
		return ""
	}
	if strings.HasSuffix(upstream, "/"+branch) {
		return upstream
	}
	if _, err := git(path, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch); err == nil {
		return "origin/" + branch
	}
	return ""
}

// CommitsSince lista os commits da branch (desde a base) feitos a partir de
// since, como "hash assunto".
func CommitsSince(path string, since time.Time) []string {
	rng := "HEAD"
	if base := baseBranch(path); base != "" {
		rng = base + "..HEAD"
	}
	out, err := git(path, "log", "--since="+since.Format(time.RFC3339), "--format=%h %s", "-n", "50", rng)
	if err != nil {
		return nil
	}
	return nonEmptyLines(out)
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimRight(l, "\r"))
		}
	}
	return out
}

func Push(path, branch string) error {
	_, err := git(path, "push", "-u", "origin", branch)
	return err
}

func RemoteURL(path string) (string, error) {
	out, err := git(path, "config", "--get", "remote.origin.url")
	return strings.TrimSpace(out), err
}

// UpstreamURL devolve o remoto do projeto de onde os MRs partem: o upstream
// quando o repo é um fork, senão o origin.
func UpstreamURL(path string) (string, error) {
	if out, err := git(path, "config", "--get", "remote.upstream.url"); err == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out), nil
	}
	return RemoteURL(path)
}

func BranchExists(repo, branch string) bool {
	_, err := git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}
