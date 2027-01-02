<br>

<div align="center">
    <!-- https://danmarshall.github.io/google-font-to-svg-path/ -->
    <!-- Font: Ysabeau, Color: #4a4a4a, Text: thx! -->
    <img src=".github/thx.svg" alt="thx" width="200"/><br>
    <!-- Font: Inter, Color: #707070, Text: /θæŋks/ -->
    <img src=".github/thanks.svg" alt="thx" width="200"/>
    <h3>optimizing the handling of templ and htmx within go applications</h3>
</div>

<hr />

<p align="center">
    <a href="https://go.dev/doc/devel/release"><img src="https://img.shields.io/badge/go-v1.26-informational" alt="Go v1.26"></a>
    &nbsp;
    <a href="https://github.com/a-h/templ"><img src="https://img.shields.io/badge/go--templ-v0.3.1020-informational" alt="Go-Templ v0.3.1020"></a>
    &nbsp;
    <a href="https://github.com/bigskysoftware/htmx"><img src="https://img.shields.io/badge/htmx-v4.0.0-informational" alt="HTMX v4.0.0"></a>
    &nbsp;
</p>

<p align="center">
    <a href="https://github.com/go-thx/thx/actions/workflows/tests_codecov.yml"><img src="https://github.com/go-thx/thx/actions/workflows/tests_codecov.yml/badge.svg" alt="tests"></a>
    &nbsp;
    <a href="https://codecov.io/gh/go-thx/thx"><img src="https://codecov.io/gh/go-thx/thx/branch/main/graph/badge.svg" alt="codecov"></a>
    &nbsp;
    <a href="https://pkg.go.dev/github.com/go-thx/thx"><img src="https://pkg.go.dev/badge/github.com/go-thx/thx.svg" alt="Go Reference"></a>
    &nbsp;
    <a href="https://goreportcard.com/report/github.com/go-thx/thx"><img src="https://goreportcard.com/badge/github.com/go-thx/thx" alt="Go Report Card"></a>
    &nbsp;
</p>

## About

This library is a companion to the already awesome libraries go-templ and htmx.
It is the glue between those layers, making writing typesafe SSR-based web controllers a joy.

## Why thx?

You can wire up templ handlers on `http.ServeMux` yourself — it works. But you'll end up rebuilding the same glue in every project: checking `HX-Request` headers to decide between full pages and partials, manually stripping layouts, decoding form data, composing middleware, wiring auth guards, setting `Vary` headers for caching correctness, handling redirects differently for HTMX vs regular requests.

thx handles all of that so your handlers stay focused on business logic:

- **Type-safe routing** — generic `[Q, I]` parameters decode query strings, form data, and JSON bodies automatically
- **Automatic partial rendering** — HTMX requests skip layouts, boosted requests get full pages, `Vary` headers are set correctly
- **Layout composition** — nest layouts declaratively with `WithLayout`, no manual wrapping
- **HTMX integration** — full request/response header coverage via `ctx.HTMX()` with fluent swap and trigger builders
- **Auth guards** — composable authorization rules on route groups and single routes, with 401/403 or redirect responses
- **OOB swaps** — update multiple page sections in a single response with `SwapOOB`
- **SSE and WebSocket** — first-class route types with HTMX 4.0 envelope support
- **Result types** — explicit `Render`, `JSON`, `Raw`, `Status().Empty()` — no silent behavior
- **Generated route helpers** — `routes.Public().PostLogin().Path()` instead of hard-coded URLs
- **Template linting** — `thx lint` catches htmx 4 mistakes and requests that do not match your routes before they reach the browser
- **Zero external router** — built on Go's `http.ServeMux` (Go 1.24+), no framework lock-in

## Getting started

```bash
go get github.com/go-thx/thx
```

