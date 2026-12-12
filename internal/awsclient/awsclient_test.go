package awsclient

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestLoadUsesLocalCredentialsWhenAnEndpointIsConfigured(t *testing.T) {
	cfg, err := Load(context.Background(), Config{Region: "us-east-2", S3Endpoint: "http://localhost:4566/"})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	creds, err := cfg.Credentials.Retrieve(context.Background())
	if err != nil {
		t.Fatalf("retrieve credentials: %v", err)
	}
	if creds.AccessKeyID != "local" || creds.SecretAccessKey != "local" {
		t.Fatalf("credentials = %#v; want local static credentials", creds)
	}
}

func TestLoadKeepsDefaultCredentialResolutionWithoutEndpoints(t *testing.T) {
	cfg, err := Load(context.Background(), Config{Region: "us-east-2"})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Credentials == nil {
		t.Fatal("credentials provider is nil")
	}
}

func TestNormalize(t *testing.T) {
	if got := normalize(" https://localhost:4566/// "); got != "https://localhost:4566" {
		t.Fatalf("normalize() = %q", got)
	}
	if got := firstEndpoint(" ", "http://one/", "http://two/"); got != "http://one" {
		t.Fatalf("firstEndpoint() = %q", got)
	}
}

func TestNewClientsConfigureCustomEndpoints(t *testing.T) {
	cfg := aws.Config{Region: "us-east-2"}
	s3c := NewS3(cfg, "http://s3.local/")
	if s3c == nil || s3c.Options().BaseEndpoint == nil || *s3c.Options().BaseEndpoint != "http://s3.local" || !s3c.Options().UsePathStyle {
		t.Fatalf("unexpected S3 options: %#v", s3c.Options())
	}
	sesc := NewSES(cfg, "http://ses.local/")
	if sesc == nil || sesc.Options().BaseEndpoint == nil || *sesc.Options().BaseEndpoint != "http://ses.local" {
		t.Fatalf("unexpected SES options: %#v", sesc.Options())
	}
}
