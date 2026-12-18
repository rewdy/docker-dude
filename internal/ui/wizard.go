package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// Wizard option rows, in display order.
const (
	optContainers = iota // always on; shown so the user sees what always happens
	optImages
	optVolumes
	optCache
	optStart
	numOpts
)

// wizard is the fresh-start modal. It has two phases: choosing what to wipe, and
// confirming. Confirmation is a keypress when only containers go, and the typed
// stack name when anything else is deleted.
type wizard struct {
	stack  compose.Stack
	images []compose.ServiceImage
	info   compose.WipeInfo
	wipe   compose.Wipe
	cursor int

	confirming    bool
	typed         string
	mismatch      bool
	refusal       string
	window        listWindow
	hidden        int
	promptVisible bool

	onGo func(plan compose.Plan, w compose.Wipe, kept []compose.Kept) tea.Cmd
}

func newWizard(s compose.Stack, images []compose.ServiceImage, info compose.WipeInfo,
	onGo func(compose.Plan, compose.Wipe, []compose.Kept) tea.Cmd) *wizard {
	return &wizard{
		stack: s, images: images, info: info, cursor: optImages, onGo: onGo,
		wipe: compose.Wipe{Start: true}, promptVisible: true, // starting again is the default
	}
}

func (w *wizard) tall() {}

func (w *wizard) hasVolumes() bool {
	return !w.info.Sizes.VolumeListKnown || len(w.info.Sizes.VolumeList) > 0
}

// plan builds the plan for the current choices.
func (w *wizard) plan() (compose.Plan, []compose.Kept) {
	return compose.FreshStart(w.stack, w.images, w.wipe, w.info.Elsewhere)
}

// needsName reports whether confirmation requires typing the stack name.
func (w *wizard) needsName() bool { return w.wipe.Destructive() }

func (w *wizard) hints() []hint {
	h := []hint{}
	if w.hidden > 0 {
		h = append(h, hint{"pgup/pgdown", "scroll"})
	}
	if w.confirming {
		if w.needsName() {
			return append(h, hint{"enter", "confirm"}, hint{"ctrl+u", "clear"}, hint{"esc", "back"})
		}
		return append(h, hint{"y", "run"}, hint{"n/esc", "back"})
	}
	return append(h, hint{"↑↓", "move"}, hint{"space", "tick"}, hint{"enter", "review"}, hint{"?", "explain"}, hint{"esc", "cancel"})
}

func (w *wizard) toggle() {
	switch w.cursor {
	case optImages:
		w.wipe.Images = !w.wipe.Images
	case optVolumes:
		if w.hasVolumes() {
			w.wipe.Volumes = !w.wipe.Volumes
		}
	case optCache:
		w.wipe.BuildCache = !w.wipe.BuildCache
	case optStart:
		w.wipe.Start = !w.wipe.Start
	}
}

func (w *wizard) update(k tea.KeyMsg) (modal, tea.Cmd) {
	if k.String() == "?" {
		return &explainerOver{inner: w, ex: newExplainer(wipeExplainKeys()...)}, nil
	}
	if w.confirming {
		return w.updateConfirm(k)
	}
	switch k.String() {
	case "pgup":
		w.window.move(-1)
		return w, nil
	case "pgdown":
		w.window.move(1)
		return w, nil
	case "esc", "q":
		return nil, nil
	case "up", "k":
		w.cursor = max(optImages, w.cursor-1) // the always-on row is not selectable
	case "down", "j":
		w.cursor = min(numOpts-1, w.cursor+1)
	case " ", "x":
		w.toggle()
	case "enter":
		if w.info.PreviewErr != "" {
			w.refusal = "Cannot review the plan: " + w.info.PreviewErr
			return w, nil
		}
		w.confirming, w.typed, w.mismatch = true, "", false
	}
	return w, nil
}

