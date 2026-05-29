package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/combproject/comb/internal/api"
	"github.com/combproject/comb/internal/build"
	"github.com/combproject/comb/internal/cluster"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"github.com/combproject/comb/pkg/version"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	var (
		cfgFile  string
		logLevel string
	)

	root := &cobra.Command{
		Use:   "combd",
		Short: "Comb container daemon — Docker-compatible with Hive clustering",
	}

	serve := &cobra.Command{
		Use:   "serve",
		Short: "Start the Comb daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemon(cfgFile, logLevel)
		},
	}
	serve.Flags().StringVar(&cfgFile, "config", "", "config file (default: /etc/comb/combd.toml)")
	serve.Flags().StringVar(&logLevel, "log-level", "info", "log level (debug, info, warn, error)")

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("combd version %s (API %s)\n", version.Version, version.APIVersion)
		},
	}

	root.AddCommand(serve, versionCmd)
	// Make serve the default command when no subcommand is given.
	root.RunE = serve.RunE
	return root
}

func runDaemon(cfgFile, logLevel string) error {
	log, err := buildLogger(logLevel)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer log.Sync()

	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		return fmt.Errorf("init dirs: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	rt, err := runtime.NewContainerdRuntime(ctx, cfg.ContainerdSocket, cfg.DataDir, log)
	if err != nil {
		return fmt.Errorf("init runtime: %w", err)
	}
	defer rt.Close()

	bus := events.NewBus()
	// Let the runtime publish supervisor die/start events (feature 007).
	rt.SetEventBus(bus)
	srv := api.NewServer(cfg, rt, bus, log)

	// Start the embedded BuildKit worker (non-fatal — build support is optional).
	builder, err := build.New(ctx, cfg.DataDir, cfg.ContainerdSocket, "comb", log)
	if err != nil {
		log.Warn("BuildKit worker failed to start — docker build will be unavailable", zap.Error(err))
	} else {
		defer builder.Close()
		srv.SetBuilder(builder)
	}

	// Start the Hive cluster layer (non-fatal — cluster is optional).
	if cfg.Cluster.Enabled {
		cl, err := cluster.New(ctx, cfg.Cluster.NodeID, cfg.Cluster.APIAddr, cfg.Cluster, log)
		if err != nil {
			log.Warn("cluster layer failed to start", zap.Error(err))
		} else {
			defer cl.Shutdown()
			srv.SetCluster(cl)
			if len(cfg.Cluster.Seeds) > 0 {
				if err := cl.Join(cfg.Cluster.Seeds); err != nil {
					log.Warn("cluster join failed", zap.Error(err))
				}
			}
			cl.StartReconciler(ctx, rt)
		}
	}

	log.Info("combd starting", zap.String("version", version.Version))
	return srv.ListenAndServe(ctx)
}

func buildLogger(level string) (*zap.Logger, error) {
	var lvl zapcore.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = zapcore.InfoLevel
	}
	cfg := zap.NewProductionConfig()
	cfg.Level = zap.NewAtomicLevelAt(lvl)
	cfg.EncoderConfig.TimeKey = "time"
	cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	return cfg.Build()
}
