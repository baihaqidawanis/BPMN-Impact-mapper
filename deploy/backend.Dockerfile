# Backend image: Go API + offline Python embedding runtime (MiniLM baked in).
# Build from the repository root:  docker compose build backend
# Build on the lab server from a git clone so the binary is stamped with a
# clean commit (a Windows CRLF checkout is reported as mapper_dirty=true).

FROM golang:1.26-bookworm AS build
WORKDIR /src
# The module has no third-party dependencies; copying everything keeps .git
# available so `go build` stamps vcs.revision / vcs.modified for provenance.
COPY . .
RUN git config --global --add safe.directory /src \
 && CGO_ENABLED=0 go build -trimpath -o /out/mapper-server ./cmd/bpmn-impact-mapper-server

FROM python:3.12-slim-bookworm
ENV PIP_NO_CACHE_DIR=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    HF_HOME=/opt/hf
# CPU-only torch keeps the image a few GB smaller than the CUDA build. Versions
# match the development runtime so embeddings and model hashes stay identical.
RUN pip install --index-url https://download.pytorch.org/whl/cpu torch==2.5.1 \
 && pip install sentence-transformers==5.2.3 transformers==5.9.0
# Download the embedding model at build time; at runtime it loads offline.
RUN python -c "from sentence_transformers import SentenceTransformer; SentenceTransformer('all-MiniLM-L6-v2', device='cpu')" \
 && chmod -R a+rX /opt/hf
ENV HF_HUB_OFFLINE=1 \
    TRANSFORMERS_OFFLINE=1 \
    BPMN_IMPACT_PYTHON=python

RUN useradd --system --uid 10001 --home-dir /data mapper \
 && mkdir -p /data && chown mapper /data
COPY --from=build /out/mapper-server /usr/local/bin/mapper-server
COPY deploy/backend-entrypoint.sh /usr/local/bin/backend-entrypoint.sh
RUN chmod 0755 /usr/local/bin/backend-entrypoint.sh

USER mapper
WORKDIR /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/backend-entrypoint.sh"]
