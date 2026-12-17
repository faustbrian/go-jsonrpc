SHELL := /usr/bin/env bash

.PHONY: interoperability

interoperability:
	GOWORK=auto go -C interoperability test ./...
