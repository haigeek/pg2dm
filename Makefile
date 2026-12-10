.PHONY: build frontend image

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
