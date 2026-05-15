package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/mymmrac/sqrl/pkg/module/version"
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
	v.SetDefault("logger.level", "debug")

	styles := log.DefaultStyles()
	for level, style := range styles.Levels {
		styles.Levels[level] = style.UnsetMaxWidth()
	}
	log.SetStyles(styles)
	log.SetTimeFormat(time.TimeOnly)

	lvl, err := log.ParseLevel(v.GetString("logger.level"))
	if err != nil {
		lvl = log.DebugLevel
		log.Error("Failed to parse log level, defaulting to DEBUG level", "error", err)
	}
	log.SetLevel(lvl)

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

			if err = run(runCtx, v); err != nil {
				return fmt.Errorf("run: %w", err)
			}

			return nil
		},
	}

	if err = rootCmd.ExecuteContext(ctx); err != nil {
		os.Exit(1) //nolint:gocritic //revive:disable:deep-exit
	}
}

func run(ctx context.Context, v *viper.Viper) error {
	log.Info("Running...")
	return nil
}
