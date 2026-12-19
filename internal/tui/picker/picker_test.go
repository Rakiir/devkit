package picker

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		case "ctrl+a":
			msg = tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
		default:
			for _, r := range k {
				m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			continue
		}
		m.Update(msg)
	}
}

var items = []Item{{Label: "api-1", Detail: "running"}, {Label: "web-1"}, {Label: "worker-1"}, {Label: "web-2"}}

func TestSingle(t *testing.T) {
	m := New(items, Options{Title: "Container"})
	press(m, "down", "down", "enter")
	if got, err := m.Result(); err != nil || !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("got %v %v", got, err)
	}

	m = New(items, Options{})
	press(m, "web", "down", "enter")
	if got, _ := m.Result(); !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("filtered: %v", got)
	}

	m = New(items, Options{})
	press(m, "zzz")
	if v := m.View().Content; !strings.Contains(v, "no matches") {
		t.Errorf("view: %q", v)
	}
	press(m, "enter") // nothing to choose: ignored
	press(m, "backspace", "backspace", "backspace", "esc")
	if _, err := m.Result(); !errors.Is(err, ErrCanceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestMulti(t *testing.T) {
	m := New(items, Options{Multi: true, Selected: []int{0}})
	press(m, "down", "space", "down", "space", "space", "enter")
	if got, _ := m.Result(); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Errorf("got %v", got)
	}
	m = New(items, Options{Multi: true})
	press(m, "web", "ctrl+a", "enter")
	if got, _ := m.Result(); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Errorf("ctrl+a: %v", got)
	}
	if v := m.View().Content; v != "" {
		t.Errorf("view after done: %q", v)
	}
}

func TestScroll(t *testing.T) {
	m := New(items, Options{Height: 2})
	press(m, "down", "down", "down")
	if m.offset != 2 || !strings.Contains(m.View().Content, "web-2") || strings.Contains(m.View().Content, "api-1") {
		t.Errorf("offset %d view %q", m.offset, m.View().Content)
	}
	press(m, "up", "up", "up")
	if m.offset != 0 {
		t.Errorf("offset %d", m.offset)
	}
}
