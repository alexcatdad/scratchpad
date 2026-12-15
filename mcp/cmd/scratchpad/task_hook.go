package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/scratchpad"
)

// Native task writes are separate from expiring agent-event telemetry.
// Only bind to a known, opted-in repository. Never create one from a hook.
func taskProject(ctx context.Context, client localcapture.OnlineService, identity string) (string, error) {
	var data struct {
		Projects []struct {
			ID       string
			Sources  []struct{ Kind, Identity string }
			Settings struct{ AgentEvents bool }
		}
	}
	reply, err := client.OnlineRequest(ctx, localcapture.OnlineRequest{Method: "GET", Path: "/projects"})
	if err != nil || reply.ErrorCode != "" || json.Unmarshal(reply.Body, &data) != nil {
		return "", errTaskSync
	}
	for _, p := range data.Projects {
		for _, src := range p.Sources {
			if src.Kind == "git_remote" && src.Identity == identity && identity != "" && p.Settings.AgentEvents {
				return p.ID, nil
			}
		}
	}
	return "", nil
}

var errTaskSync = errors.New("task sync unconfirmed; check Scratchpad Work and the local outbox")

func runTaskHook(ctx context.Context, args []string, stdin io.Reader, stderr io.Writer) int {
	agent, ok := hookAgent(args)
	raw, err := io.ReadAll(io.LimitReader(stdin, hookInputLimit+1))
	if !ok || err != nil || len(raw) > hookInputLimit {
		fmt.Fprintln(stderr, "scratchpad task-hook: invalid input")
		return 1
	}
	in, ok := parseTaskInput(raw)
	if !ok {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	git, err := scratchpad.Discover(ctx, in.CWD)
	if err != nil || git == nil || git.RepositoryIdentity == "" {
		return 0
	}
	client := localcapture.NewClient(os.Getenv("SCRATCHPAD_SERVICE_SOCKET"))
	dir, err := os.UserConfigDir()
	if err == nil {
		err = requireService(ctx, client)
	}
	if err == nil {
		var project string
		project, err = taskProject(ctx, client, git.RepositoryIdentity)
		if err == nil && project != "" {
			err = syncTasks(ctx, client, filepath.Join(dir, "Scratchpad", "task-links"), project, string(agent), in)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "scratchpad task-hook:", errTaskSync)
		return 1
	}
	return 0
}

// Cache only opaque links and comparison metadata. Titles and native
// session IDs never enter the index. The server owns every revision.
type taskLink struct {
	ID, Digest, Status string
	Version            int
}
type taskLinks struct {
	Items map[string]taskLink
	Seen  map[string]bool
}

func taskDigest(parts ...string) string {
	data, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func syncTasks(ctx context.Context, client localcapture.OnlineService, dir, project, agent string, in taskInput) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	scope := taskDigest(project, agent, in.Session)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := root.OpenFile(scope+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	state := taskLinks{Items: map[string]taskLink{}, Seen: map[string]bool{}}
	data, err := root.ReadFile(scope)
	if err == nil {
		if json.Unmarshal(data, &state) != nil || state.Items == nil || state.Seen == nil {
			return errTaskSync
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	event := taskDigest(in.EventID)
	if in.EventID != "" && state.Seen[event] {
		return nil
	}
	save := func() error {
		b, err := json.Marshal(state)
		if err != nil {
			return err
		}
		if err = root.WriteFile(scope+".tmp", b, 0600); err != nil {
			return err
		}
		return root.Rename(scope+".tmp", scope)
	}
	if in.Snapshot != "" {
		// Match by title across reordering. Never reuse a previous plan's
		// position for unrelated work or silently mark omitted steps done.
		prior := map[string]taskLink{}
		for k, v := range state.Items {
			if strings.HasPrefix(k, in.Snapshot) {
				prior[k] = v
				delete(state.Items, k)
			}
		}
		for _, c := range in.Changes {
			digest := taskDigest(c.Title)
			for i := 1; i <= 100; i++ {
				k := in.Snapshot + strconv.Itoa(i)
				if v, ok := prior[k]; ok && v.Digest == digest {
					state.Items[c.Key] = v
					delete(prior, k)
					break
				}
			}
		}
	}
	for _, change := range in.Changes {
		if change.Key == "active" || change.Key == "next" {
			want := "active"
			if change.Key == "next" {
				want = "todo"
			}
			change.Key = ""
			for i := 1; i <= 100; i++ {
				key := "plan:" + strconv.Itoa(i)
				if state.Items[key].Status == want {
					change.Key = key
					break
				}
			}
			if change.Key == "" {
				continue
			}
		}
		link := state.Items[change.Key]
		body := map[string]any{"projectId": project, "agent": agent, "sessionId": in.Session}
		if change.Title != "" && taskDigest(change.Title) != link.Digest {
			body["title"] = change.Title
			link.Digest = taskDigest(change.Title)
		}
		if change.Status != "" && change.Status != link.Status {
			body["status"] = change.Status
			link.Status = change.Status
		}
		if body["title"] == nil && body["status"] == nil {
			continue
		}
		if link.ID == "" {
			if change.Title == "" {
				return errTaskSync
			}
			body["owner"] = agent
		} else {
			body["id"] = link.ID
			body["expectedVersion"] = link.Version
		}
		body["requestId"] = "hook-" + taskDigest(scope, change.Key, event, link.ID, strconv.Itoa(link.Version), link.Digest, link.Status)
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reply, err := client.OnlineRequest(ctx, localcapture.OnlineRequest{Method: "POST", Path: "/work", Body: payload})
		var result struct {
			ID, Status string
			Version    int
		}
		if err != nil || reply.ErrorCode != "" || json.Unmarshal(reply.Body, &result) != nil || result.ID == "" || result.Version != link.Version+1 {
			return errTaskSync
		}
		link.ID, link.Version, link.Status = result.ID, result.Version, result.Status
		state.Items[change.Key] = link
		if err = save(); err != nil {
			return err
		}
	}
	if in.EventID != "" {
		state.Seen[event] = true
	}
	return save()
}
