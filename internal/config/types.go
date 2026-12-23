/*
---
relationships:
  references: [config, defaults, validate]
---
*/

package config

import (
	"time"
)

// Config is the root of the YAML configuration file. A valid merged
// configuration must define at least one entry in webhooks or subjects.
type Config struct {
	// Server configures the inbound HTTP listener.
	Server Server `yaml:"server"`
	// NATS configures the NATS JetStream connection.
	NATS NATS `yaml:"nats"`
	// Webhooks lists inbound HTTP webhook routes that publish to JetStream.
	Webhooks []Webhook `yaml:"webhooks"`
	// Subjects lists JetStream subject relays and their outbound destinations.
	Subjects []SubjectRelay `yaml:"subjects"`
	// Vault configures the OpenBao or Vault server for `*_vault` secret references. Required only when a `*_vault` reference is used.
	Vault *Vault `yaml:"vault"`
}

// Server configures the inbound HTTP listener.
type Server struct {
	// Listen is the TCP address the HTTP server binds to for webhooks and health endpoints.
	Listen string `yaml:"listen"`
	// ReadHeaderTimeout caps how long the server waits to read request headers from a client.
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout"`
}

// NATS configures the connection to the NATS server.
type NATS struct {
	// URL is the NATS server URL to connect to.
	URL string `yaml:"url"`
	// Name is the client name reported to the NATS server.
	Name string `yaml:"name"`
	// CredsFile is the path to a NATS .creds file. Mutually exclusive with creds_vault.
	CredsFile string `yaml:"creds_file"`
	// CredsVault reads the full contents of a NATS .creds file from OpenBao or Vault. Mutually exclusive with creds_file.
	CredsVault *VaultRef `yaml:"creds_vault"`
	// Creds holds credentials resolved from CredsVault. It is never read
	// from YAML.
	Creds string `yaml:"-"`
}

// Vault configures the OpenBao or Vault server that `*_vault` secret
// references are read from. Address is an https URL, an http URL on a
// loopback host, or unix:///absolute/path for a local socket.
type Vault struct {
	// Address is the OpenBao or Vault endpoint: https://..., http:// on a loopback host, or unix:///absolute/path. Required when vault is set.
	Address string `yaml:"address"`
	// Namespace is the optional Vault or OpenBao namespace sent with requests.
	Namespace string `yaml:"namespace"`
	// CAFile is an absolute path to a PEM CA bundle for https addresses. Not used with unix:// addresses.
	CAFile string `yaml:"ca_file"`
	// KVMount is the default KV version 2 mount path used by `*_vault` references that omit `mount`.
	KVMount string `yaml:"kv_mount"`
	// Timeout caps login and secret reads for each startup or reload.
	Timeout time.Duration `yaml:"timeout"`
	// Auth selects at most one authentication method; omit to send no token when a socket or agent injects one.
	Auth VaultAuth `yaml:"auth"`
}

// VaultAuth selects at most one way to obtain a token. With neither set,
// requests carry no token, which suits a socket or agent that injects one.
type VaultAuth struct {
	// TokenFile is the path to a file containing a Vault or OpenBao token. Mutually exclusive with approle.
	TokenFile string `yaml:"token_file"`
	// AppRole configures AppRole authentication. Mutually exclusive with token_file.
	AppRole *AppRole `yaml:"approle"`
}

// AppRole logs in with a role ID and a secret ID read from a file.
type AppRole struct {
	// Mount is the AppRole auth mount path.
	Mount string `yaml:"mount"`
	// RoleID is the AppRole role identifier. Required when approle is set.
	RoleID string `yaml:"role_id"`
	// SecretIDFile is the path to a file holding the AppRole secret ID. Required when approle is set.
	SecretIDFile string `yaml:"secret_id_file"`
}

// VaultRef names one field of a KV version 2 secret.
type VaultRef struct {
	// Mount is the KV version 2 mount path. Defaults to vault.kv_mount when omitted.
	Mount string `yaml:"mount"`
	// Path is the secret path relative to the mount, without leading or trailing slashes. Required.
	Path string `yaml:"path"`
	// Field is the key inside the secret data object; its value must be a non-empty string. Required.
	Field string `yaml:"field"`
}

// Transform holds optional JSONata expressions. Each expression receives an
// object with `headers`, `payload`, and `subject` fields. When both are set,
// `payload` runs before `headers`.
type Transform struct {
	// Headers is a JSONata expression returning an object that replaces the entire message header map. Runs after payload, so include Content-Type if needed when both are set.
	Headers string `yaml:"headers"`
	// Payload is a JSONata expression whose JSON-encoded result replaces the message payload and sets Content-Type: application/json (before headers replaces the map, if transform.headers is also set).
	Payload string `yaml:"payload"`
}

