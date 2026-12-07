package gdprdsar_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/jeffersongoncalves/laravel-go-gdpr"
	"github.com/jeffersongoncalves/laravel-go-gdpr-dsar"
	"github.com/jeffersongoncalves/laravel-go-privacy"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newApp(t *testing.T, months string) (*laraveltest.Client, context.Context, *gdprdsar.Package) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{
			gdpr.New(func(cfg *privacy.Config) {
				cfg.Models = []privacy.Model{
					{Name: "User", Table: "users", Fields: []privacy.Field{{Column: "email", Anonymize: privacy.Mask}}},
					{Name: "Order", Table: "orders", Fields: []privacy.Field{{Column: "address"}}},
				}
			}),
			gdprdsar.New(func(cfg *gdprdsar.Config) {
				cfg.Related = []gdprdsar.Related{{Model: "Order", Column: "user_id"}}
			}),
		},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":                   "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"DATABASE_URL":              "sqlite::memory:",
		"GDPR_DSAR_DEADLINE_MONTHS": months,
	}), laraveltest.RefreshDatabase, laraveltest.FakeDisk())
	ctx := client.Context()
	return client, ctx, gdprdsar.From(ctx)
}

func seed(t *testing.T, ctx context.Context) {
	t.Helper()
	for _, err := range []error{
		schema.Create(ctx, "users", func(t *schema.Blueprint) { t.ID(); t.String("email").Nullable() }),
		schema.Create(ctx, "orders", func(t *schema.Blueprint) {
			t.ID()
			t.BigInteger("user_id")
			t.String("address").Nullable()
		}),
		db.Table("users").Insert(ctx, db.Values{"email": "ana@example.com"}),
		db.Table("orders").Insert(ctx, db.Values{"user_id": 1, "address": "Rua A, 1"}),
		db.Table("orders").Insert(ctx, db.Values{"user_id": 1, "address": "Rua B, 2"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestAccessExportsAndErasureErases(t *testing.T) {
	client, ctx, dsar := newApp(t, "0")
	seed(t, ctx)
	ana := privacy.NewSubject("User", 1)

	data := must(dsar.Export(ctx, ana))
	if data["User"][0]["email"] != "ana@example.com" || len(data["Order"]) != 2 {
		t.Fatalf("export = %v", data)
	}

	access := must(dsar.Open(ctx, gdprdsar.Access, nil, gdprdsar.Requester{}))
	if dsar.Fulfil(ctx, &access, "") == nil {
		t.Error("not verified yet")
	}
	if err := dsar.Verify(ctx, &access, &ana); err != nil {
		t.Fatal(err)
	}
	if err := dsar.Fulfil(ctx, &access, "Sent by email"); err != nil {
		t.Fatal(err)
	}
	if access.Status != gdprdsar.Completed || access.ExportPath == nil || *access.ExportPath != "gdpr/dsar/request-1.json" {
		t.Errorf("access = %+v", access)
	}
	file := must(client.Disk("local").Get(ctx, *access.ExportPath))
	if !strings.Contains(string(file), "Rua B, 2") {
		t.Errorf("file = %s", file)
	}
	if dsar.Fulfil(ctx, &access, "") == nil {
		t.Error("already closed")
	}

	erasure := must(dsar.Open(ctx, gdprdsar.Erasure, &ana, gdprdsar.Requester{}))
	if err := dsar.Verify(ctx, &erasure, nil); err != nil {
		t.Fatal(err)
	}
	if err := dsar.Fulfil(ctx, &erasure, ""); err != nil {
		t.Fatal(err)
	}
	data = must(dsar.Export(ctx, ana))
	if data["User"][0]["email"] != "a**************" || data["Order"][0]["address"] != nil {
		t.Errorf("erased = %v", data)
	}
}

func TestManualRequestsAndOverdue(t *testing.T) {
	client, ctx, dsar := newApp(t, "0")
	objection := must(dsar.Open(ctx, gdprdsar.Objection, nil, gdprdsar.Requester{
		Name: "Ana", Email: "ana@example.com", Details: "Stop profiling me for ads."}))
	if err := dsar.Verify(ctx, &objection, &privacy.Subject{Kind: "User", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	if dsar.Fulfil(ctx, &objection, "") == nil {
		t.Error("answered by hand")
	}
	client.Travel(time.Minute)
	if n := len(must(gdprdsar.Overdue(ctx))); n != 1 {
		t.Errorf("overdue = %d: deadline of 0 months", n)
	}
	if dsar.Extend(ctx, &objection, "Complex") == nil {
		t.Error("past its deadline")
	}
	client.Command("gdpr:dsar-overdue").AssertSuccessful().AssertErrorOutputContains("1 overdue")
	if err := dsar.Complete(ctx, &objection, "Profiling stopped."); err != nil {
		t.Fatal(err)
	}
	if n := len(must(gdprdsar.Overdue(ctx))); n != 0 {
		t.Errorf("overdue after complete = %d", n)
	}

	rectification := must(dsar.Open(ctx, gdprdsar.Rectification, nil, gdprdsar.Requester{}))
	if err := dsar.Reject(ctx, &rectification, "Identity not confirmed"); err != nil {
		t.Fatal(err)
	}
	if rectification.Status != gdprdsar.Rejected || dsar.Complete(ctx, &rectification, "") == nil {
		t.Errorf("rejected = %+v", rectification)
	}
}

func TestDeadlineIsAMonthExtendedOnceByTwo(t *testing.T) {
	_, ctx, dsar := newApp(t, "1")
	request := must(dsar.Open(ctx, gdprdsar.Restriction, nil, gdprdsar.Requester{}))
	days := func() int { return int(request.DueAt.Sub(request.CreatedAt).Hours() / 24) }
	if d := days(); d < 28 || d > 31 {
		t.Errorf("one month, got %d days", d)
	}
	if err := dsar.Extend(ctx, &request, "Numerous requests"); err != nil {
		t.Fatal(err)
	}
	if d := days(); d < 89 || d > 92 {
		t.Errorf("three months, got %d days", d)
	}
	if request.ExtensionReason == nil || *request.ExtensionReason != "Numerous requests" {
		t.Errorf("reason = %v", request.ExtensionReason)
	}
	if dsar.Extend(ctx, &request, "Again") == nil {
		t.Error("only once")
	}
	if n := len(must(gdprdsar.Overdue(ctx))); n != 0 {
		t.Errorf("overdue = %d", n)
	}
}
