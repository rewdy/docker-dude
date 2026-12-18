// Package ui is docker-dude's Bubble Tea interface.
package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/fresh"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// DefaultInterval is how often stack and container data refresh.
const DefaultInterval = 3 * time.Second

const cmdTimeout = 15 * time.Second

// Backend is the Docker-facing surface the UI needs for reading state.
type Backend interface {
	Preflight(ctx context.Context) *compose.PreflightError
	Stacks(ctx context.Context) ([]compose.Stack, error)
	Containers(ctx context.Context, s compose.Stack) ([]compose.Container, error)
}

// Clock schedules messages; tests substitute a fake.
type Clock interface {
	Now() time.Time
	After(d time.Duration, msg tea.Msg) tea.Cmd
}

// RealClock is the wall clock.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }
func (RealClock) After(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// ComposeBackend reads state through the docker compose CLI.
type ComposeBackend struct{ Ex runner.Executor }

func (b ComposeBackend) Preflight(ctx context.Context) *compose.PreflightError {
	return compose.Preflight(ctx, b.Ex)
}

func (b ComposeBackend) Stacks(ctx context.Context) ([]compose.Stack, error) {
	s, _, err := compose.ListStacks(ctx, b.Ex)
	return s, err
}

func (b ComposeBackend) Containers(ctx context.Context, s compose.Stack) ([]compose.Container, error) {
	c, _, err := compose.ListContainers(ctx, b.Ex, s)
	return c, err
}

type pane int

const (
	paneStacks pane = iota
	paneContainers
)

// Messages.
type (
	preflightMsg struct{ err *compose.PreflightError }
	stacksMsg    struct {
		stacks []compose.Stack
		err    error
	}
	containersMsg struct {
		stack string
		rows  []compose.Container
		err   error
	}
	tickMsg struct{}

	// ActionDoneMsg reports a finished user-initiated command. It is logged and
	// triggers a refresh. Background polling never produces one.
	ActionDoneMsg struct{ Result runner.Result }
)

// Model is the root Bubble Tea model.
type Model struct {
	be       Backend
	clk      Clock
	interval time.Duration
	glyphs   theme.Glyphs

	width, height int
	focus         pane
	stacks        stacksPane
	table         containersTable

	preflight *compose.PreflightError // non-nil: Docker is unusable, show the error screen
	loadErr   string                  // last stack/container listing error, if any

	polling      bool // a refresh cycle (stacks then containers) is in flight
	refreshAgain bool // an action finished mid-cycle; the cycle's data may predate it

	log   []LogEntry
	modal modal // open overlay (explainer, confirmation); owns the keyboard while set

	mode         viewMode // containers, images or volumes in the right pane
	prevMode     viewMode // the view to return to when the volumes view closes
	vols         volumesState
	volSrc       VolumeSource  // nil disables the volumes view
	peeker       VolumePeeker  // nil disables peek
	remover      VolumeRemover // nil disables deleting volumes
	images       imagesTable
	imagesLoaded bool
	imagesErr    string
	env          envState
	imgSrc       ImageSource     // nil disables the images view
	checker      UpstreamChecker // nil disables upstream checks

	running runState // a make-fresh plan in flight; blocks other actions
	wipeSrc WipeSource
	wipeRun wipeRun // a fresh start in flight; blocks other actions

	act       Actions // nil disables action keys
	busy      int     // commands in flight; the UI stays responsive while > 0
	busyLabel string
	notice    notice // one-line message above the hint bar
}

// New builds the root model.
func New(be Backend, clk Clock, g theme.Glyphs) Model {
	return Model{be: be, clk: clk, interval: DefaultInterval, glyphs: g, width: 80, height: 24}
}

// Default builds the model wired to the real docker CLI.
func Default() Model {
	ex := runner.Docker{}
	return New(ComposeBackend{Ex: ex}, RealClock{}, theme.DetectGlyphs()).
		WithActions(ComposeActions{Ex: ex}).
		WithImages(ComposeImages{Ex: ex}, fresh.NewChecker(ex, nil)).
		WithWipe(ComposeWipe{Ex: ex}).
		WithVolumes(ComposeVolumes{Ex: ex}).
		WithPeek(ComposePeeker{Ex: ex}).
		WithRemover(ComposeRemover{Ex: ex})
}

// Init runs the first preflight and schedules the refresh loop.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.preflightCmd(), m.clk.After(m.interval, tickMsg{}))
}

