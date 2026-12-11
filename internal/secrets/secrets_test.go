package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

const (
	testParam  = "/micup/test/auth-secret"
	testValue  = "ssm-value-that-is-long-enough-for-signing-0001"
	testLegacy = "legacy-env-value-that-is-long-enough-000000001"
)

type fakeSSM struct {
	calls   atomic.Int32
	value   string
	kind    types.ParameterType
	err     error
	inputs  []*ssm.GetParameterInput
	mu      sync.Mutex
	gotDead bool
}

func (f *fakeSSM) GetParameter(ctx context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.inputs = append(f.inputs, in)
	_, f.gotDead = ctx.Deadline()
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	kind := f.kind
	if kind == "" {
		kind = types.ParameterTypeSecureString
	}
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{
		Name: in.Name, Value: aws.String(f.value), Type: kind, Version: 3,
	}}, nil
}

type logSink struct {
	mu    sync.Mutex
	lines []string
}

func (l *logSink) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logSink) joined() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func newTestStore(client *fakeSSM, logs *logSink) *Store {
	return NewStore(func(context.Context) (ParameterAPI, error) { return client, nil }, logs.logf)
}

func TestGetDecryptsAndCachesForProcessLifetime(t *testing.T) {
	client := &fakeSSM{value: testValue}
	logs := &logSink{}
	store := newTestStore(client, logs)

	for range 3 {
		got, err := store.Get(context.Background(), testParam)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got != testValue {
			t.Fatal("Get returned an unexpected value")
		}
	}
	if n := client.calls.Load(); n != 1 {
		t.Fatalf("GetParameter calls = %d; want 1 (cached after cold start)", n)
	}
	in := client.inputs[0]
	if aws.ToString(in.Name) != testParam || !aws.ToBool(in.WithDecryption) {
		t.Fatalf("GetParameter input = %+v; want name %s with decryption", in, testParam)
	}
	if !client.gotDead {
		t.Fatal("GetParameter context has no deadline; want a bounded cold-start read")
	}
	if !strings.Contains(logs.joined(), "version 3") {
		t.Fatalf("log = %q; want the parameter version", logs.joined())
	}
}

func TestGetSharesOneReadAcrossConcurrentCallers(t *testing.T) {
	client := &fakeSSM{value: testValue}
	store := newTestStore(client, &logSink{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := store.Get(context.Background(), testParam); err != nil {
				t.Errorf("Get: %v", err)
			}
		}()
	}
	wg.Wait()
	if n := client.calls.Load(); n != 1 {
		t.Fatalf("GetParameter calls = %d; want 1", n)
	}
}

func TestGetBuildsClientLazilyOnce(t *testing.T) {
	var built atomic.Int32
	client := &fakeSSM{value: testValue}
	store := NewStore(func(context.Context) (ParameterAPI, error) {
		built.Add(1)
		return client, nil
	}, nil)
	if built.Load() != 0 {
		t.Fatal("client built before first Get")
	}
	for _, name := range []string{"/a", "/b", "/a"} {
		if _, err := store.Get(context.Background(), name); err != nil {
			t.Fatalf("Get(%s): %v", name, err)
		}
	}
	if built.Load() != 1 || client.calls.Load() != 2 {
		t.Fatalf("built=%d calls=%d; want 1 client and 2 reads", built.Load(), client.calls.Load())
	}
}

func TestGetErrors(t *testing.T) {
	tests := []struct {
		name    string
		client  *fakeSSM
		param   string
		wantErr string
		wantIs  error
	}{
		{name: "not found", client: &fakeSSM{err: &types.ParameterNotFound{}}, param: testParam, wantErr: testParam, wantIs: ErrNotFound},
		{name: "access denied", client: &fakeSSM{err: errors.New("AccessDeniedException")}, param: testParam, wantErr: "AccessDeniedException"},
		{name: "empty value", client: &fakeSSM{value: ""}, param: testParam, wantErr: "has no value"},
		{name: "plain string", client: &fakeSSM{value: testValue, kind: types.ParameterTypeString}, param: testParam, wantErr: "must be a SecureString"},
		{name: "empty name", client: &fakeSSM{value: testValue}, param: "  ", wantErr: "name is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore(tt.client, &logSink{})
			_, err := store.Get(context.Background(), tt.param)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Get error = %v; want containing %q", err, tt.wantErr)
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Fatalf("Get error = %v; want errors.Is %v", err, tt.wantIs)
			}
			if strings.Contains(err.Error(), testValue) {
				t.Fatal("error message leaked the secret value")
			}
		})
	}
}

