// seance lists every AI coding agent session stored on this machine and
// continues a selected session in the harness of your choice.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/DevMello/seance-tui/internal/export"
	"github.com/DevMello/seance-tui/internal/harness"
	"github.com/DevMello/seance-tui/internal/model"
	"github.com/DevMello/seance-tui/internal/tui"
)

const version = "0.1.0"

const usage = `seance %s - continue any AI coding session in any harness

Usage:
  seance                       open the TUI
  seance list [--json]         list sessions across all harnesses
  seance show <harness>:<id>   print a session transcript
  seance port <harness>:<id> --to <target>
                               transplant a session into another harness's
                               store (targets: %s)
  seance export <harness>:<id> [-o out.md]
                               render a transcript as markdown

Options (all commands):
  --store <harness>=<dir>      override a store root (repeatable); harnesses:
                               %s

Session ids accept unique prefixes: seance show codex:0198d3
`

type storeFlags map[string]string

func (s storeFlags) String() string { return "" }
func (s storeFlags) Set(v string) error {
	name, dir, ok := strings.Cut(v, "=")
	if !ok || name == "" || dir == "" {
		return fmt.Errorf("expected <harness>=<dir>, got %q", v)
	}
	s[name] = dir
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "seance: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("seance", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, usage, version,
			strings.Join(harness.TargetNames, ", "), strings.Join(harness.SourceNames, ", "))
	}
	stores := storeFlags{}
	fs.Var(stores, "store", "override a store root: <harness>=<dir> (repeatable)")
	jsonOut := fs.Bool("json", false, "machine-readable output (list)")
	to := fs.String("to", "", "target harness (port)")
	outFile := fs.String("o", "", "output file (export); stdout when omitted")

	// stdlib flag stops at the first positional; re-parse so flags may appear
	// before or after positionals (seance show <ref> --store x=y)
	var pos []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	// flags may also precede the command (seance --json list): the loop above
	// consumed them, so the first leftover positional is the command
	if cmd == "" && len(pos) > 0 {
		cmd, pos = pos[0], pos[1:]
	}
	set, err := harness.DefaultSet(stores)
	if err != nil {
		return err
	}

	switch cmd {
	case "":
		return tui.Run(set)
	case "list":
		return cmdList(set, *jsonOut)
	case "show":
		return cmdShow(set, pos)
	case "port":
		return cmdPort(set, pos, *to)
	case "export":
		return cmdExport(set, pos, *outFile)
	case "version":
		fmt.Println("seance " + version)
		return nil
	case "help":
		fs.Usage()
		return nil
	default:
		fs.Usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func needRef(rest []string, cmd string) (string, error) {
	if len(rest) != 1 {
		return "", fmt.Errorf("%s takes exactly one <harness>:<id> argument", cmd)
	}
	return rest[0], nil
}

func cmdList(set *harness.Set, asJSON bool) error {
	sessions, errs := set.ScanAll()
	for name, err := range errs {
		fmt.Fprintf(os.Stderr, "seance: warning: %s store: %v\n", name, err)
	}
	if asJSON {
		type row struct {
			Harness   string    `json:"harness"`
			ID        string    `json:"id"`
			Title     string    `json:"title"`
			Cwd       string    `json:"cwd"`
			Model     string    `json:"model,omitempty"`
			Messages  int       `json:"messages"`
			CreatedAt time.Time `json:"created_at"`
			UpdatedAt time.Time `json:"updated_at"`
			Path      string    `json:"path"`
		}
		rows := make([]row, 0, len(sessions))
		for _, s := range sessions {
			rows = append(rows, row{s.Harness, s.ID, s.Title, s.Cwd, s.Model, s.NumMsgs, s.CreatedAt, s.UpdatedAt, s.Path})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(sessions) == 0 {
		fmt.Println("No sessions found in any harness store.")
		fmt.Println("Looked for: " + strings.Join(harness.SourceNames, ", ") + ". Use --store <harness>=<dir> to point at a store.")
		return nil
	}
	fmt.Printf("%-8s %-10s %-5s %-9s %-32s %s\n", "HARNESS", "ID", "MSGS", "UPDATED", "PROJECT", "TITLE")
	for _, s := range sessions {
		fmt.Printf("%-8s %-10s %-5d %-9s %-32s %s\n",
			s.Harness, shortID(s.ID), s.NumMsgs, age(s.UpdatedAt), tail(s.Cwd, 32), truncate(s.Title, 60))
	}
	return nil
}

func cmdShow(set *harness.Set, rest []string) error {
	ref, err := needRef(rest, "show")
	if err != nil {
		return err
	}
	s, msgs, err := load(set, ref)
	if err != nil {
		return err
	}
	fmt.Printf("%s session %s\n", s.Harness, s.ID)
	if s.Title != "" {
		fmt.Println("title:   " + s.Title)
	}
	if s.Cwd != "" {
		fmt.Println("project: " + s.Cwd)
	}
	if s.Model != "" {
		fmt.Println("model:   " + s.Model)
	}
	fmt.Println()
	for _, m := range msgs {
		switch m.Role {
		case model.RoleUser:
			fmt.Println("── user ─────────────────────────────")
			fmt.Println(m.Text)
		case model.RoleAssistant:
			fmt.Println("── assistant ────────────────────────")
			fmt.Println(m.Text)
		case model.RoleTool:
			name := m.Tool
			if name == "" {
				name = "output"
			}
			fmt.Printf("   [tool %s] %s\n", name, truncate(m.Text, 200))
		case model.RoleSystem:
			fmt.Printf("   (%s)\n", truncate(m.Text, 200))
		}
	}
	return nil
}

func cmdPort(set *harness.Set, rest []string, to string) error {
	ref, err := needRef(rest, "port")
	if err != nil {
		return err
	}
	if to == "" {
		return fmt.Errorf("port needs --to <target>; targets: %s", strings.Join(harness.TargetNames, ", "))
	}
	target, ok := set.Targets[to]
	if !ok {
		return fmt.Errorf("cannot transplant into %q; supported targets: %s", to, strings.Join(harness.TargetNames, ", "))
	}
	s, msgs, err := load(set, ref)
	if err != nil {
		return err
	}
	if s.Harness == to {
		cwd, argv := set.Sources[s.Harness].ResumeCmd(s)
		fmt.Printf("Session is already a %s session; resume it natively:\n", to)
		printResume(cwd, argv, to)
		return nil
	}
	res, err := target.Write(s.Title, s.Cwd, s.Harness, msgs)
	if err != nil {
		return err
	}
	fmt.Printf("Transplanted %s:%s -> %s\n", s.Harness, shortID(s.ID), to)
	fmt.Println("wrote: " + res.Path)
	fmt.Printf("The session now appears in %s's own history (%d messages carried over).\n", to, len(msgs))
	printResume(res.Cwd, res.ResumeCmd, to)
	return nil
}

func printResume(cwd string, argv []string, harnessName string) {
	cmd := strings.Join(argv, " ")
	if cwd != "" {
		fmt.Printf("resume:  cd %q && %s\n", cwd, cmd)
	} else {
		fmt.Println("resume:  " + cmd)
	}
	if !harness.Installed(argv[0]) {
		fmt.Printf("note: %q is not on PATH here; install %s first, the session file will be waiting.\n", argv[0], harnessName)
	}
}

func cmdExport(set *harness.Set, rest []string, outFile string) error {
	ref, err := needRef(rest, "export")
	if err != nil {
		return err
	}
	s, msgs, err := load(set, ref)
	if err != nil {
		return err
	}
	md := export.Markdown(s, msgs)
	if outFile == "" {
		fmt.Print(md)
		return nil
	}
	if err := os.WriteFile(outFile, []byte(md), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", outFile, err)
	}
	fmt.Println("wrote " + outFile)
	return nil
}

func load(set *harness.Set, ref string) (*model.Session, []model.Message, error) {
	s, err := set.Find(ref)
	if err != nil {
		return nil, nil, err
	}
	msgs, err := set.Sources[s.Harness].Load(s)
	if err != nil {
		return nil, nil, err
	}
	return s, msgs, nil
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func age(t time.Time) string {
	if t.IsZero() {
		return "?"
	}
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n+1:]
}

func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
