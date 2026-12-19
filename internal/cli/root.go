package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/config"
	"github.com/Rakiir/devkit/internal/output"
)

// Global flag names.
const (
	flagJSON    = "json"
	flagVerbose = "verbose"
	flagQuiet   = "quiet"
	flagNoColor = "no-color"
	flagVersion = "version"
)

func (a *app) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   a.name,
		Short: "A cross-platform toolkit of everyday developer utilities",
		Long: fmt.Sprintf(`%s is a cross-platform toolkit of everyday developer utilities.

Results go to stdout and diagnostics to stderr, so commands compose in
pipelines. Use --json for machine-readable output.`, a.name),
		Example: a.examples(
			"data uuid",
			"data json response.json",
			"file hash go.sum",
			"code todo",
			"version --json",
			"completion bash",
		),
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error { return a.setup(cmd) },
		RunE: func(cmd *cobra.Command, _ []string) error {
			if v, _ := cmd.Flags().GetBool(flagVersion); v {
				return a.runVersion(cmd)
			}
			return cmd.Help()
		},
	}

	pf := root.PersistentFlags()
	pf.Bool(flagJSON, false, "produce machine-readable JSON output")
	pf.BoolP(flagVerbose, "v", false, "enable diagnostic output on stderr")
	pf.BoolP(flagQuiet, "q", false, "suppress nonessential output")
	pf.Bool(flagNoColor, false, "disable terminal colors")
	root.Flags().Bool(flagVersion, false, "print the version and exit")

	root.SetIn(a.env.Stdin)
	root.SetOut(a.env.Stdout)
	root.SetErr(a.env.Stderr)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return clierr.Usage("%s", err.Error())
	})

	root.AddCommand(
		a.versionCommand(),
		a.configCommand(),
		a.dataCommand(),
		a.fileCommand(),
		a.codeCommand(),
		a.gitCommand(),
		a.dockerCommand(),
		a.benchCommand(),
		a.netCommand(),
		a.envCommand(),
	)

	// Create Cobra's completion command now (instead of lazily) so that an
	// unknown shell is a usage error rather than help with exit code 0.
	root.InitDefaultCompletionCmd()
	if c, _, err := root.Find([]string{"completion"}); err == nil && c != root {
		c.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	}
	return root
}

// setup resolves settings and builds the printer before any command runs.
func (a *app) setup(cmd *cobra.Command) error {
	overrides, err := flagOverrides(cmd.Flags())
	if err != nil {
		return err
	}

	path, pathErr := config.DefaultPath(a.env.GOOS, a.env.Getenv)
	var loadErr error
	if pathErr == nil {
		a.configPath = path
		a.configFile, a.configFound, loadErr = config.Load(path)
	}

	// Resolve against an empty file first if the file is broken, so the
	// error is still reported with the user's output preferences.
	file := a.configFile
	if loadErr != nil {
		file = config.File{}
	}
	settings, resolveErr := config.Resolve(overrides, a.env.Getenv, file)
	if resolveErr != nil {
		settings, _ = config.Resolve(overrides, func(string) string { return "" }, config.File{})
	}
	a.settings = settings
	a.printer = output.New(output.Options{
		Stdout:    a.env.Stdout,
		Stderr:    a.env.Stderr,
		Environ:   a.env.Environ,
		Output:    settings.Output,
		Color:     settings.Color,
		Verbosity: settings.Verbosity,
	})

	switch {
	case loadErr != nil:
		return clierr.Config(loadErr, "cannot load config file %s", path)
	case resolveErr != nil:
		return clierr.Config(resolveErr, "invalid environment")
	}

	log := a.printer.Logger()
	if a.nameInvalid {
		a.printer.Warnf("ignoring invalid %s value; using %q", EnvCommandName, a.name)
	}
	if pathErr != nil {
		log.Debug("no config location", "reason", pathErr.Error())
	} else {
		log.Debug("config", "path", path, "found", a.configFound)
	}
	return a.applyCommandDefaults(cmd)
}

func flagOverrides(fs *pflag.FlagSet) (config.Overrides, error) {
	var o config.Overrides
	verbose, _ := fs.GetBool(flagVerbose)
	quiet, _ := fs.GetBool(flagQuiet)
	if verbose && quiet {
		return o, clierr.Usage("--%s and --%s cannot be used together", flagVerbose, flagQuiet)
	}
	if fs.Changed(flagJSON) {
		if v, _ := fs.GetBool(flagJSON); v {
			o.Output = config.OutputJSON
		} else {
			o.Output = config.OutputHuman
		}
	}
	if v, _ := fs.GetBool(flagNoColor); v {
		o.Color = config.ColorNever
	}
	switch {
	case verbose:
		o.Verbosity = config.VerbosityVerbose
	case quiet:
		o.Verbosity = config.VerbosityQuiet
	}
	return o, nil
}

// configKey returns the key under "commands:" in the config file for cmd,
// for example "data.uuid" for "devkit data uuid".
func configKey(cmd *cobra.Command) string {
	parts := strings.Fields(cmd.CommandPath())
	return strings.Join(parts[1:], ".")
}

// applyCommandDefaults sets flag values from the config file's "commands"
// section for flags the user did not give explicitly. Only the command's own
// flags can be set this way; global settings have top-level keys.
func (a *app) applyCommandDefaults(cmd *cobra.Command) error {
	key := configKey(cmd)
	defaults := a.configFile.Commands[key]
	if len(defaults) == 0 {
		return nil
	}
	local := cmd.LocalNonPersistentFlags()
	for name, raw := range defaults {
		f := local.Lookup(name)
		if f == nil {
			a.printer.Warnf("config: command %q has no flag %q", key, name)
			continue
		}
		if cmd.Flags().Changed(name) {
			continue
		}
		if _, ok := f.Annotations[annotationNoConfig]; ok {
			a.printer.Warnf("config: --%s of %q can only be given on the command line; ignoring it", name, key)
			continue
		}
		if err := f.Value.Set(configValue(raw)); err != nil {
			return clierr.Config(err, "config: invalid value for %s --%s", key, name)
		}
		a.printer.Logger().Debug("flag default from config", "command", key, "flag", name)
	}
	return nil
}

// annotationNoConfig marks flags that express explicit intent (such as
// --yes on a command that deletes files), which a config file must not set.
const annotationNoConfig = "devkit_no_config"

// noConfig marks flags that cannot be given defaults in the config file.
func noConfig(fs *pflag.FlagSet, names ...string) {
	for _, n := range names {
		_ = fs.SetAnnotation(n, annotationNoConfig, []string{"true"})
	}
}

func configValue(v any) string {
	if list, ok := v.([]any); ok {
		parts := make([]string, len(list))
		for i, item := range list {
			parts[i] = fmt.Sprint(item)
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v)
}

// groupCommand returns a namespace command that only holds subcommands. It
// prints help when called alone and rejects unknown subcommands as a usage
// error.
func groupCommand(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
}
