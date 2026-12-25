module github.com/AlekseyKanaev/lens/examples/zap

go 1.24.0

require (
	github.com/AlekseyKanaev/lens v0.0.0
	go.uber.org/zap v1.27.0
)

require (
	go.uber.org/multierr v1.10.0 // indirect
	golang.org/x/mod v0.33.0 // indirect
	golang.org/x/sync v0.19.0 // indirect
	golang.org/x/tools v0.42.0 // indirect
)

replace github.com/AlekseyKanaev/lens => ../..

tool github.com/AlekseyKanaev/lens/cmd/lensgen
