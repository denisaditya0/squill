module github.com/denisaditya0/squill

go 1.27

// Pin the toolchain so coverage numbers are reproducible: statement counts (and
// therefore the floors enforced by coverage_floor_test.go) shift between Go
// patch releases. Bump this and re-measure the floors together.
toolchain go1.27.5