// Update handles messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case preflightMsg:
		recovered := m.preflight != nil && msg.err == nil
		first := m.preflight == nil && msg.err == nil && len(m.stacks.stacks) == 0 && m.loadErr == "" && !m.polling
		m.preflight = msg.err
		if msg.err != nil {
			m.polling, m.refreshAgain = false, false
			return m, nil
		}
		// Only start a poll when Docker just became usable, so a failing
		// listing cannot bounce between preflight and poll forever.
		if recovered || first {
			return m, m.startPoll()
		}
		return m, nil

	case tickMsg:
		next := m.clk.After(m.interval, tickMsg{})
		if m.preflight != nil {
			return m, tea.Batch(m.preflightCmd(), next) // auto-recover once Docker is back
		}
		cmds := []tea.Cmd{m.startPoll(), next}
		if m.mode == modeVolumes {
			cmds = append(cmds, m.loadVolumesCmd()) // df -v runs only while the view is open
		}
		return m, tea.Batch(cmds...)

	case stacksMsg:
		if msg.err != nil {
			m.loadErr = msg.err.Error()
			cmd := m.endPoll()
			return m, tea.Batch(m.preflightCmd(), cmd)
		}
		m.loadErr = ""
		m.stacks.setStacks(msg.stacks)
		cmd := m.loadContainersCmd()
		if cmd == nil { // nothing selected, so the cycle ends here
			return m, m.endPoll()
		}
		return m, cmd

	case containersMsg:
		if sel, ok := m.stacks.selected(); ok && sel.Name == msg.stack {
			if msg.err != nil {
				m.loadErr = msg.err.Error()
			} else {
				m.table.setRows(msg.rows)
			}
			if m.mode == modeImages && msg.err == nil {
				return m, tea.Batch(m.endPoll(), m.loadImagesCmd(), m.envCmd())
			}
		}
		return m, m.endPoll()

	case ActionDoneMsg:
		m.busy = max(0, m.busy-1)
		return m.record(msg.Result)

	case startedMsg:
		return m.onStarted(msg)

	case volumesMsg:
		return m.onVolumes(msg)

	case peekMsg:
		return m.onPeek(msg)

	case startDeleteMsg:
		return m.startDelete(msg)

	case deleteDoneMsg:
		return m.onDeleteDone(msg)

	case imagesMsg:
		return m.onImages(msg)

	case upstreamMsg:
		return m.onUpstream(msg)

	case envMsg:
		return m.onEnv(msg)

	case wipePrepMsg:
		return m.onWipePrep(msg)

	case startWipeMsg:
		return m.startWipe(msg)

	case wipeStepMsg:
		return m.onWipeStep(msg)

	case freshPrepMsg:
		return m.onFreshPrep(msg)

	case startPlanMsg:
		return m.startPlan(msg)

	case stepDoneMsg:
		return m.onStepDone(msg)

	case previewMsg:
		return m.onPreview(msg)

	case shellCheckMsg:
		return m.onShellCheck(msg)

	case shellExitMsg:
		return m.onShellExit(msg)
	}
	return m, nil
}

