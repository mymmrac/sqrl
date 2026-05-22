package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/template"
	"time"

	"github.com/Masterminds/sprig/v3"
	"github.com/charmbracelet/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"

	"github.com/mymmrac/sqrl/pkg/version"
)

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-signals:
			cancel() // Graceful shutdown
		}

		<-signals  // Force shutdown
		os.Exit(2) //revive:disable:deep-exit
	}()

	v := viper.New()
	v.AutomaticEnv()
	v.SetEnvPrefix("SQRL")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))

	styles := log.DefaultStyles()
	for level, style := range styles.Levels {
		styles.Levels[level] = style.UnsetMaxWidth()
	}
	log.SetStyles(styles)
	log.SetLevel(log.WarnLevel)
	log.SetTimeFormat(time.TimeOnly)

	rootCmd := &cobra.Command{
		Use: "sqrl",
		Version: fmt.Sprintf("%s (%s %s), built at %s",
			version.Version(), version.Revision(), version.Modified(), version.BuildTime(),
		),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runCtx := cmd.Context()

			if len(args) == 0 {
				return cmd.Usage()
			}

			switch {
			case v.GetBool("debug"):
				log.SetLevel(log.DebugLevel)
			case v.GetBool("verbose"):
				log.SetLevel(log.InfoLevel)
			default:
				// No change
			}

			if err := run(runCtx, v, args); err != nil {
				return err
			}

			return nil
		},
	}

	rootCmd.Flags().BoolP("debug", "g", false, "enable debug mode")
	rootCmd.Flags().BoolP("verbose", "V", false, "enable verbose logging")
	rootCmd.Flags().BoolP("dry-run", "d", false, "enable dry-run mode")

	if err := v.BindPFlags(rootCmd.Flags()); err != nil {
		log.Fatal("Bind flags", "error", err)
	}

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		if exitErr, ok := errors.AsType[interp.ExitStatus](err); ok {
			os.Exit(int(exitErr)) //revive:disable:deep-exit
		}
		os.Exit(1) //revive:disable:deep-exit
	}
}

func run(ctx context.Context, v *viper.Viper, args []string) error {
	if len(args) < 0 {
		return errors.New("no files provided")
	}
	if len(args) > 1 {
		return fmt.Errorf("too many arguments (expected one file path, but got %d args)", len(args))
	}

	start := time.Now()
	filePath := args[0]
	log.Infof("Running %s", filePath)

	fileData, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	tmpl, err := template.New("").
		Funcs(sprig.FuncMap()).
		Funcs(funcMap(ctx)).
		Parse(string(fileData))
	if err != nil {
		return fmt.Errorf("parse template file: %w", err)
	}

	buf := bytes.NewBuffer(nil)
	if err = tmpl.Execute(buf, nil); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	if v.GetBool("dry-run") {
		_, _ = fmt.Println(buf.String())
		return nil
	}

	parser := syntax.NewParser()
	parsedFile, err := parser.Parse(buf, filepath.Base(filePath))
	if err != nil {
		return fmt.Errorf("parse shell file: %w", err)
	}

	runner, err := interp.New(
		interp.Interactive(true),
		interp.StdIO(os.Stdin, os.Stdout, os.Stderr),
	)
	if err != nil {
		return fmt.Errorf("create runner: %w", err)
	}

	if err = runner.Run(ctx, parsedFile); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	log.Infof("Done in %s", time.Since(start))
	return nil
}

func funcMap(ctx context.Context) template.FuncMap {
	return map[string]any{
		"sh": func(args ...string) (string, error) {
			parser := syntax.NewParser()

			buf := bytes.NewBuffer(nil)
			runner, err := interp.New(
				interp.StdIO(nil, buf, nil),
			)
			if err != nil {
				return "", fmt.Errorf("create template runner: %w", err)
			}

			script, err := parser.Parse(strings.NewReader(strings.Join(args, " ")), "")
			if err != nil {
				return "", fmt.Errorf("parse: %w", err)
			}

			if err = runner.Run(ctx, script); err != nil {
				return "", fmt.Errorf("run: %w", err)
			}

			return buf.String(), nil
		},
	}
}
