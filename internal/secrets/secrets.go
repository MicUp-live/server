// Package secrets resolves runtime secrets from AWS Systems Manager Parameter
// Store SecureString parameters.
//
// Values are fetched once per process (a Lambda cold start) with decryption,
// kept only in memory for the lifetime of the process, and never written to
// disk or logged. Log lines carry the parameter name, version, and source only.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

// DefaultTimeout bounds a single cold-start parameter read so a slow SSM call
// cannot consume the whole Lambda init phase.
const DefaultTimeout = 5 * time.Second

// ErrNotFound reports that the configured parameter does not exist yet.
var ErrNotFound = errors.New("ssm parameter not found")

// Source names where a resolved secret came from. It is safe to log.
type Source string

const (
	// SourceSSM means the value was read from SSM Parameter Store.
	SourceSSM Source = "ssm"
	// SourceLegacyEnv means SSM was unavailable and the legacy plaintext
	// environment variable was used as a migration fallback.
	SourceLegacyEnv Source = "legacy-env"
)

// ParameterAPI is the subset of the SSM client used by Store.
type ParameterAPI interface {
	GetParameter(ctx context.Context, params *ssm.GetParameterInput, optFns ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// ClientFactory lazily builds the SSM client so processes that never read a
// parameter (local development, tests) never load AWS configuration.
type ClientFactory func(ctx context.Context) (ParameterAPI, error)

// Logf receives operational log lines. Implementations must not add values.
type Logf func(format string, args ...any)

// Store reads SecureString parameters and caches them in memory.
type Store struct {
	newClient ClientFactory
	logf      Logf
	timeout   time.Duration

	mu     sync.Mutex
	client ParameterAPI
	cache  map[string]string
}

// NewStore returns a Store that builds its SSM client on first use.
func NewStore(newClient ClientFactory, logf Logf) *Store {
	if logf == nil {
		logf = func(string, ...any) {
			// Logging disabled.
		}
	}
	return &Store{newClient: newClient, logf: logf, timeout: DefaultTimeout, cache: map[string]string{}}
}

// Get returns the decrypted value of a SecureString parameter, reading SSM at
// most once per name for the lifetime of the Store. Concurrent callers share
// the single read.
func (s *Store) Get(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("ssm parameter name is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if value, ok := s.cache[name]; ok {
		return value, nil
	}
	client, err := s.clientLocked(ctx)
	if err != nil {
		return "", err
	}
	readCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	out, err := client.GetParameter(readCtx, &ssm.GetParameterInput{
		Name:           aws.String(name),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		var notFound *types.ParameterNotFound
		if errors.As(err, &notFound) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, name)
		}
		return "", fmt.Errorf("read ssm parameter %s: %w", name, err)
	}
	if out == nil || out.Parameter == nil || aws.ToString(out.Parameter.Value) == "" {
		return "", fmt.Errorf("ssm parameter %s has no value", name)
	}
	if out.Parameter.Type != types.ParameterTypeSecureString {
		return "", fmt.Errorf("ssm parameter %s must be a SecureString, got %s", name, out.Parameter.Type)
	}
	value := aws.ToString(out.Parameter.Value)
	s.cache[name] = value
	s.logf("[SECRETS] loaded %s from SSM (version %d)", name, out.Parameter.Version)
	return value, nil
}

// Resolve returns the secret stored at paramName. While a secret is being
// migrated out of Lambda environment variables, legacyValue holds the old
// plaintext variable: if SSM cannot supply the value (the parameter is not
// seeded yet, IAM is still propagating, or SSM is unreachable) and
// legacyValue is non-empty, Resolve logs a warning and returns legacyValue so
// the function keeps serving. With no legacy value every failure is fatal.
func (s *Store) Resolve(ctx context.Context, paramName, legacyValue string) (string, Source, error) {
	value, err := s.Get(ctx, paramName)
	if err == nil {
		return value, SourceSSM, nil
	}
	if legacyValue == "" {
		return "", "", err
	}
	s.logf("[SECRETS] WARNING using legacy environment value for %s: %v", paramName, err)
	return legacyValue, SourceLegacyEnv, nil
}

func (s *Store) clientLocked(ctx context.Context) (ParameterAPI, error) {
	if s.client != nil {
		return s.client, nil
	}
	if s.newClient == nil {
		return nil, errors.New("ssm client factory is not configured")
	}
	client, err := s.newClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("configure ssm client: %w", err)
	}
	if client == nil {
		return nil, errors.New("configure ssm client: factory returned nil")
	}
	s.client = client
	return client, nil
}