// Webhook relays HTTP POST requests to a NATS subject.
type Webhook struct {
	// Path is the inbound HTTP route (POST only); must start with /, be a valid Go http.ServeMux pattern, not conflict with another webhook or /healthz or /readyz, and be unique across all files. Required.
	Path string `yaml:"path"`
	// Subject is the NATS subject template expanded after transforms using {headers.Name} and {payload.path}. Required.
	Subject string `yaml:"subject"`
	// MaxBodyBytes is the maximum accepted request body size in bytes; must be positive (negative values fail validation, and 0 or omitted uses the default); larger requests receive 413.
	MaxBodyBytes int64 `yaml:"max_body_bytes"`
	// MessageIDHeader names an inbound HTTP header copied to Nats-Msg-Id for JetStream deduplication.
	MessageIDHeader string `yaml:"message_id_header"`
	// Transform holds optional JSONata expressions applied before subject expansion and publishing.
	Transform Transform `yaml:"transform"`
	// Verify selects an inbound request verification strategy. Omit to accept unverified requests.
	Verify *Verify `yaml:"verify"`
}

// Verify selects exactly one inbound verification strategy.
type Verify struct {
	// HMAC verifies a shared-secret HMAC signature over the raw request body.
	HMAC *HMAC `yaml:"hmac"`
	// Ed25519 verifies an asymmetric Ed25519 signature over `<timestamp>.<body>`.
	Ed25519 *Ed25519 `yaml:"ed25519"`
	// Static verifies an exact shared secret in an inbound header, which is stripped before relaying.
	Static *Static `yaml:"static"`
}

// Sign selects exactly one outbound signing strategy.
type Sign struct {
	// HMAC signs the outbound request body with a shared-secret HMAC.
	HMAC *HMAC `yaml:"hmac"`
	// Ed25519 signs `<unix seconds>.<body>` with an Ed25519 private key.
	Ed25519 *Ed25519 `yaml:"ed25519"`
	// Static sends an exact shared secret in an outbound header.
	Static *Static `yaml:"static"`
}

// HMAC describes a shared-secret signature over the body.
type HMAC struct {
	// Algorithm is the HMAC hash algorithm: sha1, sha256, or sha512.
	Algorithm string `yaml:"algorithm"`
	// Header is the HTTP header carrying the signature. Required.
	Header string `yaml:"header"`
	// Prefix is an optional string stripped from inbound signatures or prepended to outbound signatures, such as sha256=.
	Prefix string `yaml:"prefix"`
	// Encoding is the signature encoding: hex or base64.
	Encoding string `yaml:"encoding"`
	// Secret is the inline shared secret. Exactly one of secret, secret_file, or secret_vault must be set.
	Secret string `yaml:"secret"`
	// SecretFile is the path to a file containing the shared secret (whitespace trimmed).
	SecretFile string `yaml:"secret_file"`
	// SecretVault reads the shared secret from OpenBao or Vault.
	SecretVault *VaultRef `yaml:"secret_vault"`
}

// Ed25519 describes an asymmetric signature over `timestamp.body`.
type Ed25519 struct {
	// SignatureHeader is the HTTP header carrying the Ed25519 signature. Required.
	SignatureHeader string `yaml:"signature_header"`
	// TimestampHeader is the HTTP header carrying the Unix timestamp in seconds. Required.
	TimestampHeader string `yaml:"timestamp_header"`
	// Encoding is the signature encoding: hex or base64.
	Encoding string `yaml:"encoding"`
	// Tolerance is the maximum allowed clock skew when verifying inbound timestamps.
	Tolerance time.Duration `yaml:"tolerance"`
	// PublicKey is the inline 32-byte public key (hex or base64) used for inbound verification.
	PublicKey string `yaml:"public_key"`
	// PublicKeyFile is the path to a file containing the public key used for inbound verification.
	PublicKeyFile string `yaml:"public_key_file"`
	// PublicKeyVault reads the public key from OpenBao or Vault for inbound verification.
	PublicKeyVault *VaultRef `yaml:"public_key_vault"`
	// PrivateKey is the inline 32-byte seed or 64-byte private key (hex or base64) used for outbound signing.
	PrivateKey string `yaml:"private_key"`
	// PrivateKeyFile is the path to a file containing the private key used for outbound signing.
	PrivateKeyFile string `yaml:"private_key_file"`
	// PrivateKeyVault reads the private key from OpenBao or Vault for outbound signing.
	PrivateKeyVault *VaultRef `yaml:"private_key_vault"`
}

// Static describes a shared secret sent verbatim in a header.
type Static struct {
	// Header is the HTTP header carrying the static secret. Required.
	Header string `yaml:"header"`
	// Secret is the inline shared secret. Exactly one of secret, secret_file, or secret_vault must be set.
	Secret string `yaml:"secret"`
	// SecretFile is the path to a file containing the shared secret (whitespace trimmed).
	SecretFile string `yaml:"secret_file"`
	// SecretVault reads the shared secret from OpenBao or Vault.
	SecretVault *VaultRef `yaml:"secret_vault"`
}

