package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	_ "time/tzdata"

	"github.com/urfave/cli/v3"

	pkgcli "github.com/JFAexe/pkg/cli"
	"github.com/JFAexe/pkg/env"
	"github.com/JFAexe/pkg/env/dotenv"
	"github.com/JFAexe/pkg/template"
	"github.com/JFAexe/pkg/template/funcs"
)

var (
	version = "custom"
	commit  = "unknown"
	date    = "unknown date"
)

const (
	defaultLeftDelim  = "[["
	defaultRightDelim = "]]"
)

const (
	flagInput        = "input"
	flagOutput       = "output"
	flagDelimLeft    = "delim-left"
	flagDelimRight   = "delim-right"
	flagWebSafe      = "web-safe"
	flagEnv          = "env"
	flagEnvFile      = "env-file"
	flagTemplateFile = "template-file"
)

var app = &cli.Command{
	Name:    "tem",
	Usage:   "tiny go template cli renderer",
	Version: fmt.Sprintf("%s (%s) built using %s at %s", version, commit, runtime.Version(), date),
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    flagInput,
			Aliases: []string{"i"},
			Sources: cli.EnvVars("TEM_INPUT_FILE"),
			Value:   "-",
			Usage:   "input file path\nreads from stdin if not specified or set to `-`",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringFlag{
			Name:    flagOutput,
			Aliases: []string{"o"},
			Sources: cli.EnvVars("TEM_OUTPUT_FILE"),
			Value:   "-",
			Usage:   "output file path\nwrites to stdout if not specified or set to `-`",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringFlag{
			Name:    flagDelimLeft,
			Aliases: []string{"l"},
			Sources: cli.EnvVars("TEM_DELIM_LEFT"),
			Value:   defaultLeftDelim,
			Usage:   "left template delimiter\nresets to default if set to an empty string",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringFlag{
			Name:    flagDelimRight,
			Aliases: []string{"r"},
			Sources: cli.EnvVars("TEM_DELIM_RIGHT"),
			Value:   defaultRightDelim,
			Usage:   "right template delimiter\nresets to default if set to an empty string",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.BoolFlag{
			Name:    flagWebSafe,
			Aliases: []string{"w"},
			Sources: cli.EnvVars("TEM_WEB_SAFE"),
			Usage:   "enables web-safe template rendering\ngenerated values are html-escaped",
		},
		&cli.StringMapFlag{
			Name:    flagEnv,
			Aliases: []string{"e"},
			Usage:   "list of values accessible as envs",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringSliceFlag{
			Name:    flagEnvFile,
			Aliases: []string{"f"},
			Usage:   "list of .env file paths\nglobs are not allowed",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringSliceFlag{
			Name:    flagTemplateFile,
			Aliases: []string{"t"},
			Usage:   "list of template definition file paths\nboth paths and globs are allowed",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
	},
	DisableSliceFlagSeparator: true,
	Metadata: map[string]any{
		"name": os.Args[0],
		"exec": runtime.GOOS != "windows",
		"notes": []string{
			"Does not provide access to shell, or http requests",
			"Writes raw template to output and error to stderr on failure",
			"Template definitions are parsed after root template",
			"Passed envs and read .envs take precedence over process environment",
			"Read .envs are parsed after flag envs",
			"Env values are expanded on lookup",
			"Supported substitutions: `:-`, `-`, `:=`, `=`, `:+`, `+`, `:?`, `?`",
			"Glob patterns support `**`, `{groups,...}` and `[classes]`",
		},
	},
	Action: run,
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	cli.RootCommandHelpTemplate = pkgcli.HelpTemplate
	cli.FlagStringer = pkgcli.FlagStringer

	if err := app.Run(ctx, os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}
}

func run(ctx context.Context, cmd *cli.Command) (err error) {
	var (
		args        = cmd.Args().Slice()
		inputPath   = cmd.String(flagInput)
		outputPath  = cmd.String(flagOutput)
		delimLeft   = cmd.String(flagDelimLeft)
		delimRight  = cmd.String(flagDelimRight)
		webSafe     = cmd.Bool(flagWebSafe)
		envs        = cmd.StringMap(flagEnv)
		envFiles    = cmd.StringSlice(flagEnvFile)
		definitions = cmd.StringSlice(flagTemplateFile)

		inputFile  = os.Stdin
		outputFile = os.Stdout
	)

	if inputPath = strings.TrimSpace(inputPath); inputPath != "" && inputPath != "-" {
		abs, err := filepath.Abs(inputPath)
		if err != nil {
			return fmt.Errorf("failed to get abs path for input file: %w", err)
		}

		if inputFile, err = os.Open(abs); err != nil {
			return fmt.Errorf("failed to open input file: %w", err)
		}
		defer inputFile.Close() //nolint:errcheck
	}

	if outputPath = strings.TrimSpace(outputPath); outputPath != "" && outputPath != "-" {
		if outputPath, err = filepath.Abs(outputPath); err != nil {
			return fmt.Errorf("failed to get abs path for output file: %w", err)
		}
	}

	rcx, cancel := context.WithCancel(ctx)
	defer cancel()

	raw, err := io.ReadAll(pkgcli.ContextReader(rcx, inputFile))
	if err != nil {
		return fmt.Errorf("failed to read root template: %w", err)
	}

	if envs, err = dotenv.ParseMap(envs); err != nil {
		return fmt.Errorf("failed to parse raw env values: %w", err)
	}

	for _, path := range envFiles {
		dotenv, err := readDotEnvFile(ctx, path)
		if err != nil {
			return err
		}

		maps.Copy(envs, dotenv)
	}

	if err := env.BatchSet(envs); err != nil {
		return fmt.Errorf("failed to update process environment: %w", err)
	}

	if delimLeft = strings.TrimSpace(delimLeft); delimLeft == "" {
		delimLeft = defaultLeftDelim
	}

	if delimRight = strings.TrimSpace(delimRight); delimRight == "" {
		delimRight = defaultRightDelim
	}

	var (
		tpl template.Executor
		buf bytes.Buffer

		name = fmt.Sprint("root_", strings.ToLower(rand.Text()))
	)

	if webSafe {
		tpl, err = initTemplate[template.HTMLRenderer](name, raw, definitions, delimLeft, delimRight)
	} else {
		tpl, err = initTemplate[template.TextRenderer](name, raw, definitions, delimLeft, delimRight)
	}

	if err != nil {
		return err
	}

	if outputPath != "" && outputPath != "-" {
		if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
			return fmt.Errorf("failed to create full path for output file: %w", err)
		}

		if outputFile, err = os.Create(outputPath); err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		defer outputFile.Close() //nolint:errcheck
	}

	if err := tpl.Execute(&buf, make(map[string]any)); err != nil {
		if _, e := outputFile.Write(raw); e != nil {
			err = errors.Join(err, fmt.Errorf("failed to write raw template to output: %w", e))
		}

		return fmt.Errorf("failed to execute template: %w", err)
	}

	if _, err = buf.WriteTo(outputFile); err != nil {
		return fmt.Errorf("failed to write rendered template to output: %w", err)
	}

	if idx := slices.Index(args, "--"); idx != -1 {
		if err := execute(args[idx+1:]); err != nil {
			return fmt.Errorf("failed to execute process: %w", err)
		}
	}

	return nil
}

func execute(args []string) error {
	if len(args) == 0 || runtime.GOOS == "windows" {
		return nil
	}

	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("failed to find %#q: %w", path, err)
	}

	if err = syscall.Exec(path, args, os.Environ()); err != nil {
		return fmt.Errorf("failed to exec %#q: %w", path, err)
	}

	return nil
}

func readDotEnvFile(ctx context.Context, path string) (env.Map, error) {
	if path := strings.TrimSpace(path); path == "" {
		return nil, nil
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to get abs path for env file: %w", err)
	}

	file, err := os.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("failed to open env file: %w", err)
	}
	defer file.Close() //nolint:errcheck

	rcx, cancel := context.WithCancel(ctx)
	defer cancel()

	var envs env.Map

	if err = dotenv.NewDecoder(pkgcli.ContextReader(rcx, file), dotenv.WithDecoderExpand(false)).Decode(&envs); err != nil {
		return nil, fmt.Errorf("failed to parse env file: %w", err)
	}

	return envs, nil
}

func initTemplate[T template.Renderer](name string, root []byte, definitions []string, left, right string) (*template.Template[T], error) {
	tpl := template.New[T](name)

	tpl.Delims(left, right)

	if _, err := tpl.Funcs(
		funcs.ExtensionFunctions(),
		funcs.UtilFunctions(),
		funcs.TemplateFunctions(tpl.Underlying()),
		funcs.FileFunctions(),
		funcs.TypeNamespace(),
		funcs.ConvertNamespace(),
		funcs.PredicateNamespace(),
		funcs.ListNamespace(),
		funcs.MapNamespace(),
		funcs.FilepathNamespace(),
		funcs.PathNamespace(),
		funcs.MathNamespace(),
		funcs.RandomNamespace(),
		funcs.RegexNamespace(),
		funcs.RuneNamespace(),
		funcs.StringNamespace(),
		funcs.TimeNamespace(),
		funcs.BytesizeNamespace(),
		funcs.URLNamespace(),
		funcs.IPNamespace(),
		funcs.UUIDNamespace(),
		funcs.HTMLNamespace(),
		funcs.HashNamespace(),
		funcs.Base32Namespace(),
		funcs.Base64Namespace(),
		funcs.HexNamespace(),
		funcs.JSONNamespace(),
		funcs.YAMLNamespace(),
		funcs.TOMLNamespace(),
		funcs.CSVNamespace(),
		funcs.DotenvNamespace(env.Process),
		funcs.EnvNamespace(env.Process),
		funcs.AgeNamespace(),
		funcs.ArmorNamespace(),
		funcs.MIMENamespace(),
	); err != nil {
		return nil, fmt.Errorf("failed to register template functions: %w", err)
	}

	if _, err := tpl.Parse(string(root)); err != nil {
		return nil, fmt.Errorf("failed to parse root template: %w", err)
	}

	if _, err := tpl.ParseOS(definitions...); err != nil && !errors.Is(err, template.ErrNoFiles) {
		return nil, fmt.Errorf("failed to parse template definitions: %w", err)
	}

	return tpl, nil
}
