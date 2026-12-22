# SiteCreator

> AI-driven website factory: from a reference website to a structured blueprint, an editable CMS site, and a verifiable release.

SiteCreator is an agent-driven engineering system, not an AI text generator attached to a CMS. Agents inspect references, produce explicit design and data blueprints, create site instances, manage structured content, validate the result, and prepare releases. Every action is represented by a contract and a durable task/audit record.

## Runtime and development baseline

- **Go** is the statically compiled control plane: application lifecycle, APIs, persistence adapters, task coordination, agent tool dispatch, security, audit, and release orchestration.
- **Native browser technologies** are the editable presentation layer: HTML, CSS, and modern JavaScript ES modules. They run directly in the browser; there is no npm, Node.js build chain, bundler, transpiler, or generated frontend bundle.
- Website templates and page definitions are runtime assets. In development mode, the renderer reads files from the project workspace so a saved edit is visible on the next preview refresh. Production releases use immutable snapshots of the same source assets.
- **EasyAdmin** provides the general administration foundation. It is pinned as the Git submodule at `lib/easyadmin`; its own `lib/easyconf`, `lib/easydb`, and `lib/easyserver` dependencies are nested submodules.

## Quick start

Clone with nested submodules:

~~~bash
git clone --recurse-submodules https://github.com/iotames/sitecreator.git
cd sitecreator
go run ./cmd/sitecreator
~~~

Open the address configured by EasyAdmin (default http://127.0.0.1:19527). The current bootstrap exposes:

- GET /api/sitecreator/factory/status
- GET /api/sitecreator/agent/tools

The current code is the P0 foundation, not a claim that website scanning, autonomous production, CMS editing, or deployment have already been implemented.

## Build and verification

~~~bash
make submodules
make check
~~~

Only Go is required to build the control plane. Reusable services under lib are nested Go modules and are tested independently by make check. Browser-side development uses source files directly. Do not add package.json, lockfiles, npm scripts, or a frontend compilation step.

## Architecture documents

- [Architecture](docs/ARCHITECTURE.md)
- [Architecture decisions](docs/DECISIONS.md)
- [Data model](docs/DATA_MODEL.md)
- [Agent engineering](docs/AGENT_ENGINEERING.md)
- [API contracts](docs/API.md)
- [Roadmap](docs/ROADMAP.md)
- [Development rules](AGENTS.md)
- [Plan governance](docs/plan/README.md)