Requires Go 1.26+ and [templ](https://github.com/a-h/templ) v0.3.1020 to v0.3.1118. The `thx` command detects the templ version your module resolves to and prints a warning to stderr when it is outside that range; the command still runs and its exit code does not change. To enforce the range, e.g. in CI, use `thx check templ`:

```bash
go tool thx check templ
```

It exits with `0` when the version is supported, `1` when it is not, and `2` when no version can be determined.

### Minimal example

```go
package main

import (
    "net/http"

    "github.com/go-thx/thx"
)

func main() {
    handler := thx.New(
        thx.Get("/", getIndex),
    )

    http.ListenAndServe(":8080", handler)
}

func getIndex(ctx thx.Context, _ struct{}) thx.Result {
    return thx.Render(ctx, indexPage())
}
```

```templ
templ indexPage() {
    <h1>Hello from thx!</h1>
}
```

### Layouts, forms, and HTMX

```go
func main() {
    handler := thx.New(
        thx.WithLayout(baseLayout,
            thx.Get("/", getIndex),
            thx.Post("/greet", postGreet),
        ),
    )

    http.ListenAndServe(":8080", handler)
}

type greetForm struct {
    Name string `thx:"name"`
}

func getIndex(ctx thx.Context, _ struct{}) thx.Result {
    return thx.Render(ctx, indexPage(""))
}

func postGreet(ctx thx.Context, _ struct{}, form greetForm) thx.Result {
    return thx.Render(ctx, indexPage(form.Name))
}
```

```templ
templ baseLayout(inner templ.Component) {
    <!DOCTYPE html>
    <html>
    <head>
        <script src="https://unpkg.com/htmx.org@4"></script>
    </head>
    <body>
        @inner
    </body>
    </html>
}

templ indexPage(name string) {
    <form hx-post="/greet" hx-target="this" hx-swap="outerHTML">
        <input type="text" name="name" value={ name } placeholder="Your name" />
        <button type="submit">Greet</button>
    </form>
    if name != "" {
        <p>Hello, { name }!</p>
    }
}
```

HTMX partial requests automatically skip the layout and return just the form fragment. Full page loads get the complete HTML with `<head>` and scripts. No manual branching needed.

### Protected routes

Your own middleware decides who the user is and puts them on the context with `thx.SetAuth`. thx never touches sessions, tokens, or passwords — it only enforces what you decide.

```go
handler := thx.New(
    thx.Get("/login", getLogin),
    thx.Post("/login", postLogin),

    auth.WithGuard("/dashboard", dashboardRoutes(),
        auth.Authenticated[model.User](),
        auth.RedirectUnauthorized("/login"),
        auth.RedirectWithCurrentPath("next"),
    ),
)
```

Unauthenticated requests get a 401, or a redirect if one is configured. HTMX requests are redirected via `HX-Redirect`, so the login page replaces the document instead of being swapped into a fragment.

`RedirectWithCurrentPath("next")` adds the page to return to after login: the requested path, or for an htmx fragment request the page it was loaded into (`HX-Current-URL`). It is always a local, cleaned path, but anyone can link to `/login?next=//evil.com` directly, so check that `next` starts with a single `/` before redirecting to it. A nil entity passed to `thx.SetAuth`, such as a `(*User)(nil)` from a failed session lookup, counts as logged out; an entity of another type than the guard's (`*User` stored, `WithGuard[User]` used) fails with `auth.ErrSubjectType` and a 500.

### Authorization rules

A `Rule` decides whether an authenticated subject may proceed. It returns `nil` to allow, `auth.Forbidden(reason)` to deny with a 403, and any other error to signal that the decision could not be made at all — which becomes a 500, never a silent denial.

```go
type Rule[T any] func(ctx thx.Context, subject T) error
```

Rules compose with `auth.All`, `auth.Any`, and `auth.Not`. `auth.Check` builds one from a plain predicate:

```go
var isAdmin = auth.Check(func(u model.User) bool { return u.Role == "admin" }, "admin only")

func hasCredit(ctx thx.Context, u model.User) error {
    balance, err := billing.Balance(ctx, u.ID)
    if err != nil {
        return err // 500 — not a denial
    }
    if balance <= 0 {
        return auth.Forbidden("no credit left")
    }
    return nil
}

auth.WithGuard("/admin", adminRoutes(), auth.All(isAdmin, hasCredit))
```

Rules attach at two levels:

| | Guard (`auth.WithGuard`) | Route (`auth.Get`, `auth.Route`) |
| --- | --- | --- |
| Runs | as middleware, before routing | inside the matched route |
| Covers | every path under the prefix, including 404s | that one route |
| `ctx.Param` | not yet parsed — empty | available |

So coarse gating belongs on the guard, and anything that depends on a path parameter belongs on the route:

```go
func ownsUser(ctx thx.Context, u model.User) error {
    if ctx.Param("id") != strconv.Itoa(u.ID) {
        return auth.Forbidden("not your account")
    }
    return nil
}

thx.Get("/users/{id}", auth.Get(c.getUser, ownsUser))
```

Route-level denials reuse the enclosing guard's denial handling, so a `RedirectForbidden` or `OnForbidden` configured once applies everywhere inside it:

```go
auth.WithGuard("/dashboard", dashboardRoutes(), isAdmin,
    auth.OnForbidden(func(ctx thx.Context, err error) thx.Result {
        return thx.Status(http.StatusForbidden).Render(ctx, deniedPage(auth.Reason(err)))
    }),
)
```

Because the guard is middleware, it cannot apply layouts to that page — a denial rendered from the guard is a bare fragment. For a fully laid-out 403, redirect to a real route instead, or deny at the route level where layouts are in scope.

Application code usually aliases the type parameter away once:

```go
package auth // your app's package

type (
    Context = thxauth.Context[model.User]
    Rule    = thxauth.Rule[model.User]
)
```

See the reference app in `internal/test/` for a complete working example with auth, layouts, SSE, and WebSocket.

## Generated route helpers

The `thx` command reads your route definitions (`thx.Get`, `thx.Post`, …, `thx.WithPath` groups, `thx.Static` assets) and generates a package with one helper per route, so templates never hard-code a URL:

```bash
go get -tool github.com/go-thx/thx/cmd/thx

go tool thx generate routes                           # ./... into gen/routes
go tool thx generate routes -o gen/routes ./web/...
```

```templ
<form hx-post={ routes.Public().PostLogin().Path() }>
<a href={ templ.URL(routes.Private().GetUser(user.ID).Query("tab", "posts").Path()) }>Posts</a>
<script src={ routes.Assets().HtmxMinJs() }></script>
```

Groups are named after their `WithPath` prefix (`/public` → `Public()`), routes after their handler (`postLogin` → `PostLogin()`), path parameters become arguments, and static assets get a content hash for cache busting. Regenerate whenever routes change, e.g. with `//go:generate go tool thx generate routes`.

Path parameters are escaped, so `GetUser("a/b?c")` yields `/users/a%2Fb%3Fc` and the value stays one segment. A `{path...}` wildcard takes a string with slashes and escapes each segment: `GetFile("docs/a b.pdf")` yields `/files/docs/a%20b.pdf`. Escaping does not neutralise `.` or `..` — browsers and `path.Clean` resolve them, encoded or not — so validate values that come from users before building URLs from them.

Route URLs have no trailing slash, and the generated helpers never add one; the exception is a `{$}` route such as `/users/{$}`, which only matches its slashed spelling, so its helper returns `/users/`. A request for `/users/`, `/users//` or `/./users` is redirected with `308` to `/users` when a route serves that method there, so a form posted to the slashed URL keeps its method and body. A path with routes for other methods only answers `405` with an `Allow` header; any other path gets the not-found handler. A `WithPath` group's middleware runs before any of this, so a guard answers before a client can learn that a route exists. `WithPath("/", …)` scopes middleware and a not-found page to routes without adding a prefix; handlers registered directly on its `Router.Mux` are not reachable there.

The generated `gen.go` also records which keys each route's query and form decoders accept, as `//thx:query` and `//thx:form` comments. They cost nothing at runtime; `thx lint` reads them.

## Describing routes

`thx describe routes` prints the same route tree `generate routes` works from, without writing anything, which is useful to check what the extractor sees:

```bash
go tool thx describe routes                           # ./...
go tool thx describe routes --json ./web/...
```

```
METHOD  PATH                 NAME       QUERY  FORM
GET     /                    GetIndex   -      -
GET     /public/login        GetLogin   path   -
POST    /public/login        PostLogin  -      email,password,path
GET     /private/users/{id}  GetUser    tab    -
SSE     /private/events      Events     -      -
WS      /private/ws          Ws         -      -

assets Assets → /assets (4 files)
```

`QUERY` and `FORM` list the keys the route's decoders accept. `--json` adds each route's group and path parameters. Extraction starts at every top-level `Routes()` method — one not called by another `Routes()` method — and follows the calls from there. Handlers registered directly on `Router.Mux` are invisible to both commands.

## Linting templates

`thx lint` checks `.templ` files for mistakes neither the Go compiler nor templ can see: htmx 4 attribute and syntax errors, and requests that do not fit the routes your app actually registers.

```bash
go tool thx lint                                      # ./...
go tool thx lint ./web/...
go tool thx lint -format json -disable a11y/button-type ./web/...
go tool thx lint -deny-elements ui-row,ui-col -classes-from web/static/app.css ./web/...
```

Patterns work like the go tool's: `dir/...` recurses (skipping hidden and `_`-prefixed directories, `testdata`, `vendor` and `node_modules`), `dir` lists one directory, and a file path is taken as is. Output is `file:line:col: severity: message (rule)`, or a JSON array with `-format json`. The exit code is `0` for no findings or warnings only, `1` for errors or files that fail to parse, and `2` for usage errors, such as an unknown rule name in `-disable`, an unknown extension in `-ext`, a missing stylesheet in `-classes-from` or an invalid config file.

| Rule | Severity | Catches |
|---|---|---|
| `htmx/unknown-attr` | error | `hx-*` names htmx 4 does not know, with the closest match |
| `htmx/removed-attr` | error / warning | htmx 2 attributes removed (or only shimmed) in htmx 4, with a migration hint |
| `htmx/swap-syntax` | error | unknown `hx-swap` / `hx-swap-oob` styles and modifiers, bad values |
| `htmx/trigger-syntax` | error | malformed `hx-trigger`, e.g. the htmx 2 `from:closest form`, which htmx 4 reads as `from:closest` |
| `htmx/extension-not-loaded` | warning | an extension attribute (`hx-sse*`, `hx-ws*`, `hx-preload`) in a module whose templates never load that extension's script |
| `htmx/target-exists` | warning | `hx-target`, `hx-indicator`, `hx-include` or `hx-disable` set to an `#id` that no template of the module declares |
| `thx/verb-mismatch` | error | a request whose method the route does not serve: `hx-post` at a GET route, `<a href>` at a POST route, `hx-sse:connect` at a non-SSE route |
| `thx/form-unknown-field` | error / warning | a form field the route does not declare: in the input struct for POST/PUT/PATCH (the decoder would answer `400`), or in the query struct for GET and DELETE (the handler never sees it) |
| `thx/query-unknown-param` | warning | `.Query("key", …)` with a key the route's query struct ignores |
| `thx/literal-route` | warning | a hard-coded URL that matches a generated route |
| `thx/unknown-route` | warning | a local URL that matches no route and no asset |
| `html/duplicate-attr` | error | an attribute declared twice on one element |
| `html/inline-style` | error | a `style` attribute on any element, static or `{ expression }` |
| `html/denied-element` | error | an element the project ruled out with `-deny-elements`; off until configured |
| `html/unknown-class` | error | a static `class` token that no stylesheet passed with `-classes-from` defines, with the closest match; off until configured |
| `a11y/img-alt` | error | `<img>` without `alt` |
| `a11y/anchor-href` | warning | `<a>` without `href` |
| `a11y/button-type` | warning | `<button>` without an explicit `type` |
| `a11y/html-lang` | warning | `<html>` without `lang` |

The `thx/*` rules apply to templates that import the generated routes package; they find it through `go.mod`, without configuration. `data-hx-*` is treated like `hx-*` everywhere. Loaded htmx extensions are detected from the module's `<script>` tags; if a bundler loads them instead, name them with `-ext sse,ws` or in the config file.

Two rules enforce project conventions and stay off until configured. `-deny-elements ui-row,ui-col` reports those tags wherever they appear. `-classes-from a.css,b.css` collects every class selector from the given stylesheets (escapes resolved, so `.md\:gap-0` defines `md:gap-0`) and reports `class="…"` tokens outside that set. Point it at the built CSS when a tool like Tailwind generates the classes.

All checks are static: dynamic values, spread attributes and fields rendered by another component are skipped rather than guessed, so a rule stays silent when it cannot be sure. To silence a finding deliberately, put a Go comment naming the rule on the line above the element. It covers the element's opening tag, including attributes on later lines, but not its children:

```templ
// thx-lint:ignore a11y/img-alt
<img src={ src }/>
```

### Configuration file

Put a `.thx-lint.jsonc` next to `go.mod` to share settings between CI, editors and the command line. It is JSON with comments and trailing commas, and every key is optional. The name `.thx-lint.json` works too, with the same syntax; having both is an error.

```jsonc
{
  "extensions": ["sse"],                  // -ext
  "denyElements": ["ui-row", "ui-col"],   // -deny-elements
  "classesFrom": ["web/static/app.css"],  // -classes-from
  "disable": ["a11y/button-type"],        // -disable
  "overrides": [
    // Mail clients ignore stylesheets.
    { "files": ["web/mail/..."], "disable": ["html/inline-style"] },
  ],
}
```

Each Go module uses its own file; files of parent modules are not merged in. Paths are relative to the config file. `overrides` disables further rules for some files, with the same patterns as the command line: `dir/...`, `dir` or a single file. A flag replaces the value of its key, while `overrides` always applies. Unknown keys, rules and extensions are errors.

### Claude Code hook

With `-format claude-hook`, `thx lint` works as a [Claude Code hook](https://code.claude.com/docs/en/hooks). Run it when Claude finishes a turn, in `.claude/settings.json`:

```json
{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "cd \"$(git rev-parse --show-toplevel)\" && go tool thx lint -format claude-hook"
          }
        ]
      }
    ]
  }
}
```

Errors go to stderr with exit code `2`, which sends Claude back to fix them. This happens once per turn: if errors remain after that, the hook lets Claude stop. Warnings alone are not reported. The hook checks the whole project, so fix existing errors before you enable it. The command finds the checkout Claude is working in, including a worktree it entered later; if your `go.mod` is not at the repository root, append its directory to the `cd` path.

## Debugging

`WithDebug` shows how thx handled a request in the browser's network panel. Wire it to your own config flag. thx never turns it on by itself:

```go
thx.New(
    thx.WithDebug(cfg.Debug,
        app.Routes(),
    ),
)
```

| Header | Example | Shows |
|---|---|---|
| `X-Thx-Route` | `GET /users/{id}` | the route that matched, with all `WithPath` prefixes |
| `X-Thx-Render` | `partial (htmx)` | why the layouts were or were not applied: `full`, `full (boosted)`, `full (history-restore)`, `partial (htmx)` or `partial` (from `thx.Partial`) |
| `X-Thx-Layouts` | `2` | how many layouts wrap the component |
| `X-Thx-Cache` | `hit` | how a `CachedPartial` answered: `hit`, `miss`, `stale` or `error` |
| `X-Thx-Decode-Error` | `decode form into web.LoginInput: thx: unknown key "csrf_token"` | why the query or body was rejected |
| `Server-Timing` | `decode;dur=0.04, handler;dur=3.12, render;dur=0.87` | time per phase, shown in the browser's timing tab |

A request that fails to decode also gets the reason as a plain-text body, unless `HandleInternalError` renders an error page, which always takes precedence.

Debug routes buffer their response so the headers can describe the finished render, so nothing streams to the client until the handler is done. SSE and WebSocket routes keep streaming and only get `X-Thx-Route`. The headers expose route patterns and type names, so keep debug off in production.

## Recipes and patterns

Common interaction patterns for use with thx. These are application-level patterns, not framework features.

### Passing data from handlers to layouts

Inner components cannot propagate data outward to layouts during rendering — by the time a component's `Render()` executes, the layout's `<head>` has already been written. Instead, set metadata on the context in the handler before returning. Layouts read it during rendering.

```go
// Define context keys in your app
type titleKey struct{}
type breadcrumbsKey struct{}

// Handler sets metadata before returning
func (c *Controller) getUser(ctx thx.Context, q userQuery) thx.Result {
    user := loadUser(q.ID)
    ctx.SetValue(titleKey{}, user.Name + " - Profile")
    ctx.SetValue(breadcrumbsKey{}, []Crumb{{"Home", "/"}, {"Users", "/users"}, {user.Name, ""}})
    return thx.Render(ctx, userProfile(user))
}
```

```templ
// Layout reads from context
templ baseLayout(inner templ.Component) {
    <html>
    <head>
        if title, ok := thx.ViewContext(ctx).Value(titleKey{}).(string); ok {
            <title>{ title }</title>
        }
    </head>
    <body>
        @inner
    </body>
    </html>
}
```

This works because the handler runs first, sets context values, then returns a `Result`. When the layout renders, it reads those values. The inner component renders last.

For HTMX partial requests, layouts are skipped entirely, so this is purely a full-page concern — partials don't need it.

### Form and query binding

The `I` and `Q` type parameters are filled by thx's built-in decoder. Fields are matched by their `thx` tag (falling back to the Go field name), and `thx:"-"` skips a field. Keys are dotted paths, so repeatable form rows and dynamic key sets bind directly:

```go
type orderForm struct {
    Customer struct {
        Name string `thx:"name"`
    } `thx:"customer"`

    Items []struct {
        SKU string `thx:"sku"`
        Qty int    `thx:"qty"`
    } `thx:"items"`

    Tags  []string          `thx:"tags"`
    Attrs map[string]string `thx:"attrs"`
}
```

```html
<input name="customer.name" value="Marc">
<input name="items.0.sku" value="A-1"><input name="items.0.qty" value="2">
<input name="items.1.sku" value="B-7"><input name="items.1.qty" value="1">
<input name="tags" value="rush"><input name="tags" value="gift">
<input name="attrs.color" value="red">
```

Indices may arrive in any order and may be sparse — missing elements stay zero. Slices also accept repeated keys without an index (`tags` twice above), scalars take the last value. Supported leaf types are strings, bools, ints, uints, floats, `[]byte`, pointers to those, and anything implementing `encoding.TextUnmarshaler`.

Two browser realities are handled for you: a checked checkbox submits `on`, which decodes to `true`, and an untouched number, date, or select input submits an empty string, which leaves the field at its zero value instead of failing. For a `*string` the empty string is kept as a value, since blank and absent differ there.

Unknown keys are ignored in query strings but rejected in form bodies, and indices are capped (1000) along with key depth (32) so a client cannot force a large allocation.

Decode failures are a `*thx.DecodeError` with a `Kind` — `thx.ErrUnknownKey`, `thx.ErrMalformedValue`, `thx.ErrLimitExceeded`, or `thx.ErrInvalidTarget` — and the offending `Key`. The kind separates a bad request from a bad handler: the first three answer `400`, while `ErrInvalidTarget` (the `I` or `Q` struct itself cannot be decoded into) answers `500`, since no request can fix it. Every failure is logged with its kind and key before the error page renders, and both `errors.Is(err, thx.ErrMalformedValue)` and `errors.As(err, &decErr)` work on it.

Decoding only fills the struct — validation stays in the handler, see the next section.

### Form validation with field-level errors

thx decodes form data into your `I` struct automatically but leaves validation to the handler. This gives you full control over how errors are presented — especially important for HTMX form submissions where you want to re-render the form with inline errors.

Use any validation library you prefer. Here's an example with `go-playground/validator`:

```go
import "github.com/go-playground/validator/v10"

var validate = validator.New(validator.WithRequiredStructEnabled())

type registerForm struct {
    Email    string `thx:"email"    validate:"required,email"`
    Password string `thx:"password" validate:"required,min=8"`
}
```

In the handler, validate and re-render with errors:

```go
func (c *Controller) postRegister(ctx thx.Context, _ struct{}, form registerForm) thx.Result {
    errs := validateStruct(form)
    if errs != nil {
        return thx.Render(ctx, registerView(form, errs))
    }

    // ... create user, set cookie, etc.
    return ctx.Redirect("/")
}
```

A small helper converts validator errors into a map your templates can use:

```go
type FieldErrors map[string]string

func (e FieldErrors) Has(field string) bool    { return e[field] != "" }
func (e FieldErrors) Get(field string) string  { return e[field] }

func validateStruct(v any) FieldErrors {
    err := validate.Struct(v)
    if err == nil {
        return nil
    }
    errs := make(FieldErrors)
    for _, fe := range err.(validator.ValidationErrors) {
        errs[fe.Field()] = fe.Error()
    }
    return errs
}
```

In your templ template, use the errors to highlight fields:

```templ
templ registerView(form registerForm, errs FieldErrors) {
    <form method="post">
        <input type="email" name="email" value={ form.Email }
               class={ templ.KV("input-error", errs.Has("Email")) } />
        if errs.Has("Email") {
            <span class="error">{ errs.Get("Email") }</span>
        }

        <input type="password" name="password"
               class={ templ.KV("input-error", errs.Has("Password")) } />
        if errs.Has("Password") {
            <span class="error">{ errs.Get("Password") }</span>
        }

        <button type="submit">Register</button>
    </form>
}
```

This pattern works with both full-page submissions and HTMX partials. The handler always runs, so you keep the submitted form values and can re-render with errors inline. No framework magic — just your validation library, your error format, your templates.

### Active search (debounced)

A search input that queries the server on keyup with a 500ms debounce:

```html
<input type="search" name="q"
    hx-get="/search"
    hx-trigger="keyup changed delay:500ms, search"
    hx-target="#results"
    hx-swap="innerHTML"
    hx-indicator="#spinner" />
<div id="results"></div>
```

The handler receives the query via thx's typed `Q` parameter and returns a partial result list.

### Infinite scroll

Trigger loading the next page when the last row becomes visible:

```html
<tr hx-get="/items?page=3"
    hx-trigger="intersect once"
    hx-swap="afterend"
    hx-indicator="#loading">
    <!-- last visible row -->
</tr>
```

The handler returns more `<tr>` elements. The last row in each batch carries the next `hx-get` to continue the chain.

### Lazy load

Load expensive content after the page renders:

```html
<div hx-get="/dashboard/stats"
     hx-trigger="load"
     hx-target="this"
     hx-swap="outerHTML">
    <!-- placeholder / skeleton -->
</div>
```

The handler returns the full component which replaces the placeholder.

### Pagination

Each page button swaps the entire table/list container:

```html
<button hx-get="/users?page=2"
        hx-target="#user-list"
        hx-swap="outerHTML">
    2
</button>
```

Use thx's typed query params to decode the page number. The response includes the list and updated pagination controls.

### Caching

thx offers three caching primitives, all with a TTL. Store the returned closure in a package-level variable so the cache persists across requests.

**`Cached`** and **`CachedByKey`** memoize a `templ.Component`. The component is built once (per key) and re-rendered with the live request context on every request, so `ViewContext` and layouts still work. Use them when the expensive part is *building* the component from already-available data:

```go
var sidebar = thx.Cached(5*time.Minute, func() templ.Component {
    return sidebarView(loadNavItems())
})

var userCard = thx.CachedByKey[string](time.Minute, func(userID string) templ.Component {
    return userCardView(loadUser(userID))
})

func (c *Controller) getPage(ctx thx.Context, _ struct{}) thx.Result {
    return thx.Render(ctx, sidebar())        // wrapped in layouts as usual
}
```

**`CachedPartial`** caches the *rendered bytes* of a partial, keyed by a request-derived key (e.g. locale). Unlike the two above, its factory receives the request `context.Context` — so it can load data with the live context on a miss — and may return an `error`, which is surfaced to the caller (HTTP 500) and never cached. Because it caches output rather than a component, consumers that bind their locale at view-context construction stay correct as long as the key includes the locale. Reach for it when the miss-time work is request-scoped or can fail (e.g. a live external API call):

```go
var greeting = thx.CachedPartial(time.Minute,
    func(ctx context.Context) string { return view.Lang(ctx) },   // cache key
    func(ctx context.Context) (templ.Component, error) {
        data, err := api.FetchGreeting(ctx)
        if err != nil {
            return nil, err
        }
        return greetingView(data), nil
    },
    thx.WithCacheControl(),                                        // optional
)

func (c *Controller) getGreeting(ctx thx.Context, _ struct{}) thx.Result {
    return greeting(ctx)                                          // returns a Result directly
}
```

`CachedPartial` renders without layouts (like `Partial`). On a miss or once an entry is stale it re-renders synchronously, single-flighted so a burst of callers triggers one render they all share. If a re-render fails while stale bytes are still held, the stale bytes are served (availability over freshness). `WithCacheControl()` adds `Cache-Control: private, max-age=<ttl>` so clients cache the fragment for the same duration.

### Flash messages and toast notifications

There are three patterns depending on the context. Use the right one for each situation.

#### HTMX requests: HX-Trigger (recommended)

The simplest approach for HTMX form submissions. The server triggers a client-side event, and a small JS listener renders the toast. This works alongside a normal content swap — a single response can update the page AND show a notification.

```go
func (c *Controller) postSomething(ctx thx.Context, _ struct{}, form myForm) thx.Result {
    // ... do work ...
    ctx.HTMX().Trigger("showToast", map[string]any{"level": "success", "message": "Saved!"})
    return thx.Render(ctx, updatedContent())
}
```

```javascript
// ~5 lines in your base layout
document.body.addEventListener("showToast", (e) => {
    const { level, message } = e.detail;
    // render your toast UI however you like
});
```

For error cases where you don't want to swap content, combine with `Reswap`:

```go
ctx.HTMX().Reswap(thx.SwapNone)
ctx.HTMX().Trigger("showToast", map[string]any{"level": "error", "message": "Validation failed"})
return thx.Empty()
```

#### HTMX requests: OOB swap (fully server-rendered)

If you want toasts rendered entirely server-side (no client JS for toast construction), use OOB swaps. Your layout needs a `<div id="flashes"></div>` container, and the server appends toast HTML as an OOB fragment.

```go
func (c *Controller) postSomething(ctx thx.Context, _ struct{}, form myForm) thx.Result {
    // ... do work ...
    return thx.SwapOOB(ctx, updatedContent(),
        thx.OOBWithStrategy("#flashes", thx.SwapAfterBegin, toastSuccess("Saved!")),
    )
}
```

Using `afterbegin` appends new toasts without clearing existing ones.

#### HTMX requests: automatic flash OOB

If every handler ends up repeating the same OOB swap, opt into `WithFlashOOB`. It appends pending flash messages to every rendered HTML response of the wrapped routes, so handlers only call `thx.Flash*`:

```go
thx.New(
    thx.WithFlashOOB("#flashes", thx.SwapAfterBegin, toasts,
        thx.Get("/dashboard", c.getDashboard),
        thx.Post("/settings", c.postSettings),
    ),
)

// toasts is yours — thx never dictates the container or the markup
templ toasts(flashes []thx.FlashMessage) {
    for _, f := range flashes {
        @toast(f.Level, f.Message)
    }
}
```

```go
func (c *Controller) postSettings(ctx thx.Context, _ struct{}, form settingsForm) thx.Result {
    // ... do work ...
    thx.FlashSuccess(ctx, "Saved!")
    return thx.Render(ctx, updatedContent())
}
```

Only HTMX *partial* requests are touched. Boosted and history-restore responses replace the whole body, which would wipe the element the swap just wrote into — those render with layouts, so the layout's own `Flashes` call displays them as on a normal page load. On partial requests the swap owns the flashes: they are consumed before the component renders, so `Flashes` returns nil afterwards. Responses that are not rendered HTML — redirects, `JSON`, `Raw`, `Empty` — leave the cookie intact, so a flash set before `ctx.Redirect` still shows on the next page load. `CachedPartial` results get the swap too, except with `WithCacheControl()`, where a one-time message must not end up in the browser cache. The swap is appended after any explicit `SwapOOB` swaps.

One caveat: flashes are consumed before the response body is written, because clearing the cookie requires an unwritten header. If the primary component then fails mid-render, the response becomes a 500 and the messages are gone — the cookie is already deleted, so there is nothing left to retry on the next request. Buffering every render to close that window costs streaming on all responses to salvage an error path, so it is not done. Flashes that must survive a failed render belong in your own storage, not in a one-shot cookie.

#### Full-page redirects: cookie-based flash

For redirects that leave the HTMX context (login, logout, initial navigation), use thx's cookie-based flash messages. These survive across the redirect and are consumed on the next page load.

```go
// POST handler — set flash before redirect
func (c *Controller) postLogin(ctx thx.Context, _ struct{}, form loginForm) thx.Result {
    // ... authenticate ...
    thx.FlashSuccess(ctx, "Welcome back!")
    return ctx.Redirect("/dashboard")
}

// GET handler — read and display flashes
func (c *Controller) getDashboard(ctx thx.Context, _ struct{}) thx.Result {
    flashes := thx.Flashes(ctx) // reads and clears cookie
    return thx.Render(ctx, dashboardView(flashes))
}
```

Note: `HX-Trigger` headers on 3xx responses are ignored by HTMX, so cookie-based flashes are the only option for redirects.

### Out-of-band updates

Update multiple page sections in a single response using thx's OOB helpers:

```go
func (c *Controller) postComment(ctx thx.Context, _ struct{}, form commentForm) thx.Result {
    // ... save comment ...
    return thx.SwapOOB(ctx, commentList(comments),
        thx.OOBWithStrategy("#comment-count", thx.SwapInnerHTML, commentCount(len(comments))),
    )
}
```

The primary component renders normally with layouts. OOB swaps are appended for HTMX requests only.

## Testing

The `thxtest` package tests routes and handlers with the standard `testing` package — no assertion library, no running server.

```bash
go get github.com/go-thx/thx/thxtest
```

### Route tests

`thxtest.New` builds a client around a set of routes and drives them through the real router: middleware, query and form decoding, layouts, partial rendering, and panic recovery all behave as in production.

```go
func TestGetUser(t *testing.T) {
    client := thxtest.New(t, controller.Routes()...)

    // Full page: layouts applied.
    client.Get("/users/42").
        AssertOK().
        AssertBodyContains("<html", "Ada Lovelace")

    // Partial request: fragment only.
    client.Get("/users/42", thxtest.Partial()).
        AssertOK().
        AssertBodyNotContains("<html")
}
```

Request options build everything a handler can read: `Query`, `QueryValues`, `Header`, `Cookie`, `Param`, `Form`, `Field`, `File`, `JSON`, `Body`, `Auth`, `WithValue`, and the HTMX shorthands `HTMX`, `Partial`, `Boosted`, `HistoryRestore`, `CurrentURL`, `Source`, `Target`.

```go
client.Post("/users",
    thxtest.Form(url.Values{"name": {"Ada"}}),
    thxtest.Field("tags", "go"),
    thxtest.Field("tags", "htmx"),
    thxtest.File("avatar", "face.png", pngBytes),
).AssertStatus(http.StatusCreated)
```

`thxtest.Auth` marks a request as authenticated, so guarded routes and `auth.Context[T]` handlers can be tested without wiring the real auth middleware:

```go
client.Get("/private/me").AssertStatus(http.StatusUnauthorized)
client.Get("/private/me", thxtest.Auth(model.User{ID: 1, Name: "Ada"})).
    AssertBodyContains("Ada")
```

Cookies set by a response are sent with subsequent requests, mirroring the browser. That makes redirect and flash flows testable end to end:

```go
client.Post("/posts", thxtest.Form(url.Values{"title": {"Hello"}})).
    AssertRedirect("/posts").
    AssertFlash("success", "Post created.")

client.Get("/posts").AssertBodyContains("Post created.")
```

Use `client.ClearCookies()` to reset, or `thxtest.NewHandler(t, handler)` when the application wires its routes into a mux or outer middleware.

### Response assertions

Every assertion returns the response for chaining and reports failures via `t.Errorf`.

| Area | Assertions |
| --- | --- |
| Status | `AssertOK`, `AssertStatus`, `AssertStopPolling` |
| Body | `AssertBody`, `AssertBodyContains`, `AssertBodyNotContains` |
| JSON | `AssertJSON`, `DecodeJSON` |
| Headers | `AssertHeader`, `AssertNoHeader` |
| Navigation | `AssertRedirect`, `AssertLocation`, `AssertPushURL`, `AssertReplaceURL`, `AssertRefresh` |
| Swapping | `AssertRetarget`, `AssertReselect`, `AssertReswap` |
| Events | `AssertTrigger`, `AssertTriggerData`, `AssertNoTrigger`, `Triggers` |
| Cookies | `AssertCookie`, `AssertCookieDeleted`, `Cookies` |
| Flashes | `AssertFlash`, `Flashes` |

`AssertRedirect` matches `HX-Redirect` for HTMX requests and `Location` otherwise, so the same assertion covers both paths. `AssertReswap` compares the full header including modifiers:

```go
client.Post("/save", thxtest.HTMX()).
    AssertReswap("outerHTML swap:100ms transition:true").
    AssertRetarget("#form").
    AssertTriggerData("saved", map[string]any{"id": 1})
```

Reach for `resp.Recorder()`, `resp.Status()`, `resp.Body()`, or `resp.Header(key)` for anything the assertions do not cover.

### Handler and component tests

`thxtest.Context` builds a `thx.Context` without a router, for unit-testing a single handler or a templ component that calls `thx.ViewContext`. The returned response records what the context writes; `Write` runs the `thx.Result` a handler returned.

```go
func TestDeleteUser(t *testing.T) {
    ctx, res := thxtest.Context(t, thxtest.Param("id", "42"), thxtest.HTMX())

    res.Write(controller.deleteUser(ctx, struct{}{})).
        AssertOK().
        AssertTrigger("userDeleted")
}

func TestUserCard(t *testing.T) {
    ctx, _ := thxtest.Context(t, thxtest.HTMX(), thxtest.Target("#list"))

    html := thxtest.Render(t, ctx, userCard(user))
    if !strings.Contains(html, "Ada") {
        t.Errorf("card = %q", html)
    }
}
```

Router behaviour is not applied here: layouts are not wrapped and partial requests do not disable them. Use `thxtest.New` for the full pipeline, and `thxtest.ContextFor(t, method, target, opts...)` when the handler inspects the method or request URI.

## Intentionally not included

### CSRF protection

thx does not include CSRF token middleware. For a typical thx application, browser-level protections are sufficient:

- **`SameSite=Lax` cookies** — thx sets this on all cookies by default. The browser will not send auth cookies on cross-origin POST/PUT/DELETE form submissions, which prevents classic CSRF attacks.
- **HTMX custom headers** — HTMX adds `HX-Request: true` on every request. Custom headers trigger CORS preflight, so cross-origin HTMX requests are blocked unless the server explicitly allows them.

Together, these cover the standard CSRF attack surface without tokens. If your application has unusual requirements (complex subdomain trust models, very old browser support), use a dedicated CSRF middleware like `gorilla/csrf` or `justinas/nosurf` via `thx.WithMiddleware`.

Token middleware usually reads the token from a form field, and thx's form decoder rejects keys your `I` struct does not declare, so that field turns every submission into a `400`. Send the token in a header instead (`hx-headers:inherited` on `<body>` covers every HTMX request; htmx 4 does not inherit a plain `hx-headers`), or remove the field from `r.PostForm` once the middleware has checked it, as the reference app's CSRF middleware in `internal/test/web/mw` does.

### Request ID

Request ID generation (for logging/tracing correlation) is a standard HTTP middleware — it generates a UUID, stores it in context, and sets a response header. There is no framework integration needed. Use any existing middleware or write your own:

```go
func RequestID(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        id := uuid.NewString()
        ctx := context.WithValue(r.Context(), requestIDKey{}, id)
        w.Header().Set("X-Request-ID", id)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

Wire it in with `thx.WithMiddleware(RequestID, ...)`.

### Flash conventions by default

Auto-appended flash OOB swaps are opt-in via `WithFlashOOB`, never on by default. The container selector, the swap strategy, and the markup all come from the application — thx supplies no toast component, no `#flashes` convention, and no client JS. Toast presentation varies wildly between apps (libraries, animations, positioning, stacking), so the framework only handles the plumbing: consume pending flashes, render the app's component, append it as an OOB template.

Without the opt-in, the building blocks stand alone: `ctx.HTMX().Trigger()` for HTMX requests (~5 lines of client JS), `thx.SwapOOB()` for fully server-rendered toasts, and `thx.Flash()` for redirects.

See [Flash messages and toast notifications](#flash-messages-and-toast-notifications) in the recipes section for all patterns.

## References and inspiration

### [go-htmx](https://github.com/donseba/go-htmx)

A per-request HTMX helper layer for Go. Wraps `http.ResponseWriter` to provide typed access to all HTMX request/response headers, plus fluent builders for swap strategies and trigger events. Framework-agnostic with zero dependencies. Includes a `html/template`-based component system, SSE broadcast manager, and toast notification shortcuts via `HX-Trigger` (baked-in `showMessage` event with level/message payload). **thx** adopts the idea of typed swap and trigger builders but intentionally leaves notification conventions to the application. Otherwise covers the same ground more deeply — automatic partial rendering, `Vary` headers, type-safe generic handlers, route composition, and templ integration are all built-in rather than left to the developer.

### [htmx-go](https://github.com/angelofallars/htmx-go)

A stateless, functional Go package for HTMX header handling with zero dependencies. Provides package-level functions for reading request headers and a `Response` builder (value type, chainable) for setting response headers. Features a `SwapStrategy` typed string with modifier methods that deduplicate by prefix, three trigger types (`Trigger`, `TriggerDetail`, `TriggerObject`) with automatic JSON serialization, and templ integration via duck-typed interface (no import dependency). Notable for `PreventPushURL`/`PreventReplaceURL` and `scroll:window`/`show:window` modifiers. **thx** adopted swap modifier deduplication, window scroll/show targets, prevent push/replace URL, and native `time.Duration` formatting from this project's approach. thx goes further with automatic partial rendering, `Vary` headers, context-integrated HTMX API, layout composition, and SSE/WebSocket support.

### [htmgo](https://github.com/maddalax/htmgo)

A full Go+HTMX framework that replaces templating with a pure Go HTML DSL — every element is a function call (`h.Div(h.Class("..."), h.Text("..."))`) with attributes and children as variadic arguments. Built on chi router with convention-based routing via AST code generation (pages in `pages/`, partials in `partials/`). Features type-safe partial references via reflection, a rich JS command system for common interactions without writing JavaScript (`OnClick(h.ToggleClass("hidden"))`), component-level caching with TTL and per-key variants, OOB swap helpers for multi-target updates, and query param fallback to `HX-Current-URL` for partial handlers. **thx** adopted the ideas of component caching, OOB swap helpers, and query param fallback from this project. thx takes a different path overall — templ for HTML, generic type parameters for type-safe form/query binding, automatic layout composition and partial rendering, and stdlib-only routing without code generation.

### [goldr](https://github.com/mobiletoly/goldr)

A layout-driven Go+HTMX framework built on templ, where the filesystem under `app/routes/` *is* the route map. Each directory holds `route.go` (a `goldr.RouteDef` declaring the page, HTMX fragments, and mutation actions), `page.templ`, and optionally `layout.go` / `layout.templ` that wrap that directory and everything below it. A `goldr generate` step AST-scans the tree and emits route dispatch plus typed URL helpers (`urls.Users.ByID.Bind(id).Path()`), so templates never hard-code paths in `hx-get`. Notable: HTMX stays deliberately visible in markup (no component abstraction over `hx-*`); render functions never receive `http.ResponseWriter` (headers are declared on the response value — `goldr.NewFragment(c).WithStatus(422).WithHeader(hx.HeaderRetarget, "#form")`) and the component is buffered before headers are committed; a rich CLI (`routes list`, `routes explain`, `routes layouts`, `routes refs`, `assets list`, `check`, `dev`); a `csrf` package with `csrf.Headers(token)` for `hx-headers` and an `@csrf.Input()` templ component; asset fingerprinting with an embedded `assets.FS()`; and a shipped agent skill (`docs/skills/goldr/`) so coding agents use the framework correctly.

The most interesting idea is **template inspection**: an opt-in dev mode that wraps every page/layout/fragment render boundary in paired HTML comments carrying the kind, route, and app-relative source file (`<!--goldr:start id=… kind=page route=/users source=app/routes/users/page.templ-->`), plus a browser overlay script that reads those markers and draws labeled outlines over each region. thx could do this well — it already knows its layout stack and partial boundaries, and `Scope()` derives stable IDs from the call stack. **CLI route introspection** is the second: thx's routes are explicit `Route` values, so listing them, explaining which layouts wrap each one, and inventorying hard-coded `hx-*` URLs in `.templ` files are all straightforward. goldr's **buffer-before-commit** rendering is also worth adopting — thx streams templ output straight to the `ResponseWriter`, so a mid-render failure leaves a truncated 200 that `writeResult`'s `WriteHeader(500)` cannot fix.

thx deliberately does not follow goldr on filesystem-as-route-map or generated wiring — routes are explicit values with generic `[Q, I, O]` type parameters, layouts compose via `WithLayout`, and HTMX partial rendering is automatic rather than a separate `Fragments` declaration. Typed URL helpers are the real cost of that choice: goldr gets compile-time-safe paths from codegen, while thx templates still build paths by hand. On CSRF the two disagree by design — goldr ships tokens, thx relies on `SameSite=Lax` plus origin checks (see [CSRF protection](#csrf-protection)).

### [goshipit](https://github.com/haatos/goshipit)

A templ component library wrapping DaisyUI 5, distributed via a CLI that copies `.templ` source files into your project (shadcn/ui model). Not a framework — no routing, no middleware. Provides ~45 pre-built components with consistent props-struct APIs. The HTMX-integrated components (active search, infinite scroll, pagination, date picker, lazy load) demonstrate the real patterns every Go+HTMX app needs, though with hardcoded URLs and implicit handler contracts. Notable for a server-driven toast pattern using `HX-Retarget: body` + `HX-Reswap: beforeend` to inject notifications from any handler without client-side JS listeners. **thx** does not ship UI components — that is application territory — but documents the HTMX interaction patterns as recipes (see above). thx's type-safe routing would make these patterns compile-time safe rather than relying on string URLs.

### [djxi](https://github.com/rollinger/djxi)

An HTMX integration for Django built around the `DXEndpointBattery` — a single class that bundles URL patterns, HTTP handlers (`@dx_get`, `@dx_post`, …), and the HTML templates they render. Templates are split into named fragments with custom `<dx-section>` / `<dx-include>` tags, parsed once per class and cached on the class rather than the instance. A missing section raises in `DEBUG` but degrades to an empty string in production. Every render automatically appends the Django messages partial as an OOB swap, so any handler can emit notifications without client-side JS. Also ships a `djxi_routes` management command that prints all registered routes as a table or JSON, and a `djxi.testing` module (`DXRequestFactory` that runs the real middleware stack, `DXBatteryTestCase`, section assertion helpers).

The section machinery is a workaround for Django templates having no first-class component unit — templ gives thx that natively, and `thx.Routes` already groups related handlers. The transferable ideas are **route introspection** (thx's routes are explicit values, so listing them needs no import heuristics — see `FRAGMENTS.md` item 12 where djxi concedes its `__subclasses__()` discovery is fragile), **first-class test helpers** for building a `thx.Context` and asserting on rendered output and HTMX response headers, and **automatic OOB flash injection** on every partial render as an opt-in rather than the manual `thx.SwapOOB()` / `thx.Flash()` calls thx requires today.

### [Go Axum Handlers](https://kubuzetto.github.io/posts/go-axum-handlers/) ([+Part 2](https://kubuzetto.github.io/posts/go-axum-handlers-pt2/))

Explores bringing Rust's axum pattern to Go: handler functions declare their needs through parameter types (each implementing an `Extractor` interface), and the framework automatically parses requests and serializes responses. Part 2 optimizes this by packing extractors into a struct and using `unsafe.Pointer` field offsets to avoid per-request reflection.

The pattern is powerful for general-purpose REST APIs with many diverse input sources, but requires reflection or unsafe code to inspect handler signatures at runtime. **thx** takes a different approach: fixed generic type parameters `[Q, I, O]` (query, input, output) give fully type-safe extraction at compile time with zero reflection — a simpler trade-off that fits the narrow templ+htmx domain well.

### [gorilla/schema](https://github.com/gorilla/schema)

The de-facto standard for filling Go structs from `url.Values`. Matches keys via a configurable alias tag, descends into nested structs and slices with dotted and indexed keys (`user.addr.city`, `items.0.name`), supports `map` fields, per-type converters, `IgnoreUnknownKeys`, `ZeroEmpty` for blank inputs, and aggregates every failure into a `MultiError` keyed by field path instead of stopping at the first one. **thx** has a built-in decoder in the same spirit — the `thx` struct tag, dotted keys for nested structs, registered converters, `encoding.TextUnmarshaler` support, and a type-keyed field cache warmed at route registration so no per-request type walk happens. Dotted and indexed keys, `map` fields, and blank-input-means-zero (gorilla's `ZeroEmpty`) are all present. It deliberately stays smaller: no dependency, and one error at a time rather than a `MultiError` — validation and field-level error reporting are the handler's job in thx, so aggregating decode errors would duplicate it. Unknown keys are fatal for form bodies but ignored for query strings, which matches how the two are actually used.

### [ajg/form](https://github.com/ajg/form)

An encoder *and* decoder for `application/x-www-form-urlencoded`, shaped like `encoding/json`. Flattens arbitrarily nested maps, slices, arrays, and structs into dot-delimited paths, with the delimiter and escape character configurable (`DelimitWith`, `EscapeWith`) so literal dots in keys round-trip. Handles `time.Time`, `url.URL`, `math/big`, and `image/color` as leaf values, falls back to `json` tags, supports `omitempty`, `IgnoreCase`, and a `KeysWith` hook to rewrite field names (e.g. to snake_case). Notable for treating untrusted input as untrusted: `MaxSize`, `MaxDepth`, and `MaxBytes` bound allocation, and failures come back as a typed `*form.Error` classifying parse errors, unknown keys, and limit violations. **thx** takes the decode-only half — it never needs to encode, since templ renders the HTML. It adopted four ideas from this project: indexed keys for repeatable form rows (`items.0.name`), `map` fields for dynamic key sets, bounded indices and key depth so those two cannot be turned into an allocation attack, and errors classified by kind so a malformed request can be told apart from an undecodable target struct. The encoder, complex numbers, colors, `math/big`, and configurable delimiters are outside what an htmx form submission needs.
