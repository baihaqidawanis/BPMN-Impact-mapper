# Deploying BPMN Impact Mapper in the lab

BPMN Impact Mapper runs as **one feature inside the lab's main web
application**. The main web owns login, users and navigation; the mapper has
no accounts of its own. Users reach it only through the main web (a link,
menu entry or iframe), and the mapper port must not be reachable from
outside.

```
browser ── lab main web / reverse proxy (login) ──► web :3000 (Next.js)
                                                        │ /backend/* proxy
                                                        ▼
                                                    backend :8080 (Go API, internal only)
                                                        │ embeddings: local Python + MiniLM
                                                        │ planning:   Ollama (AGENT_URL)
                                                        ▼
                                                    volume mapper-data (/data)
```

## What runs where

| Service | Image | Published | Purpose |
|---|---|---|---|
| `web` | `deploy/web.Dockerfile` | yes (`WEB_BIND:WEB_PORT`, default `127.0.0.1:3000`) | UI; proxies `/backend/*` to the API |
| `backend` | `deploy/backend.Dockerfile` | no | Go API, parsing, diff, retrieval, Planning agents |
| Ollama | not included | — | the lab GPU server; set `AGENT_URL` |

Repositories are provided by **uploading a ZIP** in the analysis form. With
`MAPPER_ALLOW_LOCAL_REPOS=false` (the default in Docker) the API rejects any
server path that is not an upload, so users cannot read other folders of the
server.

## Requirements

- Docker Engine with Compose v2.24 or newer.
- About 6 GB RAM for the backend on a medium repository (embedding is CPU) and
  about 5 GB of disk for the images (CPU torch + MiniLM).
- Network access from the backend container to Ollama if Planning is used.
- Internet access **during the image build** only (Go/npm/pip packages, the
  MiniLM model). At runtime the mapper works offline.

## First deployment

