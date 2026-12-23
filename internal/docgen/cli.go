package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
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

func generateCLIAndEndpointsReference(root string) ([]byte, error) {
	appPath := filepath.Join(root, "internal", "app", "app.go")
	serverPath := filepath.Join(root, "internal", "server", "server.go")
	webhookPath := filepath.Join(root, "internal", "webhook", "handler.go")
	metricsPath := filepath.Join(root, "internal", "relay", "metrics.go")
	relayPath := filepath.Join(root, "internal", "relay", "relay.go")

	flags, logLevels, appMetrics, err := parseAppSource(appPath)
	if err != nil {
		return nil, err
	}
	healthRoutes, err := parseHealthRoutes(serverPath)
	if err != nil {
		return nil, err
	}
	webhookOutcomes, webhookMetrics, err := parseWebhookSource(webhookPath)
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

	b := newPage("Command line, endpoints, and telemetry reference", "internal/app/app.go, internal/server/server.go, internal/webhook/handler.go, internal/relay/metrics.go, and internal/relay/relay.go")
	b.WriteString("This reference describes Trowel's command-line flags, environment variables, signals, exit codes, HTTP endpoints, webhook responses, dead-letter headers, and OpenTelemetry metrics.\n\n")

	b.WriteString("## Synopsis\n\n")
	b.WriteString("```text\ntrowel [-config PATH] [-validate]\n```\n\n")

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
	b.WriteString("| `TROWEL_CONFIG` | file path | `config.yml` | Path to the YAML configuration file when `-config` is omitted. |\n")
	fmt.Fprintf(b, "| `TROWEL_LOG_LEVEL` | %s | `info` | JSON log level written to stderr and exported when OpenTelemetry logs are enabled. |\n", formatCodeList(logLevels))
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
	b.WriteString("| Exit `0` | Clean shutdown or valid configuration (`-validate`). |\n")
	b.WriteString("| Exit `1` | Telemetry setup, OpenBao or Vault resolution, startup, or runtime failure. |\n")
	b.WriteString("| Exit `2` | Invalid command-line flags or configuration load/validation error. |\n")
	b.WriteString("| `SIGHUP` | Reloads the configuration file, `conf.d` snippets, and `*_file`/`*_vault` secrets even when file contents did not change. |\n")
	b.WriteString("| `SIGINT`, `SIGTERM` | Stops accepting HTTP requests, drains consumers and NATS connections, flushes telemetry (up to 5s), and exits `0`. |\n\n")

	b.WriteString("## HTTP endpoints\n\n")
	b.WriteString("Health endpoints are served on the same `server.listen` listener as configured webhook paths.\n\n")
	b.WriteString("| Route | Status codes | Behavior |\n")
	b.WriteString("| --- | --- | --- |\n")
	for _, r := range healthRoutes {
		switch r {
		case "GET /healthz":
			b.WriteString("| `GET /healthz` | `200` | Returns `ok` while the HTTP server process is running. |\n")
		case "GET /readyz":
			b.WriteString("| `GET /readyz` | `200`, `503` | Returns `200 ready` once NATS is connected and every durable consumer is running; otherwise `503 not ready`. |\n")
		default:
			fmt.Fprintf(b, "| `%s` | `200` | Built-in server route. |\n", r)
		}
	}
	b.WriteString("| `POST <webhooks[].path>` | `202`, `400`, `401`, `405`, `413`, `422`, `503` | Verifies, optionally transforms, expands the subject template, and returns `202` after JetStream acknowledges the publish. |\n\n")

	b.WriteString("### Webhook HTTP status codes\n\n")
	b.WriteString("| Status | Metric outcome (`trowel.outcome`) | Cause |\n")
	b.WriteString("| --- | --- | --- |\n")
	statusTable := map[string][2]string{
		"published":          {"`202 Accepted`", "Message published and acknowledged by JetStream."},
		"bad_request":        {"`400 Bad Request`", "Request body could not be read."},
		"unauthorized":       {"`401 Unauthorized`", "Inbound signature or static token verification failed."},
		"method_not_allowed": {"`405 Method Not Allowed`", "Request method was not `POST` (response sets `Allow: POST`)."},
		"too_large":          {"`413 Request Entity Too Large`", "Request body exceeded `max_body_bytes`."},
		"transform_failed":   {"`422 Unprocessable Entity`", "Inbound JSONata header or payload transform failed."},
		"subject_failed":     {"`422 Unprocessable Entity`", "Subject template referenced a missing header or payload field."},
		"publish_failed":     {"`503 Service Unavailable`", "JetStream publish failed (for example, no stream covers the expanded subject)."},
	}
	for _, outcome := range webhookOutcomes {
		row, ok := statusTable[outcome]
		if !ok {
			return nil, fmt.Errorf("undocumented webhook outcome constant %q in %s", outcome, webhookPath)
		}
		fmt.Fprintf(b, "| %s | `%s` | %s |\n", row[0], outcome, row[1])
	}
	b.WriteString("\n")

	b.WriteString("## Command destination environment contract\n\n")
	b.WriteString("| Variable | Value |\n")
	b.WriteString("| --- | --- |\n")
	b.WriteString("| `RELAY_SUBJECT` | Full NATS subject of the delivered message. |\n")
	b.WriteString("| `<env_prefix><HEADER_NAME>` | Each relayed message header, with the header name upper-cased and non-alphanumeric characters replaced by `_` (default prefix `RELAY_HEADER_`). |\n")
	b.WriteString("| `TRACEPARENT`, `TRACESTATE`, `BAGGAGE` | W3C trace context for the current delivery attempt, overriding inherited or `command.env` values. |\n\n")

	b.WriteString("## Dead-letter headers\n\n")
	b.WriteString("When a message exhausts `max_deliver` or fails a relay transform and `dlq_subject` is set, Trowel publishes the original payload to `dlq_subject` with these headers before terminating the message:\n\n")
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

	b.WriteString("Trowel also emits `go.*` runtime metrics and `otelhttp` HTTP server/client request duration metrics. Server HTTP spans omit query strings, and spans follow one trace across `POST <path>` (server), `send <subject template>` (producer), `process <subject>` (consumer), `HTTP <method>` (client), and `send <dlq_subject>` (producer). For setup and central/satellite tracing, see [Monitor telemetry and handle dead letters](../monitor-and-handle-dead-letters.md) and [Delivery guarantees and telemetry](../delivery-and-telemetry.md).\n")

	return b.Bytes(), nil
}

