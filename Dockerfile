# syntax=docker/dockerfile:1

# 前端构建阶段：使用锁文件安装依赖并生成静态资源。
# 固定在构建平台执行，避免多架构构建时重复通过 QEMU 运行 Node。
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend
WORKDIR /build/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Go 构建阶段：把前端产物复制进嵌入目录后交叉编译目标平台二进制。
FROM --platform=$BUILDPLATFORM golang:1.25.8-alpine AS backend
ARG TARGETOS
ARG TARGETARCH
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /build/frontend/dist/ ./internal/webui/assets/
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags="-s -w" -o /out/pg2dm ./cmd/pg2dm

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S pg2dm \
    && adduser -S -G pg2dm -h /app pg2dm \
    && mkdir -p /data \
    && chown pg2dm:pg2dm /data

WORKDIR /app
COPY --from=backend /out/pg2dm /app/pg2dm

ENV PG2DM_ADDR=0.0.0.0:8080 \
    PG2DM_DATASOURCES_FILE=/data/datasources.json \
    PG2DM_BASE_PATH=/

USER pg2dm
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/app/pg2dm"]
