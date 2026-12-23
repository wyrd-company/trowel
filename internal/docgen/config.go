package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/wyrd-company/trowel/internal/config"
)

type structDoc struct {
	name   string
	doc    string
	fields []fieldDoc
}

type fieldDoc struct {
	yamlName string
	goType   string
	doc      string
	def      string
}

var configStructOrder = []string{
	"Config",
	"Server",
	"NATS",
	"Vault",
	"VaultAuth",
	"AppRole",
	"VaultRef",
	"Webhook",
	"Verify",
	"SubjectRelay",
	"Consumer",
	"Destination",
	"HTTP",
	"Sign",
	"Command",
	"HMAC",
	"Ed25519",
	"Static",
	"Transform",
}

var configSectionTitle = map[string]string{
	"Config":       "Top-level keys",
	"Server":       "`server`",
	"NATS":         "`nats`",
	"Vault":        "`vault`",
	"VaultAuth":    "`vault.auth`",
	"AppRole":      "`vault.auth.approle`",
	"VaultRef":     "`*_vault` reference",
	"Webhook":      "`webhooks[]`",
	"Verify":       "`webhooks[].verify`",
	"SubjectRelay": "`subjects[]`",
	"Consumer":     "`subjects[].consumer`",
	"Destination":  "`subjects[].destinations[]`",
	"HTTP":         "`http` destination",
	"Sign":         "`http.sign`",
	"Command":      "`command` destination",
	"HMAC":         "`hmac` strategy",
	"Ed25519":      "`ed25519` strategy",
	"Static":       "`static` strategy",
	"Transform":    "`transform`",
}

func configFieldDefaults() map[string]string {
	return map[string]string{
		"Server.listen":              fmt.Sprintf("`%s`", config.DefaultListen),
		"Server.read_header_timeout": fmt.Sprintf("`%s`", config.DefaultReadHeaderTimeout),
		"NATS.url":                   fmt.Sprintf("`%s`", config.DefaultNATSURL),
		"NATS.name":                  fmt.Sprintf("`%s`", config.DefaultNATSName),
		"Vault.ca_file":              "system roots",
		"Vault.kv_mount":             fmt.Sprintf("`%s`", config.DefaultVaultKVMount),
		"Vault.timeout":              fmt.Sprintf("`%s`", config.DefaultVaultTimeout),
		"AppRole.mount":              fmt.Sprintf("`%s`", config.DefaultAppRoleMount),
		"VaultRef.mount":             "`vault.kv_mount`",
		"Webhook.max_body_bytes":     formatByteSize(config.DefaultMaxBodyBytes),
		"Consumer.deliver_policy":    fmt.Sprintf("`%s`", config.DefaultDeliverPolicy),
		"Consumer.ack_wait":          fmt.Sprintf("`%s`", config.DefaultAckWait),
		"Consumer.max_deliver":       fmt.Sprintf("`%d`", config.DefaultMaxDeliver),
		"Consumer.max_ack_pending":   fmt.Sprintf("`%d`", config.DefaultMaxAckPending),
		"HTTP.method":                fmt.Sprintf("`%s`", config.DefaultHTTPMethod),
		"HTTP.timeout":               fmt.Sprintf("`%s`", config.DefaultHTTPTimeout),
		"Command.dir":                "inherited",
		"Command.env_prefix":         fmt.Sprintf("`%s`", config.DefaultEnvPrefix),
		"Command.timeout":            fmt.Sprintf("`%s`", config.DefaultCommandTimeout),
		"HMAC.algorithm":             fmt.Sprintf("`%s`", config.DefaultHMACAlgorithm),
		"HMAC.encoding":              fmt.Sprintf("`%s`", config.DefaultEncoding),
		"Ed25519.encoding":           fmt.Sprintf("`%s`", config.DefaultEncoding),
		"Ed25519.tolerance":          fmt.Sprintf("`%s`", config.DefaultTolerance),
	}
}

