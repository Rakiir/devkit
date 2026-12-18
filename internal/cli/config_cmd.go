package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/output"
)

func (a *app) configCommand() *cobra.Command {
	cmd := groupCommand("config", "Inspect configuration")
	cmd.Long = fmt.Sprintf(`Inspect configuration.

Settings are resolved in this order, highest precedence first:
  1. command-line flags
  2. environment variables (DEVKIT_OUTPUT, DEVKIT_COLOR, NO_COLOR, DEVKIT_VERBOSITY)
  3. the configuration file
  4. built-in defaults

The configuration file is optional. Set DEVKIT_CONFIG to use another path.
Run '%s config path' to see where it is read from.`, a.name)
	cmd.Example = a.examples("config path", "config show", "config show --json")
	cmd.AddCommand(a.configPathCommand(), a.configShowCommand())
	return cmd
}

type configPathResult struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

func (a *app) configPathCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "path",
		Short:   "Print the configuration file location",
		Example: a.examples("config path"),
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res := configPathResult{Path: a.configPath, Exists: a.configFound}
			return a.printer.Result(res, func(w io.Writer) error {
				_, err := fmt.Fprintln(w, res.Path)
				if err == nil && !res.Exists {
					a.printer.Infof("(file does not exist; built-in defaults are used)")
				}
				return err
			})
		},
	}
}

type configShowResult struct {
	ConfigPath   string            `json:"config_path"`
	ConfigExists bool              `json:"config_exists"`
	Output       string            `json:"output"`
	Color        string            `json:"color"`
	Verbosity    string            `json:"verbosity"`
	Sources      map[string]string `json:"sources"`
	Commands     map[string]any    `json:"commands"`
}

func (a *app) configShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show the effective settings and where each came from",
		Long: `Show the effective settings and where each came from.

The source of each setting is one of: flag, env, file or default.`,
		Example: a.examples("config show", "config show --json"),
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			s := a.settings
			res := configShowResult{
				ConfigPath:   a.configPath,
				ConfigExists: a.configFound,
				Output:       s.Output,
				Color:        s.Color,
				Verbosity:    s.Verbosity,
				Sources:      s.Sources,
				Commands:     map[string]any{},
			}
			for k, v := range a.configFile.Commands {
				res.Commands[k] = v
			}
			return a.printer.Result(res, func(w io.Writer) error {
				return a.printer.KeyValues(w, []output.KV{
					{Key: "config", Value: describePath(res.ConfigPath, res.ConfigExists)},
					{Key: "output", Value: fmt.Sprintf("%s (%s)", s.Output, s.Sources["output"])},
					{Key: "color", Value: fmt.Sprintf("%s (%s)", s.Color, s.Sources["color"])},
					{Key: "verbosity", Value: fmt.Sprintf("%s (%s)", s.Verbosity, s.Sources["verbosity"])},
					{Key: "command defaults", Value: fmt.Sprintf("%d command(s)", len(res.Commands))},
				})
			})
		},
	}
}

func describePath(path string, exists bool) string {
	switch {
	case path == "":
		return "(no location available)"
	case !exists:
		return path + " (not found)"
	default:
		return path
	}
}
