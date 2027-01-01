// Package config loads service configuration from a YAML file and the environment.
package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config is the configuration shared by all services.
type Config struct {
	API struct {
		Port int `yaml:"port"`
		// AdvertiseHost is the host that other services use to reach this one.
		AdvertiseHost string `yaml:"advertiseHost"`
	} `yaml:"api"`
	ServiceDiscovery struct {
		Consul struct {
			Address string `yaml:"address"`
		} `yaml:"consul"`
		// Static maps service names to addresses. It is used when no Consul address is set.
		Static map[string][]string `yaml:"static"`
	} `yaml:"serviceDiscovery"`
	Jaeger struct {
		URL string `yaml:"url"`
	} `yaml:"jaeger"`
	Prometheus struct {
		MetricsPort int `yaml:"metricsPort"`
	} `yaml:"prometheus"`
	Pprof struct {
		// Address of the profiling endpoint. Profiling is off when it is empty.
		Address string `yaml:"address"`
	} `yaml:"pprof"`
	MySQL struct {
		// DSN of the database. Data is kept in memory when it is empty.
		DSN string `yaml:"dsn"`
	} `yaml:"mysql"`
	Redis struct {
		// Address of the cache. Metadata is cached inside the service when it is empty.
		Address string `yaml:"address"`
		// Password is only read from the environment.
		Password string `yaml:"-"`
	} `yaml:"redis"`
	Kafka struct {
		// Address of the broker. Ingestion is off when it is empty.
		Address string `yaml:"address"`
		GroupID string `yaml:"groupId"`
		Topic   string `yaml:"topic"`
	} `yaml:"kafka"`
	TLS struct {
		CertFile string `yaml:"certFile"`
		KeyFile  string `yaml:"keyFile"`
		CAFile   string `yaml:"caFile"`
	} `yaml:"tls"`
	RateLimit struct {
		RequestsPerSecond int `yaml:"requestsPerSecond"`
		Burst             int `yaml:"burst"`
	} `yaml:"rateLimit"`
	Processor struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"processor"`
	UploadDir string `yaml:"uploadDir"`
	// JWTSecret is only read from the environment, so that it never ends up in a file.
	JWTSecret string `yaml:"-"`
}

// Load reads the YAML file at path and applies environment variable overrides.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var cfg Config
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for name, dst := range map[string]*string{
		"ADVERTISE_HOST": &cfg.API.AdvertiseHost,
		"CONSUL_ADDRESS": &cfg.ServiceDiscovery.Consul.Address,
		"JAEGER_URL":     &cfg.Jaeger.URL,
		"PPROF_ADDRESS":  &cfg.Pprof.Address,
		"MYSQL_DSN":      &cfg.MySQL.DSN,
		"REDIS_ADDRESS":  &cfg.Redis.Address,
		"REDIS_PASSWORD": &cfg.Redis.Password,
		"KAFKA_ADDRESS":  &cfg.Kafka.Address,
		"TLS_CERT_FILE":  &cfg.TLS.CertFile,
		"TLS_KEY_FILE":   &cfg.TLS.KeyFile,
		"TLS_CA_FILE":    &cfg.TLS.CAFile,
		"UPLOAD_DIR":     &cfg.UploadDir,
		"JWT_SECRET":     &cfg.JWTSecret,
	} {
		if v, ok := os.LookupEnv(name); ok {
			*dst = v
		}
	}
	if v := os.Getenv("PROCESSOR_ENABLED"); v != "" {
		if cfg.Processor.Enabled, err = strconv.ParseBool(v); err != nil {
			return nil, fmt.Errorf("PROCESSOR_ENABLED: %w", err)
		}
	}
	if cfg.API.AdvertiseHost == "" {
		cfg.API.AdvertiseHost = "localhost"
	}
	if cfg.API.Port == 0 {
		return nil, fmt.Errorf("%s: api.port is required", path)
	}
	return &cfg, nil
}
