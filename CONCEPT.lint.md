# thx lint — concept

A linter for `.templ` files in thx applications. It catches the class of bugs
that templ, htmx and the Go compiler all let through silently: misspelled or
removed `hx-*` attributes, malformed swap/trigger values, requests sent with the
wrong verb, and form fields the handler's input struct does not know.

Shipped as a subcommand of the existing CLI:

```
thx lint [-format text|json] [-disable rule,...] [-ext name,...]
         [-deny-elements name,...] [-classes-from file.css,...] [<pattern> ...]
```

Patterns follow go-tool syntax but are resolved by walking directories, not by
loading packages, so Layer 1 never touches the Go type checker:

- `dir/...` walks `dir` recursively (default: `./...`), skipping hidden,
  `_`-prefixed, `node_modules`, `testdata` and `vendor` directories below it
- `dir` lints only the `.templ` files directly inside `dir`
- `file.templ` lints that file

## Why a dedicated linter

- **htmx fails silently.** An unknown attribute (`hx-tagret`) or an invalid
  `hx-swap` value is ignored in the browser. Nothing errors, the page just does
  the wrong thing.
- **templ only checks Go expressions.** Attribute names and static attribute
  values are opaque strings to the templ compiler.
- **thx knows things nobody else does.** The route tree (methods, paths, query
  and input types) is already extracted by `internal/codegen` for
  `thx generate routes`. Cross-referencing templates against it turns runtime
  400s into lint errors. Example: the thx form decoder rejects unknown keys with
  `ErrUnknownKey`, so a typo in `<input name="emial">` is a guaranteed
  400 Bad Request — and fully detectable statically.
- **golangci-lint does not read `.templ` files**, and generated `_templ.go` code
  has lost the structure needed to report useful positions.

## Where it lives

Inside the thx module, as `thx lint`. Reasons:

- `internal/codegen` (route extraction) stays internal — no public API surface
  to keep stable.
- One binary, one version: the linter always matches the thx version whose
  routing and decoding semantics it checks.
- The standalone prototype `go-thx/templ-lint` (engine + html/a11y rules) is
  folded in and retired.

### Package layout

```
cmd/thx/main.go              subcommand dispatch: generate routes | lint
cmd/thx/lint.go              flags, file collection, exit codes
internal/codegen/            route extraction and decoded keys (see below)
internal/formkeys/           key cases shared by decoder and lint tests
internal/lint/               engine, diagnostic, walker, reporters, file
                             patterns, rule selection, element helpers
                             (AttrName, HasAttr, HasSpread) shared by all rules
internal/lint/linttest/      fixture harness for rule tests
internal/lint/gomod/         finds a file's Go module, shared by routes and
                             project lookups
internal/lint/routetable/    parses generated routes packages, matches URLs,
                             resolves templ expressions to routes
internal/lint/rules/         registry: rules.All()
internal/lint/rules/html/    ported from templ-lint
internal/lint/rules/a11y/    ported from templ-lint
internal/lint/rules/htmx/    htmx v4 attribute and value checks
internal/lint/rules/thx/     route- and form-aware checks
```

Element helpers live in `internal/lint` itself rather than a separate package:
every rule package already imports `lint` for `Diagnostic` and `Pass`.

## Architecture

Two layers, both driven by one engine walking the templ AST
(`github.com/a-h/templ/parser/v2`, already a thx dependency).

### Layer 1 — syntactic

Needs only the parsed `.templ` file. Fast, per file, no Go type loading. Rules
follow the shape of `go/analysis` ✅:

```go
type Rule interface {
	Name() string
	Check(pass *Pass, node parser.Node)
}

type Pass struct {
	File *File // Path, Template, Routes (nil without generated routes)
}

func (p *Pass) Report(diagnostic Diagnostic)
```

`Pass.Report` sets `Diagnostic.Rule` from `Name()`, so rules only report
message, severity and range. Everything a rule may need about the file hangs
off `Pass.File`, so new inputs do not change the `Check` signature.

Neither a second per-file hook nor a separate first pass turned out to be
needed (✅):

- Rules that see a whole subtree (`form-unknown-field`) start at the subtree's
  root node and walk its children themselves.