func parseAppSource(filename string) ([]cliFlag, []string, []metricDef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var flags []cliFlag
	var levels []string
	var metrics []metricDef

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "fs" && len(x.Args) == 3 {
				name, ok1 := stringLit(x.Args[0])
				desc, ok2 := stringLit(x.Args[2])
				if !ok1 || !ok2 {
					return true
				}
				switch sel.Sel.Name {
				case "String":
					def := "`config.yml` (or `TROWEL_CONFIG`)"
					if call, ok := x.Args[1].(*ast.CallExpr); ok && len(call.Args) == 2 {
						envKey, _ := stringLit(call.Args[0])
						defVal, _ := stringLit(call.Args[1])
						if envKey != "" && defVal != "" {
							def = fmt.Sprintf("`%s` (or `%s`)", defVal, envKey)
						}
					}
					flags = append(flags, cliFlag{name: name, kind: "string", def: def, desc: desc})
				case "Bool":
					def := "`false`"
					if bIdent, ok := x.Args[1].(*ast.Ident); ok {
						def = "`" + bIdent.Name + "`"
					}
					flags = append(flags, cliFlag{name: name, kind: "bool", def: def, desc: desc})
				}
			}
			if sel.Sel.Name == "Int64Counter" || sel.Sel.Name == "Float64Histogram" {
				if m, ok := parseMetricCall(x); ok {
					metrics = append(metrics, m)
				}
			}
		case *ast.FuncDecl:
			if x.Name.Name == "logLevel" {
				ast.Inspect(x.Body, func(n ast.Node) bool {
					cc, ok := n.(*ast.CaseClause)
					if !ok {
						return true
					}
					for _, expr := range cc.List {
						if s, ok := stringLit(expr); ok {
							levels = append(levels, s)
						}
					}
					return true
				})
			}
		}
		return true
	})

	if len(flags) == 0 {
		return nil, nil, nil, fmt.Errorf("no CLI flags found in %s", filename)
	}
	// Include default "info" level in order: debug, info, warn, error.
	orderedLevels := []string{"debug", "info"}
	for _, lv := range levels {
		if lv != "debug" && lv != "info" {
			orderedLevels = append(orderedLevels, lv)
		}
	}
	return flags, orderedLevels, metrics, nil
}

func parseHealthRoutes(filename string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	var routes []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 1 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" {
			return true
		}
		if route, ok := stringLit(call.Args[0]); ok {
			routes = append(routes, route)
		}
		return true
	})
	if len(routes) == 0 {
		return nil, fmt.Errorf("no health routes found in %s", filename)
	}
	return routes, nil
}

func parseWebhookSource(filename string) ([]string, []metricDef, error) {
	return parseOutcomesAndMetrics(filename)
}

func parseRelayMetricsSource(filename string) ([]string, []metricDef, error) {
	return parseOutcomesAndMetrics(filename)
}

func parseOutcomesAndMetrics(filename string) ([]string, []metricDef, error) {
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
