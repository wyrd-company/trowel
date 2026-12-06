package telemetry

import (
	"context"
	"net/url"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/embedded"
)

// Redacted replaces sensitive parts of a URL.
const Redacted = "REDACTED"

// RedactURL keeps the scheme, host, and port of raw and replaces the
// userinfo, the path, and every query value, any of which can carry a
// credential, as in signed URLs or webhook URLs with a token in the path.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return Redacted
	}
	if u.User != nil {
		u.User = url.UserPassword(Redacted, Redacted)
	}
	if u.Path != "" && u.Path != "/" {
		u.Path, u.RawPath = "/"+Redacted, ""
	}
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			q[k] = []string{Redacted}
		}
		u.RawQuery = q.Encode()
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

// RedactingTracerProvider rewrites the full URL on outgoing HTTP spans.
func RedactingTracerProvider(display func(context.Context, string) string) trace.TracerProvider {
	return redactingProvider{redact: func(ctx context.Context, a attribute.KeyValue) attribute.KeyValue {
		if a.Key == semconv.URLFullKey {
			return semconv.URLFull(display(ctx, a.Value.AsString()))
		}
		return a
	}}
}

// WebhookTracerProvider omits the request query from incoming HTTP spans.
func WebhookTracerProvider() trace.TracerProvider {
	return redactingProvider{redact: func(_ context.Context, a attribute.KeyValue) attribute.KeyValue {
		if a.Key == semconv.URLQueryKey {
			return attribute.KeyValue{}
		}
		return a
	}}
}

type redactAttribute func(context.Context, attribute.KeyValue) attribute.KeyValue

func (redact redactAttribute) attributes(ctx context.Context, attrs []attribute.KeyValue) []attribute.KeyValue {
	out := make([]attribute.KeyValue, 0, len(attrs))
	for _, a := range attrs {
		if safe := redact(ctx, a); safe.Valid() {
			out = append(out, safe)
		}
	}
	return out
}

type redactingProvider struct {
	embedded.TracerProvider
	redact redactAttribute
}

func (p redactingProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return redactingTracer{Tracer: otel.GetTracerProvider().Tracer(name, opts...), redact: p.redact}
}

type redactingTracer struct {
	trace.Tracer
	redact redactAttribute
}

func (t redactingTracer) Start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	// The server instrumentation sets request attributes at span creation.
	// Filter them before the SDK can pass them to the sampler.
	cfg := trace.NewSpanStartConfig(opts...)
	if attrs := cfg.Attributes(); len(attrs) > 0 {
		opts = []trace.SpanStartOption{
			trace.WithAttributes(t.redact.attributes(ctx, attrs)...),
			trace.WithLinks(cfg.Links()...),
			trace.WithSpanKind(cfg.SpanKind()),
			trace.WithTimestamp(cfg.Timestamp()),
		}
		if cfg.NewRoot() {
			opts = append(opts, trace.WithNewRoot())
		}
	}
	spanCtx, span := t.Tracer.Start(ctx, name, opts...)
	span = redactingSpan{Span: span, ctx: ctx, redact: t.redact}
	return trace.ContextWithSpan(spanCtx, span), span
}

type redactingSpan struct {
	trace.Span
	ctx    context.Context
	redact redactAttribute
}

func (s redactingSpan) SetAttributes(kv ...attribute.KeyValue) {
	s.Span.SetAttributes(s.redact.attributes(s.ctx, kv)...)
}
