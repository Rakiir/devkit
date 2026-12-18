package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/buildinfo"
	"github.com/Rakiir/devkit/internal/output"
)

// versionResult is the JSON shape of the version command.
type versionResult struct {
	Name       string `json:"name"`
	Executable string `json:"executable"`
	buildinfo.Info
}

func (a *app) versionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Long: `Print version information.

With --quiet only the version number is printed. With --verbose the commit,
build date, Go version, platform and executable name are included.`,
		Example: a.examples("version", "version --json", "--version"),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runVersion(cmd)
		},
	}
}

func (a *app) runVersion(_ *cobra.Command) error {
	res := versionResult{Name: a.name, Executable: a.env.Executable, Info: buildinfo.Get()}
	p := a.printer
	return p.Result(res, func(w io.Writer) error {
		switch {
		case p.Quiet():
			_, err := fmt.Fprintln(w, res.Version)
			return err
		case p.Verbose():
			return p.KeyValues(w, []output.KV{
				{Key: "name", Value: res.Name},
				{Key: "executable", Value: res.Executable},
				{Key: "version", Value: res.Version},
				{Key: "commit", Value: res.Commit},
				{Key: "date", Value: res.Date},
				{Key: "go", Value: res.GoVersion},
				{Key: "platform", Value: res.Platform},
			})
		default:
			_, err := fmt.Fprintf(w, "%s %s\n", res.Name, res.Version)
			return err
		}
	})
}