- Facts from other files (`htmx/target-exists`) come from `Pass.File.Project`:
  every templ file of the linted file's Go module, found through `go.mod` and
  not limited to the patterns passed to `thx lint`, so linting one partial
  still sees the layout's ids. The project is gathered lazily on the first
  question and cached per module; parsed templates are shared with linting.
  Nested modules below the root are included, which can only hide findings.

### Layer 2 — semantic

Needs the app's routes. Implemented (✅) by parsing the generated routes
package (`gen.go`) syntactically, not by re-running the extractor:

- No `go/packages`, no type checking: linting stays fast and works on a
  module that does not currently compile.
- It checks templates against what they can actually call. If `gen.go` is
  stale, the templ code using it is too, and `go build` reports that.

`routetable` reads the package with `go/parser` and evaluates the path
expressions of the generated methods (string literals, `{param}` from
parameters, prefix fields, `+` and `path.Join`) into a `Table` of routes, each
with its helper chain (`[Private, Admin, DeleteUser]`), method, pattern and
parameter names. Asset groups contribute URL prefixes. A contract test feeds a
`RouteTree` through `codegen.Generate` and parses the result, so a change to
the generator's output shape fails a test instead of silently disabling the
rules.

The routes package is found per file, without flags: each import of the templ
file that lies inside the module of the nearest `go.mod` is mapped to its
directory, and the first directory containing a file with the generated header
`// Code generated by github.com/go-thx/thx; DO NOT EDIT.` is the routes
package. Its alias, or else its package name, is the root identifier to
match. Tables are cached per directory for the run.

Files without such an import get no route checks. A generated package that
fails to parse is reported once on stderr as `notice: …`; Layer 1 still runs
and notices do not change the exit code.

### Resolving route expressions

Templates reference routes through generated code:

```templ
<form hx-post={ routes.Public().PostLogin().Path() }>
```

Full type-checking of templ expressions is not needed. `routetable`:

1. parses the attribute expression with `go/parser.ParseExpr`,
2. unwraps `templ.URL(…)` / `templ.SafeURL(…)`, a trailing `.Path()` or
   `.String()`, and any `.Query(…)` calls,
3. unwinds the remaining call chain into `[Public, PostLogin]`, requiring the
   root identifier to be the routes import name of this file,
4. looks the chain up in the table.

Unresolvable expressions (route stored in a variable, passed as a parameter,
built by a helper) resolve to "unknown" and every rule stays silent. False
negatives over false positives.

### Decoded keys

`gen.go` carried no input or query types, so the generator now records them,
keeping the lint side syntactic (✅). The extractor reads `Q` and `I` from the
handler as passed to `thx.Get/Post/…` (before an `auth` wrapper is unwrapped)
and computes the keys the decoder accepts. The generator writes them as
directive comments above each helper, so they cost nothing at runtime:

```go
//thx:query
//thx:form email
//thx:form items.{n}.qty
//thx:form attrs.{key}
func (p public) PostLogin() Route {
```

- One pattern per line, since a `thx` tag name may contain spaces.
- A bare directive marks a struct without keys: any form field fails.
- No directive means unknown (the type is not a struct), and rules stay silent.
- `{n}` is an index (`0`–`999`, as the decoder bounds it), `{key}` a map key,
  and a trailing `**` stands for anything below a recursive type.
- Only keys that carry a value are listed: scalars, byte slices,
  `encoding.TextUnmarshaler` types, and slices of those (repeated values).
  A key naming a whole struct fails to decode, so it is not listed.
- `//thx:form` is only written for POST, PUT, PATCH and DELETE, the methods
  that decode a body.

Key resolution mirrors the runtime decoder (`form.go`): `thx` tags, `thx:"-"`,
flattened untagged embedded structs, dotted paths through pointers, structs,
slices, arrays and maps. `internal/formkeys` holds an input type plus key
cases that both `form_test.go` (against the real decoder) and the routetable
tests (through `codegen.KeySchemaOf` and the lint matcher) must agree on.
The lint side may accept more where the type alone cannot tell: array indices
beyond the array length, and anything below a recursive type.

## Rule catalogue

Severity: **error** = definitely broken at runtime; **warning** = likely broken
or bad practice, may have legitimate exceptions.