func TestGetDoesNotCacheFailures(t *testing.T) {
	client := &fakeSSM{err: &types.ParameterNotFound{}}
	store := newTestStore(client, &logSink{})
	if _, err := store.Get(context.Background(), testParam); !errors.Is(err, ErrNotFound) {
		t.Fatalf("first Get error = %v; want ErrNotFound", err)
	}
	client.err = nil
	client.value = testValue
	if got, err := store.Get(context.Background(), testParam); err != nil || got != testValue {
		t.Fatalf("second Get = (redacted, %v); want the seeded value", err)
	}
}

func TestGetClientFactoryErrors(t *testing.T) {
	store := NewStore(func(context.Context) (ParameterAPI, error) { return nil, errors.New("no credentials") }, nil)
	if _, err := store.Get(context.Background(), testParam); err == nil || !strings.Contains(err.Error(), "no credentials") {
		t.Fatalf("Get error = %v; want factory error", err)
	}
	store = NewStore(nil, nil)
	if _, err := store.Get(context.Background(), testParam); err == nil {
		t.Fatal("Get with no factory succeeded; want error")
	}
	store = NewStore(func(context.Context) (ParameterAPI, error) { return nil, nil }, nil)
	if _, err := store.Get(context.Background(), testParam); err == nil {
		t.Fatal("Get with nil client succeeded; want error")
	}
}

func TestGetHonorsTimeout(t *testing.T) {
	store := NewStore(func(context.Context) (ParameterAPI, error) { return blockingSSM{}, nil }, nil)
	store.timeout = 10 * time.Millisecond
	start := time.Now()
	_, err := store.Get(context.Background(), testParam)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Get error = %v; want deadline exceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Get did not stop at its timeout")
	}
}

type blockingSSM struct{}

func (blockingSSM) GetParameter(ctx context.Context, _ *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestResolvePrefersSSM(t *testing.T) {
	store := newTestStore(&fakeSSM{value: testValue}, &logSink{})
	got, source, err := store.Resolve(context.Background(), testParam, testLegacy)
	if err != nil || got != testValue || source != SourceSSM {
		t.Fatalf("Resolve source=%s err=%v; want SSM value", source, err)
	}
}

func TestResolveFallsBackToLegacyDuringMigration(t *testing.T) {
	for name, fail := range map[string]error{
		"not seeded":    &types.ParameterNotFound{},
		"access denied": errors.New("AccessDeniedException: not authorized"),
	} {
		t.Run(name, func(t *testing.T) {
			logs := &logSink{}
			store := newTestStore(&fakeSSM{err: fail}, logs)
			got, source, err := store.Resolve(context.Background(), testParam, testLegacy)
			if err != nil || got != testLegacy || source != SourceLegacyEnv {
				t.Fatalf("Resolve source=%s err=%v; want legacy fallback", source, err)
			}
			out := logs.joined()
			if !strings.Contains(out, "WARNING") || !strings.Contains(out, testParam) {
				t.Fatalf("log = %q; want a warning naming the parameter", out)
			}
			if strings.Contains(out, testLegacy) {
				t.Fatal("log leaked the legacy secret value")
			}
		})
	}
}

func TestResolveFailsClosedWithoutLegacy(t *testing.T) {
	store := newTestStore(&fakeSSM{err: &types.ParameterNotFound{}}, &logSink{})
	if _, _, err := store.Resolve(context.Background(), testParam, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Resolve error = %v; want ErrNotFound", err)
	}
}

func TestLogsNeverContainSecretValues(t *testing.T) {
	logs := &logSink{}
	store := newTestStore(&fakeSSM{value: testValue}, logs)
	if _, _, err := store.Resolve(context.Background(), testParam, testLegacy); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	out := logs.joined()
	if strings.Contains(out, testValue) || strings.Contains(out, testLegacy) {
		t.Fatal("log leaked a secret value")
	}
}
