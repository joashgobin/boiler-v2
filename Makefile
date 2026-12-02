from="/mnt/c/Users/Joash Gobin/Desktop/dev/joashgobin.github.io"
to="core/styles/"

.PHONY: styles
styles:
	cp ${from}/*.css ${to}
	cp core/air/.golangci.yaml .

.PHONY: update
update:
	go get -u -v ./...
	go mod tidy
	go mod vendor

.PHONY: audit
audit:
	staticcheck ./...

.PHONY: align
align:
	fieldalignment ./...

.PHONY: align/fix
align/fix:
	fieldalignment -fix ./...
