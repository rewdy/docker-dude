package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/fresh"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

type viewMode int

const (
	modeContainers viewMode = iota
	modeImages
	modeVolumes
)

// ImageSource reads image facts. Reads only: nothing here changes Docker state.
type ImageSource interface {
	Images(ctx context.Context, s compose.Stack, cs []compose.Container) ([]compose.ServiceImage, error)
	Env(ctx context.Context, s compose.Stack) (compose.EnvProblem, error)
}

// UpstreamChecker answers whether a newer image exists upstream. *fresh.Checker
// satisfies it; tests substitute a fake.
type UpstreamChecker interface {
	Check(ctx context.Context, si compose.ServiceImage) compose.UpstreamResult
	Cached(si compose.ServiceImage) (compose.UpstreamResult, bool)
	Reset()
	Forget(ref string)
}

var _ UpstreamChecker = (*fresh.Checker)(nil)

// ComposeImages reads image facts through the docker CLI.
type ComposeImages struct{ Ex runner.Executor }

func (c ComposeImages) Images(ctx context.Context, s compose.Stack, cs []compose.Container) ([]compose.ServiceImage, error) {
	return compose.ListImages(ctx, c.Ex, s, cs)
}

func (c ComposeImages) Env(ctx context.Context, s compose.Stack) (compose.EnvProblem, error) {
	p, _, err := compose.CheckEnv(ctx, c.Ex, s)
	return p, err
}

// WithImages enables the images view.
func (m Model) WithImages(src ImageSource, chk UpstreamChecker) Model {
	m.imgSrc, m.checker = src, chk
	return m
}

// Messages produced by the images view. None of them is ever logged.
type (
	imagesMsg struct {
		stack string
		list  []compose.ServiceImage
		err   error
	}
	upstreamMsg struct {
		stack, service, ref string
		res                 compose.UpstreamResult
	}
	envMsg struct {
		stack   string
		problem compose.EnvProblem
		err     error
	}
)

// envState is the latest environment check for one stack.
type envState struct {
	stack   string
	problem compose.EnvProblem
	err     string // compose could not be read at all; nothing may be assumed safe
}

const imagesActionMsg = "Press i to go back to containers for restart, pause and shell."

// selectedStack is the selected stack with its project directory filled in from
// its containers, so commands can carry the stack's files.
func (m Model) selectedStack() (compose.Stack, bool) {
	s, ok := m.stacks.selected()
	if !ok {
		return s, false
	}
	if s.ProjectDir == "" {
		s.ProjectDir = compose.ProjectDirOf(m.table.rows)
	}
	return s, true
}

// imagesFocused reports whether the right pane is the images table.
func (m Model) imagesFocused() bool { return m.mode == modeImages && m.focus == paneContainers }

func (m Model) toggleImages() (Model, tea.Cmd) {
	if m.imgSrc == nil || m.checker == nil {
		return m.warn("The images view is unavailable."), nil
	}
	if m.mode == modeImages {
		m.mode = modeContainers
		return m, nil
	}
	m.mode = modeImages
	return m, tea.Batch(m.loadImagesCmd(), m.envCmd())
}

// recheck discards every cached upstream answer and asks the registry again.
func (m Model) recheck() (Model, tea.Cmd) {
	if m.checker == nil {
		return m, nil
	}
	m.checker.Reset()
	m.notice = notice{}
	rows := append([]imageRow(nil), m.images.rows...)
	for i := range rows {
		rows[i].Pending, rows[i].Checked = true, false
	}
	m.images.rows = rows
	return m, tea.Batch(m.loadImagesCmd(), m.envCmd())
}

func (m *Model) loadImagesCmd() tea.Cmd {
	s, ok := m.selectedStack()
	if !ok || m.imgSrc == nil {
		return nil
	}
	src := m.imgSrc
	cs := append([]compose.Container(nil), m.table.rows...)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		list, err := src.Images(ctx, s, cs)
		return imagesMsg{stack: s.Name, list: list, err: err}
	}
}

func (m *Model) envCmd() tea.Cmd {
	s, ok := m.selectedStack()
	if !ok || m.imgSrc == nil {
		return nil
	}
	src := m.imgSrc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		p, err := src.Env(ctx, s)
		return envMsg{stack: s.Name, problem: p, err: err}
	}
}

func (m Model) checkCmd(stack string, si compose.ServiceImage) tea.Cmd {
	chk := m.checker
	return func() tea.Msg {
		// The checker applies its own per-request timeout and concurrency cap.
		return upstreamMsg{stack: stack, service: si.Service, ref: si.Ref, res: chk.Check(context.Background(), si)}
	}
}

