package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type cliFlag struct {
	name string
	kind string
	def  string
	desc string
}

type metricDef struct {
	name string
	unit string
	desc string
}

type appMeta struct {
	flags           []cliFlag
	logLevels       []string
	logLevelEnv     string
	logLevelDefault string
	metrics         []metricDef
	configFlag      string
	configEnv       string
	configDefault   string
	validateFlag    string
}

type routeDef struct {
	pattern        string
	statuses       []int
	readyStatus    int
	notReadyStatus int
}

type webhookResponse struct {
	outcome string
	status  int
}

var httpStatusConstants = map[string]int{
	"StatusOK":                    http.StatusOK,
	"StatusCreated":               http.StatusCreated,
	"StatusAccepted":              http.StatusAccepted,
	"StatusNoContent":             http.StatusNoContent,
	"StatusBadRequest":            http.StatusBadRequest,
	"StatusUnauthorized":          http.StatusUnauthorized,
	"StatusForbidden":             http.StatusForbidden,
	"StatusNotFound":              http.StatusNotFound,
	"StatusMethodNotAllowed":      http.StatusMethodNotAllowed,
	"StatusConflict":              http.StatusConflict,
	"StatusRequestEntityTooLarge": http.StatusRequestEntityTooLarge,
	"StatusUnprocessableEntity":   http.StatusUnprocessableEntity,
	"StatusTooManyRequests":       http.StatusTooManyRequests,
	"StatusInternalServerError":   http.StatusInternalServerError,
	"StatusBadGateway":            http.StatusBadGateway,
	"StatusServiceUnavailable":    http.StatusServiceUnavailable,
	"StatusGatewayTimeout":        http.StatusGatewayTimeout,
}

var httpMethodConstants = map[string]string{
	"MethodGet":     http.MethodGet,
	"MethodHead":    http.MethodHead,
	"MethodPost":    http.MethodPost,
	"MethodPut":     http.MethodPut,
	"MethodPatch":   http.MethodPatch,
	"MethodDelete":  http.MethodDelete,
	"MethodConnect": http.MethodConnect,
	"MethodOptions": http.MethodOptions,
	"MethodTrace":   http.MethodTrace,
}

var slogLevelConstants = map[string]string{
	"LevelDebug": "debug",
	"LevelInfo":  "info",
	"LevelWarn":  "warn",
	"LevelError": "error",
}

