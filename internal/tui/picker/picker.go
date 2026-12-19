// Package picker is an interactive, filterable list for choosing one or
// several items in a terminal. Commands use it only when both stdin and the
// terminal output are interactive; they never prompt in a pipeline.
package picker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ErrCanceled is returned when the user quits without choosing.
var ErrCanceled = errors.New("canceled")

// Item is one choice.
type Item struct {
	Label  string // matched by the filter
	Detail string // shown dimmed after the label
}

// Options configure a picker.
type Options struct {
	Title    string
	Multi    bool  // choose several with space, confirm with enter
	Selected []int // initially selected items (Multi only)
	Height   int   // rows of items shown; 10 when zero
}

// Run shows the picker on out, reading keys from in, and returns the
// indexes of the chosen items in their original order.
func Run(ctx context.Context, in io.Reader, out io.Writer, environ []string, items []Item, opts Options) ([]int, error) {
	if len(items) == 0 {
		return nil, errors.New("nothing to choose from")
	}
	m := New(items, opts)
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithEnvironment(environ))
	final, err := p.Run()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return final.(*Model).Result()
}

// Model is the picker's Bubble Tea model. It is exported for tests.
type Model struct {
	items    []Item
	opts     Options
	filter   string
	visible  []int // indexes into items that match the filter
	cursor   int   // position in visible
	offset   int   // first visible row shown
	selected map[int]bool
	done     bool
	canceled bool
}

// New returns a model for items.
func New(items []Item, opts Options) *Model {
	if opts.Height <= 0 {
		opts.Height = 10
	}
	m := &Model{items: items, opts: opts, selected: map[int]bool{}}
	for _, i := range opts.Selected {
		if i >= 0 && i < len(items) {
			m.selected[i] = true
		}
	}
	m.refilter()
	return m
}

func (m *Model) refilter() {
	m.visible = m.visible[:0]
	f := strings.ToLower(m.filter)
	for i, it := range m.items {
		if f == "" || strings.Contains(strings.ToLower(it.Label), f) {
			m.visible = append(m.visible, i)
		}
	}
	m.cursor = min(m.cursor, max(len(m.visible)-1, 0))
	m.scroll()
}

func (m *Model) scroll() {
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+m.opts.Height {
		m.offset = m.cursor - m.opts.Height + 1
	}
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc":
		m.canceled = true
		return m, tea.Quit
	case "enter":
		if len(m.visible) == 0 && (!m.opts.Multi || len(m.selected) == 0) {
			return m, nil
		}
		m.done = true
		return m, tea.Quit
	case "up", "ctrl+p", "shift+tab":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "ctrl+n", "tab":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
		}
	case "space":
		if m.opts.Multi {
			m.toggle()
			return m, nil
		}
		m.appendFilter(" ")
	case "ctrl+a":
		if m.opts.Multi {
			all := true
			for _, i := range m.visible {
				all = all && m.selected[i]
			}
			for _, i := range m.visible {
				m.selected[i] = !all
			}
		}
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
			m.refilter()
		}
	default:
		if key.Text != "" {
			m.appendFilter(key.Text)
		}
	}
	m.scroll()
	return m, nil
}

func (m *Model) appendFilter(s string) {
	m.filter += s
	m.refilter()
}

func (m *Model) toggle() {
	if len(m.visible) == 0 {
		return
	}
	i := m.visible[m.cursor]
	m.selected[i] = !m.selected[i]
}

var (
	dim    = lipgloss.NewStyle().Faint(true)
	active = lipgloss.NewStyle().Bold(true)
)

// View implements tea.Model.
func (m *Model) View() tea.View {
	if m.done || m.canceled {
		return tea.NewView("")
	}
	var b strings.Builder
	title := m.opts.Title
	if title == "" {
		title = "Choose"
	}
	fmt.Fprintf(&b, "%s  %s\n", active.Render(title), dim.Render("filter: ")+m.filter)
	end := min(m.offset+m.opts.Height, len(m.visible))
	for row := m.offset; row < end; row++ {
		i := m.visible[row]
		pointer := "  "
		if row == m.cursor {
			pointer = "> "
		}
		box := ""
		if m.opts.Multi {
			box = "[ ] "
			if m.selected[i] {
				box = "[x] "
			}
		}
		label := m.items[i].Label
		if row == m.cursor {
			label = active.Render(label)
		}
		line := pointer + box + label
		if d := m.items[i].Detail; d != "" {
			line += "  " + dim.Render(d)
		}
		b.WriteString(line + "\n")
	}
	if len(m.visible) == 0 {
		b.WriteString(dim.Render("  no matches") + "\n")
	}
	help := "type to filter, up/down to move, enter to choose, esc to cancel"
	if m.opts.Multi {
		help = fmt.Sprintf("%d selected; space to toggle, ctrl+a for all, enter to confirm, esc to cancel", len(m.chosen()))
	}
	b.WriteString(dim.Render(help))
	return tea.NewView(b.String())
}

func (m *Model) chosen() []int {
	var out []int
	for i := range m.items {
		if m.selected[i] {
			out = append(out, i)
		}
	}
	return out
}

// Result returns the chosen indexes, or ErrCanceled.
func (m *Model) Result() ([]int, error) {
	switch {
	case m.canceled || !m.done:
		return nil, ErrCanceled
	case m.opts.Multi:
		return m.chosen(), nil
	}
	return []int{m.visible[m.cursor]}, nil
}
