// Package tui is the interactive front end: browse sessions across harnesses,
// preview transcripts, and continue a session natively or in another harness.
package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"

	"github.com/DevMello/seance-tui/internal/export"
	"github.com/DevMello/seance-tui/internal/harness"
	"github.com/DevMello/seance-tui/internal/model"
)

type screen int

const (
	scrBrowse screen = iota
	scrPreview
	scrMenu
	scrResult
)

var (
	styTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("13"))
	styDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styHarness  = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styCursor   = lipgloss.NewStyle().Foreground(lipgloss.Color("13")).Bold(true)
	styUser     = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	styAsst     = lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true)
	styTool     = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	styErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	styOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	styMenuItem = lipgloss.NewStyle().PaddingLeft(2)
	styMenuCur  = lipgloss.NewStyle().PaddingLeft(0).Bold(true).Foreground(lipgloss.Color("13"))
)

type menuItem struct {
	label  string
	action string // "resume", "port:<target>", "export"
}

type launchSpec struct {
	cwd  string
	argv []string
}

type execDoneMsg struct{ err error }

type m struct {
	set      *harness.Set
	sessions []model.Session
	scanErrs map[string]error

	scr      screen
	filter   textinput.Model
	filtered []int // indices into sessions
	cursor   int
	offset   int
	w, h     int

	vp        viewport.Model
	current   *model.Session
	menuItems []menuItem
	menuCur   int

	resultLines []string
	launch      *launchSpec
	status      string
}

// Run starts the TUI over the given registry.
func Run(set *harness.Set) error {
	sessions, errs := set.ScanAll()
	fi := textinput.New()
	fi.Placeholder = "type to filter, enter to preview, c to continue, q to quit"
	fi.Prompt = "/ "
	mdl := &m{set: set, sessions: sessions, scanErrs: errs, filter: fi, w: 100, h: 30}
	mdl.applyFilter()
	p := tea.NewProgram(mdl, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (mm *m) Init() tea.Cmd { return nil }

func (mm *m) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(mm.filter.Value()))
	mm.filtered = mm.filtered[:0]
	for i, s := range mm.sessions {
		if q == "" {
			mm.filtered = append(mm.filtered, i)
			continue
		}
		hay := strings.ToLower(s.Title + " " + s.Cwd + " " + s.Harness + " " + s.ID)
		if strings.Contains(hay, q) {
			mm.filtered = append(mm.filtered, i)
		}
	}
	if mm.cursor >= len(mm.filtered) {
		mm.cursor = max(0, len(mm.filtered)-1)
	}
}

func (mm *m) selected() *model.Session {
	if len(mm.filtered) == 0 {
		return nil
	}
	return &mm.sessions[mm.filtered[mm.cursor]]
}

func (mm *m) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		mm.w, mm.h = msg.Width, msg.Height
		mm.vp.Width = msg.Width
		mm.vp.Height = msg.Height - 4
		return mm, nil
	case execDoneMsg:
		if msg.err != nil {
			mm.status = styErr.Render("launch failed: " + msg.err.Error())
		} else {
			mm.status = styOK.Render("harness exited; back in seance")
		}
		return mm, nil
	case tea.KeyMsg:
		switch mm.scr {
		case scrBrowse:
			return mm.updateBrowse(msg)
		case scrPreview:
			return mm.updatePreview(msg)
		case scrMenu:
			return mm.updateMenu(msg)
		case scrResult:
			return mm.updateResult(msg)
		}
	}
	return mm, nil
}