func generateCLIAndEndpointsReference(root string, app appMeta) ([]byte, error) {
	serverPath := filepath.Join(root, "internal", "server", "server.go")
	webhookPath := filepath.Join(root, "internal", "webhook", "handler.go")
	metricsPath := filepath.Join(root, "internal", "relay", "metrics.go")
	relayPath := filepath.Join(root, "internal", "relay", "relay.go")
	destPath := filepath.Join(root, "internal", "relay", "destination.go")

	flags, logLevels, appMetrics := app.flags, app.logLevels, app.metrics
	healthRoutes, err := parseHealthRoutes(serverPath)
	if err != nil {
		return nil, err
	}
	webhookMethod, webhookOutcomes, webhookResponses, webhookMetrics, err := parseWebhookSource(webhookPath)
	if err != nil {
		return nil, err
	}
	relayOutcomes, relayMetrics, err := parseRelayMetricsSource(metricsPath)
	if err != nil {
		return nil, err
	}
	dlqHeaders, err := parseDLQHeaders(relayPath)
	if err != nil {
		return nil, err
	}
	outboundSubjectHeader, err := parseHTTPSubjectHeader(destPath)
	if err != nil {
		return nil, err
	}

	b := newPage("Command line, endpoints, and telemetry reference", "internal/app/app.go, internal/server/server.go, internal/webhook/handler.go, internal/relay/destination.go, internal/relay/metrics.go, and internal/relay/relay.go")
	b.WriteString("This reference describes Trowel's command-line flags, environment variables, signals, exit codes, HTTP endpoints, webhook responses, outbound destination contracts, dead-letter headers, and OpenTelemetry metrics.\n\n")

	b.WriteString("## Synopsis\n\n")
	fmt.Fprintf(b, "```text\n%s\n```\n\n", formatSynopsis(flags))

	b.WriteString("## Flags\n\n")
	b.WriteString("| Flag | Type | Default | Description |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, f := range flags {
		fmt.Fprintf(b, "| `-%s` | `%s` | %s | %s |\n", f.name, f.kind, f.def, escapeCell(f.desc))
	}
	b.WriteString("\n")

	b.WriteString("## Environment variables\n\n")
	b.WriteString("| Variable | Accepted values | Default | Purpose |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(b, "| `%s` | file path | `%s` | Path to the YAML configuration file when `-%s` is omitted. |\n", app.configEnv, app.configDefault, app.configFlag)
	fmt.Fprintf(b, "| `%s` | %s | `%s` | JSON log level written to stderr and exported when OpenTelemetry logs are enabled. |\n", app.logLevelEnv, formatCodeList(logLevels), app.logLevelDefault)
	b.WriteString("| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://...` or `https://...` | unset | Enables OTLP export for traces, metrics, and logs. The URL scheme selects TLS (`https://`) or plaintext (`http://`). |\n")
	b.WriteString("| `OTEL_EXPORTER_OTLP_<SIGNAL>_ENDPOINT` | `http://...` or `https://...` | unset | Enables OTLP export for one signal (`TRACES`, `METRICS`, or `LOGS`). |\n")
	b.WriteString("| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf`, `grpc` | `http/protobuf` | OTLP transport protocol. |\n")
	b.WriteString("| `OTEL_<SIGNAL>_EXPORTER` | `otlp`, `console`, `none` (plus `prometheus` for `METRICS`) | unset | Selects the exporter for `TRACES`, `METRICS`, or `LOGS`. |\n")
	b.WriteString("| `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES` | string / key-value pairs | `trowel` | OpenTelemetry resource attributes. |\n")
	b.WriteString("| `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG` | OpenTelemetry sampler | `parentbased_always_on` | Trace sampling policy. |\n")
	b.WriteString("| `OTEL_SDK_DISABLED` | `true`, `false` | `false` | Disables all OpenTelemetry export when set to `true`. |\n")
	b.WriteString("| `OTEL_GO_X_HTTP_METRICS_OPTIN` | comma-separated metric names | unset | Opts into optional HTTP body-size metrics (`http.client.request.body.size`, `http.server.request.body.size`, `http.server.response.body.size`). |\n")
	b.WriteString("| `OTEL_GO_X_HTTP_METRIC_ATTRIBUTES_OPTIN` | `url.scheme` | unset | Enables the optional `url.scheme` attribute on HTTP client metrics. |\n\n")

	b.WriteString("## Exit codes and signals\n\n")
	b.WriteString("| Code / signal | Meaning |\n")
	b.WriteString("| --- | --- |\n")
	fmt.Fprintf(b, "| Exit `0` | Clean shutdown or valid configuration (`-%s`). |\n", app.validateFlag)
	b.WriteString("| Exit `1` | Telemetry setup, OpenBao or Vault resolution, startup, or runtime failure. |\n")
	b.WriteString("| Exit `2` | Invalid command-line flags or configuration load/validation error. |\n")
	b.WriteString("| `SIGHUP` | Reloads the configuration file, `conf.d` snippets, and `*_file`/`*_vault` secrets even when file contents did not change. |\n")
	b.WriteString("| `SIGINT`, `SIGTERM` | Stops accepting HTTP requests, stops consumers and cancels in-flight delivery contexts (so an active HTTP or command delivery can be interrupted, unlike hot reload which lets replaced generations finish in-flight deliveries), drains the HTTP server and NATS connections, flushes telemetry (up to 5s), and exits `0`. |\n\n")

	b.WriteString("## HTTP endpoints\n\n")
	b.WriteString("Health endpoints are served on the same `server.listen` listener as configured webhook paths.\n\n")
	b.WriteString("| Route | Status codes | Behavior |\n")
	b.WriteString("| --- | --- | --- |\n")
	for _, r := range healthRoutes {
		codes := formatIntCodeList(r.statuses)
		switch r.pattern {
		case "GET /healthz":
			fmt.Fprintf(b, "| `GET /healthz` | %s | Returns `ok` while the HTTP server process is running. |\n", codes)
		case "GET /readyz":
			if r.readyStatus == 0 || r.notReadyStatus == 0 {
				return nil, fmt.Errorf("route GET /readyz in %s must expose both ready and not-ready HTTP status codes", serverPath)
			}
			fmt.Fprintf(b, "| `GET /readyz` | %s | Startup and shutdown lifecycle flag: `App.Run` marks the server ready before starting the HTTP listener, so callers receive `%d ready` once the listener is serving and `%d not ready` while it shuts down. It does not flip on rejected reloads or later NATS disconnects. |\n", codes, r.readyStatus, r.notReadyStatus)
		default:
			fmt.Fprintf(b, "| `%s` | %s | Built-in server route. |\n", r.pattern, codes)
		}
	}

	webhookStatusSet := map[int]bool{}
	var webhookStatusList []int
	successStatus := 0
	for _, wr := range webhookResponses {
		if !webhookStatusSet[wr.status] {
			webhookStatusSet[wr.status] = true
			webhookStatusList = append(webhookStatusList, wr.status)
		}
		if wr.outcome == "published" {
			successStatus = wr.status
		}
	}
	sort.Ints(webhookStatusList)
	fmt.Fprintf(b, "| `%s <webhooks[].path>` | %s | Verifies, optionally transforms, expands the subject template, and returns `%d` after JetStream acknowledges the publish. |\n\n", webhookMethod, formatIntCodeList(webhookStatusList), successStatus)

	b.WriteString("### Webhook HTTP status codes\n\n")
	b.WriteString("| Status | Metric outcome (`trowel.outcome`) | Cause |\n")
	b.WriteString("| --- | --- | --- |\n")
	causeByOutcome := map[string]string{
		"published":          "Message published and acknowledged by JetStream.",
		"bad_request":        "Request body could not be read.",
		"unauthorized":       "Inbound signature or static token verification failed.",
		"method_not_allowed": fmt.Sprintf("Request method was not `%s` (response sets `Allow: %s`).", webhookMethod, webhookMethod),
		"too_large":          "Request body exceeded `max_body_bytes`.",
		"transform_failed":   "Inbound JSONata header or payload transform failed.",
		"subject_failed":     "Subject template referenced a missing header or payload field.",
		"publish_failed":     "JetStream publish failed (for example, no stream covers the expanded subject).",
	}
	statusByOutcome := map[string]int{}
	for _, wr := range webhookResponses {
		statusByOutcome[wr.outcome] = wr.status
	}
	for _, outcome := range webhookOutcomes {
		cause, ok := causeByOutcome[outcome]
		if !ok {
			return nil, fmt.Errorf("undocumented webhook outcome constant %q in %s", outcome, webhookPath)
		}
		code, ok := statusByOutcome[outcome]
		if !ok {
			return nil, fmt.Errorf("no HTTP status code found in serve() for webhook outcome %q in %s", outcome, webhookPath)
		}
		fmt.Fprintf(b, "| `%d %s` | `%s` | %s |\n", code, http.StatusText(code), outcome, cause)
	}
	b.WriteString("\n")

	b.WriteString("## Outbound HTTP destination contract\n\n")
	b.WriteString("HTTP destinations send the message payload as the request body (following redirects via Go's default `http.Client` policy and checking the final status for `2xx`) with headers applied in this order:\n\n")
	b.WriteString("| Header | Value |\n")
	b.WriteString("| --- | --- |\n")
	b.WriteString("| Relayed message headers | Copied from the message after transport and configured static-verification header filtering (or replaced by `transform.headers`). |\n")
	b.WriteString("| Static `http.headers` | Configured static key/value pairs, overriding relayed headers of the same name. |\n")
	fmt.Fprintf(b, "| `%s` | Full NATS subject of the delivered message (overrides any relayed or static `%s`). |\n", outboundSubjectHeader, outboundSubjectHeader)
	b.WriteString("| Outbound signing headers | Set by `http.sign` (`hmac`, `ed25519`, or `static`) over the final payload. |\n")
	b.WriteString("| `traceparent`, `tracestate`, `baggage` | W3C trace context injected by OpenTelemetry HTTP transport instrumentation. |\n\n")

	b.WriteString("## Command destination environment contract\n\n")
	b.WriteString("Command destinations inherit Trowel's process environment (`os.Environ()`), then append configured `command.env` entries, `RELAY_SUBJECT`, and `<env_prefix><HEADER_NAME>` entries in that order (later entries override earlier ones). Before starting the child, Trowel strips any inherited or `command.env`-configured `TRACEPARENT`, `TRACESTATE`, and `BAGGAGE` variables and injects replacements only when the active trace or baggage context supplies them (otherwise those variables are absent).\n\n")
	b.WriteString("| Variable | Value |\n")
	b.WriteString("| --- | --- |\n")
	b.WriteString("| Process environment & `command.env` | Inherited Trowel environment variables followed by static `command.env` overrides. |\n")
	b.WriteString("| `RELAY_SUBJECT` | Full NATS subject of the delivered message. |\n")
	b.WriteString("| `<env_prefix><HEADER_NAME>` | Each relayed message header (after transport and configured static-verification header filtering), with the header name upper-cased, non-alphanumeric characters replaced by `_`, repeated header values joined by `, `, and default prefix `RELAY_HEADER_`. |\n")
	b.WriteString("| `TRACEPARENT`, `TRACESTATE`, `BAGGAGE` | W3C trace context injected only when present on the active delivery context; inherited or `command.env` values for these names are always removed first. |\n\n")

	b.WriteString("## Dead-letter headers\n\n")
	b.WriteString("When a message exhausts `max_deliver` or fails a relay transform and `dlq_subject` is set, Trowel attempts a best-effort publish of the original payload to `dlq_subject` with these headers, then terminates the message even if the dead-letter publish fails (so a full or unavailable DLQ cannot stall the consumer):\n\n")
	b.WriteString("| Header | Meaning |\n")
	b.WriteString("| --- | --- |\n")
	dlqDesc := map[string]string{
		"Relay-Origin-Subject":  "Original NATS subject of the failed message.",
		"Relay-Origin-Stream":   "JetStream stream name the message came from.",
		"Relay-Origin-Sequence": "Stream sequence number of the original message.",
		"Relay-Name":            "Configured `subjects[].name` relay identifier.",
		"Relay-Destination":     "Configured `destinations[].name` destination identifier.",
		"Relay-Attempts":        "Delivery attempt count at termination.",
		"Relay-Error":           "Single-line failure summary (truncated at 1024 bytes; HTTP URLs use display redaction).",
		"Relay-Failed-At":       "UTC RFC3339 timestamp when the message was dead-lettered.",
	}
	for _, hdr := range dlqHeaders {
		desc, ok := dlqDesc[hdr]
		if !ok {
			return nil, fmt.Errorf("undocumented dead-letter header %q in %s", hdr, relayPath)
		}
		fmt.Fprintf(b, "| `%s` | %s |\n", hdr, desc)
	}
	b.WriteString("\n")

	b.WriteString("## OpenTelemetry metrics and spans\n\n")
	b.WriteString("Instrumentation scope: `github.com/wyrd-company/trowel`.\n\n")
	b.WriteString("| Metric | Unit | Description | Outcome values |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	allMetrics := append(append([]metricDef{}, webhookMetrics...), relayMetrics...)
	allMetrics = append(allMetrics, appMetrics...)
	for _, m := range allMetrics {
		outcomes := ""
		switch m.name {
		case "trowel.webhook.requests":
			outcomes = formatCodeList(webhookOutcomes)
		case "trowel.relay.deliveries", "trowel.relay.delivery.duration":
			outcomes = formatCodeList(relayOutcomes)
		case "trowel.relay.dead_letters":
			outcomes = "`published`, `failed`"
		case "trowel.config.reloads":
			outcomes = "`applied`, `failed`"
		default:
			return nil, fmt.Errorf("undocumented metric %q", m.name)
		}
		fmt.Fprintf(b, "| `%s` | `%s` | %s | %s |\n", m.name, m.unit, escapeCell(m.desc), outcomes)
	}
	b.WriteString("\n")

	fmt.Fprintf(b, "Trowel also emits `go.*` runtime metrics and `otelhttp` HTTP server/client request duration metrics. Server HTTP spans omit query strings, and spans follow one trace across `%s <path>` (server), `send <subject template>` (producer), `process <subject>` (consumer), `HTTP <method>` (client), and `send <dlq_subject>` (producer). For setup and central/satellite tracing, see [Export telemetry and replay dead letters](../monitor-and-handle-dead-letters.md) and [Delivery guarantees, dead letters, and telemetry](../delivery-and-telemetry.md).\n", webhookMethod)

	return b.Bytes(), nil
}

var nonRegistrationFlagSetMethods = map[string]bool{
	"Parse":         true,
	"SetOutput":     true,
	"Usage":         true,
	"Args":          true,
	"Arg":           true,
	"NArg":          true,
	"NFlag":         true,
	"Parsed":        true,
	"Visit":         true,
	"VisitAll":      true,
	"Lookup":        true,
	"Set":           true,
	"PrintDefaults": true,
}

func parseAppSource(filename string) (appMeta, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return appMeta{}, fmt.Errorf("parse %s: %w", filename, err)
	}
	var meta appMeta
	var levels []string
	var parseErr error
	boolVarToFlag := map[string]string{}
	var validateCandidates []string

	ast.Inspect(file, func(n ast.Node) bool {
		if parseErr != nil {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Lhs) == 1 && len(x.Rhs) == 1 {
				if id, ok := x.Lhs[0].(*ast.Ident); ok {
					if call, ok := x.Rhs[0].(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Bool" && len(call.Args) == 3 {
							if fsID, ok := sel.X.(*ast.Ident); ok && fsID.Name == "fs" {
								if flagName, ok := stringLit(call.Args[0]); ok {
									boolVarToFlag[id.Name] = flagName
								}
							}
						}
					}
				}
			}
		case *ast.IfStmt:
			if star, ok := x.Cond.(*ast.StarExpr); ok {
				if id, ok := star.X.(*ast.Ident); ok {
					if flagName, ok := boolVarToFlag[id.Name]; ok && blockExitsZeroWithConfigValid(x.Body) {
						validateCandidates = append(validateCandidates, flagName)
					}
				}
			}
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "fs" {
				if nonRegistrationFlagSetMethods[sel.Sel.Name] {
					return true
				}
				switch sel.Sel.Name {
				case "String":
					if len(x.Args) != 3 {
						parseErr = fmt.Errorf("%s: unexpected fs.String arity %d", filename, len(x.Args))
						return false
					}
					name, ok1 := stringLit(x.Args[0])
					desc, ok2 := stringLit(x.Args[2])
					if !ok1 || !ok2 {
						parseErr = fmt.Errorf("%s: fs.String must use string literals for name and description", filename)
						return false
					}
					def := ""
					if call, ok := x.Args[1].(*ast.CallExpr); ok && len(call.Args) == 2 {
						envKey, _ := stringLit(call.Args[0])
						defVal, _ := stringLit(call.Args[1])
						if envKey == "" || defVal == "" {
							parseErr = fmt.Errorf("%s: fs.String default helper for %q must use string literals", filename, name)
							return false
						}
						def = fmt.Sprintf("`%s` (or `%s`)", defVal, envKey)
						if name == "config" {
							meta.configFlag = name
							meta.configEnv = envKey
							meta.configDefault = defVal
						}
					} else if lit, ok := stringLit(x.Args[1]); ok {
						def = "`" + lit + "`"
						if name == "config" {
							meta.configFlag = name
							meta.configDefault = lit
						}
					} else {
						parseErr = fmt.Errorf("%s: unsupported default expression for fs.String %q", filename, name)
						return false
					}
					meta.flags = append(meta.flags, cliFlag{name: name, kind: "string", def: def, desc: desc})
				case "Bool":
					if len(x.Args) != 3 {
						parseErr = fmt.Errorf("%s: unexpected fs.Bool arity %d", filename, len(x.Args))
						return false
					}
					name, ok1 := stringLit(x.Args[0])
					desc, ok2 := stringLit(x.Args[2])
					if !ok1 || !ok2 {
						parseErr = fmt.Errorf("%s: fs.Bool must use string literals for name and description", filename)
						return false
					}
					def := "`false`"
					if bIdent, ok := x.Args[1].(*ast.Ident); ok {
						def = "`" + bIdent.Name + "`"
					}
					meta.flags = append(meta.flags, cliFlag{name: name, kind: "bool", def: def, desc: desc})
				default:
					parseErr = fmt.Errorf("%s: unsupported flag registration fs.%s; extend internal/docgen/cli.go to document it", filename, sel.Sel.Name)
					return false
				}
			}
			if sel.Sel.Name == "Int64Counter" || sel.Sel.Name == "Float64Histogram" {
				if m, ok := parseMetricCall(x); ok {
					meta.metrics = append(meta.metrics, m)
				}
			}
		case *ast.FuncDecl:
			if x.Name.Name == "logLevel" {
				if nStmts := len(x.Body.List); nStmts > 0 {
					if ret, ok := x.Body.List[nStmts-1].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
						if sel, ok := ret.Results[0].(*ast.SelectorExpr); ok {
							if id, ok := sel.X.(*ast.Ident); ok && id.Name == "slog" {
								if lv, ok := slogLevelConstants[sel.Sel.Name]; ok {
									meta.logLevelDefault = lv
								} else {
									parseErr = fmt.Errorf("%s: unknown slog level constant slog.%s", filename, sel.Sel.Name)
									return false
								}
							}
						}
					}
				}
				ast.Inspect(x.Body, func(n ast.Node) bool {
					switch y := n.(type) {
					case *ast.CallExpr:
						if sel, ok := y.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Getenv" && len(y.Args) == 1 {
							if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" {
								if envName, ok := stringLit(y.Args[0]); ok {
									meta.logLevelEnv = envName
								}
							}
						}
					case *ast.CaseClause:
						for _, expr := range y.List {
							if s, ok := stringLit(expr); ok {
								levels = append(levels, s)
							}
						}
					}
					return true
				})
			}
		}
		return true
	})

	if parseErr != nil {
		return appMeta{}, parseErr
	}
	if len(meta.flags) == 0 {
		return appMeta{}, fmt.Errorf("no CLI flags found in %s", filename)
	}
	if meta.configFlag == "" || meta.configEnv == "" || meta.configDefault == "" {
		return appMeta{}, fmt.Errorf("config flag metadata not found in %s", filename)
	}
	if len(validateCandidates) != 1 {
		return appMeta{}, fmt.Errorf("expected exactly 1 validation bool branch returning 0 in %s, found %d (%v)", filename, len(validateCandidates), validateCandidates)
	}
	meta.validateFlag = validateCandidates[0]
	if meta.logLevelEnv == "" {
		return appMeta{}, fmt.Errorf("log level environment variable not found in logLevel() in %s", filename)
	}
	if meta.logLevelDefault == "" {
		return appMeta{}, fmt.Errorf("default log level return not found in logLevel() in %s", filename)
	}
	levelSet := map[string]bool{meta.logLevelDefault: true}
	for _, lv := range levels {
		levelSet[lv] = true
	}
	var orderedLevels []string
	for _, lv := range []string{"debug", "info", "warn", "error"} {
		if levelSet[lv] {
			orderedLevels = append(orderedLevels, lv)
			delete(levelSet, lv)
		}
	}
	for _, lv := range levels {
		if levelSet[lv] {
			orderedLevels = append(orderedLevels, lv)
			delete(levelSet, lv)
		}
	}
	meta.logLevels = orderedLevels
	return meta, nil
}

