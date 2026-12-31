package main

import (
	"flag"
	"fmt"
	"strconv"
	"time"
)

// config holds the runtime settings for the server command. Each field can be
// set by its command line flag or by the matching environment variable; an
// explicit flag always wins over the environment.
type config struct {
	Addr            string
	WebDir          string
	TurnTimeout     time.Duration
	DisconnectGrace time.Duration
	Debug           bool
}

// Environment variables read as defaults, so the systemd unit can keep its
// settings in an EnvironmentFile instead of a long ExecStart line.
const (
	envAddr            = "KARAMBOL_ADDR"
	envWebDir          = "KARAMBOL_WEB_DIR"
	envTurnTimeout     = "KARAMBOL_TURN_TIMEOUT"
	envDisconnectGrace = "KARAMBOL_DISCONNECT_GRACE"
	envDebug           = "KARAMBOL_DEBUG"
)

// loadConfig builds the server config from environment defaults overlaid with
// the given command line arguments.
func loadConfig(args []string, getenv func(string) string) (config, error) {
	turnTimeout, err := envDuration(getenv, envTurnTimeout, 40*time.Second)
	if err != nil {
		return config{}, err
	}
	grace, err := envDuration(getenv, envDisconnectGrace, 60*time.Second)
	if err != nil {
		return config{}, err
	}
	debug, err := envBool(getenv, envDebug)
	if err != nil {
		return config{}, err
	}

	cfg := config{
		Addr:            envOr(getenv, envAddr, ":8080"),
		WebDir:          envOr(getenv, envWebDir, "client/dist"),
		TurnTimeout:     turnTimeout,
		DisconnectGrace: grace,
		Debug:           debug,
	}

	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.StringVar(&cfg.Addr, "addr", cfg.Addr, "HTTP listen address")
	fs.StringVar(&cfg.WebDir, "web", cfg.WebDir, "directory containing the built PixiJS client")
	fs.DurationVar(&cfg.TurnTimeout, "turn-timeout", cfg.TurnTimeout, "shot clock per turn")
	fs.DurationVar(&cfg.DisconnectGrace, "disconnect-grace", cfg.DisconnectGrace, "reconnect grace before an active match is forfeited")
	fs.BoolVar(&cfg.Debug, "debug", cfg.Debug, "enable debug logging")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if cfg.TurnTimeout <= 0 {
		return config{}, fmt.Errorf("turn timeout must be positive, got %s", cfg.TurnTimeout)
	}
	if cfg.DisconnectGrace <= 0 {
		return config{}, fmt.Errorf("disconnect grace must be positive, got %s", cfg.DisconnectGrace)
	}
	return cfg, nil
}

func envOr(getenv func(string) string, name, fallback string) string {
	if v := getenv(name); v != "" {
		return v
	}
	return fallback
}

func envDuration(getenv func(string) string, name string, fallback time.Duration) (time.Duration, error) {
	v := getenv(name)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return d, nil
}

func envBool(getenv func(string) string, name string) (bool, error) {
	v := getenv(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %w", name, err)
	}
	return b, nil
}