func (m Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	// An open modal owns the keyboard, so `q` closes an explainer rather than quitting.
	if m.modal != nil {
		var cmd tea.Cmd
		m.modal, cmd = m.modal.update(k)
		return m, cmd
	}
	if k.String() == "q" {
		return m, tea.Quit
	}
	if m.preflight != nil {
		if k.String() == "r" {
			return m, m.preflightCmd()
		}
		return m, nil
	}
	if m.mode == modeVolumes {
		if nm, cmd, handled := m.volumeKey(k); handled {
			return nm, cmd
		}
	}
	switch k.String() {
	case "?":
		m.modal = newExplainerWith(m.explainVars(), m.explainKeys()...)
		return m, nil
	case "i":
		return m.toggleImages()
	case "v":
		return m.toggleVolumes()
	case "c":
		if m.mode == modeImages {
			return m.recheck()
		}
		return m, nil
	case "W":
		return m.wipeKey()
	case "f":
		return m.freshKey(false)
	case "F":
		return m.freshKey(true)
	case "r":
		if m.mode == modeImages {
			return m.warn(imagesActionMsg), nil
		}
		return m.restartKey()
	case "p":
		if m.mode == modeImages {
			return m.warn(imagesActionMsg), nil
		}
		return m.pauseKey()
	case "d":
		return m.downKey(false)
	case "D":
		return m.downKey(true)
	case "s":
		if m.mode == modeImages {
			return m.warn(imagesActionMsg), nil
		}
		return m.shellKey()
	case "enter":
		// Step into the selected stack's list. Nothing to step into without one.
		if m.focus == paneStacks && m.stacks.selectedName() != "" {
			m.focus = paneContainers
		}
	case "esc":
		// Step back out to the stacks. Harmless when already there.
		m.focus = paneStacks
	case "tab": // kept as a toggle for anyone used to it
		if m.focus == paneStacks {
			m.focus = paneContainers
		} else {
			m.focus = paneStacks
		}
	case "up", "k":
		return m.move(-1)
	case "down", "j":
		return m.move(1)
	}
	return m, nil
}

func (m Model) move(delta int) (tea.Model, tea.Cmd) {
	if m.focus == paneContainers {
		switch m.mode {
		case modeImages:
			m.images.move(delta)
		case modeVolumes:
			return m.volumeMove(delta)
		default:
			m.table.move(delta)
		}
		return m, nil
	}
	before := m.stacks.selectedName()
	m.stacks.move(delta)
	if m.stacks.selectedName() == before {
		return m, nil
	}
	m.table.setRows(nil) // do not show the previous stack's containers under the new name
	m.table.sel = 0
	m.resetImages()
	cmd := m.loadContainersCmd()
	if m.mode == modeImages {
		// Images need the new stack's containers (for the recreate check), which
		// arrive with containersMsg; the images load follows from there.
		return m, cmd
	}
	return m, cmd
}

// startPoll begins a refresh cycle unless one is already running.
func (m *Model) startPoll() tea.Cmd {
	if m.polling {
		return nil
	}
	m.polling = true
	be := m.be
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		s, err := be.Stacks(ctx)
		return stacksMsg{stacks: s, err: err}
	}
}

// endPoll finishes a cycle, starting another if an action landed mid-cycle.
func (m *Model) endPoll() tea.Cmd {
	m.polling = false
	if m.refreshAgain {
		m.refreshAgain = false
		return m.startPoll()
	}
	return nil
}

func (m *Model) preflightCmd() tea.Cmd {
	be := m.be
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		return preflightMsg{err: be.Preflight(ctx)}
	}
}

// loadContainersCmd loads the selected stack's containers, or returns nil
// (and clears the table) when no stack is selected.
func (m *Model) loadContainersCmd() tea.Cmd {
	sel, ok := m.stacks.selected()
	if !ok {
		m.table.setRows(nil)
		return nil
	}
	be := m.be
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		rows, err := be.Containers(ctx, sel)
		return containersMsg{stack: sel.Name, rows: rows, err: err}
	}
}

// explainKeys returns the explainer cards for the focused item, most specific
// first, so `?` on a paused container shows its state before the pane.
func (m Model) explainKeys() []string {
	if m.mode == modeVolumes {
		return m.volumeExplainKeys()
	}
	if m.mode == modeImages && m.focus == paneContainers {
		return m.imageExplainKeys()
	}
	if m.focus == paneStacks {
		return []string{explain.PaneStacks, explain.PaneContainers, explain.PaneLog}
	}
	var keys []string
	if c, ok := m.table.selected(); ok {
		keys = append(keys, explain.ForState(c.State))
		switch c.Health {
		case "unhealthy":
			keys = append(keys, explain.HealthUnhealthy)
		case "starting":
			keys = append(keys, explain.HealthStarting)
		}
		if c.OneOff {
			keys = append(keys, explain.ContainerRun)
		}
	}
	return append(keys, explain.PaneContainers, explain.PaneLog)
}

// Fixed chrome around the body: blank line after the banner, log title, hint bar.
const logHeight = 4

