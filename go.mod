module github.com/Open-LibraryConnect/almaproxy

go 1.27.4

require (
	emperror.dev/errors v0.8.1
	github.com/BurntSushi/toml v1.6.0
	github.com/Open-LibraryConnect/go-libraryclient v0.0.0
	github.com/gin-contrib/cors v1.7.11
	github.com/gin-gonic/gin v1.12.0
	github.com/je4/utils/v2 v2.0.71
	github.com/rs/zerolog v1.35.1
	github.com/stretchr/testify v1.12.1
	go.ub.unibas.ch/cloud/certloader/v2 v2.0.29
	go.ub.unibas.ch/library-infrastructure/wsbrokerclient v0.0.0-20261102112902-b3737d5b0631
	golang.org/x/exp v0.0.0-20261128033645-f63ec7c7eed0
)

replace github.com/Open-LibraryConnect/go-libraryclient => C:\daten\go\dev\go-libraryclient
