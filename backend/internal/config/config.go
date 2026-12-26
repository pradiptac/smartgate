// Package config reads and validates settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/pradiptac/smartgate/backend/internal/mobileapp"
	"github.com/pradiptac/smartgate/backend/internal/oidc"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

// Environment names.
const (
	Development = "development"
	Production  = "production"
)

// publishedKey is how the keys in .env.example start: "gatepass development key" in base64.
const publishedKey = "Z2F0ZXBhc3MgZGV2ZWxvcG1lbnQga2V5"

// Config holds every setting the binaries share. Fields that a binary does not use may
// be empty; Load reports only what the named binary needs.
type Config struct {
	Environment     string
	ListenAddress   string
	DatabaseURL     string
	RedisURL        string
	JWTKeys         string
	EncryptionKeys  string
	LookupKey       string
	SecureCookies   bool
	TrustedProxies  []netip.Prefix
	AllowedOrigins  []string
	AdminWebURL     string
	ReceptionWebURL string
	VisitorWebURL   string
	// MicrosoftLoginURL is where people with a Microsoft account sign in.
	MicrosoftLoginURL string
	PhoneRegion       string
	SMTPAddress       string
	SMTPUsername      string
	SMTPPassword      string
	SMTPFrom          string
	SMSProvider       string
	PushProvider      string
	// ExpoToken lets the worker send push messages for an Expo project that asks for it.
	ExpoToken string
	Storage   storage.Config
	// UploadOrigins are the web apps from which browsers upload files.
	UploadOrigins []string
	ClamAVAddress string
	// MetricsAddress is where Prometheus reads measurements. Empty turns them off.
	MetricsAddress string
	// MinimumApps are the oldest versions of the mobile apps that may be used.
	MinimumApps mobileapp.Minimum
}

// Binary selects which settings are mandatory.
type Binary int

// The binaries that load a configuration.
const (
	API Binary = iota
	Worker
	Provision
	// Storage is the part of Provision that prepares the bucket.
	Storage
)

