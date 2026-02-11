.PHONY: build push

IMAGE_NAME := ghcr.io/stuart23/exporter-api
IMAGE_TAG := latest

build:
	docker build -t $(IMAGE_NAME):$(IMAGE_TAG) --platform=linux/amd64 -f api/Dockerfile api/

push: build
	docker push $(IMAGE_NAME):$(IMAGE_TAG)