func (w *wizard) updateConfirm(k tea.KeyMsg) (modal, tea.Cmd) {
	back := func() (modal, tea.Cmd) {
		w.confirming, w.typed, w.mismatch = false, "", false
		return w, nil
	}
	if k.String() == "esc" {
		return back()
	}
	run := func() (modal, tea.Cmd) {
		if !w.promptVisible || w.info.PreviewErr != "" {
			return w, nil
		}
		p, kept := w.plan()
		return nil, w.onGo(p, w.wipe, kept)
	}
	if !w.needsName() {
		switch k.String() {
		case "y":
			return run()
		case "n":
			return back()
		}
		return w, nil
	}
	switch k.Type {
	case tea.KeyEnter:
		if w.typed == w.stack.Name {
			return run()
		}
		w.mismatch = true
	case tea.KeyBackspace:
		if _, size := utf8.DecodeLastRuneInString(w.typed); size > 0 {
			w.typed = w.typed[:len(w.typed)-size]
		}
		w.mismatch = false
	case tea.KeyCtrlU:
		w.typed, w.mismatch = "", false
	case tea.KeyRunes:
		w.typed += string(k.Runes)
		w.mismatch = false
	case tea.KeySpace:
		w.typed += " "
		w.mismatch = false
	}
	return w, nil
}

func (w *wizard) view(width, height int, g theme.Glyphs) string {
	boxW := min(width-2, 100)
	inner := max(boxW-4, 24)
	accent := theme.Amber
	if w.needsName() {
		accent = theme.Red
	}

	head := []string{theme.Fg(accent).Bold(true).Render("Fresh start: " + w.stack.Name), ""}
	var flex, tail []string
	if w.confirming {
		flex, tail = w.confirmRows(inner)
	} else {
		// On a short screen the full option rows would leave no room for any
		// command. Keep the choices visible in one line so the plan stays
		// reviewable; on a normal screen they get their usual rows.
		if height < 20 {
			head = append(head, theme.Fg(theme.Mint).Render(w.compactOptions(inner)))
		} else {
			head = append(head, w.optionRows(inner)...)
		}
		head = append(head, "", theme.Fg(theme.Dim).Render("Steps, in order:"))
		flex, tail = w.stepRows(inner)
	}

	rows, hidden, tailFits := pagedRows(head, flex, tail, max(height-2, 1), &w.window)
	w.hidden, w.promptVisible = hidden, tailFits
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(accent)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}

// compactOptions keeps every choice on one row on short screens. The cursor
// marker still shows which option Space toggles.
func (w *wizard) compactOptions(inner int) string {
	opts := []struct {
		label       string
		on, enabled bool
	}{
		{"Images", w.wipe.Images, true},
		{"Volumes", w.wipe.Volumes, w.hasVolumes()},
		{"Cache (all projects)", w.wipe.BuildCache, true},
		{"Start again", w.wipe.Start, true},
	}
	parts := make([]string, 0, len(opts))
	for i, o := range opts {
		box := "[ ]"
		if o.on {
			box = "[x]"
		}
		if !o.enabled {
			box = "[-]"
		}
		mark := "  "
		if i+optImages == w.cursor {
			mark = "> "
		}
		parts = append(parts, mark+box+" "+o.label)
	}
	return truncate(strings.Join(parts, "  "), inner)
}

func (w *wizard) optionRows(inner int) []string {
	type opt struct {
		label, detail string
		on, enabled   bool
		color         string
	}
	s := w.info.Sizes
	vol := "unknown"
	if w.info.Sizes.VolumeListKnown {
		vol = "none for this stack"
		if w.hasVolumes() {
			vol = fmt.Sprintf("%s in %d volume(s): databases and uploads live here", s.Volumes.Human(), len(s.VolumeList))
		}
	}
	opts := [numOpts]opt{
		optContainers: {"Containers and networks", "always removed", true, false, theme.Mint},
		optImages:     {"Images", fmt.Sprintf("%s in %d image(s)", s.Images.Human(), s.ImageCount), w.wipe.Images, true, theme.Amber},
		optVolumes:    {"Volumes", vol, w.wipe.Volumes, w.hasVolumes(), theme.Red},
		optCache:      {"Build cache", s.BuildCache.Human() + ", shared by EVERY project on this machine", w.wipe.BuildCache, true, theme.Amber},
		optStart:      {"Start the stack again", "fetch fresh images and bring it back up", w.wipe.Start, true, theme.Green},
	}
	var out []string
	for i, o := range opts {
		box := "[ ]"
		if o.on {
			box = "[x]"
		}
		if !o.enabled && i != optContainers {
			box = "[-]"
		}
		cursor := "  "
		if i == w.cursor {
			cursor = "> "
		}
		style := theme.Fg(theme.Mint)
		if !o.enabled && i != optContainers {
			style = theme.Fg(theme.Dim)
		} else if o.on && i != optContainers && i != optStart {
			style = theme.Fg(o.color).Bold(true)
		}
		text := truncate(cursor+box+" "+o.label+" - "+o.detail, inner)
		if i == w.cursor {
			style = style.Background(lipglossColor(theme.Surface))
		}
		out = append(out, style.Render(fit(text, inner)))
		if i == optCache {
			// Always shown, never truncated: clearing this affects other projects.
			for _, l := range wrapLines(theme.Fg(theme.Amber).Render("Clearing it slows the next build of all of them."), inner-6) {
				out = append(out, "      "+l)
			}
		}
	}
	return out
}

