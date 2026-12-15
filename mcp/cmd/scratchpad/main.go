// Command scratchpad is the command-line interface to Scratchpad for coding
// agents and scripts. It hosts the Scratchpad tool registry in-process and
// calls it over an in-memory MCP transport, so every tool, its input
// validation and its output match the MCP server's. Each call
// is a short-lived process, so it always runs the installed version.
//
// The bundled CLI asks macOS to activate a missing service so a sandboxed
// agent shell cannot pass its restrictions on to the collector.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/alexcatdad/scratchpad/mcp/internal/localcapture"
	"github.com/alexcatdad/scratchpad/mcp/internal/scratchpad"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is injected by release builds with -ldflags "-X main.version=<tag>".
var version = "dev"

const usage = `Usage:
  scratchpad <tool> [-f key=value]... [-F key=json]... [--input <file>|-] [--text]
  scratchpad tools [<tool>]       List tools, or show one tool's input schema
  scratchpad queue [list [state [cursor]]]  Show local receipt metadata
  scratchpad queue projects
  scratchpad queue assign <receipt-id> <project-id>
  scratchpad queue discard <receipt-id> --confirm
  scratchpad status               Show the capture service status and connection
  scratchpad connect --server <https-origin> [--public-key <file.pub>] [--agent-socket <path>]
                                  Connect the capture service to a server
  scratchpad hook --agent <name>  Record one agent hook event from stdin
                                  (claude-code or codex; for hook configuration)
  scratchpad task-hook --agent <name>  Sync a native task update from stdin
  scratchpad hooks print --agent <name> [--tasks]
                                  Print the hook configuration for an agent
  scratchpad --version

<tool> is any Scratchpad tool, with dashes or underscores
(record-decision, get-project-context, search-memory, ...).
  -f key=value   string field
  -F key=value   JSON field (numbers, booleans, arrays, objects); plain text if not JSON
  --input FILE   read a JSON object of fields from FILE, or stdin with "-"
  --text         print the tool's text content instead of JSON

The project is resolved from the current directory.
`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, newSession)
	cancel()
	os.Exit(code)
}

// sessionFactory connects an MCP client to an in-process Scratchpad server.
type sessionFactory func(ctx context.Context) (*mcp.ClientSession, error)

func newSession(ctx context.Context) (*mcp.ClientSession, error) {
	socket := os.Getenv("SCRATCHPAD_SERVICE_SOCKET")
	if err := requireService(ctx, localcapture.NewClient(socket)); err != nil {
		return nil, err
	}
	c, err := scratchpad.NewLocalClient(socket)
	if err != nil {
		return nil, err
	}
	c.Config.Mirror = os.Getenv("SCRATCHPAD_MIRROR") == "true"
	c.Config.MirrorPath = os.Getenv("SCRATCHPAD_MIRROR_PATH")
	if c.Config.MirrorPath == "" {
		c.Config.MirrorPath = "scratchpad/decisions.jsonl"
	}
	return connect(ctx, scratchpad.NewServerWithVersion(c, version))
}

// connect runs server and an MCP client over in-memory transports.
func connect(ctx context.Context, server *mcp.Server) (*mcp.ClientSession, error) {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "scratchpad-cli", Version: version}, nil)
	return client.Connect(ctx, clientTransport, nil)
}

type statusClient interface {
	Status(ctx context.Context) (localcapture.ServiceStatus, error)
}

func requireService(ctx context.Context, client statusClient) error {
	status, err := serviceStatus(ctx, client.Status, activateService)
	if err != nil {
		return err
	}
	switch status.Lifecycle {
	case localcapture.LifecycleRunning, localcapture.LifecyclePaused:
		return nil
	case localcapture.LifecycleStopped:
		return errors.New("collection is stopped; choose Start Capture Service in Scratchpad")
	default:
		return errors.New("capture service is restarting; retry after the upgrade completes")
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, open sessionFactory) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	switch args[0] {
	case "--version", "version":
		fmt.Fprintf(stdout, "scratchpad %s\n", version)
		return 0
	case "queue":
		return runQueue(ctx, args[1:], stdout, stderr)
	case "status":
		return printStatus(ctx, localcapture.NewClient(os.Getenv("SCRATCHPAD_SERVICE_SOCKET")), stdout, stderr)
	case "connect":
		return runConnect(ctx, args[1:], stdout, stderr)
	case "task-hook":
		return runTaskHook(ctx, args[1:], stdin, stderr)
	case "hook":
		return runHook(ctx, args[1:], stdin, stderr, defaultHookDeps())
	case "hooks":
		return runHooks(args[1:], stdout, stderr, executablePath)
	}
	session, err := open(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "scratchpad: %v\n", err)
		return 1
	}
	defer session.Close()
	if args[0] == "tools" {
		return listTools(ctx, session, args[1:], stdout, stderr)
	}
	name := toolName(args[0])
	fields, text, err := parseFields(args[1:], stdin)
	if err != nil {
		fmt.Fprintf(stderr, "scratchpad: %v\n", err)
		return 2
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: fields})
	if err != nil {
		fmt.Fprintf(stderr, "scratchpad: %s: %v\n", name, err)
		return 1
	}
	if result.IsError {
		fmt.Fprintf(stderr, "scratchpad: %s: %s\n", name, contentText(result))
		return 1
	}
	if text || result.StructuredContent == nil {
		fmt.Fprintln(stdout, contentText(result))
		return 0
	}
	return writeJSON(stdout, stderr, result.StructuredContent)
}