func blockExitsZeroWithConfigValid(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	returnsZero := false
	mentionsConfigValid := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt:
			if len(x.Results) == 1 {
				if lit, ok := x.Results[0].(*ast.BasicLit); ok && lit.Kind == token.INT && lit.Value == "0" {
					returnsZero = true
				}
			}
		case *ast.BasicLit:
			if s, ok := stringLit(x); ok && strings.Contains(strings.ToLower(s), "config valid") {
				mentionsConfigValid = true
			}
		}
		return true
	})
	return returnsZero && mentionsConfigValid
}

func formatSynopsis(flags []cliFlag) string {
	parts := []string{"trowel"}
	for _, f := range flags {
		if f.kind == "bool" {
			parts = append(parts, fmt.Sprintf("[-%s]", f.name))
		} else {
			placeholder := "VALUE"
			if f.name == "config" {
				placeholder = "PATH"
			}
			parts = append(parts, fmt.Sprintf("[-%s %s]", f.name, placeholder))
		}
	}
	return strings.Join(parts, " ")
}

func parseHealthRoutes(filename string) ([]routeDef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var routes []routeDef
	var parseErr error
	ast.Inspect(file, func(n ast.Node) bool {
		if parseErr != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" {
			return true
		}
		pattern, ok := stringLit(call.Args[0])
		if !ok {
			return true
		}
		statuses, writeHeaderStatus, errorStatus, err := extractRouteHTTPStatuses(call.Args[1], filename)
		if err != nil {
			parseErr = err
			return false
		}
		if len(statuses) == 0 {
			parseErr = fmt.Errorf("%s: route %q writes no recognized HTTP status code", filename, pattern)
			return false
		}
		routes = append(routes, routeDef{
			pattern:        pattern,
			statuses:       statuses,
			readyStatus:    writeHeaderStatus,
			notReadyStatus: errorStatus,
		})
		return true
	})
	if parseErr != nil {
		return nil, parseErr
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("no health routes found in %s", filename)
	}
	return routes, nil
}