func (mm *m) updateBrowse(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if mm.filter.Focused() {
		switch k.String() {
		case "esc":
			mm.filter.Blur()
			mm.filter.SetValue("")
			mm.applyFilter()
			return mm, nil
		case "enter":
			mm.filter.Blur()
			return mm, nil
		default:
			var cmd tea.Cmd
			mm.filter, cmd = mm.filter.Update(k)
			mm.applyFilter()
			return mm, cmd
		}
	}
	switch k.String() {
	case "q", "ctrl+c":
		return mm, tea.Quit
	case "/":
		mm.filter.Focus()
		return mm, textinput.Blink
	case "up", "k":
		if mm.cursor > 0 {
			mm.cursor--
		}
	case "down", "j":
		if mm.cursor < len(mm.filtered)-1 {
			mm.cursor++
		}
	case "pgup":
		mm.cursor = max(0, mm.cursor-mm.pageSize())
	case "pgdown":
		mm.cursor = min(len(mm.filtered)-1, mm.cursor+mm.pageSize())
	case "enter":
		return mm.openPreview()
	case "c":
		return mm.openMenu()
	case "e":
		return mm.doExport()
	}
	return mm, nil
}

func (mm *m) openPreview() (tea.Model, tea.Cmd) {
	s := mm.selected()
	if s == nil {
		return mm, nil
	}
	msgs, err := mm.set.Sources[s.Harness].Load(s)
	if err != nil {
		mm.status = styErr.Render(err.Error())
		return mm, nil
	}
	mm.current = s
	mm.vp = viewport.New(mm.w, mm.h-4)
	mm.vp.SetContent(renderTranscript(msgs, mm.w))
	mm.scr = scrPreview
	return mm, nil
}

func (mm *m) updatePreview(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "q", "esc":
		mm.scr = scrBrowse
		return mm, nil
	case "c":
		return mm.openMenu()
	default:
		var cmd tea.Cmd
		mm.vp, cmd = mm.vp.Update(k)
		return mm, cmd
	}
}

func (mm *m) openMenu() (tea.Model, tea.Cmd) {
	s := mm.selected()
	if s == nil {
		return mm, nil
	}
	mm.current = s
	mm.menuItems = mm.menuItems[:0]
	origin := s.Harness
	inst := func(bin string) string {
		if harness.Installed(bin) {
			return ""
		}
		return styDim.Render("  (not installed)")
	}
	mm.menuItems = append(mm.menuItems, menuItem{
		label:  fmt.Sprintf("Resume in %s (native)%s", origin, inst(origin)),
		action: "resume",
	})
	for _, t := range harness.TargetNames {
		if t == origin {
			continue
		}
		mm.menuItems = append(mm.menuItems, menuItem{
			label:  fmt.Sprintf("Continue in %s (transplant into its session store)%s", t, inst(t)),
			action: "port:" + t,
		})
	}
	mm.menuItems = append(mm.menuItems, menuItem{label: "Export transcript as markdown", action: "export"})
	mm.menuCur = 0
	mm.scr = scrMenu
	return mm, nil
}

func (mm *m) updateMenu(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "q", "esc":
		mm.scr = scrBrowse
		return mm, nil
	case "up", "k":
		if mm.menuCur > 0 {
			mm.menuCur--
		}
	case "down", "j":
		if mm.menuCur < len(mm.menuItems)-1 {
			mm.menuCur++
		}
	case "enter":
		return mm.runAction(mm.menuItems[mm.menuCur].action)
	}
	return mm, nil
}

func (mm *m) runAction(action string) (tea.Model, tea.Cmd) {
	s := mm.current
	switch {
	case action == "resume":
		cwd, argv := mm.set.Sources[s.Harness].ResumeCmd(s)
		mm.showResult([]string{
			"Native resume for this " + s.Harness + " session:",
			"", "  " + resumeLine(cwd, argv),
		}, &launchSpec{cwd, argv})
		return mm, nil
	case action == "export":
		return mm.doExport()
	case strings.HasPrefix(action, "port:"):
		targetName := strings.TrimPrefix(action, "port:")
		target := mm.set.Targets[targetName]
		msgs, err := mm.set.Sources[s.Harness].Load(s)
		if err != nil {
			mm.showResult([]string{styErr.Render("loading transcript: " + err.Error())}, nil)
			return mm, nil
		}
		res, err := target.Write(s.Title, s.Cwd, s.Harness, msgs)
		if err != nil {
			mm.showResult([]string{styErr.Render("transplant failed: " + err.Error())}, nil)
			return mm, nil
		}
		mm.showResult([]string{
			styOK.Render(fmt.Sprintf("Transplanted %s:%s -> %s", s.Harness, short(s.ID), targetName)),
			"",
			"wrote:  " + res.Path,
			fmt.Sprintf("%d messages carried over; the session now shows up in %s's own history.", len(msgs), targetName),
			"",
			"  " + resumeLine(res.Cwd, res.ResumeCmd),
		}, &launchSpec{res.Cwd, res.ResumeCmd})
		return mm, nil
	}
	return mm, nil
}

