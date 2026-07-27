# Third-party notices

- `gotdx`: sourced from `github.com/bensema/gotdx` at commit `65d06686f484`, MIT License. The original `LICENSE` is retained in `third_party/gotdx/LICENSE`.

Only the local TDX K-line adapter uses this dependency. Its optional text-decoding and conversion helpers were reduced so the desktop build can compile without external module downloads; no upstream application code or go-stock code was copied into this project.
