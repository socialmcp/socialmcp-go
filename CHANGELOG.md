# Changelog

## Unreleased

- X Articles: `Posts.Create` with `Article: &socialmcp.Article{Title, Cover}` and `Text` publishes the text (Markdown) as a long-form post on X. `Part.Article` does the same on a part, for `Posts.Update` and `Overrides`.
- `Post.Kind` can be `article`; `NetworkInfo` has `Articles` and `Documents`; an account's `X` has `AllowsArticles`.

## 0.1.0

First release: posts (create, list, get, update, cancel, retry, delete), media and video uploads, accounts, networks, posting slots, settings, login links. Each post says when it last changed (`UpdatedAt`), and `UpdatedSince` lists only the posts changed since you last checked. Typed errors for `errors.Is`/`errors.As`, safe retries with idempotency keys, auto-paging with `range`.