func (mm *m) doExport() (tea.Model, tea.Cmd) {
	s := mm.selected()
	if mm.scr != scrBrowse && mm.current != nil {
		s = mm.current
	}
	if s == nil {
		return mm, nil
	}
	msgs, err := mm.set.Sources[s.Harness].Load(s)
	if err != nil {
		mm.status = styErr.Render(err.Error())
		return mm, nil
	}
	name := fmt.Sprintf("seance-%s-%s.md", s.Harness, short(s.ID))
	if err := os.WriteFile(name, []byte(export.Markdown(s, msgs)), 0o644); err != nil {
		mm.status = styErr.Render("export: " + err.Error())
		return mm, nil
	}
	mm.showResult([]string{styOK.Render("Exported transcript"), "", "wrote:  " + name}, nil)
	return mm, nil
}

func (mm *m) showResult(lines []string, l *launchSpec) {
	mm.resultLines = lines
	mm.launch = l
	mm.scr = scrResult
}

func (mm *m) updateResult(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "q", "esc", "enter":
		mm.scr = scrBrowse
		return mm, nil
	case "l", "L":
		if mm.launch == nil {
			return mm, nil
		}
		if !harness.Installed(mm.launch.argv[0]) {
			mm.status = styErr.Render(mm.launch.argv[0] + " is not on PATH; run the printed command once it is installed")
			return mm, nil
		}
		c := exec.Command(mm.launch.argv[0], mm.launch.argv[1:]...)
		if mm.launch.cwd != "" {
			c.Dir = mm.launch.cwd
		}
		return mm, tea.ExecProcess(c, func(err error) tea.Msg { return execDoneMsg{err} })
	}
	return mm, nil
}

func (mm *m) pageSize() int { return max(1, mm.h-6) }

func (mm *m) View() string {
	switch mm.scr {
	case scrPreview:
		return mm.viewPreview()
	case scrMenu:
		return mm.viewMenu()
	case scrResult:
		return mm.viewResult()
	default:
		return mm.viewBrowse()
	}
}

func (mm *m) viewBrowse() string {
	var b strings.Builder
	b.WriteString(styTitle.Render("seance") + styDim.Render("  every session, any harness") + "\n")
	b.WriteString(mm.filter.View() + "\n")
	for name, err := range mm.scanErrs {
		b.WriteString(styErr.Render(fmt.Sprintf("warning: %s store: %v", name, err)) + "\n")
	}
	if len(mm.sessions) == 0 {
		b.WriteString("\nNo sessions found in any harness store.\n")
		b.WriteString(styDim.Render("Looked for: "+strings.Join(harness.SourceNames, ", ")) + "\n")
		b.WriteString(styDim.Render("press q to quit") + "\n")
		return b.String()
	}
	if len(mm.filtered) == 0 {
		b.WriteString("\nNothing matches the filter.\n" + styDim.Render("esc clears it") + "\n")
		return b.String()
	}
	rows := mm.pageSize()
	if mm.cursor < mm.offset {
		mm.offset = mm.cursor
	}
	if mm.cursor >= mm.offset+rows {
		mm.offset = mm.cursor - rows + 1
	}
	end := min(mm.offset+rows, len(mm.filtered))
	for i := mm.offset; i < end; i++ {
		s := mm.sessions[mm.filtered[i]]
		cur := "  "
		if i == mm.cursor {
			cur = styCursor.Render("> ")
		}
		title := s.Title
		if title == "" {
			title = styDim.Render("(untitled)")
		}
		line := fmt.Sprintf("%s%s %-10s %4d msg %8s  %s  %s",
			cur, styHarness.Render(fmt.Sprintf("%-8s", s.Harness)), short(s.ID),
			s.NumMsgs, age(s.UpdatedAt), truncate(title, max(10, mm.w-70)), styDim.Render(tail(s.Cwd, 25)))
		b.WriteString(line + "\n")
	}
	b.WriteString(styDim.Render(fmt.Sprintf("%d/%d sessions   enter preview · c continue · e export · / filter · q quit",
		len(mm.filtered), len(mm.sessions))))
	if mm.status != "" {
		b.WriteString("\n" + mm.status)
	}
	return b.String()
}

