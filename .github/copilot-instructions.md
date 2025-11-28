# Copilot Instructions for `opms`

## Project Overview
- `opms` is a Go CLI for orchestrating data workflows, with commands for graph analysis, resource management, query lineage, and more.
- Major components are organized under `cmd/` (commands), `lib/` (core libraries), and `external/` (integration).
- Data warehouse tables and their lineage are modeled as graphs using `lib/graph`.

## Key Architectural Patterns
- **Graph Construction:**
  - Use `lib/graph` for table/column lineage graphs. Tables are `TableVertex`, columns are `Column`, edges are column-level dependencies.
  - Thread-safe graph operations via internal mutexes.
- **Parallelism:**
  - Use `lib/pool` (`RunWithWorkers`, `StartPool`) for concurrent processing (e.g., reading table metadata/jobs in parallel).
- **Resource Discovery:**
  - Table definitions are loaded from YAML (see `resource.yaml.tmpl` for schema).
  - Associated jobs and SQL files are discovered per table for lineage extraction.
- **Lineage Extraction:**
  - Use the `query` library to parse SQL and extract lineage, then update the graph.

## Developer Workflows
- **Build:**
  - Use `make` or `go build ./...` from the repo root.
- **Test:**
  - Run `go test ./...` for all tests. Key tests for graph logic are in `lib/graph/graph_test.go` and validation in `lib/graph/VALIDATION.md`.
- **Debug:**
  - Use CLI flags for command debugging (see `cmdutil` for helpers).

## Command Patterns
- **Graph Command:**
  - Reads `resource.yaml` in parallel, builds graph, enters prompt loop for interactive lineage queries.
  - Exposes commands for upstream/downstream lineage by table/column.
- **Resource Command:**
  - Operates on resources (tables/jobs) as defined in YAML/JSON.
- **Query Command:**
  - Manages query parsing and lineage extraction.

## Conventions & Integration
- **Thread Safety:**
  - All graph mutations are thread-safe; use goroutines and pools for parallelism.
- **File Discovery:**
  - Table/job/SQL file discovery is dynamic; avoid hardcoding paths.
- **Extensibility:**
  - Metadata fields in graph vertices/edges are open for extension.
- **Prompt Loop:**
  - Interactive commands should support `quit`/`q` to exit.

## Key Files & Directories
- `cmd/graph/dag.go`, `cmd/graph/graph.go`: Graph command logic
- `lib/graph/graph.go`, `vertex.go`, `edge.go`: Graph data structures
- `lib/pool/basic.go`, `realtime.go`: Parallel job execution
- `cmd/query/query.go`: Query lineage extraction
- `cmd/mc/resource/resource.go`: Resource command logic
- `lib/graph/VALIDATION.md`: Graph validation and requirements

## Example: Graph Command Workflow
1. Read tables from `resource.yaml` using goroutines/pool.
2. For each table, find job and SQL file, extract lineage via `query`.
3. Build/update graph with lineage edges.
4. Enter prompt loop for interactive lineage queries (upstream/downstream by table/column).

---

If any conventions or workflows are unclear, please provide feedback for further refinement.
