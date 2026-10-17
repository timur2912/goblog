.PHONY: proto-lint proto-generate proto

proto-lint:
	buf lint

proto-generate:
	buf generate

proto: proto-lint proto-generate