func (mm *m) viewPreview() string {
	s := mm.current
	head := styTitle.Render(fmt.Sprintf("%s:%s", s.Harness, short(s.ID))) + "  " + truncate(s.Title, 60) + "\n" +
		styDim.Render(s.Cwd) + "\n"
	return head + mm.vp.View() + "\n" + styDim.Render("↑/↓ scroll · c continue · esc back")
}

func (mm *m) viewMenu() string {
	s := mm.current
	var b strings.Builder
	b.WriteString(styTitle.Render("Continue session") + "\n")
	b.WriteString(fmt.Sprintf("%s:%s  %s\n", styHarness.Render(s.Harness), short(s.ID), truncate(s.Title, 60)))
	if s.Cwd != "" {
		b.WriteString(styDim.Render("project: "+s.Cwd) + "\n")
	}
	b.WriteString("\n")
	for i, it := range mm.menuItems {
		if i == mm.menuCur {
			b.WriteString(styMenuCur.Render("> "+it.label) + "\n")
		} else {
			b.WriteString(styMenuItem.Render(it.label) + "\n")
		}
	}
	b.WriteString("\n" + styDim.Render("enter select · esc back"))
	return b.String()
}

func (mm *m) viewResult() string {
	var b strings.Builder
	for _, l := range mm.resultLines {
		b.WriteString(l + "\n")
	}
	b.WriteString("\n")
	if mm.launch != nil {
		if harness.Installed(mm.launch.argv[0]) {
			b.WriteString(styDim.Render("L launch now · esc back") + "\n")
		} else {
			b.WriteString(styDim.Render(mm.launch.argv[0]+" is not installed; copy the command above · esc back") + "\n")
		}
	} else {
		b.WriteString(styDim.Render("esc back") + "\n")
	}
	if mm.status != "" {
		b.WriteString(mm.status + "\n")
	}
	return b.String()
}

func renderTranscript(msgs []model.Message, width int) string {
	var b strings.Builder
	for _, msg := range msgs {
		switch msg.Role {
		case model.RoleUser:
			b.WriteString(styUser.Render("user") + "\n" + msg.Text + "\n\n")
		case model.RoleAssistant:
			b.WriteString(styAsst.Render("assistant") + "\n" + msg.Text + "\n\n")
		case model.RoleTool:
			name := msg.Tool
			if name == "" {
				name = "output"
			}
			b.WriteString(styTool.Render("tool "+name) + " " + truncate(msg.Text, max(20, width-15)) + "\n\n")
		case model.RoleSystem:
			b.WriteString(styDim.Render("("+truncate(msg.Text, max(20, width-5))+")") + "\n\n")
		}
	}
	if b.Len() == 0 {
		return styDim.Render("(empty transcript)")
	}
	return b.String()
}

func resumeLine(cwd string, argv []string) string {
	cmd := strings.Join(argv, " ")
	if cwd != "" {
		return fmt.Sprintf("cd %q && %s", cwd, cmd)
	}
	return cmd
}

func short(id string) string {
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
