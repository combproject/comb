package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/combproject/comb/internal/api/handlers"
	"github.com/combproject/comb/internal/api/middleware"
)

func newRouter(s *Server) (http.Handler, *handlers.Handler) {
	h := handlers.New(s.cfg, s.rt, s.bus, s.log)

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(middleware.StripVersionPrefix) // handles /v1.41/... → /...
	r.Use(middleware.APIVersion)
	r.Use(middleware.Logging(s.log))

	// Ping / version / info
	r.Get("/_ping", h.Ping)
	r.Head("/_ping", h.Ping)
	r.Get("/version", h.Version)
	r.Get("/info", h.Info)
	r.Get("/system/df", h.SystemDF)

	// Events (SSE)
	r.Get("/events", h.Events)

	// ── Containers ───────────────────────────────────────────────────
	r.Route("/containers", func(r chi.Router) {
		r.Get("/json", h.ListContainers)
		r.Post("/create", h.CreateContainer)
		r.Post("/prune", h.PruneContainers)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/json", h.InspectContainer)
			r.Get("/top", h.TopContainer)
			r.Get("/logs", h.ContainerLogs)
			r.Get("/changes", h.ContainerChanges)
			r.Get("/export", h.ExportContainer)
			r.Get("/stats", h.ContainerStats)
			r.Post("/resize", h.ResizeContainerTTY)
			r.Post("/start", h.StartContainer)
			r.Post("/stop", h.StopContainer)
			r.Post("/restart", h.RestartContainer)
			r.Post("/kill", h.KillContainer)
			r.Post("/update", h.UpdateContainer)
			r.Post("/rename", h.RenameContainer)
			r.Post("/pause", h.PauseContainer)
			r.Post("/unpause", h.UnpauseContainer)
			r.Post("/attach", h.AttachContainer)
			r.Get("/attach/ws", h.AttachContainerWS)
			r.Post("/wait", h.WaitContainer)
			r.Delete("/", h.RemoveContainer)
			r.Get("/archive", h.GetContainerArchive)
			r.Put("/archive", h.ExtractToContainer)
			r.Head("/archive", h.HeadContainerArchive)

			// Exec
			r.Post("/exec", h.CreateExec)
		})
	})

	// ── Exec ──────────────────────────────────────────────────────────
	r.Route("/exec/{id}", func(r chi.Router) {
		r.Post("/start", h.StartExec)
		r.Post("/resize", h.ResizeExec)
		r.Get("/json", h.InspectExec)
	})

	// ── Images ───────────────────────────────────────────────────────
	r.Route("/images", func(r chi.Router) {
		r.Get("/json", h.ListImages)
		r.Post("/create", h.CreateImage)
		r.Post("/load", h.LoadImage)
		r.Get("/search", h.SearchImages)
		r.Post("/prune", h.PruneImages)
		r.Get("/get", h.SaveImages)

		r.Route("/{name}", func(r chi.Router) {
			r.Get("/json", h.InspectImage)
			r.Get("/history", h.ImageHistory)
			r.Post("/push", h.PushImage)
			r.Post("/tag", h.TagImage)
			r.Delete("/", h.RemoveImage)
			r.Get("/get", h.SaveImage)
		})
	})

	// Commit
	r.Post("/commit", h.CommitContainer)

	// ── Networks ─────────────────────────────────────────────────────
	r.Route("/networks", func(r chi.Router) {
		r.Get("/", h.ListNetworks)
		r.Post("/create", h.CreateNetwork)
		r.Post("/prune", h.PruneNetworks)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", h.InspectNetwork)
			r.Delete("/", h.RemoveNetwork)
			r.Post("/connect", h.ConnectNetwork)
			r.Post("/disconnect", h.DisconnectNetwork)
		})
	})

	// ── Volumes ──────────────────────────────────────────────────────
	r.Route("/volumes", func(r chi.Router) {
		r.Get("/", h.ListVolumes)
		r.Post("/create", h.CreateVolume)
		r.Post("/prune", h.PruneVolumes)

		r.Route("/{name}", func(r chi.Router) {
			r.Get("/", h.InspectVolume)
			r.Delete("/", h.RemoveVolume)
		})
	})

	// ── Swarm / Services / Tasks (Phase 3) ───────────────────────────
	r.Get("/swarm", h.SwarmInspect)
	r.Post("/swarm/init", h.SwarmInit)
	r.Post("/swarm/join", h.SwarmJoin)
	r.Post("/swarm/leave", h.SwarmLeave)
	r.Get("/nodes", h.ListNodes)
	r.Get("/nodes/{id}", h.InspectNode)
	r.Post("/nodes/{id}/update", h.UpdateNode)
	r.Delete("/nodes/{id}", h.DeleteNode)
	r.Get("/services", h.ListServices)
	r.Post("/services/create", h.CreateService)
	r.Get("/services/{id}", h.InspectService)
	r.Post("/services/{id}/update", h.UpdateService)
	r.Delete("/services/{id}", h.DeleteService)
	r.Get("/services/{id}/logs", h.ServiceLogs)
	r.Get("/tasks", h.ListTasks)
	r.Get("/tasks/{id}", h.InspectTask)
	r.Get("/secrets", h.ListSecrets)
	r.Post("/secrets/create", h.CreateSecret)
	r.Get("/secrets/{id}", h.InspectSecret)
	r.Post("/secrets/{id}/update", h.UpdateSecret)
	r.Delete("/secrets/{id}", h.DeleteSecret)
	r.Get("/configs", h.ListConfigs)
	r.Post("/configs/create", h.CreateConfig)
	r.Get("/configs/{id}", h.InspectConfig)
	r.Post("/configs/{id}/update", h.UpdateConfig)
	r.Delete("/configs/{id}", h.DeleteConfig)

	// ── Build (Phase 2) ───────────────────────────────────────────────
	r.Post("/build", h.Build)
	r.Post("/build/prune", h.BuildPrune)

	// Distribution
	r.Get("/distribution/{name}/json", h.DistributionInspect)

	// Plugin stubs
	r.Get("/plugins", h.ListPlugins)

	return r, h
}