Only static attribute values are checked. Expression values (`{ ... }`) are
skipped unless a rule explicitly resolves them (route rules). Elements using
spread attributes (`{ attrs... }`) are skipped by rules that check for the
absence of something. Attributes inside conditional blocks
(`<img if ok { alt="x" }/>`) count in both branches (`lint.StaticAttributes`),
so presence checks don't fire on conditionally set attributes.

Messages name the attribute as written (`data-hx-tagret`, not the normalized
`hx-tagret`), and suggestions keep the author's prefix.

### htmx (Layer 1)

| Rule | Sev | Checks |
|---|---|---|
| `htmx/unknown-attr` ✅ | error | `hx-*` name not in the htmx v4 core set or a shipped extension's set. Suggests the closest known name; malformed `hx-on…` and `hx-status:<code>` names get a syntax hint instead. |
| `htmx/removed-attr` ✅ | error / warning | Attribute that existed in htmx 2 but is gone in v4, with a migration hint. Severity per entry, see below. |
| `htmx/swap-syntax` ✅ | error | `hx-swap` and `hx-swap-oob`: style and modifiers. |
| `htmx/trigger-syntax` ✅ | error | `hx-trigger` grammar: events, `every <t>`, modifiers, `[filter]`. Error like `swap-syntax`: unknown modifiers are silently ignored, so the trigger never behaves as written. |
| `htmx/extension-not-loaded` ✅ | warning | Extension attribute (`hx-sse*`, `hx-ws*`, `hx-preload`) while no `<script src>` of the module loads that extension. Silent when no script loads htmx core (bundled setups); `-ext` overrides detection. |
| `htmx/target-exists` ✅ | warning | `hx-target`, `hx-indicator`, `hx-include` or `hx-disable` set to a plain `#id` with no static `id="id"` in any templ file of the module. Ignores `this`, `closest`, `find`, `next`, `previous`, `body` and dynamic values. Project-wide rather than per file, because thx partials routinely target elements in layouts; the remaining hits are ids that exist nowhere statically. |

Every rule matching attribute names treats `data-hx-*` as `hx-*`: htmx 4
checks both forms for every attribute (`config.prefix`, default `data-hx-`).

Known attribute names, confirmed against the htmx build vendored in
`internal/test/gen/assets` (htmx 4.0.0):

- **Core:** `hx-action` `hx-boost` `hx-config` `hx-confirm` `hx-delete`
  `hx-disable` `hx-encoding` `hx-get` `hx-headers` `hx-history-elt` `hx-ignore`
  `hx-include` `hx-indicator` `hx-method` `hx-morph-skip`
  `hx-morph-skip-children` `hx-on:<event>` `hx-patch` `hx-post` `hx-preserve`
  `hx-push-url` `hx-put` `hx-query` `hx-replace-url` `hx-select`
  `hx-select-oob` `hx-status:<code>` `hx-swap` `hx-swap-oob` `hx-sync`
  `hx-target` `hx-trigger` `hx-validate` `hx-vals`
- **Suffixes:** `:inherited`, `:append` (v4 explicit inheritance), valid on any
  core attribute.
- **Extensions:** `hx-sse`, `hx-sse:connect`, `hx-sse:close` · `hx-ws`,
  `hx-ws:connect`, `hx-ws:send` · `hx-preload`.

The tables are hand-maintained Go slices: about 35 names don't justify a
generator. A test guards against drift by asserting each core and extension
name appears in the vendored `htmx.min.js` / `hx-*.min.js` (as `hx-<name>` or
as the bare `<name>` for names htmx builds from a list, e.g. the verbs), so an
htmx upgrade that drops a name fails the build. The `removed-attr` list and the
swap/trigger grammars must be confirmed against the official v4 migration guide
before the rule messages are written. They are not derived from the minified
build alone.

Extension attributes are always "known" to `unknown-attr`. Whether the
extension is actually loaded is the separate warning `htmx/extension-not-loaded`
(✅), so it can be disabled on its own:

- The project collects the `src` of every `<script>` in the module's templates,
  static URLs and `{ … }` expressions alike. Compared lowercase with only
  letters and digits kept, `/assets/hx-sse.min.js`, a CDN URL and
  `routes.Assets().HxSseMinJs()` all contain `hxsse`.
- If no script loads htmx core (`htmx`), the scripts are bundled elsewhere and
  the rule stays silent rather than flagging every extension attribute.
- `-ext sse,ws` overrides detection, e.g. for bundler setups. Unknown names exit
  `2`.

