// Package build embeds a BuildKit worker inside combd, sharing the containerd
// content store. This gives docker-build-compatible builds without a separate daemon.
package build

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	ctd "github.com/containerd/containerd/v2/client"
	"github.com/moby/buildkit/client"
	"github.com/moby/buildkit/control"
	"github.com/moby/buildkit/frontend"
	"github.com/moby/buildkit/frontend/dockerfile/builder"
	"github.com/moby/buildkit/frontend/gateway/forwarder"
	"github.com/moby/buildkit/session"
	"github.com/moby/buildkit/solver"
	"github.com/moby/buildkit/solver/bboltcachestorage"
	"github.com/moby/buildkit/util/db/boltutil"
	"github.com/moby/buildkit/util/network/netproviders"
	bkworker "github.com/moby/buildkit/worker"
	"github.com/moby/buildkit/worker/base"
	bkcontainerd "github.com/moby/buildkit/worker/containerd"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const buildkitSocket = "/run/comb/buildkit.sock"

// Builder wraps an embedded BuildKit worker + controller + client.
type Builder struct {
	client   *client.Client
	server   *grpc.Server
	listener net.Listener
	log      *zap.Logger
}

// New creates and starts the embedded BuildKit worker.
// dataDir is the base data directory (e.g. /var/lib/comb).
// containerdSocket is the path to the containerd socket.
// namespace is the containerd namespace shared with the runtime (e.g. "comb").
func New(ctx context.Context, dataDir, containerdSocket, namespace string, log *zap.Logger) (*Builder, error) {
	buildDir := filepath.Join(dataDir, "build")
	if err := os.MkdirAll(buildDir, 0700); err != nil {
		return nil, fmt.Errorf("create build dir: %w", err)
	}

	// ── 1. Containerd-backed worker ───────────────────────────────────
	workerOpt, err := bkcontainerd.NewWorkerOpt(bkcontainerd.WorkerOptions{
		Root:            buildDir,
		Address:         containerdSocket,
		SnapshotterName: "overlayfs",
		Namespace:       namespace,
		NetworkOpt:      netproviders.Opt{Mode: "host"},
	}, ctd.WithTimeout(30*time.Second))
	if err != nil {
		return nil, fmt.Errorf("buildkit worker opt: %w", err)
	}

	w, err := base.NewWorker(ctx, workerOpt)
	if err != nil {
		return nil, fmt.Errorf("buildkit base worker: %w", err)
	}

	wc := &bkworker.Controller{}
	if err := wc.Add(w); err != nil {
		return nil, fmt.Errorf("add worker: %w", err)
	}

	// ── 2. Controller ─────────────────────────────────────────────────
	sessionMgr, err := session.NewManager()
	if err != nil {
		return nil, fmt.Errorf("session manager: %w", err)
	}

	cacheStorage, err := bboltcachestorage.NewStore(filepath.Join(buildDir, "cache.db"))
	if err != nil {
		return nil, fmt.Errorf("cache storage: %w", err)
	}

	historyDB, err := boltutil.SafeOpen(filepath.Join(buildDir, "history.db"), 0600, nil)
	if err != nil {
		return nil, fmt.Errorf("history db: %w", err)
	}

	defaultWorker, err := wc.GetDefault()
	if err != nil {
		return nil, fmt.Errorf("get default worker: %w", err)
	}

	ctrl, err := control.NewController(control.Opt{
		SessionManager:   sessionMgr,
		WorkerController: wc,
		Frontends: map[string]frontend.Frontend{
			"dockerfile.v0": forwarder.NewGatewayForwarder(wc.Infos(), builder.Build),
		},
		CacheManager: solver.NewCacheManager(ctx, "local", cacheStorage,
			bkworker.NewCacheResultStorage(wc)),
		HistoryDB:      historyDB,
		CacheStore:     cacheStorage,
		LeaseManager:   defaultWorker.LeaseManager(),
		ContentStore:   defaultWorker.ContentStore(),
		GarbageCollect: defaultWorker.GarbageCollect,
		GracefulStop:   ctx.Done(),
	})
	if err != nil {
		return nil, fmt.Errorf("buildkit controller: %w", err)
	}

	// ── 3. gRPC server ────────────────────────────────────────────────
	os.MkdirAll(filepath.Dir(buildkitSocket), 0700)
	os.Remove(buildkitSocket)

	ln, err := net.Listen("unix", buildkitSocket)
	if err != nil {
		return nil, fmt.Errorf("buildkit socket: %w", err)
	}

	srv := grpc.NewServer()
	ctrl.Register(srv)
	go srv.Serve(ln)

	// ── 4. Client ─────────────────────────────────────────────────────
	bkClient, err := client.New(ctx, "unix://"+buildkitSocket,
		client.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
	)
	if err != nil {
		srv.Stop()
		ln.Close()
		return nil, fmt.Errorf("buildkit client: %w", err)
	}

	log.Info("BuildKit worker ready", zap.String("socket", buildkitSocket))
	return &Builder{
		client:   bkClient,
		server:   srv,
		listener: ln,
		log:      log,
	}, nil
}

// Client returns the underlying BuildKit client.
func (b *Builder) Client() *client.Client { return b.client }

// PruneResult is the outcome of a build cache prune.
type PruneResult struct {
	CachesDeleted  []string
	SpaceReclaimed int64
}

// Prune deletes build cache records and reports the freed space (docker
// builder prune / POST /build/prune). When all is false only unused
// (reclaimable) cache is removed; keepDuration and reservedSpace, when > 0,
// constrain what is kept.
func (b *Builder) Prune(ctx context.Context, all bool, keepDuration time.Duration, reservedSpace int64) (*PruneResult, error) {
	ch := make(chan client.UsageInfo)
	res := &PruneResult{CachesDeleted: []string{}}
	done := make(chan struct{})
	go func() {
		for u := range ch {
			res.CachesDeleted = append(res.CachesDeleted, u.ID)
			res.SpaceReclaimed += u.Size
		}
		close(done)
	}()

	var opts []client.PruneOption
	if all {
		opts = append(opts, client.PruneAll)
	}
	if keepDuration > 0 || reservedSpace > 0 {
		opts = append(opts, client.WithKeepOpt(keepDuration, reservedSpace, 0, 0))
	}
	err := b.client.Prune(ctx, ch, opts...)
	close(ch)
	<-done
	return res, err
}

// Close shuts down the embedded worker gracefully.
func (b *Builder) Close() error {
	b.client.Close()
	b.server.GracefulStop()
	return b.listener.Close()
}