// Load reads the environment and reports every problem at once.
func Load(binary Binary) (*Config, error) {
	var problems []error
	require := func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			problems = append(problems, fmt.Errorf("%s is not set", name))
		}
		return value
	}

	c := &Config{
		Environment:       optional("GATEPASS_ENV", Development),
		ListenAddress:     optional("GATEPASS_LISTEN", ":8080"),
		AdminWebURL:       optional("GATEPASS_ADMIN_WEB_URL", "http://localhost:3000"),
		ReceptionWebURL:   optional("GATEPASS_RECEPTION_WEB_URL", "http://localhost:3001"),
		MicrosoftLoginURL: optional("GATEPASS_MICROSOFT_LOGIN_URL", oidc.MicrosoftAddress),
		VisitorWebURL:     optional("GATEPASS_VISITOR_WEB_URL", "http://localhost:3002"),
		PhoneRegion:       optional("GATEPASS_PHONE_REGION", "IN"),
		SMTPAddress:       os.Getenv("GATEPASS_SMTP_ADDRESS"),
		SMTPUsername:      os.Getenv("GATEPASS_SMTP_USERNAME"),
		SMTPPassword:      os.Getenv("GATEPASS_SMTP_PASSWORD"),
		SMTPFrom:          optional("GATEPASS_SMTP_FROM", "GatePass <no-reply@localhost>"),
		SMSProvider:       os.Getenv("GATEPASS_SMS_PROVIDER"),
		PushProvider:      os.Getenv("GATEPASS_PUSH_PROVIDER"),
		ExpoToken:         os.Getenv("GATEPASS_EXPO_ACCESS_TOKEN"),
		ClamAVAddress:     os.Getenv("GATEPASS_CLAMAV_ADDRESS"),

		MetricsAddress: os.Getenv("GATEPASS_METRICS_LISTEN"),
	}
	c.SecureCookies = c.Environment != Development

	if c.Environment != Development && c.Environment != "staging" && c.Environment != Production {
		problems = append(problems, fmt.Errorf("GATEPASS_ENV must be development, staging or production"))
	}

	// Each binary has its own database login. See ADR-0002.
	switch binary {
	case API:
		c.DatabaseURL = require("GATEPASS_API_DATABASE_URL")
		c.RedisURL = require("GATEPASS_REDIS_URL")
		c.JWTKeys = require("GATEPASS_JWT_KEYS")
	case Worker:
		c.DatabaseURL = require("GATEPASS_WORKER_DATABASE_URL")
		if c.SMTPAddress == "" {
			problems = append(problems, errors.New("GATEPASS_SMTP_ADDRESS is not set"))
		}
		if c.Environment != Development && c.SMSProvider == "mailbox" {
			problems = append(problems, errors.New("GATEPASS_SMS_PROVIDER=mailbox is for development only"))
		}
		if c.PushProvider != "" && c.PushProvider != "expo" {
			problems = append(problems, errors.New("GATEPASS_PUSH_PROVIDER must be expo or empty"))
		}
		// A file must never count as clean because nobody looked at it.
		if c.Environment != Development && c.ClamAVAddress == "" {
			problems = append(problems, errors.New("GATEPASS_CLAMAV_ADDRESS is not set"))
		}
	case Provision:
		c.DatabaseURL = require("GATEPASS_PLATFORM_DATABASE_URL")
	case Storage:
	}
	if binary != Storage {
		c.EncryptionKeys = require("GATEPASS_ENCRYPTION_KEYS")
		c.LookupKey = require("GATEPASS_LOOKUP_KEY")
	}
	for name, value := range map[string]string{"GATEPASS_JWT_KEYS": c.JWTKeys, "GATEPASS_ENCRYPTION_KEYS": c.EncryptionKeys, "GATEPASS_LOOKUP_KEY": c.LookupKey} {
		if c.Environment != Development && strings.Contains(value, publishedKey) {
			problems = append(problems, fmt.Errorf("%s has a key from .env.example, which everybody can read", name))
		}
	}
	if binary != Provision {
		c.Storage = storage.Config{
			Endpoint: os.Getenv("GATEPASS_STORAGE_ENDPOINT"), PublicEndpoint: os.Getenv("GATEPASS_STORAGE_PUBLIC_ENDPOINT"),
			Region: optional("GATEPASS_STORAGE_REGION", "us-east-1"), Bucket: require("GATEPASS_STORAGE_BUCKET"),
			AccessKey: require("GATEPASS_STORAGE_ACCESS_KEY"), SecretKey: require("GATEPASS_STORAGE_SECRET_KEY"),
		}
		for name, address := range map[string]string{
			"GATEPASS_STORAGE_ENDPOINT": c.Storage.Endpoint, "GATEPASS_STORAGE_PUBLIC_ENDPOINT": c.Storage.PublicEndpoint,
		} {
			if u, err := url.Parse(address); address != "" && (err != nil || u.Host == "" || u.Path != "") {
				problems = append(problems, fmt.Errorf("%s must look like https://storage.example.com", name))
			}
		}
	}

	for _, item := range list("GATEPASS_TRUSTED_PROXIES") {
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			problems = append(problems, fmt.Errorf("GATEPASS_TRUSTED_PROXIES: %w", err))
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, prefix)
	}
	for name, into := range map[string]*[]string{"GATEPASS_ALLOWED_ORIGINS": &c.AllowedOrigins, "GATEPASS_UPLOAD_ORIGINS": &c.UploadOrigins} {
		for _, origin := range list(name) {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
				problems = append(problems, fmt.Errorf("%s: %q is not an origin", name, origin))
				continue
			}
			*into = append(*into, origin)
		}
	}
	if u, err := url.Parse(c.MicrosoftLoginURL); err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Scheme != "https" && c.Environment != Development {
		problems = append(problems, errors.New("GATEPASS_MICROSOFT_LOGIN_URL must look like "+oidc.MicrosoftAddress))
	}
	var err error
	if c.MinimumApps, err = mobileapp.ParseMinimum(list("GATEPASS_MINIMUM_APPS")); err != nil {
		problems = append(problems, fmt.Errorf("GATEPASS_MINIMUM_APPS: %w", err))
	}
	if value := os.Getenv("GATEPASS_SECURE_COOKIES"); value != "" {
		secure, err := strconv.ParseBool(value)
		if err != nil {
			problems = append(problems, errors.New("GATEPASS_SECURE_COOKIES must be true or false"))
		} else if !secure && c.Environment == Production {
			problems = append(problems, errors.New("GATEPASS_SECURE_COOKIES cannot be false in production"))
		}
		c.SecureCookies = secure
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("configuration: %w", errors.Join(problems...))
	}
	return c, nil
}

func optional(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func list(name string) []string {
	var items []string
	for item := range strings.SplitSeq(os.Getenv(name), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