func extractRouteHTTPStatuses(node ast.Node, filename string) ([]int, int, int, error) {
	seen := map[int]bool{}
	var codes []int
	writeHeaderStatus := 0
	errorStatus := 0
	var parseErr error
	ast.Inspect(node, func(n ast.Node) bool {
		if parseErr != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		var statusArg ast.Expr
		isError := false
		switch sel.Sel.Name {
		case "WriteHeader":
			if len(call.Args) == 1 {
				statusArg = call.Args[0]
			}
		case "Error":
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "http" && len(call.Args) == 3 {
				statusArg = call.Args[2]
				isError = true
			}
		default:
			return true
		}
		code, err := resolveHTTPStatusExpr(statusArg, filename)
		if err != nil {
			parseErr = err
			return false
		}
		if isError {
			errorStatus = code
		} else {
			writeHeaderStatus = code
		}
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
		return true
	})
	if parseErr != nil {
		return nil, 0, 0, parseErr
	}
	sort.Ints(codes)
	return codes, writeHeaderStatus, errorStatus, nil
}

func extractHTTPStatuses(node ast.Node, filename string) ([]int, error) {
	codes, _, _, err := extractRouteHTTPStatuses(node, filename)
	return codes, err
}

func resolveHTTPStatusExpr(expr ast.Expr, filename string) (int, error) {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && id.Name == "http" {
			if code, ok := httpStatusConstants[e.Sel.Name]; ok {
				return code, nil
			}
			return 0, fmt.Errorf("%s: unknown http status constant http.%s; add it to internal/docgen/cli.go", filename, e.Sel.Name)
		}
	case *ast.BasicLit:
		if e.Kind == token.INT {
			code, err := strconv.Atoi(e.Value)
			if err != nil {
				return 0, err
			}
			return code, nil
		}
	}
	return 0, fmt.Errorf("%s: unsupported HTTP status expression %T", filename, expr)
}