// onImages rebuilds the rows from fresh local facts. Answers already held by
// the checker appear at once; the rest show as checking and are requested.
func (m Model) onImages(msg imagesMsg) (Model, tea.Cmd) {
	if sel := m.stacks.selectedName(); sel == "" || sel != msg.stack {
		return m, nil // a late answer for a stack that is no longer selected
	}
	m.imagesLoaded = true
	if msg.err != nil {
		m.imagesErr = msg.err.Error()
		return m, nil
	}
	m.imagesErr = ""
	rows := make([]imageRow, len(msg.list))
	var cmds []tea.Cmd
	for i, si := range msg.list {
		r := imageRow{Image: si}
		if m.checker != nil {
			if res, ok := m.checker.Cached(si); ok {
				r.Upstream, r.Checked = res, true
			} else {
				r.Pending = true
				cmds = append(cmds, m.checkCmd(msg.stack, si))
			}
		}
		rows[i] = r
	}
	m.images.setRows(rows)
	return m, tea.Batch(cmds...)
}

func (m Model) onUpstream(msg upstreamMsg) (Model, tea.Cmd) {
	if m.stacks.selectedName() != msg.stack {
		return m, nil
	}
	rows := append([]imageRow(nil), m.images.rows...)
	for i := range rows {
		if rows[i].Image.Service == msg.service && rows[i].Image.Ref == msg.ref {
			rows[i].Upstream, rows[i].Checked, rows[i].Pending = msg.res, true, false
		}
	}
	m.images.rows = rows
	return m, nil
}

func (m Model) onEnv(msg envMsg) (Model, tea.Cmd) {
	if m.stacks.selectedName() != msg.stack {
		return m, nil
	}
	m.env = envState{stack: msg.stack, problem: msg.problem}
	if msg.err != nil {
		m.env.err = msg.err.Error()
	}
	return m, nil
}

// resetImages forgets everything about the previous stack's images.
func (m *Model) resetImages() {
	m.images.setRows(nil)
	m.images.sel = 0
	m.imagesLoaded, m.imagesErr = false, ""
	m.env = envState{}
}

// explainVars fills the {placeholders} in explainer text for the focused row.
func (m Model) explainVars() map[string]string {
	vars := map[string]string{}
	if s, ok := m.selectedStack(); ok {
		vars["compose"] = runner.Result{Args: append([]string{"docker"}, s.Base()...)}.CommandLine()
	}
	if m.env.stack == m.stacks.selectedName() {
		vars["vars"] = strings.Join(m.env.problem.Unset, ", ")
	}
	if r, ok := m.images.selected(); ok && m.imagesFocused() {
		vars["service"] = r.Image.Service
		vars["reason"] = "no answer yet"
		if r.Upstream.Reason != compose.ReasonNone {
			vars["reason"] = r.Upstream.Reason.String()
		}
	}
	return vars
}

// imageExplainKeys: the focused row's status first, then the view itself.
func (m Model) imageExplainKeys() []string {
	var keys []string
	if r, ok := m.images.selected(); ok {
		keys = append(keys, r.status().Key())
	}
	if m.env.stack == m.stacks.selectedName() && !m.env.problem.OK() {
		keys = append(keys, explain.EnvUnset)
	}
	return append(keys, explain.PaneImages, explain.PaneLog)
}

// imagesBody renders the right pane in images mode: an environment banner when
// compose cannot resolve the stack, then the table (or why there is none).
func (m Model) imagesBody(width, height int) string {
	sel := m.stacks.selectedName()
	switch {
	case sel == "":
		return emptyState("select a stack to see its images", width, height, m.glyphs)
	case m.imagesErr != "" && len(m.images.rows) == 0:
		return emptyState("could not read this stack's images: "+firstLineOf(m.imagesErr), width, height, m.glyphs)
	case !m.imagesLoaded && len(m.images.rows) == 0:
		return emptyState("loading images...", width, height, m.glyphs)
	}
	banner, bh := "", 0
	if m.env.stack == sel && !m.env.problem.OK() {
		// The table needs its header and one row; the banner gets what is left,
		// so the pane never grows past the height it was given.
		const tableMin = 2
		rows := max(height-tableMin, 1)
		text := m.env.problem.Short()
		if rows < 2 || width < 40 {
			text = m.env.problem.Tight() // a single row: lead with the variable name
		}
		banner, bh = envBanner(text, width, rows)
	}
	table := m.images.view(width, max(height-bh, 1), m.glyphs, m.focus == paneContainers)
	if banner == "" {
		return table
	}
	return banner + "\n" + table
}

// envBanner wraps text to width in the caution style, in at most maxRows rows
// (and never more than three). When it is cut, the last row ends in an ellipsis.
func envBanner(text string, width, maxRows int) (string, int) {
	limit := max(min(maxRows, 3), 1)
	lines := strings.Split(lipgloss.NewStyle().Width(max(width, 10)).Render(text), "\n")
	if len(lines) > limit {
		lines = lines[:limit]
		lines[limit-1] = ansi.Truncate(strings.TrimRight(lines[limit-1], " "), max(width-1, 1), "") + "…"
	}
	for i, l := range lines {
		lines[i] = theme.Fg(theme.Amber).Render(fit(strings.TrimRight(l, " "), width))
	}
	return strings.Join(lines, "\n"), len(lines)
}

func firstLineOf(s string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return first
}