// SubjectRelay consumes a NATS subject and delivers each message to one or
// more destinations. Each destination gets its own durable consumer.
type SubjectRelay struct {
	// Name is the relay identifier (matches `^[A-Za-z0-9_-]+$`) used in durable consumer names `relay-<name>-<destination>`. Unique across all files. Required.
	Name string `yaml:"name"`
	// Stream is the JetStream stream name; resolved automatically from subject when omitted.
	Stream string `yaml:"stream"`
	// Subject is the JetStream filter subject this relay consumes. Required.
	Subject string `yaml:"subject"`
	// Transform holds optional JSONata expressions applied before delivery; transform errors dead-letter immediately.
	Transform Transform `yaml:"transform"`
	// Consumer configures JetStream durable consumer delivery, retries, and dead-lettering.
	Consumer Consumer `yaml:"consumer"`
	// Destinations lists one or more HTTP or command targets; each receives its own durable consumer. Required.
	Destinations []Destination `yaml:"destinations"`
}

// Consumer holds JetStream consumer delivery and acknowledgement settings.
type Consumer struct {
	// DeliverPolicy selects where a new durable consumer starts: all, new, or last.
	DeliverPolicy string `yaml:"deliver_policy"`
	// AckWait is how long JetStream waits for an acknowledgement before redelivering a message when `backoff` is unset. When `backoff` is set, JetStream uses the `backoff` schedule in place of `ack_wait`.
	AckWait time.Duration `yaml:"ack_wait"`
	// MaxDeliver is the maximum delivery attempts before dead-lettering or terminating (-1 for unlimited).
	MaxDeliver int `yaml:"max_deliver"`
	// Backoff is an optional list of retry delays; must have fewer entries than `max_deliver` when `max_deliver` is positive. On JetStream, setting `backoff` overrides `ack_wait` with the first backoff interval, so a slow handler that exceeds `backoff[0]` can be redelivered before its first attempt completes.
	Backoff []time.Duration `yaml:"backoff"`
	// MaxAckPending caps the number of unacknowledged messages in flight for each consumer.
	MaxAckPending int `yaml:"max_ack_pending"`
	// DLQSubject is the optional subject where Trowel attempts a best-effort publish of permanently failed messages with `Relay-*` headers before terminating them; requires a positive `max_deliver`.
	DLQSubject string `yaml:"dlq_subject"`
}

// Destination is exactly one of an HTTP endpoint or a command.
type Destination struct {
	// Name is the destination identifier (matches `^[A-Za-z0-9_-]+$`), unique within its relay. Required.
	Name string `yaml:"name"`
	// HTTP delivers each message as an outbound HTTP request. Mutually exclusive with command.
	HTTP *HTTP `yaml:"http"`
	// Command delivers each message to a child process on stdin. Mutually exclusive with http.
	Command *Command `yaml:"command"`
}

// HTTP delivers the message body as an HTTP request.
type HTTP struct {
	// URL is the target HTTP or HTTPS URL. Required.
	URL string `yaml:"url"`
	// Method is the HTTP request method.
	Method string `yaml:"method"`
	// Headers sets static outbound headers applied after relayed message headers.
	Headers map[string]string `yaml:"headers"`
	// Timeout caps the outbound HTTP request duration.
	Timeout time.Duration `yaml:"timeout"`
	// Sign selects an optional outbound request signing strategy.
	Sign *Sign `yaml:"sign"`
	// Show lists ${NAME} references present in url whose expanded values may appear in logs, dead-letter headers, and trace spans.
	Show []string `yaml:"show"`
	// Template is URL as written, before ${NAME} expansion. It is never
	// read from YAML.
	Template string `yaml:"-"`
	// DisplayURL names the destination in logs, dead-letter headers, and
	// spans. It is empty when URL has no references, and then the URL is
	// redacted in full.
	DisplayURL string `yaml:"-"`
}

// Command delivers the message body on stdin of a child process.
type Command struct {
	// Argv is the executable path and argument vector (invoked directly without a shell). Required.
	Argv []string `yaml:"argv"`
	// Dir is the working directory for the child process; inherits Trowel's working directory when omitted.
	Dir string `yaml:"dir"`
	// Env sets additional environment variables passed to the child process.
	Env map[string]string `yaml:"env"`
	// EnvPrefix is the prefix prepended to upper-cased message header environment variables.
	EnvPrefix string `yaml:"env_prefix"`
	// Timeout caps how long each command invocation may run before it is cancelled and treated as a failed delivery.
	Timeout time.Duration `yaml:"timeout"`
}