func parseWebhookSource(filename string) (string, []string, []webhookResponse, []metricDef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	outcomesByIdent := map[string]string{}
	var outcomes []string
	var metrics []metricDef
	var serveDecl *ast.FuncDecl

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			for i, name := range x.Names {
				if strings.HasPrefix(name.Name, "outcome") && i < len(x.Values) {
					if val, ok := stringLit(x.Values[i]); ok {
						outcomes = append(outcomes, val)
						outcomesByIdent[name.Name] = val
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Int64Counter" || sel.Sel.Name == "Float64Histogram") {
				if m, ok := parseMetricCall(x); ok {
					metrics = append(metrics, m)
				}
			}
		case *ast.FuncDecl:
			if x.Name.Name == "serve" && x.Recv != nil {
				serveDecl = x
			}
		}
		return true
	})

	if serveDecl == nil {
		return "", nil, nil, nil, fmt.Errorf("serve method not found in %s", filename)
	}

	guardMethod, allowMethod, err := extractWebhookMethod(serveDecl, filename)
	if err != nil {
		return "", nil, nil, nil, err
	}
	if guardMethod != allowMethod {
		return "", nil, nil, nil, fmt.Errorf("%s: webhook method guard (%s) disagrees with Allow header (%s)", filename, guardMethod, allowMethod)
	}

	var responses []webhookResponse
	var walkBlock func(stmts []ast.Stmt) error
	walkBlock = func(stmts []ast.Stmt) error {
		lastStatus := 0
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *ast.ExprStmt:
				codes, err := extractHTTPStatuses(s.X, filename)
				if err != nil {
					return err
				}
				if len(codes) == 1 {
					lastStatus = codes[0]
				}
			case *ast.IfStmt:
				if err := walkBlock(s.Body.List); err != nil {
					return err
				}
				if s.Else != nil {
					switch el := s.Else.(type) {
					case *ast.BlockStmt:
						if err := walkBlock(el.List); err != nil {
							return err
						}
					case *ast.IfStmt:
						if err := walkBlock([]ast.Stmt{el}); err != nil {
							return err
						}
					}
				}
			case *ast.ReturnStmt:
				if len(s.Results) != 1 {
					continue
				}
				id, ok := s.Results[0].(*ast.Ident)
				if !ok {
					continue
				}
				outcome, ok := outcomesByIdent[id.Name]
				if !ok {
					return fmt.Errorf("%s: serve() returns unknown outcome identifier %s", filename, id.Name)
				}
				if lastStatus == 0 {
					return fmt.Errorf("%s: serve() returns %s without a preceding HTTP status write", filename, id.Name)
				}
				responses = append(responses, webhookResponse{outcome: outcome, status: lastStatus})
			}
		}
		return nil
	}
	if err := walkBlock(serveDecl.Body.List); err != nil {
		return "", nil, nil, nil, err
	}
	return guardMethod, outcomes, responses, metrics, nil
}

