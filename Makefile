.PHONY: test

# Extra arguments for go test: make test ARGS="-run Isolation -v"
test:
	./scripts/test.sh $(ARGS)