htmx's `config.metaCharacter` (e.g. `hx-on-click` instead of `hx-on:click`) is
not supported: thx apps use the default `:`, and accepting both would hide
real typos.

#### removed-attr

From the [htmx 4 migration guide](https://four.htmx.org/migration-guide-htmx-4/)
and the extension sources:

| Attribute | Sev | Hint |
|---|---|---|
| `hx-disabled-elt` | error | use `hx-disable` |
| `hx-vars` | error | `hx-vals` with the `js:` prefix |
| `hx-params` | error | `htmx:config:request` listener |
| `hx-prompt` | error | hx-prompt extension (not shipped) or `hx-on` |
| `hx-ext` | error | include the extension script |
| `hx-inherit`, `hx-disinherit` | error | explicit `:inherited` |
| `hx-request` | error | `hx-config` |
| `hx-history` | error | no localStorage cache in v4 |
| `sse-swap` | error | unnamed messages swap automatically |
| `sse-connect`, `sse-close`, `ws-connect`, `ws-send` | warning | still shimmed by the v4 extensions (with a console warning); use `hx-sse:*` / `hx-ws:*` |

`hx-disable` is deliberately not flagged: it still exists but changed meaning
(old `hx-disabled-elt` → `hx-disable`, old `hx-disable` → `hx-ignore`). A
leftover htmx 2 `hx-disable` is valid v4 syntax with different behaviour, and
no static check can tell which was meant.

The drift test also asserts the removed `hx-*` names are absent from the
vendored core build, so a re-added attribute fails the build too.

#### swap-syntax

Mirrors htmx 4's `parseSwapSpec` + HCON:

- A leading token without `:` is the style. It must be one of `innerHTML`
  `outerHTML` `textContent` `innerMorph` `outerMorph` `outerSync`
  `beforebegin` `afterbegin` `beforeend` `afterend`, the aliases `before`
  `after` `prepend` `append`, or `delete` `none`. Styles are case-sensitive,
  and anything else throws `Unknown swap style` at runtime, since none of the
  shipped extensions register a `handle_swap` hook. A trailing comma
  (`innerHTML, swap:1s`) is part of the style token and therefore an error
  too.
- Modifiers are `key:value` pairs split at whitespace and commas outside
  quotes. Known keys and accepted values: `swap`/`settle` (duration as in
  `htmx.parseInterval`), `transition`/`ignoreTitle`/`focusScroll`/`strip`/
  `swapEmpty` (boolean, bare key means true), `scroll`/`show` (`top` or
  `bottom`), `scrollTarget`/`showTarget`/`target` (selector). Unknown keys are
  errors because htmx silently ignores them. Suggestions catch htmx 2
  spellings like `focus-scroll`.
- htmx 2's combined `scroll:#el:top` gets a rewrite hint to
  `scroll:top scrollTarget:#el`.
- JSON values (`{...}`) are skipped.
- `hx-swap-oob` also accepts `true` and the compact `style:selector` form
  (no spaces), where only the style is checked.

#### trigger-syntax

Mirrors `parseTriggerSpecs` (✅): specs split at top-level commas
(`HCON.split`: not inside quotes, `[]`, `()` or `<…/>`), each an event name
with an optional `[filter]` attached directly, then HCON modifiers.

- Known modifiers: `once`, `prevent`, `stop`, `halt`, `consume`, `changed`,
  `capture`, `passive` (boolean); `delay`, `throttle` (duration); `from`,
  `target`, `root` (selector); `threshold` (number); `rootMargin`. A drift
  test checks each is still read by the vendored `htmx.min.js`.
- `every` needs an interval as its first token (`every 2s`).
- Event names are not checked: custom events are arbitrary.
- htmx 2 leftovers get targeted hints: an unquoted multi-word selector
  (`from:closest form` is read as `from:closest` plus a modifier `form`), a
  filter after the modifiers (`every 1s [cond]`), and the removed `queue`
  (now `hx-sync`).

### thx (Layer 2)

| Rule | Sev | Checks |
|---|---|---|
| `thx/verb-mismatch` ✅ | error | `hx-get/post/put/patch/delete` (and `<form method>` + `action`) points at a route registered with a different method. `hx-sse:connect` must target an `SSE` route, `hx-ws:connect` a `WS` route. `href` must target a `GET` route. |
| `thx/form-unknown-field` ✅ | error / warning | Inside a `<form>` whose request resolves to a route, a static `name` on `input`/`select`/`textarea`/`button` that the route does not decode. POST/PUT/PATCH check the input type's keys (error, mirrors `ErrUnknownKey`); GET and DELETE, whose fields htmx sends in the query string, check the query type's keys (warning, the query decoder drops them). |
| `thx/query-unknown-param` ✅ | warning | `routes.X().Query("key", …)` with a static key not present in the route's query type. Query decoding ignores unknown keys, so this is a silent no-op. |
| `thx/literal-route` ✅ | warning | Static URL in a request/link attribute that matches a registered route pattern. Use the generated `routes` helper instead. |
| `thx/unknown-route` ✅ | warning | Static same-origin URL (`/…`) that matches neither a registered route nor an asset prefix. Warning because other handlers may be mounted on `Router.Mux` directly. |

#### verb-mismatch

Checked on both route expressions and static URLs. Implemented (✅) as:

- `hx-get` may also target an `SSE` route: SSE routes are registered as `GET`
  and the htmx 4 SSE extension streams any event-stream response.
- `hx-action` takes its method from a static `hx-method`, default `GET`.
- `<form action>` mirrors the browser: only `GET` and `POST` are submitted,
  any other `method` falls back to `GET` and the message says so.
  `method="dialog"` is skipped.
- A static URL is only flagged when it matches routes but none with an allowed
  method; matching nothing is `unknown-route`'s job.

`literal-route` and `unknown-route` look at static values starting with `/`
(not `//`), ignoring query and fragment. Patterns match `{param}` as one
segment and `{param...}` as the rest; a trailing slash is ignored. Only
literal URLs are checked: a dynamic `{ … }` that does not resolve to a route
helper is not seen.

`query-unknown-param` looks at every `routes.X().Query("key", …)` with a
literal key (✅), including chained and nested calls, in attribute values,
`{ … }` output, `@component(…)` arguments and `{{ … }}` code blocks. Go code
outside templates in a `.templ` file is not checked.

`form-unknown-field` resolves the form's route like `verb-mismatch` (helper
expression or literal URL) and checks the keys the fields arrive in: form keys
for POST/PUT/PATCH, query keys for GET and DELETE (htmx 4 moves their fields
into the URL). Routes without known keys are skipped. Controls that never submit their name
(`input` of type `button`/`reset`/`image`, `button` of type `button`/`reset`)
are skipped, as are nested forms. Implemented (✅).