// View renders the screen on the theme background.
func (m Model) View() string {
	return theme.Paint(m.render(), m.width, m.height)
}

func (m Model) render() string {
	if m.preflight != nil {
		return m.errorScreen()
	}
	banner := theme.BannerFor(m.width, m.height, m.glyphs)
	bannerH := strings.Count(banner, "\n") + 1

	leftW := min(max(m.width/4, 22), 34)
	rightW := max(m.width-leftW-1, 10)
	// banner + gap + pane title + body + log title + log + status + hint bar
	bodyH := max(m.height-bannerH-1-1-1-logHeight-1-1, 3)

	selName := m.stacks.selectedName()
	rightTitle := "CONTAINERS"
	switch m.mode {
	case modeImages:
		rightTitle = "IMAGES"
	case modeVolumes:
		rightTitle = "VOLUMES"
		if m.vols.table != nil {
			rightTitle = m.vols.table.title()
		}
	}
	if selName != "" && m.mode != modeVolumes { // volumes are machine-wide, not the stack's
		rightTitle += " - " + selName
	}
	rightBody := m.table.view(rightW, bodyH, m.glyphs, m.focus == paneContainers)
	switch m.mode {
	case modeImages:
		rightBody = m.imagesBody(rightW, bodyH)
	case modeVolumes:
		rightBody = m.volumesBody(rightW, bodyH)
	}
	left := lipgloss.JoinVertical(lipgloss.Left,
		titleBar("STACKS", leftW, m.glyphs, m.focus == paneStacks),
		m.stacks.view(leftW, bodyH, m.glyphs, m.focus == paneStacks))
	right := lipgloss.JoinVertical(lipgloss.Left,
		titleBar(rightTitle, rightW, m.glyphs, m.focus == paneContainers),
		rightBody)

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	if m.modal != nil {
		if _, tall := m.modal.(tallModal); !tall {
			body = overlay(body, m.modal.view(m.width, bodyH+1, m.glyphs))
		}
	}

	screen := strings.Join([]string{
		banner,
		"",
		body,
		titleBar("LOG", m.width, m.glyphs, false),
		logView(m.log, m.width, logHeight, m.glyphs),
	}, "\n")
	if _, tall := m.modal.(tallModal); tall && m.modal != nil {
		// Everything above the status and hint rows is available to the modal.
		screen = overlay(screen, m.modal.view(m.width, strings.Count(screen, "\n")+1, m.glyphs))
	}
	return strings.Join([]string{screen, m.statusLine(), hintBar(m.hints(), m.width)}, "\n")
}

// statusLine shows what is running, or the latest notice: amber for guidance,
// red for a failed action. It is always one row so the layout never jumps.
func (m Model) statusLine() string {
	text, isErr, busy := m.statusText()
	if text == "" {
		return ""
	}
	color := theme.Amber
	switch {
	case busy:
		color = theme.Cyan
	case isErr:
		color = theme.Red
	case m.notice.good:
		color = theme.Green
	}
	return theme.Fg(color).Render(ansi.Truncate(text, m.width, "…"))
}

// overlay replaces the top rows of base with the modal's rows. The modal is
// drawn over the pane area, so the banner and log stay visible behind it.
func overlay(base, top string) string {
	bl := strings.Split(base, "\n")
	tl := strings.Split(top, "\n")
	for i := range tl {
		if i < len(bl) {
			bl[i] = tl[i]
		}
	}
	return strings.Join(bl, "\n")
}

// errorScreen explains a Docker problem in plain English.
func (m Model) errorScreen() string {
	w := max(m.width-4, 20)
	wrap := lipgloss.NewStyle().Width(w)
	body := lipgloss.JoinVertical(lipgloss.Left,
		theme.Fg(theme.Red).Bold(true).Render(m.preflight.Title),
		"",
		wrap.Render(theme.Fg(theme.Mint).Render(m.preflight.Help)),
		"",
		theme.Fg(theme.Dim).Render("r retry   q quit   (also retries automatically)"),
	)
	return theme.Banner(m.width, m.glyphs) + "\n\n" + lipgloss.NewStyle().PaddingLeft(2).Render(body)
}