On the lab server, from a git clone (not a copied Windows folder, see
[Provenance](#provenance)):

```sh
git clone https://gitlab.iimlab.id/business-process-agentic-ai/bpmn-impact-mapper.git
cd bpmn-impact-mapper
cp .env.example .env
# edit .env: AGENT_URL (Ollama as seen from the container), AGENT_MODEL, WEB_PORT
docker compose up -d --build
docker compose logs -f backend    # expect: "BPMN Impact Mapper API listening"
```

Check:

```sh
curl -s http://127.0.0.1:3000/backend/api/v1/repositories
# {"uploads_enabled":true,"local_paths_allowed":false,"uploads":[]}
```

Then open the web, upload a repository ZIP, upload the two BPMN files and run
an analysis.

### Making a repository ZIP

Preferred, because the commit is recorded as the analysis revision:

```sh
git -C /path/to/repo archive --format=zip -o repo.zip HEAD
```

"Download ZIP" from GitHub/GitLab also carries the commit. A ZIP made by the
file manager works too; fill **Revision** manually in that case. Limits:
`MAPPER_MAX_ARCHIVE_MB` (default 200) compressed and `MAPPER_MAX_EXTRACTED_MB`
(default 1024) extracted. Symlinks are skipped; paths that escape the archive
are rejected.

### Frontend and backend in separate repositories

A system kept in separate repositories (one for the frontend, one for the
backend) is uploaded as one **workspace**: choose all ZIPs at once in
**Upload repository ZIP**, name a folder for each (for example `frontend` and
`backend`), and select **Upload as one workspace**. Each archive is extracted
into its folder, so the analysis reads the same tree as one repository holding
both folders. A single fullstack ZIP is still uploaded on its own and lands at
the snapshot root.

The same request without the web (each `folder` field names the folder of the
`archive` after it):

```sh
curl -s -F folder=frontend -F archive=@shop-frontend.zip \
        -F folder=backend  -F archive=@shop-backend.zip \
        http://127.0.0.1:3000/backend/api/v1/repositories
```

Rules: at most 8 archives; folders are relative paths of letters, digits,
`.`, `_` and `-` (`apps/web` is allowed) and must not repeat or contain one
another, ignoring case; the size limits above apply to all archives together.
Uploading the same archives into the same folders again, in any order, reuses
the stored snapshot. The snapshot lists its archives under `parts` and records
the commit of each one as its revision, for example
`backend@<commit>, frontend@<commit>`.

## Connecting it to the main web

| Option | Change needed | Notes |
|---|---|---|
| **Own host name**, e.g. `bpmn-mapper.<lab-domain>` behind the main reverse proxy | none | Recommended. The main web links or embeds it. |
| **iframe** inside a main-web page | none | Point the iframe at the host name above. |
| **Sub-path**, e.g. `<lab-domain>/bpmn-mapper/` | not supported yet | Needs a Next.js `basePath` build and prefixed API calls. |

Example nginx server block on the main reverse proxy (login handled by the
main web or by `auth_request`, as the lab already does for other features):

```nginx
server {
    server_name bpmn-mapper.example.lab;

    client_max_body_size 210m;          # ZIP uploads (MAPPER_MAX_ARCHIVE_MB + headroom)
    proxy_request_buffering off;        # stream uploads instead of buffering to disk
    proxy_buffering off;                # stream agent progress
    proxy_read_timeout 700s;            # analyses may take up to 10 minutes
    proxy_send_timeout 700s;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

## Configuration (`.env`)

| Variable | Default | Meaning |
|---|---|---|
| `WEB_BIND`, `WEB_PORT` | `127.0.0.1`, `3000` | Host address of the web. Keep `127.0.0.1` when the proxy is on the same host. |
| `MAPPER_ALLOW_LOCAL_REPOS` | `false` | `true` accepts any server path. Only for single-user machines. |
| `MAPPER_REPOSITORY_ROOTS` | empty | Extra directories (mounted into `backend`) that may be analysed, separated by `:`. |
| `MAPPER_MAX_ARCHIVE_MB` | `200` | Upload limit; `0` disables uploads. Keep the proxy limit above it. |
| `MAPPER_MAX_EXTRACTED_MB` | `1024` | Extracted size limit per upload. |
| `AGENT_MODEL` | empty | Ollama model for Planning; empty disables Planning. |
| `AGENT_URL` | `http://host.docker.internal:11434` | Ollama endpoint from inside the container. |
| `AGENT_CONTEXT`, `AGENT_OUTPUT` | `32768`, `6144` | Context and output tokens. |
| `AGENT_PROFILE`, `AGENT_SEED` | `coding`, `-1` | Sampling profile; `-1` uses the profile seed. |
| `AGENT_REVIEW_JSON` | `true` | Schema-guided Reviewer. |
| `PATTERN_RULES` | `on` | `off` only for ablation runs. |
| `MAPPER_TAU_CONTEXT` | `on` | Invisible prime task (τ) labels in the change context. They change nothing for diagrams without τ and help direct flows that skip, repeat or switch without a named task. `off` reproduces analyses made without the rule book. |
| `AGENT_STRATEGY` | `standard` | Default Ultra Light strategy when the UI does not choose one. `detailed`: one batch per BPMN change (slowest, richest per-change detail). `standard`: each source file planned once for all its changes. `fast`: source read before a single Analyst turn and one review without correction (quickest, may miss tests or edge cases). Users pick per run in the Planning panel. |
| `AGENT_PARALLEL` | `1` | BPMN changes analysed at once (1-4, file strategy). Raise only when Ollama runs requests in parallel (`OLLAMA_NUM_PARALLEL` at least this value); otherwise requests queue and may hit the 10-minute turn timeout. |
| `BACKEND_MEM_LIMIT` | `6g` | Memory cap of the backend container. |

Any other server flag can be appended in `compose.yaml` under
`backend.command`, e.g. `command: ["--agent-think"]`.

## Operating notes

- **One Planning session at a time.** A second user gets "Another Qwen session
  is running"; analyses (parsing, diff, retrieval) are not limited.
- **Data** lives in the `mapper-data` volume: analyses, plans, agent
  checkpoints and uploaded repositories. Back it up with
  `docker run --rm -v bpmn-impact-mapper_mapper-data:/data -v "$PWD":/backup busybox tar czf /backup/mapper-data.tgz -C /data .`
- **Uploads are not deleted automatically.** List them with
  `docker compose exec backend ls /data/repositories`; deleting a folder there
  removes that snapshot (analyses that used it keep their reports).
- **Updating:** `git pull && docker compose up -d --build`. Agent sessions
  started by an older build are not resumed by a newer protocol; start a new
  session.
- **Logs:** `docker compose logs backend` shows each model call with tokens
  and duration.

## Provenance

The backend binary records the mapper commit in every plan
(`provenance.mapper_commit`, `mapper_dirty`). Build from a clean git clone on
the server so `mapper_dirty` is `false`. Building from a Windows checkout with
CRLF line endings, or with local edits, records `mapper_dirty=true`; such runs
should not be reported as thesis results.

## Without Docker (manual Linux setup)

```sh
# backend
go build -o bin/mapper-server ./cmd/bpmn-impact-mapper-server
python3 -m venv .venv && . .venv/bin/activate
pip install --index-url https://download.pytorch.org/whl/cpu torch==2.5.1
pip install sentence-transformers==5.2.3 transformers==5.9.0
python -c "from sentence_transformers import SentenceTransformer; SentenceTransformer('all-MiniLM-L6-v2')"
export BPMN_IMPACT_PYTHON="$PWD/.venv/bin/python" HF_HUB_OFFLINE=1
./bin/mapper-server --addr 127.0.0.1:8080 --data-dir /var/lib/bpmn-mapper \
  --allow-local-repos=false --agent-model qwen3.5:35b-a3b-q4_K_M --agent-url http://<ollama-host>:11434 \
  --agent-context 32768 --agent-output 6144 --agent-profile coding --agent-review-json

# web (another shell)
cd web && npm ci && BPMN_MAPPER_BACKEND_URL=http://127.0.0.1:8080 npm run build
npx next start -H 127.0.0.1 -p 3000
```

Run both under systemd (or similar) and put the reverse proxy above in front.
