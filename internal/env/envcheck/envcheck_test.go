package envcheck

import (
	"reflect"
	"testing"

	"github.com/Rakiir/devkit/internal/dotenv"
)

func TestCheck(t *testing.T) {
	env := NewLookup([]string{"A=1", "B=", "path=/bin", "=C:=C:\\"}, false)
	file := LookupFromEntries([]dotenv.Entry{{Key: "B", Value: "x"}, {Key: "C", Value: ""}, {Key: "D", Value: "y"}}, false)
	reqs := []Requirement{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}, {Name: "E", Optional: true}, {Name: "PATH"}}
	got := Check(reqs, []Source{{FromEnvironment, env}, {".env", file}})
	status := func(i int) (string, string) {
		from := ""
		if got[i].From != nil {
			from = *got[i].From
		}
		return got[i].Status, from
	}
	want := [][2]string{{"set", "environment"}, {"set", ".env"}, {"empty", ".env"}, {"set", ".env"}, {"missing", ""}, {"missing", ""}}
	for i, w := range want {
		if s, f := status(i); s != w[0] || f != w[1] {
			t.Errorf("%s: got %s/%s, want %s/%s", reqs[i].Name, s, f, w[0], w[1])
		}
	}
	if !got[4].Optional {
		t.Error("optional flag lost")
	}

	// Case-insensitive names, as on Windows.
	env = NewLookup([]string{"Path=C:\\bin"}, true)
	got = Check([]Requirement{{Name: "PATH"}}, []Source{{FromEnvironment, env}})
	if got[0].Status != StatusSet {
		t.Errorf("insensitive: %+v", got[0])
	}
}

func TestRequirements(t *testing.T) {
	got := Requirements([]dotenv.Entry{
		{Key: "A"}, {Key: "B", Comment: "Optional: used for metrics"}, {Key: "C", Comment: "required"}, {Key: "A", Comment: "optional"},
	})
	want := []Requirement{{Name: "A", Optional: true}, {Name: "B", Optional: true}, {Name: "C"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