func generateConfigReference(root string, app appMeta) ([]byte, error) {
	typesFile := filepath.Join(root, "internal", "config", "types.go")
	structs, err := parseConfigStructs(typesFile)
	if err != nil {
		return nil, err
	}
	webhookPath := filepath.Join(root, "internal", "webhook", "handler.go")
	_, _, webhookResponses, _, err := parseWebhookSource(webhookPath)
	if err != nil {
		return nil, err
	}
	subjectFailedStatus := 0
	for _, wr := range webhookResponses {
		if wr.outcome == "subject_failed" {
			subjectFailedStatus = wr.status
		}
	}
	if subjectFailedStatus == 0 {
		return nil, fmt.Errorf("subject_failed HTTP status not found in %s", webhookPath)
	}

	b := newPage("Configuration reference", "internal/config/types.go, internal/config/defaults.go, internal/app/app.go, and internal/webhook/handler.go")
	b.WriteString("This page describes every configuration source, precedence rule, YAML field, default, and validation constraint enforced by Trowel.\n\n")

	b.WriteString("## Configuration sources and precedence\n\n")
	b.WriteString("Trowel loads one primary YAML file and optional snippet files from the `" + config.SnippetDirName + "` directory beside it. Unknown YAML fields are rejected.\n\n")
	b.WriteString("| Order | Source | Surface | Behavior |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(b, "| 1 | `-%s` flag | CLI flag | Highest precedence for selecting the primary configuration file path. |\n", app.configFlag)
	fmt.Fprintf(b, "| 2 | `%s` | Environment variable | Selects the primary configuration file path when `-%s` is omitted. |\n", app.configEnv, app.configFlag)
	fmt.Fprintf(b, "| 3 | `%s` | Built-in default | Default primary configuration file path when neither `-%s` nor `%s` is set. |\n", app.configDefault, app.configFlag, app.configEnv)
	b.WriteString("| 4 | `<config dir>/" + config.SnippetDirName + "/*.yml`, `*.yaml` | Snippet directory | Loaded after the primary file in lexical filename order (dot-prefixed names and non-regular files are ignored; symlinks to regular files are followed). `webhooks` and `subjects` lists are appended in load order; `server`, `nats`, and `vault` may each be set in only one file. |\n")
	fmt.Fprintf(b, "| 5 | `${NAME}` references | Load-time environment expansion | Expanded across every YAML scalar value in the primary file and snippets at load time from Trowel's process environment. An unset variable fails validation (`-%s` checks YAML structure and `${NAME}` expansion only; it does not read `*_file` or `*_vault` secrets). |\n", app.validateFlag)
	b.WriteString("| 6 | `*_vault` fields | Startup and reload Vault resolution | Resolved from OpenBao or Vault KV v2 at startup and on every reload before connecting to NATS (mutually exclusive with inline values and `*_file`). |\n")
	b.WriteString("| 7 | `nats.creds_file` | NATS connection credentials | Read when establishing or reconnecting the NATS connection (mutually exclusive with `nats.creds_vault`). |\n")
	b.WriteString("| 8 | Webhook and destination `*_file` fields | Handler and signer construction | Read when building webhook handlers and outbound signers after connecting to NATS, and again on every reload (surrounding whitespace trimmed; mutually exclusive with inline values and `*_vault`). |\n\n")

	b.WriteString("For step-by-step configuration workflows, see [Manage snippets and hot reload](../configure-snippets-and-reload.md) and [Configure secrets](../configure-secrets.md). For how merging and reload work, see [How reload and snippets work](../how-reload-and-snippets-work.md).\n\n")

	b.WriteString("## Downloadable validated examples\n\n")
	b.WriteString("Every sample configuration below is validated by `task docs:check` against Trowel's configuration parser:\n\n")
	b.WriteString("- [Complete annotated configuration (`config.example.yml`)](../examples/config.example.yml)\n")
	b.WriteString("- [Event-to-command tutorial configuration (`tutorial-trowel.yml`)](../examples/tutorial-trowel.yml)\n")
	b.WriteString("- [Reloadable `conf.d` snippet example (`tutorial-snippet.yml`)](../examples/tutorial-snippet.yml)\n")
	b.WriteString("- [OpenBao / Wyrwood socket secrets configuration (`vault-wyrwood.yml`)](../examples/vault-wyrwood.yml)\n\n")

	for _, name := range configStructOrder {
		sd, ok := structs[name]
		if !ok {
			return nil, fmt.Errorf("config struct %s not found in internal/config/types.go", name)
		}
		title := configSectionTitle[name]
		fmt.Fprintf(b, "## %s\n\n", title)
		if sd.doc != "" {
			fmt.Fprintf(b, "%s\n\n", cleanComment(sd.doc))
		}
		b.WriteString("| Field | Type | Default | Description |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, f := range sd.fields {
			def := f.def
			if def == "" {
				def = "none"
			}
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s |\n", f.yamlName, f.goType, def, escapeCell(f.doc))
		}
		b.WriteString("\n")
	}

	b.WriteString("## JSONata transform input\n\n")
	b.WriteString("Each `transform.headers` and `transform.payload` expression receives a JSON object with `headers` (map of header name to string), `payload` (decoded JSON value or raw string), and `subject` (empty string for inbound webhooks, NATS subject for outbound relays). HTTP header keys are canonicalized by Go's `net/http` (for example `X-GitHub-Event` becomes `X-Github-Event`), and JSONata object lookups are case-sensitive. Quote header names containing `-` with backticks, such as `` headers.`X-Github-Event` ``.\n\n")

	b.WriteString("## Subject template expansion\n\n")
	fmt.Fprintf(b, "Webhook `subject` templates expand `{headers.Name}` (case-insensitive header lookup) and `{payload.a.b[0]}` after transforms run. Expanded characters `.`, `*`, `>`, and whitespace are replaced with `_`. A placeholder that resolves to nothing fails the request with HTTP `%d` (see [Webhook HTTP status codes](command-line-and-endpoints.md#webhook-http-status-codes)).\n", subjectFailedStatus)

	return b.Bytes(), nil
}

func parseConfigStructs(filename string) (map[string]structDoc, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}
	defaults := configFieldDefaults()
	result := map[string]structDoc{}

	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			doc := ""
			if ts.Doc != nil {
				doc = ts.Doc.Text()
			} else if gd.Doc != nil {
				doc = gd.Doc.Text()
			}
			sd := structDoc{name: ts.Name.Name, doc: doc}
			for _, f := range st.Fields.List {
				if f.Tag == nil {
					continue
				}
				tag := reflect.StructTag(strings.Trim(f.Tag.Value, "`")).Get("yaml")
				yamlName := strings.Split(tag, ",")[0]
				if yamlName == "" || yamlName == "-" {
					continue
				}
				fdoc := ""
				if f.Doc != nil {
					fdoc = cleanComment(f.Doc.Text())
				} else if f.Comment != nil {
					fdoc = cleanComment(f.Comment.Text())
				}
				if fdoc == "" {
					return nil, fmt.Errorf("%s: struct field %s.%s (yaml:%q) has no doc comment", filename, ts.Name.Name, f.Names[0].Name, yamlName)
				}
				sd.fields = append(sd.fields, fieldDoc{
					yamlName: yamlName,
					goType:   formatYAMLType(f.Type),
					doc:      fdoc,
					def:      defaults[ts.Name.Name+"."+yamlName],
				})
			}
			result[sd.name] = sd
		}
	}
	return result, nil
}

func formatYAMLType(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		switch t.Name {
		case "int", "int64":
			return "integer"
		case "string":
			return "string"
		default:
			return t.Name
		}
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok && id.Name == "time" && t.Sel.Name == "Duration" {
			return "duration"
		}
		return t.Sel.Name
	case *ast.StarExpr:
		return formatYAMLType(t.X)
	case *ast.ArrayType:
		return "list of " + formatYAMLType(t.Elt)
	case *ast.MapType:
		return "map of " + formatYAMLType(t.Key) + " to " + formatYAMLType(t.Value)
	default:
		return "any"
	}
}

func cleanComment(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func formatByteSize(n int64) string {
	const mib = 1 << 20
	if n > 0 && n%mib == 0 {
		return fmt.Sprintf("`%d` (%d MiB)", n, n/mib)
	}
	return fmt.Sprintf("`%d`", n)
}
