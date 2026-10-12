# 0019 — Build with toolchain go1.27.2 for standard-library security fixes

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** Design §2 pins `go 1.27.1`. Once the edge imported `net/http`, `govulncheck` (part of `make check`) reported nine standard-library vulnerabilities reachable from Hewn's code (`net/http`, its internal `http2`, `net/textproto`, `crypto/tls`), all fixed in go1.27.2.
- **Decision:** `go.mod` keeps `go 1.27.1` as the language and minimum version and adds `toolchain go1.27.2`, so every local and CI build (`GOTOOLCHAIN=auto`, `go-version-file: go.mod`) compiles with the patched standard library.
- **Consequences:** `make check` stays the definition of done with govulncheck in it. Future patch releases are taken the same way: bump the `toolchain` line, not the `go` line.
- **Links:** design §2, §10.7.
