package scratchpad

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type GitContext struct {
	RepositoryIdentity string `json:"repositoryIdentity,omitempty"`
	Remote             string `json:"remote,omitempty"`
	Branch             string `json:"branch,omitempty"`
	Commit             string `json:"commit,omitempty"`
	RootPathHint       string `json:"rootPathHint,omitempty"`
	Dirty              bool   `json:"dirty"`
	Worktree           struct {
		Detected bool   `json:"detected"`
		Name     string `json:"name,omitempty"`
	} `json:"worktree"`
}

func NormalizeRemote(remote string) (string, error) {
	id, _, err := parseRemote(remote)
	return id, err
}

var scpRemote = regexp.MustCompile(`^(?:[^@\s]+@)?([^:/\s]+):(.+)$`)

// Keep the routing URL separate from the comparison key. The server chooses
// the default port by scheme and unescapes each path segment exactly once.
func parseRemote(remote string) (string, string, error) {
	remote = strings.TrimSpace(remote)
	if !strings.Contains(remote, "://") {
		match := scpRemote.FindStringSubmatch(remote)
		if match == nil {
			return "", "", errors.New("local Git remotes need an explicit project")
		}
		remote = "ssh://" + match[1] + "/" + match[2]
	}
	u, err := url.Parse(remote)
	if err != nil || u.Hostname() == "" {
		return "", "", errors.New("invalid Git remote")
	}
	defaultPort := map[string]string{"ssh": "22", "https": "443", "http": "80", "git": "9418"}[u.Scheme]
	if defaultPort == "" {
		return "", "", errors.New("unsupported Git remote scheme")
	}
	host := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if n, err := strconv.ParseUint(port, 10, 16); err == nil {
		port = strconv.FormatUint(n, 10)
	}
	if port != "" && port != defaultPort {
		host += ":" + port
	}
	var segments []string
	for _, part := range strings.Split(u.EscapedPath(), "/") {
		decoded, err := url.PathUnescape(part)
		if err != nil || strings.ContainsAny(decoded, "/\\") {
			return "", "", errors.New("invalid Git remote path")
		}
		switch decoded {
		case ".":
		case "..":
			if len(segments) > 0 {
				segments = segments[:len(segments)-1]
			}
		default:
			segments = append(segments, url.PathEscape(decoded))
		}
	}
	path := strings.TrimSuffix(strings.Trim(strings.Join(segments, "/"), "/"), ".git")
	if path == "" || strings.HasSuffix(path, "/") {
		return "", "", errors.New("invalid Git remote")
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return host + "/" + path, u.String(), nil
}
func git(ctx context.Context, dir string, args ...string) (string, error) {
	options := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "submodule.recurse=false", "-c", "status.submoduleSummary=false", "-C", dir}
	if len(args) > 0 && args[0] == "status" {
		// Read names only: never execute or expose repository-selected commands.
		keys, err := git(ctx, dir, "config", "--null", "--name-only", "--get-regexp", `^filter\..*\.(clean|smudge|process|required)$`)
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			return "", err
		}
		drivers := map[string]bool{}
		for _, key := range strings.Split(keys, "\x00") {
			if i := strings.LastIndex(key, "."); i > 0 {
				drivers[key[:i]] = true
			}
		}
		for driver := range drivers {
			options = append(options, "-c", driver+".clean=", "-c", driver+".smudge=", "-c", driver+".process=", "-c", driver+".required=false")
		}
	}
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...) //nolint:gosec // git with fixed options; arguments are passed as argv, not a shell
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
func Discover(ctx context.Context, dir string) (*GitContext, error) {
	version, err := exec.CommandContext(ctx, "git", "--version").Output()
	if err != nil {
		return nil, err
	}
	var major, minor int
	if _, err := fmt.Sscanf(string(version), "git version %d.%d", &major, &minor); err != nil || major < 2 || (major == 2 && minor < 36) {
		return nil, errors.New("checkout discovery requires Git 2.36 or later to safely disable filesystem monitors")
	}
	root, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, nil
	}
	// Collect checkout provenance before selecting a remote. Explicit project
	// resolution must not discard branch/commit metadata when remotes disagree.
	g := &GitContext{RootPathHint: root}
	g.Branch, _ = git(ctx, root, "symbolic-ref", "--short", "-q", "HEAD")
	g.Commit, _ = git(ctx, root, "rev-parse", "HEAD")
	status, err := git(ctx, root, "status", "--porcelain", "--ignore-submodules=all", "--untracked-files=normal")
	if err != nil {
		return g, err
	}
	g.Dirty = status != ""
	// Cached diff examines the parent index only, retaining staged gitlinks
	// without inspecting a child worktree or invoking diff converters/helpers.
	_, err = git(ctx, root, "diff", "--cached", "--quiet", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none")
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return g, err
		}
		g.Dirty = true
	}
	common, _ := git(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	actual, _ := git(ctx, root, "rev-parse", "--absolute-git-dir")
	g.Worktree.Detected = common != actual
	g.Worktree.Name = filepath.Base(root)
	names, err := git(ctx, root, "remote")
	if err != nil {
		return nil, err
	}
	identities := map[string]string{}
	var origin string
	for _, name := range strings.Fields(names) {
		remotes, e := git(ctx, root, "remote", "get-url", "--all", name)
		if e != nil {
			continue
		}
		for _, remote := range strings.Split(remotes, "\n") {
			id, clean, e := parseRemote(remote)
			if e != nil {
				continue
			}
			if identities[id] == "" || name == "origin" && origin == "" {
				identities[id] = clean
			}
			if name == "origin" {
				if origin != "" && origin != id {
					return g, &APIError{Code: "PROJECT_IDENTITY_AMBIGUOUS", Message: "origin has competing remote identities"}
				}
				origin = id
			}
		}
	}
	id := origin
	if id == "" {
		if len(identities) > 1 {
			candidates := make([]string, 0, len(identities))
			for candidate := range identities {
				candidates = append(candidates, candidate)
			}
			sort.Strings(candidates)
			return g, &APIError{Code: "PROJECT_IDENTITY_AMBIGUOUS", Message: "Choose a project explicitly; remotes identify different repositories", Details: candidates}
		}
		for candidate := range identities {
			id = candidate
		}
	}
	g.RepositoryIdentity = id
	g.Remote = identities[id]
	return g, nil
}