func resolveHTTPMethodExpr(expr ast.Expr, filename string) (string, error) {
	if s, ok := stringLit(expr); ok && s != "" {
		return s, nil
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == "http" {
			if m, ok := httpMethodConstants[sel.Sel.Name]; ok {
				return m, nil
			}
			return "", fmt.Errorf("%s: unknown http method constant http.%s; add it to internal/docgen/cli.go", filename, sel.Sel.Name)
		}
	}
	return "", fmt.Errorf("%s: unsupported HTTP method expression %T", filename, expr)
}

func extractWebhookMethod(serveDecl *ast.FuncDecl, filename string) (string, string, error) {
	var guardMethod, allowMethod string
	var parseErr error
	ast.Inspect(serveDecl.Body, func(n ast.Node) bool {
		if parseErr != nil {
			return false
		}
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if x.Op == token.NEQ {
				if sel, ok := x.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Method" {
					m, err := resolveHTTPMethodExpr(x.Y, filename)
					if err != nil {
						parseErr = err
						return false
					}
					guardMethod = m
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Set" && len(x.Args) == 2 {
				if hdr, ok := stringLit(x.Args[0]); ok && strings.EqualFold(hdr, "Allow") {
					m, err := resolveHTTPMethodExpr(x.Args[1], filename)
					if err != nil {
						parseErr = err
						return false
					}
					allowMethod = m
				}
			}
		}
		return true
	})
	if parseErr != nil {
		return "", "", parseErr
	}
	if guardMethod == "" || allowMethod == "" {
		return "", "", fmt.Errorf("%s: serve() must check r.Method and set the Allow header", filename)
	}
	return guardMethod, allowMethod, nil
}

