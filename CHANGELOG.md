# Changelog

## 0.1.0

First release: posts (create, list, get, update, cancel, retry, delete), media and video uploads, accounts, networks, posting slots, settings, login links. Each post says when it last changed (`UpdatedAt`), and `UpdatedSince` lists only the posts changed since you last checked. Typed errors for `errors.Is`/`errors.As`, safe retries with idempotency keys, auto-paging with `range`.
