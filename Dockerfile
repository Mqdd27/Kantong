# VERSION: short commit and build date, e.g. "866d9cd 2026-12-18", read from .git without git itself
FROM node:24-alpine AS version
WORKDIR /git
COPY .git/ ./
RUN head=$(cat HEAD); ref=${head#ref: }; \
    if [ "$ref" = "$head" ]; then c=$head; \
    elif [ -f "$ref" ]; then c=$(cat "$ref"); \
    else c=$(grep " $ref\$" packed-refs 2>/dev/null | cut -d' ' -f1); fi; \
    echo "$(echo "${c:-unknown}" | cut -c1-7) $(date +%F)" > /version

FROM node:24-alpine AS web
WORKDIR /src
COPY package.json package-lock.json ./
COPY apps/web/package.json apps/web/
# cache mounts keep npm downloads and Go's compile cache between deploys (modernc sqlite takes minutes cold)
RUN --mount=type=cache,target=/root/.npm npm ci
COPY apps/web/ apps/web/
COPY --from=version /version /version
RUN VITE_VERSION="$(cat /version)" npm run build -w web

FROM golang:1.27 AS build
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/api/ ./
COPY --from=web /src/apps/api/web/dist ./web/dist
COPY --from=version /version /version
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X 'main.version=$(cat /version)'" -o /money-manager . && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /money-manager /money-manager
COPY --from=build --chown=65532:65532 /data /data
ENV TZ=Asia/Jakarta DB_PATH=/data/money.db PORT=8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/money-manager"]