// toolName accepts record-decision or record_decision.
func toolName(arg string) string { return strings.ReplaceAll(arg, "-", "_") }

func parseFields(args []string, stdin io.Reader) (map[string]any, bool, error) {
	fields := map[string]any{}
	text := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", arg)
			}
			i++
			return args[i], nil
		}
		switch arg {
		case "--text":
			text = true
		case "-f", "-F":
			pair, err := next()
			if err != nil {
				return nil, false, err
			}
			key, value, ok := strings.Cut(pair, "=")
			if !ok || key == "" {
				return nil, false, fmt.Errorf("%s expects key=value, got %q", arg, pair)
			}
			fields[key] = value
			if arg == "-F" {
				var typed any
				if json.Unmarshal([]byte(value), &typed) == nil {
					fields[key] = typed
				}
			}
		case "--input":
			path, err := next()
			if err != nil {
				return nil, false, err
			}
			var data []byte
			if path == "-" {
				data, err = io.ReadAll(stdin)
			} else {
				data, err = os.ReadFile(path) //nolint:gosec // the caller names the input file
			}
			if err != nil {
				return nil, false, err
			}
			var object map[string]any
			if err = json.Unmarshal(data, &object); err != nil {
				return nil, false, fmt.Errorf("--input must be a JSON object: %w", err)
			}
			for k, v := range object {
				fields[k] = v
			}
		default:
			return nil, false, fmt.Errorf("unknown argument %q (see scratchpad --help)", arg)
		}
	}
	return fields, text, nil
}

func listTools(ctx context.Context, session *mcp.ClientSession, args []string, stdout, stderr io.Writer) int {
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		fmt.Fprintf(stderr, "scratchpad: %v\n", err)
		return 1
	}
	tools := listed.Tools
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	if len(args) > 0 {
		want := toolName(args[0])
		for _, tool := range tools {
			if tool.Name == want {
				return writeJSON(stdout, stderr, map[string]any{
					"name": strings.ReplaceAll(tool.Name, "_", "-"), "description": tool.Description, "input": tool.InputSchema,
				})
			}
		}
		fmt.Fprintf(stderr, "scratchpad: no tool %q\n", args[0])
		return 1
	}
	for _, tool := range tools {
		summary, _, _ := strings.Cut(tool.Description, ". ")
		fmt.Fprintf(stdout, "%-24s %s\n", strings.ReplaceAll(tool.Name, "_", "-"), summary)
	}
	return 0
}

type statusReader interface {
	StatusWithEvents(context.Context) (localcapture.ServiceStatus, error)
	GetConfiguration(ctx context.Context) (localcapture.ServiceConfiguration, error)
}

// printStatus prints the service status and, when one is saved, the
// connection configuration.
func printStatus(ctx context.Context, client statusReader, stdout, stderr io.Writer) int {
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, err := serviceStatus(probe, client.StatusWithEvents, activateService)
	if err != nil {
		fmt.Fprintf(stderr, "scratchpad: capture service unavailable: %v\n", err)
		return 1
	}
	out := map[string]any{"service": status}
	if cfg, err := client.GetConfiguration(probe); err == nil {
		out["configuration"] = cfg
	}
	return writeJSON(stdout, stderr, out)
}

func contentText(result *mcp.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func writeJSON(stdout, stderr io.Writer, value any) int {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		fmt.Fprintf(stderr, "scratchpad: %v\n", err)
		return 1
	}
	return 0
}

func runQueue(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	client := localcapture.NewClient(os.Getenv("SCRATCHPAD_SERVICE_SOCKET"))
	var action func() (any, error)
	switch {
	case args[0] == "list" && len(args) <= 3:
		q := localcapture.ListReceiptsRequest{Limit: 25}
		if len(args) >= 2 && args[1] != "all" {
			q.State = localcapture.ReceiptState(args[1])
		}
		if len(args) == 3 {
			q.Cursor = args[2]
		}
		action = func() (any, error) {
			page, err := client.ListReceipts(ctx, q)
			for i := range page.Receipts {
				page.Receipts[i].Content = nil
				page.Receipts[i].WorkDraft = nil
			}
			return page, err
		}
	case args[0] == "projects" && len(args) == 1:
		action = func() (any, error) { return client.ListProjects(ctx) }
	case args[0] == "assign" && len(args) == 3 && args[1] != "" && args[2] != "":
		action = func() (any, error) {
			return client.SelectProject(ctx, localcapture.SelectProjectRequest{ReceiptID: args[1], ProjectID: args[2]})
		}
	case args[0] == "discard" && len(args) == 3 && args[1] != "" && args[2] == "--confirm":
		action = func() (any, error) { return client.DiscardReceipt(ctx, args[1]) }
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err := requireService(ctx, client); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	result, err := action()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if receipt, ok := result.(localcapture.Receipt); ok {
		receipt.Content, receipt.WorkDraft = nil, nil
		result = receipt
	}
	return writeJSON(stdout, stderr, result)
}
