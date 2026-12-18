package capability_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	logtospecs "github.com/Aliud-Corp/logto-operator/api/logto"
	"github.com/Aliud-Corp/logto-operator/internal/logto/capability"
	"github.com/Aliud-Corp/logto-operator/internal/logto/client"
	"github.com/Aliud-Corp/logto-operator/internal/logto/logtofake"
)

func target(t *testing.T, version string) *capability.Spec {
	t.Helper()
	raw, err := logtospecs.Spec(version)
	if err != nil {
		t.Fatal(err)
	}
	fake := logtofake.New("boot", "boot-secret")
	fake.ServeSpec(raw)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	s, err := capability.Fetch(context.Background(), client.New(client.Config{Endpoint: srv.URL, ClientID: "boot", ClientSecret: "boot-secret"}))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestADeclaredFieldTheTargetLacksIsRefused(t *testing.T) {
	need := capability.Need{OperationID: "UpdateSignInExp", Fields: []string{"crossOriginOpenerPolicy"}, Where: "spec.signInExperience"}
	if err := target(t, "1.46.0").Check(need); err != nil {
		t.Fatalf("1.46.0 has the field: %v", err)
	}
	err := target(t, "1.44.0").Check(need)
	if err == nil || !strings.Contains(err.Error(), "spec.signInExperience.crossOriginOpenerPolicy: this Logto does not accept") {
		t.Fatalf("err = %v", err)
	}
}

func TestFieldsListsWhatWillBeSent(t *testing.T) {
	type wire struct {
		Color *struct {
			Primary string `json:"primaryColor"`
		} `json:"color,omitempty"`
		URL string `json:"unknownSessionRedirectUrl,omitempty"`
	}
	got, err := capability.Fields(wire{URL: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "unknownSessionRedirectUrl" {
		t.Fatalf("fields = %v (an omitted field must not be checked)", got)
	}
}

// fakeTarget is a fake Logto serving version's spec, and a client of it.
func fakeTarget(t *testing.T, version string) (*logtofake.Server, *client.Client) {
	t.Helper()
	raw, err := logtospecs.Spec(version)
	if err != nil {
		t.Fatal(err)
	}
	fake := logtofake.New("boot", "boot-secret")
	fake.ServeSpec(raw)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	return fake, client.New(client.Config{Endpoint: srv.URL, ClientID: "boot", ClientSecret: "boot-secret"})
}

// Logto builds its spec at every request and stalls while it does: a cached spec is not read again before its TTL.
func TestTheCacheReadsTheSpecOncePerTTL(t *testing.T) {
	fake, c := fakeTarget(t, "1.44.0")
	now := time.Unix(0, 0)
	cache := &capability.Cache{TTL: time.Hour, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := cache.Fetch(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.SpecReads(); got != 1 {
		t.Fatalf("spec read %d times within the TTL, want 1", got)
	}
	now = now.Add(time.Hour)
	if _, err := cache.Fetch(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := fake.SpecReads(); got != 2 {
		t.Fatalf("spec read %d times once the TTL ran out, want 2", got)
	}
}

// An upgraded Logto serves another spec: Forget drops the entry, and the next Fetch reads the new one.
func TestForgetReadsTheSpecAgain(t *testing.T) {
	fake, c := fakeTarget(t, "1.44.0")
	cache := &capability.Cache{TTL: time.Hour}
	before, err := cache.Fetch(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := logtospecs.Spec("1.46.0")
	if err != nil {
		t.Fatal(err)
	}
	fake.ServeSpec(raw)
	cache.Forget(c.Endpoint())
	after, err := cache.Fetch(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if fake.SpecReads() != 2 || before.Version != "1.44.0" || after.Version != "1.46.0" {
		t.Fatalf("reads %d, versions %q then %q, want 2 reads, 1.44.0 then 1.46.0", fake.SpecReads(), before.Version, after.Version)
	}
}

// A failed read is not cached.
func TestAFailedReadIsNotCached(t *testing.T) {
	fake, c := fakeTarget(t, "1.44.0")
	fake.FailNext("/api/swagger.json", 400)
	cache := &capability.Cache{TTL: time.Hour}
	if _, err := cache.Fetch(context.Background(), c); err == nil {
		t.Fatal("a 400 must fail the fetch")
	}
	if _, err := cache.Fetch(context.Background(), c); err != nil {
		t.Fatalf("the next fetch must read again: %v", err)
	}
}
