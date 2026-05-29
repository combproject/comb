package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

type Config struct {
	DataDir          string `mapstructure:"data_dir"`
	SocketPath       string `mapstructure:"socket_path"`
	ListenAddr       string `mapstructure:"listen_addr"`
	ContainerdSocket string `mapstructure:"containerd_socket"`
	LogLevel         string `mapstructure:"log_level"`

	Cluster ClusterConfig `mapstructure:"cluster"`
}

type ClusterConfig struct {
	Enabled       bool     `mapstructure:"enabled"`
	NodeID        string   `mapstructure:"node_id"`
	BindAddr      string   `mapstructure:"bind_addr"`
	BindPort      int      `mapstructure:"bind_port"`
	AdvertiseAddr string   `mapstructure:"advertise_addr"`
	APIAddr       string   `mapstructure:"api_addr"` // address other nodes use to reach this node's HTTP API
	Seeds         []string `mapstructure:"seeds"`
	DataDir       string   `mapstructure:"data_dir"`
}

func Load(cfgFile string) (*Config, error) {
	v := viper.New()

	v.SetDefault("data_dir", "/var/lib/comb")
	v.SetDefault("socket_path", "/run/comb/combd.sock")
	v.SetDefault("listen_addr", "")
	v.SetDefault("containerd_socket", "/run/containerd/containerd.sock")
	v.SetDefault("log_level", "info")
	v.SetDefault("cluster.enabled", false)
	v.SetDefault("cluster.bind_port", 7946)

	v.SetEnvPrefix("COMB")
	v.AutomaticEnv()

	if cfgFile != "" {
		v.SetConfigFile(cfgFile)
	} else {
		v.SetConfigName("combd")
		v.SetConfigType("toml")
		v.AddConfigPath("/etc/comb")
		v.AddConfigPath("$HOME/.comb")
		v.AddConfigPath(".")
	}

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	if cfg.Cluster.DataDir == "" {
		cfg.Cluster.DataDir = filepath.Join(cfg.DataDir, "cluster")
	}
	if cfg.Cluster.NodeID == "" {
		cfg.Cluster.NodeID = generateNodeID()
	}

	return &cfg, nil
}

func generateNodeID() string {
	b := make([]byte, 8)
	rand.Read(b) //nolint:errcheck
	return "comb-" + hex.EncodeToString(b)
}

func (c *Config) EnsureDirs() error {
	dirs := []string{
		c.DataDir,
		filepath.Join(c.DataDir, "volumes"),
		filepath.Join(c.DataDir, "images"),
		filepath.Dir(c.SocketPath),
	}
	if c.Cluster.Enabled {
		dirs = append(dirs, c.Cluster.DataDir)
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0700); err != nil {
			return err
		}
	}
	return nil
}
