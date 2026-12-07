![Laravel Go GDPR DSAR](banners/laravel-go-gdpr-dsar.png)

# Laravel Go GDPR DSAR

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-gdpr-dsar?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-gdpr-dsar/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-gdpr-dsar/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-gdpr-dsar/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-gdpr-dsar?style=flat-square)](LICENSE.md)

GDPR data subject requests (Arts. 15 to 22) for [Laravel for Go](https://go.laravel.com): open a request, verify the requester, fulfil access and portability (a JSON export on a disk, Arts. 15 and 20) or erasure (the anonymization of [laravel-go-privacy](https://github.com/jeffersongoncalves/laravel-go-privacy), Art. 17) on its own, answer the other rights by hand, track the one-month deadline and its one-time two-month extension (Art. 12(3)) and list overdue requests (`gdpr:dsar-overdue`). Models are declared on [laravel-go-gdpr](https://github.com/jeffersongoncalves/laravel-go-gdpr).

Go port of [jeffersongoncalves/laravel-gdpr-dsar](https://github.com/jeffersongoncalves/laravel-gdpr-dsar).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-gdpr-dsar
```

```go
import (
	"github.com/jeffersongoncalves/laravel-go-gdpr"
	"github.com/jeffersongoncalves/laravel-go-gdpr-dsar"
	"github.com/jeffersongoncalves/laravel-go-privacy"
)

laravel.Options{
	Packages: []laravel.Package{
		gdpr.New(func(cfg *privacy.Config) {
			cfg.Models = []privacy.Model{
				{Name: "User", Table: "users", Fields: []privacy.Field{{Column: "email", Anonymize: privacy.Mask}}},
				{Name: "Order", Table: "orders", Fields: []privacy.Field{{Column: "address"}}},
			}
		}),
		gdprdsar.New(func(cfg *gdprdsar.Config) {
			// orders.user_id points at the subject: their orders are theirs too
			cfg.Related = []gdprdsar.Related{{Model: "Order", Column: "user_id"}}
		}),
	},
}
```

| Env | Default | |
|---|---|---|
| `GDPR_DSAR_DEADLINE_MONTHS` | `1` | Months to answer (Art. 12(3)) |
| `GDPR_DSAR_EXTENSION_MONTHS` | `2` | One-time extension for complex or numerous requests |
| `GDPR_DSAR_DISK` | default disk | Disk of the exports |
| `GDPR_DSAR_DIRECTORY` | `gdpr/dsar` | Directory of the exports |

Months are calendar months in UTC (Jan 31 + 1 month = Feb 28). The `gdpr_dsar_requests` migration is registered by the package.

## Usage

```go
dsar := gdprdsar.From(r)
ana := privacy.NewSubject("User", user.ID)

req, err := dsar.Open(r, gdprdsar.Access, nil, gdprdsar.Requester{Email: "ana@example.com"})
dsar.Verify(r, &req, &ana)                 // identity checked, subject attached
dsar.Fulfil(r, &req, "Sent by email")      // export to gdpr/dsar/request-1.json, completed

dsar.Fulfil(r, &erasure, "")               // erasure: anonymize every record
dsar.Extend(r, &complex, "Numerous requests")             // once, within the first deadline
dsar.Complete(r, &objection, "Profiling stopped.")        // rights answered by hand
dsar.Reject(r, &rectification, "Identity not confirmed")  // Art. 12(4)

dsar.Export(r, ana)                        // {"User": [{..}], "Order": [{..}, {..}]}
gdprdsar.Overdue(r)                        // open requests past their deadline
```

```bash
your-app gdpr:dsar-overdue
```

Every function returns an `error` (closed, unverified or by-hand request, no subject, an extension that is a second one or too late, unknown model, query and disk errors). Differences from the PHP package: no notifications or events (check `Overdue` from your own schedule), and a subject's records are its own privacy model plus `Related` ones.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