Limits, accepted for v1:

- Fields rendered by a nested component call (`@fields()`) are not seen.
- Inputs associated through the `form="id"` attribute, and values added via
  `hx-include` / `hx-vals`, are not considered.
- Dynamic `name={ … }` is skipped.

### html / a11y (Layer 1, ported)

`html/duplicate-attr`, `a11y/img-alt`, `a11y/anchor-href`, `a11y/button-type`,
`a11y/html-lang` — same checks as in templ-lint.

### html project conventions (Layer 1, opt-in)

| Rule | Sev | Checks |
|---|---|---|
| `html/denied-element` ✅ | error | Element whose tag (case-insensitive) is listed in `-deny-elements`. |
| `html/unknown-class` ✅ | error | Static `class="…"` token not defined by any stylesheet in `-classes-from`, with the closest match. Expression values, `templ.KV` and spreads are skipped. |

Both are always registered, so `-disable` and `thx-lint:ignore` accept their
names in every project, but stay silent until their flag is set. Class
selectors are read with a small scanner rather than a CSS parser: the text
before `{` is a selector (unless it starts with `@`), the text before `;` or
`}` is a declaration and skipped. That handles nesting, at-rules and values
like `1.5rem` without a dependency. Escapes are resolved (`.md\:gap-0` →
`md:gap-0`, `.\31 0` → `10`).

templ-lint's `html/void-children` was dropped: it could never fire. The templ
parser never gives a void element children and silently discards void close
tags (`</br>`, `</img>`, …) anywhere, so `<br>oops</br>` parses as `<br>` plus
the text `oops` and renders valid HTML.

## Output

- **text** (default): `file:line:col: severity: message (rule)`, 1-based, as in
  templ-lint. Works with editor problem matchers and `grep`.
