package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/F31/liteAIG/internal/app"
	"github.com/F31/liteAIG/internal/platform/bundle"
)

var version = "dev"

// bundleSchemaVersion is the RuntimeBundle schema written by the Control Plane
// signer in split mode.
const bundleSchemaVersion = "v1"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run starts the runtime and blocks until a termination signal triggers drain.
// Tests may inject a signal channel (e.g. an already-closed channel) via
// signals to exercise startup without blocking or binding a real port.
func run(args []string, stdout, stderr io.Writer, signals ...<-chan struct{}) int {
	flags := flag.NewFlagSet("liteaig", flag.ContinueOnError)
	flags.SetOutput(stderr)
	modeValue := flags.String("mode", string(app.ModeAll), "runtime mode: all, gateway, or control")
	profileValue := flags.String("profile", string(app.ProfileLite), "product profile: lite, standard, or enterprise")
	readyAddr := flags.String("ready-addr", ":8080", "address for the readiness server")
	autoPorts := flags.Bool("auto-ports", false, "select the next free port when a requested listen address is already in use (prints actual addresses)")
	adminAddr := flags.String("admin-addr", "127.0.0.1:8081", "address for the Lite management plane (admin API + Console); defaults to loopback because it carries credentials")
	gatewayAddr := flags.String("gateway-addr", ":8082", "address for the Lite data plane gateway")
	gatewayRPM := flags.Int("gateway-rpm", 0, "max gateway requests per tenant+project per minute (default 600)")
	gatewayTPM := flags.Int64("gateway-tpm", 0, "max tokens per tenant+project per minute (0 disables TPM metering)")
	routingMetricsExportLimit := flags.Int("routing-metrics-export-limit", 0, "max adaptive routing deployment samples exported on /metrics (default 4096)")
	gatewayMaxBodyBytes := flags.Int64("gateway-max-body-bytes", 0, "max inbound data-plane request body bytes (default 1 MiB; raise for audio/vision/files)")
	gatewayMaxConcurrent := flags.Int("gateway-max-concurrent", 0, "max concurrent gateway data-plane requests (default 1024)")
	gatewayMaxQueue := flags.Int("gateway-max-queue", 0, "max queued gateway requests before 503 overload (default 256)")
	gatewayQueueTimeout := flags.Duration("gateway-queue-timeout", 0, "max wait for a gateway request slot (default 2s)")
	gatewayMaxStreamBytes := flags.Int64("gateway-max-stream-bytes", 0, "max accumulated bytes for one streaming response (default 16 MiB)")
	gatewayMaxActiveStreamBytes := flags.Int64("gateway-max-active-stream-bytes", 0, "max accumulated bytes across all active streams (default 256 MiB)")
	gatewayTenantMaxConcurrent := flags.Int("gateway-tenant-max-concurrent", 0, "max concurrent gateway requests per tenant/project/model (default 64)")
	gatewayTenantMaxQueue := flags.Int("gateway-tenant-max-queue", 0, "max queued gateway requests per tenant/project/model (default 8)")
	gatewayTenantQueueTimeout := flags.Duration("gateway-tenant-queue-timeout", 0, "max wait per tenant/project/model slot (default 1s)")
	accountingSpoolDir := flags.String("accounting-spool-dir", "", "durable accounting WAL directory (required to enable spooling for Postgres; SQLite derives it automatically)")
	accountingSpoolDefaultMode := flags.String("accounting-spool-default-mode", "direct", "spool mode for tenants without explicit policy: direct|soft|hard")
	dynamicCatalogURL := flags.String("dynamic-catalog-url", "", "external dynamic provider/model catalog feed URL; empty disables it")
	dynamicCatalogSHA256 := flags.String("dynamic-catalog-sha256", "", "optional SHA256 pin for the dynamic catalog feed body")
	attemptTimeout := flags.Duration("attempt-timeout", 0, "non-streaming per-attempt timeout (default 120s)")
	totalTimeout := flags.Duration("total-timeout", 0, "non-streaming total timeout across retries (default 300s)")
	streamTotalTimeout := flags.Duration("stream-total-timeout", 0, "overall streaming timeout; 0 means no overall deadline (default 0)")
	streamIdleTimeout := flags.Duration("stream-idle-timeout", 0, "max gap between streaming chunks (default 60s)")
	firstTokenTimeout := flags.Duration("first-token-timeout", 0, "max wait for the first streaming chunk before failover (default 30s)")
	externalGuardrailURL := flags.String("external-guardrail-url", "", "external content-safety endpoint for the streaming shadow guard; empty disables Layer 3")
	externalGuardrailToken := flags.String("external-guardrail-token", "", "bearer token for the external guardrail endpoint")
	externalGuardrailTimeout := flags.Duration("external-guardrail-timeout", 0, "external guardrail request timeout (default 2s)")
	externalGuardrailFailMode := flags.String("external-guardrail-fail-mode", "fail_open", "external guardrail outage behavior: fail_open, fail_closed, or bypass")
	// RuntimeBundle delivery (Stage 11): the Control Plane signs every published
	// snapshot; split mode=gateway processes pull signed bundles from a remote
	// Control Plane over the authenticated endpoint.
	bundleSigningKey := flags.String("bundle-signing-key", "", "hex Ed25519 private key used by the Control Plane to sign RuntimeBundles")
	bundleToken := flags.String("bundle-token", "", "shared secret that authenticates Data Plane bundle pulls")
	controlURL := flags.String("control-url", "", "Control Plane base URL for split mode=gateway bundle pulls (http://host:port)")
	bundlePublicKey := flags.String("bundle-public-key", "", "hex Ed25519 public key used by a mode=gateway process to verify Control Plane bundles")
	coordinatorURL := flags.String("coordinator", "", "Redis/Valkey coordinator URL (redis://host:port/db) for Standard tier budget ledger, concurrency leases, and inflight counters; empty keeps the in-memory Lite implementations")
	egressAllowCIDRs := flags.String("egress-allow-cidrs", "", "comma-separated private/internal networks reachable by upstream connectors (self-hosted Kubernetes in-cluster providers); all other SSRF guardrails stay enabled")
	dbDsn := flags.String("db", "", "SQLite DSN for the Lite management plane (empty disables the management plane)")
	minPasswordSize := flags.Int("min-password-size", 0, "minimum admin/console password length for setup and password reset (default 8); lowering it weakens security and is intended for local development only")
	cookieSecure := flags.Bool("cookie-secure", true, "set the Secure flag on the admin session cookie (requires HTTPS); set to false for plain-HTTP local development")
	oidcIssuer := flags.String("oidc-issuer", "", "OIDC issuer URL for SSO; empty keeps local login only (JWKS is fetched from <issuer>/.well-known/jwks.json)")
	oidcClientID := flags.String("oidc-client-id", "", "OIDC public client id")
	oidcAudience := flags.String("oidc-audience", "", "expected id_token audience (default: client id)")
	oidcAuthzEndpoint := flags.String("oidc-authz-endpoint", "", "OIDC authorization endpoint")
	oidcTokenEndpoint := flags.String("oidc-token-endpoint", "", "OIDC token endpoint")
	oidcRedirectURI := flags.String("oidc-redirect-uri", "", "OIDC redirect URI (default: <admin base URL>/login)")
	oidcAdminSubjects := flags.String("oidc-admin-subjects", "", "comma-separated subject allow-list mapped to tenant_admin")
	oidcOperatorSubjects := flags.String("oidc-operator-subjects", "", "comma-separated subject allow-list mapped to tenant_operator")
	oidcStateTTL := flags.Duration("oidc-state-ttl", 0, "PKCE state lifetime (default 5m)")
	analyticsBaseURL := flags.String("analytics-clickhouse-url", "", "ClickHouse HTTP endpoint for the analytics sink (e.g. http://localhost:8123); empty disables the sink")
	analyticsTable := flags.String("analytics-clickhouse-table", "", "ClickHouse table for the analytics sink (e.g. liteaig.analytics_events)")
	otlpTracesEndpoint := flags.String("otlp-traces-endpoint", "", "OTLP/HTTP traces endpoint; empty falls back to LITEAIG_OTLP_TRACES_ENDPOINT or LITEAIG_OTLP_ENDPOINT")
	otlpMetricsEndpoint := flags.String("otlp-metrics-endpoint", "", "OTLP/HTTP metrics endpoint; empty falls back to LITEAIG_OTLP_METRICS_ENDPOINT")
	otlpLogsEndpoint := flags.String("otlp-logs-endpoint", "", "OTLP/HTTP logs endpoint; empty falls back to LITEAIG_OTLP_LOGS_ENDPOINT")
	webhookURL := flags.String("webhook-url", "", "alert/approval/guardrail metadata webhook via Lite egress policy; empty disables notifications (requires --db)")
	smtpHost := flags.String("smtp-host", "", "SMTP relay host for the email password-reset flow; empty disables email reset")
	smtpPort := flags.Int("smtp-port", 587, "SMTP relay port (587 STARTTLS, 465 implicit TLS)")
	smtpUser := flags.String("smtp-user", "", "SMTP authentication username (empty for a relay without auth)")
	smtpPassword := flags.String("smtp-password", "", "SMTP authentication password")
	smtpFrom := flags.String("smtp-from", "", "From address for reset-code emails")
	smtpAlertTo := flags.String("smtp-alert-to", "", "recipient for alert notification emails; empty disables the email alert channel")
	smtpTLSMode := flags.String("smtp-tls-mode", "starttls", "SMTP transport security: starttls, implicit, or none (local relay)")
	drainTimeout := flags.Duration("drain-timeout", 0, "graceful drain timeout (default 30s)")
	streamDrainTimeout := flags.Duration("stream-drain-timeout", 0, "long-stream drain timeout (default 60s)")
	forceShutdownTimeout := flags.Duration("force-shutdown-timeout", 0, "hard cap on drain (default 70s)")
	showVersion := flags.Bool("version", false, "print version and exit")
	configureFlagUsage(flags, stderr, profileFromArgs(args))
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "liteaig %s\n", version)
		return 0
	}

	mode, err := app.ParseMode(*modeValue)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	profile, err := app.ParseProfile(*profileValue)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if profile == app.ProfileLite && mode != app.ModeAll {
		fmt.Fprintf(stderr, "profile lite requires --mode=all; use --profile=standard or --profile=enterprise for --mode=%s\n", mode)
		return 2
	}
	plan := app.Compose(mode)
	if *webhookURL != "" && *dbDsn == "" {
		fmt.Fprintln(stderr, "webhook-url requires --db")
		return 2
	}
	var readyListener, adminListener, gatewayListener net.Listener
	var liveListeners []net.Listener
	defer func() {
		for _, listener := range liveListeners {
			_ = listener.Close()
		}
	}()
	if *autoPorts {
		var listenErr error
		readyListener, *readyAddr, listenErr = listenFirstAvailable(*readyAddr)
		if listenErr != nil {
			fmt.Fprintln(stderr, "liteaig: ready-addr:", listenErr)
			return 2
		}
		liveListeners = append(liveListeners, readyListener)
		if *dbDsn != "" && (plan.Control || plan.Gateway) {
			if plan.Control {
				adminListener, *adminAddr, listenErr = listenFirstAvailable(*adminAddr)
				if listenErr != nil {
					fmt.Fprintln(stderr, "liteaig: admin-addr:", listenErr)
					return 2
				}
				liveListeners = append(liveListeners, adminListener)
			}
			if plan.Gateway {
				gatewayListener, *gatewayAddr, listenErr = listenFirstAvailable(*gatewayAddr)
				if listenErr != nil {
					fmt.Fprintln(stderr, "liteaig: gateway-addr:", listenErr)
					return 2
				}
				liveListeners = append(liveListeners, gatewayListener)
			}
		}
	}
	if plan.Control && !isLoopbackAddr(*adminAddr) {
		fmt.Fprintf(stderr, "warning: admin-addr %s is reachable off-loopback; the Console exposes credentials and the setup wizard is gated by a bootstrap token — prefer 127.0.0.1 with a reverse proxy\n", *adminAddr)
	}

	config := app.DrainConfig{
		DrainTimeout:         *drainTimeout,
		StreamDrainTimeout:   *streamDrainTimeout,
		ForceShutdownTimeout: *forceShutdownTimeout,
	}
	lifecycle, err := app.NewLifecycle(config, app.NewStreamRegistry(), nil)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	// Install the signal handler before serving /healthz or composing storage:
	// a SIGTERM during startup must drain/exit cleanly, not kill the process
	// with the default handler.
	var signalChannel <-chan struct{}
	if len(signals) > 0 {
		signalChannel = signals[0]
	} else {
		signalChannel = installSignalChannel()
	}

	// runtimeReady gates /readyz on the data plane having a loaded tenant
	// runtime. liteRef is written after composition (below) and read
	// concurrently by the readiness server, so it must be atomic.
	var liteRef atomic.Pointer[app.Lite]
	runtimeReady := func() bool {
		if !plan.Gateway {
			return true
		}
		value := liteRef.Load()
		return value == nil || value.HasActiveRuntime()
	}
	readiness := app.NewReadinessServer(*readyAddr, lifecycle, runtimeReady)
	go serveHTTP(readiness, readyListener, stderr)

	var lite *app.Lite
	var admin *http.Server
	var gateway *http.Server
	if *dbDsn != "" && (plan.Control || plan.Gateway) {
		var composeErr error
		var oidcOptions *app.OIDCOptions
		if *oidcIssuer != "" {
			redirectURI := *oidcRedirectURI
			if redirectURI == "" {
				redirectURI = publicBaseURL(*adminAddr) + "/login"
			}
			oidcOptions = &app.OIDCOptions{
				Issuer:                *oidcIssuer,
				ClientID:              *oidcClientID,
				Audience:              *oidcAudience,
				AuthorizationEndpoint: *oidcAuthzEndpoint,
				TokenEndpoint:         *oidcTokenEndpoint,
				RedirectURI:           redirectURI,
				StateTTL:              *oidcStateTTL,
				AdminSubjects:         splitCommaList(*oidcAdminSubjects),
				OperatorSubjects:      splitCommaList(*oidcOperatorSubjects),
			}
		}
		var analyticsOptions *app.AnalyticsOptions
		if *analyticsBaseURL != "" && *analyticsTable != "" {
			analyticsOptions = &app.AnalyticsOptions{BaseURL: *analyticsBaseURL, Table: *analyticsTable}
		}
		var mailOptions *app.MailOptions
		if *smtpHost != "" {
			mailOptions = &app.MailOptions{
				Host: *smtpHost, Port: *smtpPort, Username: *smtpUser, Password: *smtpPassword,
				From: *smtpFrom, TLSMode: *smtpTLSMode, AlertTo: *smtpAlertTo,
			}
		}
		var signer *bundle.Signer
		if *bundleSigningKey != "" {
			parsed, parseErr := bundle.NewSignerFromHex(*bundleSigningKey, bundleSchemaVersion, 1)
			if parseErr != nil {
				fmt.Fprintln(stderr, "lite: bundle signing key:", parseErr)
				_ = readiness.Close()
				return 2
			}
			signer = parsed
		}
		lite, composeErr = app.NewLite(context.Background(), app.LiteOptions{
			DSN:                 *dbDsn,
			Profile:             profile,
			BaseURL:             publicBaseURL(*gatewayAddr),
			Lifecycle:           lifecycle,
			OIDC:                oidcOptions,
			Analytics:           analyticsOptions,
			WebhookURL:          *webhookURL,
			Mail:                mailOptions,
			OTLPTracesEndpoint:  *otlpTracesEndpoint,
			OTLPMetricsEndpoint: *otlpMetricsEndpoint,
			OTLPLogsEndpoint:    *otlpLogsEndpoint,
			Gateway: app.GatewayOptions{
				RequestsPerMinute:    *gatewayRPM,
				TPM:                  *gatewayTPM,
				MaxBodyBytes:         *gatewayMaxBodyBytes,
				MaxConcurrent:        *gatewayMaxConcurrent,
				MaxQueue:             *gatewayMaxQueue,
				QueueTimeout:         *gatewayQueueTimeout,
				MaxStreamBytes:       *gatewayMaxStreamBytes,
				MaxActiveStreamBytes: *gatewayMaxActiveStreamBytes,
				TenantMaxConcurrent:  *gatewayTenantMaxConcurrent,
				TenantMaxQueue:       *gatewayTenantMaxQueue,
				TenantQueueTimeout:   *gatewayTenantQueueTimeout,
			},
			RoutingMetricsExportLimit:  *routingMetricsExportLimit,
			AccountingSpoolDir:         *accountingSpoolDir,
			AccountingSpoolDefaultMode: *accountingSpoolDefaultMode,
			DynamicCatalogURL:          *dynamicCatalogURL,
			DynamicCatalogSHA256:       *dynamicCatalogSHA256,
			Timeouts: app.TimeoutOptions{
				Attempt:     *attemptTimeout,
				Total:       *totalTimeout,
				StreamTotal: *streamTotalTimeout,
				StreamIdle:  *streamIdleTimeout,
				FirstToken:  *firstTokenTimeout,
			},
			ExternalGuardrailURL:      *externalGuardrailURL,
			ExternalGuardrailToken:    *externalGuardrailToken,
			ExternalGuardrailTimeout:  *externalGuardrailTimeout,
			ExternalGuardrailFailMode: *externalGuardrailFailMode,
			BundleSigner:              signer,
			BundleToken:               *bundleToken,
			ControlURL:                *controlURL,
			BundlePublicKeyHex:        *bundlePublicKey,
			CoordinatorURL:            *coordinatorURL,
			EgressAllowCIDRs:          splitCommaList(*egressAllowCIDRs),
			MinPasswordSize:           *minPasswordSize,
			CookieSecure:              cookieSecure,
		})
		if composeErr != nil {
			fmt.Fprintln(stderr, "lite:", composeErr)
			_ = readiness.Close()
			return 2
		}
		liteRef.Store(lite)
		if plan.Control {
			admin = &http.Server{
				Addr:              *adminAddr,
				Handler:           lite.Handler(),
				ReadHeaderTimeout: 5 * time.Second,
			}
			go serveHTTP(admin, adminListener, stderr)
		}
		if plan.Gateway {
			gateway = &http.Server{
				Addr:              *gatewayAddr,
				Handler:           lite.GatewayHandler(),
				ReadHeaderTimeout: 5 * time.Second,
			}
			go serveHTTP(gateway, gatewayListener, stderr)
		}
	}

	fmt.Fprintf(stdout, "liteaig %s profile=%s mode=%s gateway=%t control=%t ready-addr=%s admin-addr=%s gateway-addr=%s management=%t oidc=%t analytics=%t mail=%t coordinator=%t\n", version, profile, plan.Mode, plan.Gateway, plan.Control, *readyAddr, *adminAddr, *gatewayAddr, admin != nil, *oidcIssuer != "", *analyticsBaseURL != "" && *analyticsTable != "", *smtpHost != "", *coordinatorURL != "")

	if err := lifecycle.WaitForSignal(context.Background(), signalChannel); err != nil {
		fmt.Fprintln(stderr, "drain:", err)
		return 1
	}
	if admin != nil {
		_ = admin.Close()
	}
	if gateway != nil {
		_ = gateway.Close()
	}
	if lite != nil {
		_ = lite.Close()
	}
	_ = readiness.Close()
	return 0
}

func publicBaseURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}

func splitCommaList(value string) []string {
	var result []string
	for _, part := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func installSignalChannel() <-chan struct{} {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	done := make(chan struct{}, 1)
	go func() {
		<-signals
		signal.Stop(signals)
		close(done)
	}()
	return done
}

// isLoopbackAddr reports whether a listen address binds only to loopback.
// Wildcards (:addr, 0.0.0.0, ::, *) bind every interface and are not loopback.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if host == "" || host == "::" || host == "*" || host == "0.0.0.0" || host == "[::]" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// profileFromArgs finds --profile before flag parsing so help output can be
// scoped to the selected product envelope. Invalid values fall back to lite
// and are reported by the normal parser below.
func profileFromArgs(args []string) app.Profile {
	profile := app.ProfileLite
	for i := 0; i < len(args); i++ {
		arg := args[i]
		for _, prefix := range []string{"--profile=", "-profile="} {
			if strings.HasPrefix(arg, prefix) {
				if parsed, err := app.ParseProfile(strings.TrimPrefix(arg, prefix)); err == nil {
					profile = parsed
				}
			}
		}
		if (arg == "--profile" || arg == "-profile") && i+1 < len(args) {
			if parsed, err := app.ParseProfile(args[i+1]); err == nil {
				profile = parsed
			}
		}
	}
	return profile
}

func profileRank(profile app.Profile) int {
	switch profile {
	case app.ProfileEnterprise:
		return 2
	case app.ProfileStandard:
		return 1
	default:
		return 0
	}
}

func minimumFlagProfile(name string) app.Profile {
	switch name {
	case "coordinator", "control-url", "bundle-signing-key", "bundle-token", "bundle-public-key",
		"dynamic-catalog-url", "dynamic-catalog-sha256",
		"otlp-traces-endpoint", "otlp-metrics-endpoint", "otlp-logs-endpoint",
		"analytics-clickhouse-url", "analytics-clickhouse-table":
		return app.ProfileStandard
	case "oidc-issuer", "oidc-client-id", "oidc-audience", "oidc-authz-endpoint", "oidc-token-endpoint",
		"oidc-redirect-uri", "oidc-admin-subjects", "oidc-operator-subjects", "oidc-state-ttl",
		"external-guardrail-url", "external-guardrail-token", "external-guardrail-timeout", "external-guardrail-fail-mode":
		return app.ProfileEnterprise
	default:
		return app.ProfileLite
	}
}

func configureFlagUsage(flags *flag.FlagSet, output io.Writer, profile app.Profile) {
	flags.Usage = func() {
		fmt.Fprintf(output, "Usage of liteaig (profile %s):\n", profile)
		flags.VisitAll(func(f *flag.Flag) {
			if profileRank(minimumFlagProfile(f.Name)) > profileRank(profile) {
				return
			}
			fmt.Fprintf(output, "  -%s\n    \t%s (default %s)\n", f.Name, f.Usage, f.DefValue)
		})
	}
}
