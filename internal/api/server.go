package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/combproject/comb/internal/api/handlers"
	"github.com/combproject/comb/internal/build"
	"github.com/combproject/comb/internal/cluster"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"go.uber.org/zap"
)

// Server is the Docker-compatible API server.
type Server struct {
	cfg     *config.Config
	rt      runtime.Runtime
	bus     *events.Bus
	log     *zap.Logger
	handler http.Handler
	h       *handlers.Handler
}

func NewServer(cfg *config.Config, rt runtime.Runtime, bus *events.Bus, log *zap.Logger) *Server {
	s := &Server{
		cfg: cfg,
		rt:  rt,
		bus: bus,
		log: log,
	}
	s.handler, s.h = newRouter(s)
	return s
}

// SetBuilder attaches the BuildKit worker after it's started.
func (s *Server) SetBuilder(b *build.Builder) {
	s.h.SetBuilder(b)
}

// SetCluster attaches the Hive cluster layer after it's started.
func (s *Server) SetCluster(c *cluster.Cluster) {
	s.h.SetCluster(c)
}

// Handler returns the HTTP handler (useful for testing).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe starts the Unix socket (and optional TCP) listener.
func (s *Server) ListenAndServe(ctx context.Context) error {
	socketPath := s.cfg.SocketPath
	if err := os.MkdirAll(filepath.Dir(socketPath), 0700); err != nil {
		return fmt.Errorf("create socket dir: %w", err)
	}
	os.Remove(socketPath)

	unixListener, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", socketPath, err)
	}
	if err := os.Chmod(socketPath, 0660); err != nil {
		return err
	}

	srv := &http.Server{Handler: s.handler}

	errCh := make(chan error, 2)
	go func() {
		s.log.Info("Docker API listening", zap.String("socket", socketPath))
		errCh <- srv.Serve(unixListener)
	}()

	if s.cfg.ListenAddr != "" {
		tcpListener, err := net.Listen("tcp", s.cfg.ListenAddr)
		if err != nil {
			return fmt.Errorf("listen on TCP %s: %w", s.cfg.ListenAddr, err)
		}
		go func() {
			s.log.Info("Docker API listening", zap.String("tcp", s.cfg.ListenAddr))
			errCh <- srv.Serve(tcpListener)
		}()
	}

	select {
	case <-ctx.Done():
		return srv.Shutdown(context.Background())
	case err := <-errCh:
		return err
	}
}