// stepRows returns the command list (which shrinks on a short screen) and the
// rows that must stay visible: what compose's dry run says will be removed, and
// the images that are being kept.
func (w *wizard) stepRows(inner int) (flex, tail []string) {
	plan, kept := w.plan()
	if w.refusal != "" {
		tail = append(tail, theme.Fg(theme.Red).Render(truncate(w.refusal, inner)), "")
	}
	for i, st := range plan.Steps {
		flex = append(flex, theme.Fg(theme.Dim).Render(truncate(fmt.Sprintf("%d. %s", i+1, st.Note), inner)))
		for _, l := range wrapParts(st.Parts(), inner-3, inner-3) {
			flex = append(flex, "   "+theme.Fg(theme.Mint).Render(l))
		}
	}
	tail = append(tail, w.removalPreview(inner)...)
	const maxKept = 3
	for i, k := range kept {
		if i == maxKept {
			tail = append(tail, theme.Fg(theme.Dim).Render(fmt.Sprintf("...and %d more kept", len(kept)-maxKept)))
			break
		}
		tail = append(tail, theme.Fg(theme.Dim).Render(truncate("Kept: "+k.Ref+" ("+k.Reason+")", inner)))
	}
	return flex, tail
}

// removalPreview shows what compose's own dry run says the removal will touch.
func (w *wizard) removalPreview(inner int) []string {
	p := w.info.Preview
	if w.wipe.Volumes {
		p = w.info.PreviewVolumes
	}
	var out []string
	if w.info.PreviewErr != "" {
		return []string{theme.Fg(theme.Amber).Render(truncate("Dry run: "+w.info.PreviewErr, inner))}
	}
	if len(p.Remove) > 0 {
		var names []string
		for _, it := range p.Remove {
			names = append(names, it.Kind+" "+it.Name)
		}
		out = append(out, theme.Fg(theme.Dim).Render(truncate("Removal dry run: "+strings.Join(names, ", "), inner)))
	}
	for _, it := range p.Kept {
		out = append(out, theme.Fg(theme.Dim).Render(truncate("Left alone: "+it.Kind+" "+it.Name+" ("+p.Reasons[it]+")", inner)))
	}
	return out
}

// confirmRows returns the list part (commands, kept images) and the part that
// must always stay visible (what is deleted, and the typed-name prompt).
func (w *wizard) confirmRows(inner int) (flex, tail []string) {
	plan, kept := w.plan()
	flex = append(flex, theme.Fg(theme.Mint).Render(fmt.Sprintf("This will run %d command(s):", len(plan.Steps))))
	for _, c := range plan.Commands() {
		flex = append(flex, "  "+theme.Fg(theme.Mint).Render(truncate(c, inner-2)))
	}
	for _, k := range kept {
		flex = append(flex, theme.Fg(theme.Dim).Render(truncate("Kept: "+k.Ref+" ("+k.Reason+")", inner)))
	}

	tail = append(tail, "")
	if !w.needsName() {
		tail = append(tail, theme.Fg(theme.Green).Render("Only containers and networks are removed. Volumes and images are kept."))
		return flex, tail
	}
	var gone []string
	if w.wipe.Volumes {
		gone = append(gone, "volumes (your data)")
	}
	if w.wipe.Images {
		gone = append(gone, "images")
	}
	if w.wipe.BuildCache {
		gone = append(gone, "the build cache for every project")
	}
	tail = append(tail, wrapLines(theme.Fg(theme.Red).Render("This permanently deletes: "+strings.Join(gone, ", ")+". It cannot be undone."), inner)...)
	tail = append(tail, "",
		theme.Fg(theme.Mint).Render(fmt.Sprintf("Type %q to confirm:", w.stack.Name)),
		theme.Fg(theme.Red).Bold(true).Render("> "+w.typed+"_"))
	if w.mismatch {
		tail = append(tail, theme.Fg(theme.Red).Render("That doesn't match the stack name. Nothing was changed."))
	}
	return flex, tail
}
