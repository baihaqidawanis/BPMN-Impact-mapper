# Web image: Next.js production server (`next build` + `next start`).
# next.config is read at build time, so the backend URL is a build argument.

FROM node:22-bookworm-slim AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
ARG BPMN_MAPPER_BACKEND_URL=http://backend:8080
ENV BPMN_MAPPER_BACKEND_URL=${BPMN_MAPPER_BACKEND_URL}
RUN npm run build

FROM node:22-bookworm-slim
WORKDIR /app
ARG BPMN_MAPPER_BACKEND_URL=http://backend:8080
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    BPMN_MAPPER_BACKEND_URL=${BPMN_MAPPER_BACKEND_URL}
COPY --from=build --chown=node:node /app ./
USER node
EXPOSE 3000
CMD ["node_modules/.bin/next", "start", "-H", "0.0.0.0", "-p", "3000"]
