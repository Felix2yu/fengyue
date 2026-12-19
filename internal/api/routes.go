package api

import "net/http"

func (s *Server) routes() {
	m := s.mux
	// /healthz 是跨仓库统一探活入口（见 .github/docs/api-contract.md），/api/health 保留为别名。
	m.HandleFunc("GET /healthz", s.handleHealth)
	m.HandleFunc("GET /api/health", s.handleHealth)
	m.HandleFunc("GET /api/agent-guide", s.handleAgentGuide)
	m.HandleFunc("POST /api/auth/login", s.handleLogin)
	m.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	m.HandleFunc("GET /api/system", s.handleSystem)
	m.HandleFunc("GET /api/stats", s.handleStats)
	m.HandleFunc("GET /api/logs", s.handleListAppLogs)
	m.HandleFunc("DELETE /api/logs", s.handleClearAppLogs)
	m.HandleFunc("POST /api/network/check", s.handleNetworkCheck)

	m.HandleFunc("GET /api/config", s.handleGetConfig)
	m.HandleFunc("PATCH /api/config", s.handlePatchConfig)

	m.HandleFunc("GET /api/libraries", s.handleListLibraries)
	m.HandleFunc("POST /api/libraries", s.handleCreateLibrary)
	m.HandleFunc("PATCH /api/libraries/{id}", s.handleUpdateLibrary)
	m.HandleFunc("DELETE /api/libraries/{id}", s.handleDeleteLibrary)
	m.HandleFunc("POST /api/libraries/{id}/scan", s.handleScanLibrary)
	m.HandleFunc("POST /api/libraries/{id}/activity", s.handleLibraryActivity)
	m.HandleFunc("POST /api/libraries/{id}/organize", s.handleOrganizeLibrary)

	m.HandleFunc("GET /api/media", s.handleListMedia)
	m.HandleFunc("POST /api/media/batch/delete", s.handleDeleteMedia)
	m.HandleFunc("POST /api/media/{id}/detach", s.handleDetachMedia)

	m.HandleFunc("GET /api/metadata", s.handleListMetadata)
	m.HandleFunc("POST /api/metadata", s.handleCreateMetadata)
	m.HandleFunc("POST /api/metadata/import", s.handleImportMetadata)
	m.HandleFunc("POST /api/metadata/batch/scrape", s.handleBatchScrape)
	m.HandleFunc("POST /api/metadata/batch", s.handleMetadataBatch)
	m.HandleFunc("POST /api/metadata/merge", s.handleMergeMetadata)
	m.HandleFunc("GET /api/metadata/{id}", s.handleGetMetadata)
	m.HandleFunc("GET /api/metadata/{id}/cover", s.handleMetadataCover)
	m.HandleFunc("POST /api/metadata/{id}/cover/refresh", s.handleRefreshCover)
	m.HandleFunc("PATCH /api/metadata/{id}", s.handlePatchMetadata)
	m.HandleFunc("POST /api/metadata/{id}/adopt-source", s.handleAdoptSource)
	m.HandleFunc("DELETE /api/metadata/{id}", s.handleDeleteMetadata)
	m.HandleFunc("PUT /api/metadata/{id}/locks", s.handleMetadataLocks)
	m.HandleFunc("POST /api/metadata/{id}/comments", s.handleAddComment)
	m.HandleFunc("PATCH /api/comments/{id}", s.handleUpdateComment)
	m.HandleFunc("DELETE /api/comments/{id}", s.handleDeleteComment)

	m.HandleFunc("GET /api/tags", s.handleListCanonicalTags)
	m.HandleFunc("POST /api/tags", s.handleCreateTag)
	m.HandleFunc("GET /api/tags/{id}", s.handleGetTag)
	m.HandleFunc("PATCH /api/tags/{id}", s.handleUpdateTag)
	m.HandleFunc("POST /api/tags/{id}/merge", s.handleMergeTag)
	m.HandleFunc("POST /api/tags/{id}/split", s.handleSplitTag)
	m.HandleFunc("POST /api/tags/{id}/aliases", s.handleTagAlias)
	m.HandleFunc("GET /api/categories", s.handleListCategories)

	m.HandleFunc("GET /api/studios", s.handleListStudios)
	m.HandleFunc("POST /api/studios/merge", s.handleMergeStudios)
	m.HandleFunc("POST /api/studios/{id}/aliases", s.handleStudioAlias)

	m.HandleFunc("GET /api/cn-keywords", s.handleListCNKeywords)
	m.HandleFunc("POST /api/cn-keywords", s.handleCreateCNKeyword)
	m.HandleFunc("PATCH /api/cn-keywords/{id}", s.handleUpdateCNKeyword)
	m.HandleFunc("DELETE /api/cn-keywords/{id}", s.handleDeleteCNKeyword)

	m.HandleFunc("GET /api/actors", s.handleListActors)
	m.HandleFunc("GET /api/actors/names", s.handleListActorNames)
	m.HandleFunc("POST /api/actors", s.handleCreateActor)
	m.HandleFunc("POST /api/actors/batch/scrape", s.handleBatchScrapeActors)
	m.HandleFunc("POST /api/actors/merge", s.handleMergeActors)
	m.HandleFunc("GET /api/actors/{id}", s.handleGetActor)
	m.HandleFunc("PATCH /api/actors/{id}", s.handlePatchActor)
	m.HandleFunc("DELETE /api/actors/{id}", s.handleDeleteActor)
	m.HandleFunc("POST /api/actors/{id}/scrape", s.handleScrapeActor)
	m.HandleFunc("POST /api/actors/{id}/tags", s.handleActorTag)
	m.HandleFunc("POST /api/actors/{id}/aliases", s.handleActorAlias)

	m.HandleFunc("GET /api/tasks", s.handleListTasks)
	m.HandleFunc("GET /api/tasks/{id}", s.handleGetTask)
	m.HandleFunc("GET /api/tasks/{id}/logs", s.handleTaskLogs)
	m.HandleFunc("POST /api/tasks/batch", s.handleTaskBatch)
	m.HandleFunc("GET /api/tasks/worker", s.handleWorkerStatus)
	m.HandleFunc("POST /api/tasks/worker", s.handleWorkerControl)

	m.HandleFunc("GET /api/feeds", s.handleListFeeds)
	m.HandleFunc("POST /api/feeds", s.handleCreateFeed)
	m.HandleFunc("PATCH /api/feeds/{id}", s.handleUpdateFeed)
	m.HandleFunc("DELETE /api/feeds/{id}", s.handleDeleteFeed)
	m.HandleFunc("POST /api/feeds/{id}/fetch", s.handleFetchFeed)
	m.HandleFunc("GET /api/feeds/{id}/items", s.handleFeedItems)

	m.HandleFunc("GET /api/schedules", s.handleListSchedules)
	m.HandleFunc("POST /api/schedules", s.handleCreateSchedule)
	m.HandleFunc("PATCH /api/schedules/{id}", s.handleUpdateSchedule)
	m.HandleFunc("DELETE /api/schedules/{id}", s.handleDeleteSchedule)
	m.HandleFunc("POST /api/schedules/{id}/trigger", s.handleTriggerSchedule)

	m.HandleFunc("GET /api/resources/{hash}", s.handleResource)
	m.HandleFunc("GET /api/proxy", s.handleProxy)
	m.HandleFunc("GET /api/files", s.handleFiles)

	m.HandleFunc("POST /api/scrape", s.handleScrape)
	m.HandleFunc("POST /api/organize", s.handleOrganize)
	m.HandleFunc("POST /api/cleanup", s.handleCleanup)

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	m.HandleFunc("/", s.serveStatic)
}