func parseHTTPSubjectHeader(filename string) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", filename, err)
	}
	var found string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Set" {
			return true
		}
		if hdr, ok := stringLit(call.Args[0]); ok {
			if argSel, ok := call.Args[1].(*ast.SelectorExpr); ok && argSel.Sel.Name == "Subject" {
				found = hdr
			}
		}
		return true
	})
	if found == "" {
		return "", fmt.Errorf("outbound subject header not found in %s", filename)
	}
	return found, nil
}

func parseRelayMetricsSource(filename string) ([]string, []metricDef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var outcomes []string
	var metrics []metricDef
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			for i, name := range x.Names {
				if strings.HasPrefix(name.Name, "outcome") && i < len(x.Values) {
					if val, ok := stringLit(x.Values[i]); ok {
						outcomes = append(outcomes, val)
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Int64Counter" || sel.Sel.Name == "Float64Histogram") {
				if m, ok := parseMetricCall(x); ok {
					metrics = append(metrics, m)
				}
			}
		}
		return true
	})
	return outcomes, metrics, nil
}

func parseDLQHeaders(filename string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var headers []string
	seen := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Set" {
			return true
		}
		if hdr, ok := stringLit(call.Args[0]); ok && strings.HasPrefix(hdr, "Relay-") && !seen[hdr] {
			seen[hdr] = true
			headers = append(headers, hdr)
		}
		return true
	})
	if len(headers) == 0 {
		return nil, fmt.Errorf("no Relay-* headers found in %s", filename)
	}
	return headers, nil
}

func parseMetricCall(call *ast.CallExpr) (metricDef, bool) {
	if len(call.Args) == 0 {
		return metricDef{}, false
	}
	name, ok := stringLit(call.Args[0])
	if !ok {
		return metricDef{}, false
	}
	m := metricDef{name: name}
	for _, arg := range call.Args[1:] {
		c, ok := arg.(*ast.CallExpr)
		if !ok || len(c.Args) != 1 {
			continue
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		val, ok := stringLit(c.Args[0])
		if !ok {
			continue
		}
		switch sel.Sel.Name {
		case "WithUnit":
			m.unit = val
		case "WithDescription":
			m.desc = val
		}
	}
	return m, true
}

func stringLit(expr ast.Expr) (string, bool) {
	bl, ok := expr.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(bl.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

func formatCodeList(items []string) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = "`" + item + "`"
	}
	return strings.Join(out, ", ")
}

func formatIntCodeList(items []int) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = fmt.Sprintf("`%d`", item)
	}
	return strings.Join(out, ", ")
}
