//go:build cgo

package store

// Enable FTS5 in go-sqlite3.
// This is compiled in via CGO_CFLAGS at build time.