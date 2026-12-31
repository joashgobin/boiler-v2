production_host_ip = "<ip>"
project_name = "<appName>"
username = "<user>"

YELLOW=\033[33m
NC=\033[0m

## help: list all options
.PHONY: help
help:
	@echo 'Usage:'
	@sed -n 's/^##//p' ${MAKEFILE_LIST} | column -t -s ':' |  sed -e 's/^/ /'

## status: see the status of the remote app
.PHONY: status
status:
	@ssh ${username}@${production_host_ip} "service <appName> status"

## deploy: upload updated version of app to VPS
.PHONY: deploy
deploy: deploy/static deploy/app

## deploy/db: sign into VPS and set up database
.PHONY: deploy/db
deploy/db:
	@-figlet "Deploy db"
	@echo "• deploying database on VPS"
	@ssh -t ${username}@${production_host_ip} "cd ~/${project_name}/ && sudo make up"

## deploy/nginx: sign into VPS and set up nginx config
.PHONY: deploy/nginx
deploy/nginx:
	@-figlet "Deploy nginx"
	@echo "• setting up nginx config on VPS"
	@ssh -t ${username}@${production_host_ip} "cd ~/${project_name}/ && sudo make nginx"

## deploy/first: upload first version of app to VPS
.PHONY: deploy/first
deploy/first: deploy/folder deploy/static deploy/db deploy/app
	@echo "• installed app on VPS"

## deploy/app: upload only app
.PHONY: deploy/app
deploy/app: build
	@-figlet "Deploy app"
	@echo "• stopping service prior to binary transfer"
	@-ssh -t ${username}@${production_host_ip} "sudo systemctl stop ${project_name}.service"
	@echo "• transferring binary to VPS"
	@echo "${YELLOW}"
	@rsync -cP ./bin/linux_amd64/web ${username}@${production_host_ip}:~/${project_name}/
	@echo "${NC}"
	@-figlet "Restart app"
	@echo "• restarting app service"
	@ssh -t ${username}@${production_host_ip} "cd ~/${project_name}/ && sudo systemctl link remote/${project_name}.service && sudo systemctl daemon-reload && sudo systemctl enable ${project_name}.service && sudo systemctl restart ${project_name}.service"

## deploy/folder: create app folder
.PHONY: deploy/folder
deploy/folder:
	@-figlet "Deploy folder"
	@echo "• setting up project folder on VPS"
	@ssh -t ${username}@${production_host_ip} "mkdir -p ~/${project_name}/static && sudo gpasswd -a www-data ${username} && sudo chmod g+x ~/${project_name}/static && chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys"

## deploy/static: upload only static files
.PHONY: deploy/static
deploy/static:
	@-figlet "Deploy static"
	@echo "• transferring static files to VPS"
	@echo "${YELLOW}"
	@rsync -uzrP --exclude='static/gen' ./static ./remote ./Makefile ./config.env ${username}@${production_host_ip}:~/${project_name}/
	@echo "${NC}"

## build: build local copy
.PHONY: build
build:
	@-figlet "Build app"
	@echo "• building binary locally"
	@go build -o=./bin/web .
	@GOOS=linux GOARCH=amd64 go build -o=./bin/linux_amd64/web .

## tidy: tidy module dependencies and format all .go files
.PHONY: tidy
tidy:
	@-figlet "Tidy"
	@echo '• tidying module dependencies...'
	go mod tidy
	@echo '• verifying and vendoring module dependencies...'
	go mod verify
	go mod vendor
	@echo '• formatting .go files...'
	go fmt ./...

## audit: run quality control checks
.PHONY: audit
audit:
	@-figlet "Audit"
	@echo '• checking module dependencies...'
	go mod tidy
	go mod verify
	@echo '• vetting code...'
	go vet ./...
	staticcheck ./...
	@echo '• running tests...'
	go test -race -vet=off ./...

## user: create fiber user
.PHONY: user
user:
	@-figlet "Create user"
	sh ./remote/create_fiber_user.sh

## user/remote: create fiber user on remote machine
.PHONY: user/remote
user/remote: deploy/static
	@-figlet "Create user"
	@ssh -t ${username}@${production_host_ip} "cd ~/${project_name}/ && sh ./remote/create_fiber_user.sh"

## up: create app database
.PHONY: up
up:
	@-figlet "Migrate up"
	cat remote/create_app_database.sql | mysql

## nginx: move nginx config into sites-enabled directory
.PHONY: nginx
nginx:
	@-figlet "Set up nginx"
	sudo cp remote/<ip>.nginx /etc/nginx/sites-enabled/
	sudo certbot --nginx -d <ip> -d www.<ip>
	sudo /etc/init.d/nginx reload

## prof: profile app using pprof tool
.PHONY: prof
prof:
	@-figlet "Prof"
	go tool pprof -inuse_space http://localhost:<port>/profiler/debug/pprof/heap

## prof/png: output png of pprof
.PHONY: prof/png
prof/png:
	@-figlet "Prof/png"
	@-go tool pprof -inuse_space -png http://localhost:<port>/profiler/debug/pprof/heap > static/gen/prof.png

## prof/cpu: profile cpu
.PHONY: prof/cpu
prof/cpu:
	@-figlet "Prof/cpu"
	@-curl http://localhost:<port>/profiler/debug/pprof/profile?seconds=30 > cpu.pprof
	@-go tool pprof cpu.pprof

## prof/heap: profile heap
.PHONY: prof/heap
prof/heap:
	@-figlet "Prof/heap"
	@-curl http://localhost:<port>/profiler/debug/pprof/heap > heap.pprof
	@-go tool pprof heap.pprof

## prof/alloc: profile cumulative allocations
.PHONY: prof/alloc
prof/alloc:
	@-go tool pprof -top -cum -alloc_space http://localhost:<port>/profiler/debug/pprof/allocs

## prof/allocs: profile allocations
.PHONY: prof/allocs
prof/allocs:
	@-figlet "Prof/allocs"
	@-curl http://localhost:<port>/profiler/debug/pprof/allocs?seconds=30 > mem.pprof
	@-go tool pprof mem.pprof

## prof/gc: profile heap after garbage collection
.PHONY: prof/gc
prof/gc:
	@-figlet "Prof/gc"
	go tool pprof -top "http://localhost:<port>/profiler/debug/pprof/heap?gc=1"

## align: check for possible fixes to struct alignment
.PHONY: align
align:
	fieldalignment ./...

## align/fix: apply struct alignment fixes
.PHONY: align/fix
align/fix:
	fieldalignment -fix ./...