- **json**: one array of `{file, line, col, endLine, endCol, severity, rule,
  message}` for CI annotations and tooling.

SARIF is deferred until there is a concrete consumer.

Exit codes: `0` clean or warnings only, `1` at least one error or parse
failure, `2` usage or setup error.

## Configuration

Flags only for v1: `-disable`, `-ext`, `-format`, `-deny-elements`,
`-classes-from`. A config file is
added only once flags stop being enough. `-disable` rejects unknown rule names
(exit `2`), so a typo never leaves a rule silently enabled; `-ext` rejects unknown
extension names the same way, and a stylesheet in `-classes-from` that cannot
be read exits `2` too.

Inline suppression uses a templ Go comment on the line above the element:

```templ
// thx-lint:ignore a11y/img-alt
<img src={ src }/>
```

templ parses `//` and `/* */` inside template bodies into `*parser.GoComment`
nodes and does not render them, unlike `<!-- -->` HTML comments which reach the
client. This is the same mechanism the test fixtures use for `// want`.

Implemented (✅) as:

- Rule names separated by commas and/or spaces; at least one is required, so
  there is no blanket ignore.
- It applies to diagnostics starting on the line directly below the comment
  and, when an element starts there, on the further lines of its opening tag,
  so attributes of a multi-line tag are covered. Children of the element are
  not.
- Unknown rule names are not an error: the diagnostic simply stays visible,
  which makes the typo obvious.

## Testing

- One `testdata/<rule>/` directory per rule, next to the rule package, with
  `.templ` fixtures checked by `linttest.Run`, in the spirit of `analysistest`.
  Expected diagnostics are declared with a Go comment on the line above the
  offending element, listing the expected rule names:

  ```templ
  // want "a11y/img-alt"
  <img src="/logo.png"/>
  ```

  Every diagnostic must be expected and every expectation met. Fixtures include
  the negative cases (valid markup, dynamic values, spreads) without a `want`.
- Layer 2 fixtures live in a fixture module (`testdata/app` with its own
  `go.mod`) containing a `gen.go` in the generator's format. The routetable
  contract test runs the real generator, so generator changes are covered
  too.
- `internal/test` (reference app) must lint clean. It is a separate module
  (`thx.test`), so the root `go test ./...` does not reach it; instead
  `task test` runs `task test-lint-templ`, and the `build-internal` CI job runs
  `go tool thx lint ./web/...` before generating.

## Roadmap

1. **Skeleton.** ✅ CLI dispatcher, port templ-lint engine + html/a11y rules,
   text/json reporters, `-disable`, test harness.
2. **htmx syntax.** ✅ `unknown-attr`, `removed-attr`, `swap-syntax`;
   attribute tables with drift test; inline suppression. `-ext` and extension
   detection followed after step 5.
3. **Route resolution.** ✅ `routetable` (generated `gen.go` parsing),
   `Pass` API; `verb-mismatch`, `literal-route`, `unknown-route`.
4. **Forms.** ✅ Generator key directives, shared decoder key cases
   (`internal/formkeys`); `form-unknown-field`.
5. **Rest.** ✅ `trigger-syntax`, `target-exists`, `query-unknown-param`.

Steps 1–3 are the MVP.

## Out of scope

- **Render-graph target resolution.** Knowing which page a partial is swapped
  into needs a render graph; not worth it for v1. `target-exists` uses the
  project-wide id set instead.
- **Go-side handler analysis** (e.g. `SwapOOB` with a component lacking a root
  `id`). Belongs in a `go/analysis` analyzer runnable from golangci-lint, as a
  separate effort.
- **Auto-fix**, **LSP integration**.
- **"Missing field" checks.** thx has no required-field validation, so an input
  struct field without a matching form input is not detectably wrong.

## Open questions

1. **Extension enablement.** ✅ Answered: detected from the module's `<script>`
   tags, with `-ext` as override (see `htmx/extension-not-loaded`).
2. **Runtime parity.** Should `thx/form-unknown-field` also run as a debug-mode
   runtime assertion, so the decoder and the linter are guaranteed to agree?
3. **templ-lint repo.** ✅ Answered: deleted. `thx lint` covers it completely,
   and its html, a11y and htmx rules also run on templ projects without thx.
