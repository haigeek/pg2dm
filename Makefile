IMAGE ?=
TAG ?= latest
PLATFORMS ?= linux/amd64,linux/arm64
BUILDER ?= pg2dm-multi

.PHONY: build frontend image image-multi

build: frontend
	go build -trimpath -o build/pg2dm ./cmd/pg2dm

frontend:
	cd frontend && npm ci
	cd frontend && npm run build
	mkdir -p internal/webui/assets
	find internal/webui/assets -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
	cp -R frontend/dist/. internal/webui/assets/
	touch internal/webui/assets/.gitkeep

image:
	docker build -t pg2dm:latest .

image-multi:
	@if [ -z "$(IMAGE)" ]; then \
		echo "错误：image-multi 需要 IMAGE，例如 make image-multi IMAGE=registry.example.com/namespace/pg2dm" >&2; \
		exit 1; \
	fi
	docker buildx build --builder "$(BUILDER)" --platform "$(PLATFORMS)" -t "$(IMAGE):$(TAG)" --push .
