# TaxStreem for Go

The TaxStreem API from Go: file returns with the NRS and LIRS, work out tax, read invoices, clear e-invoices, keep inventory and books for your merchants, and act for businesses that connected your app. Every endpoint in the [API reference](https://developer-portal.taxstreem.com/apis-reference) has a method here.

Go 1.22 or later. No dependencies outside the standard library.

```bash
go get github.com/TaxStreem/taxstreem-go
```

## Start

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/TaxStreem/taxstreem-go"
)

func main() {
	ctx := context.Background()
	client := taxstreem.New(os.Getenv("TAXSTREEM_API_KEY"), os.Getenv("TAXSTREEM_SHARED_SECRET"))

	company, err := client.Flux.ValidateRc(ctx, "RC38931")
	if err != nil {
		var apiErr *taxstreem.APIError
		if errors.As(err, &apiErr) {
			log.Fatalf("%d: %s", apiErr.Status, apiErr.Message)
		}
		log.Fatal(err)
	}
	fmt.Println(company.Data())
}
```

Your key and shared secret are in the [developer portal](https://developer-portal.taxstreem.com). A `txsm_test_` key works with test data and costs nothing; a `txsm_live_` key does real work. Both use `https://api.taxstreem.com`, so going live is changing the key.

## How methods are called

Each product is a field on the client (`client.Flux`, `client.Numen`, `client.Countev`...) and each endpoint is a method named after its operation in the API reference. Arguments come in this order:

1. a `context.Context`
2. the values in the endpoint's path, in order (`merchantID`, `itemID`...)
3. the request body (a struct or a `map[string]any`, sent as JSON), or for a GET a `taxstreem.Query`
4. options: `taxstreem.WithIdempotencyKey(...)`, `taxstreem.WithQuery(...)`

```go
// POST with a body
cit, err := client.Numen.CitCompute(ctx, map[string]any{
	"company":          map[string]any{"name": "Acme Foods Limited", "taxId": "2522507763846"},
	"taxYear":          2026,
	"transactionCount": 3840,
	"figures":          map[string]any{"revenueNgn": 420000000, "profitBeforeTaxNgn": 68500000},
})

// GET with a path value and a query
stock, err := client.Countev.StockLevels(ctx, "mer_123", taxstreem.Query{"low": true, "limit": 50})

// A path value, a body and your own idempotency key
sale, err := client.Countev.CreateSale(ctx, "mer_123", sale, taxstreem.WithIdempotencyKey("sale-000123"))
```

Every method returns `(taxstreem.Response, error)`. `Response` is the API's answer as a `map[string]any`; `Data()` returns its `data` field.

## Filing: sealing a login

Filing requests carry the business's tax portal login, sealed with your shared secret so only TaxStreem can open it:

```go
sealed, err := client.SealLogin(map[string]string{"email": "finance@acme.example", "password": os.Getenv("NRS_PASSWORD")}) // NRS
lirs, err := client.SealLogin(map[string]string{"payerId": "C-0001234", "password": os.Getenv("LIRS_PASSWORD")})          // LIRS

_, err = client.Flux.VatSingle(ctx, map[string]any{
	"filingId": "vat-2026-11-acme", "encryptedPayload": sealed, "taxId": "12345678-0001",
	"month": 11, "year": 2026, "vatAmount": 67500, "interestAmount": 0, "penaltyAmount": 0,
	"scheduleUrl": "https://files.example.com/vat-2026-11.xlsx",
})
```

The result arrives at your webhook.

## Webhooks

```go
http.HandleFunc("/webhooks/taxstreem", func(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	if !taxstreem.VerifyWebhook(raw, r.Header.Get("X-Webhook-Signature"), os.Getenv("TAXSTREEM_WEBHOOK_SECRET")) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusOK)
})
```

## Errors and retries

A failed call returns an `*taxstreem.APIError` with `Status`, `Message`, `Code` (for example `DAILY_CAP_EXCEEDED`), `Errors` (one entry per field the API refused) and `Body`. `Status` is 0 when no answer came back.

Calls that cannot do the work twice (reads, and calls with an idempotency key or a filing id) are retried on network failures, 429, 500, 502, 503 and 504, up to twice by default with a growing, random wait. Where an endpoint takes an `Idempotency-Key`, the SDK sends yours or makes one for the call and keeps it across its retries. A spent daily cap is not retried. Other calls are made once.

Client options: `taxstreem.New(key, secret, taxstreem.WithMaxRetries(n), taxstreem.WithHTTPClient(h), taxstreem.WithBaseURL(u))`. The default HTTP client times out after 60 seconds.

## Methods

<!-- methods:start -->

### `client.Flux`

Flux: VAT, WHT and CIT returns with the NRS; PIT, PAYE, WHT and annual returns with LIRS.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `CitSingle(ctx, body)` | `POST /v1/flux/cit-filing/single` | File a CIT return |
| `CompanyAnnualReturns(ctx, body)` | `POST /v1/flux/company-filing/annual-returns` | File a company's annual returns |
| `CompanyOperation(ctx, body)` | `POST /v1/flux/company-filing/operations` | After a company filing |
| `CompanyPaye(ctx, body)` | `POST /v1/flux/company-filing/paye` | File a company's PAYE |
| `CompanyWht(ctx, body)` | `POST /v1/flux/company-filing/wht` | Raise a company's WHT bills |
| `PitBatch(ctx, body)` | `POST /v1/flux/pit-filing/batch` | File many PIT returns |
| `PitOperation(ctx, body)` | `POST /v1/flux/pit-filing/operations` | After a PIT filing |
| `PitSingle(ctx, body)` | `POST /v1/flux/pit-filing/single` | File a PIT return |
| `TaxProfileRead(ctx, body)` | `POST /v1/flux/tax-profile` | Read a tax profile |
| `TaxProfileGet(ctx, filerRef, query)` | `GET /v1/flux/tax-profile/{filerRef}` | Get a tax profile |
| `ValidateRc(ctx, rc)` | `GET /v1/flux/validate/rc/{rc}` | Look up a company by RC number |
| `ValidateTaxId(ctx, taxId)` | `GET /v1/flux/validate/taxid/{taxId}` | Look up a business by Tax ID |
| `VatBatch(ctx, body)` | `POST /v1/flux/vat-filing/batch` | File many VAT returns |
| `VatSingle(ctx, body)` | `POST /v1/flux/vat-filing/single` | File a VAT return |
| `WhtBatch(ctx, body)` | `POST /v1/flux/wht-filing/batch` | File many WHT returns |
| `WhtSingle(ctx, body)` | `POST /v1/flux/wht-filing/single` | File a WHT return |

### `client.Numen`

Numen: the tax treatment of transactions, CIT computations and PIT filing packs.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `CitCompute(ctx, body)` | `POST /v1/numen/cit/compute` | Work out a company's CIT |
| `CitComputeBatch(ctx, body)` | `POST /v1/numen/cit/compute/batch` | Work out CIT for several companies |
| `CitGet(ctx, computationId)` | `GET /v1/numen/cit/compute/{computationId}` | Get a CIT computation |
| `PitPack(ctx, body)` | `POST /v1/numen/pit/filing-pack` | Work out a person's PIT |
| `GetPitPack(ctx, packId, query)` | `GET /v1/numen/pit/filing-pack/{packId}` | Get a PIT filing pack |
| `PitCategories(ctx, packId, body)` | `PATCH /v1/numen/pit/filing-pack/{packId}/categories` | Confirm categories in a PIT pack |
| `TreatBatch(ctx, body)` | `POST /v1/numen/transaction-tax-treatment/batch` | Tax treatment of many transactions |
| `BatchStatus(ctx, jobId)` | `GET /v1/numen/transaction-tax-treatment/batch/{job_id}/status` | Whether a job is still running |
| `TreatSingle(ctx, body)` | `POST /v1/numen/transaction-tax-treatment/single` | Tax treatment of a transaction |

### `client.Prism`

Prism: supplier invoices read and checked, with the VAT and WHT on each line.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `AnalyzeBatch(ctx, body)` | `POST /v1/prism/invoice-analyze/batch` | Analyse many invoices |
| `BatchStatus(ctx, jobId)` | `GET /v1/prism/invoice-analyze/batch/{job_id}/status` | Whether a job is still running |
| `AnalyzeSingle(ctx, body)` | `POST /v1/prism/invoice-analyze/single` | Analyse an invoice |
| `TreatmentBatch(ctx, body)` | `POST /v1/prism/invoice-treatment/batch` | Analyse many invoices (older name) (older name) |
| `TreatmentSingle(ctx, body)` | `POST /v1/prism/invoice-treatment/single` | Analyse an invoice (older name) (older name) |
| `TreatmentStatus(ctx, jobId)` | `GET /v1/prism/invoice-treatment/{job_id}/status` | Whether a job is still running (older name) (older name) |

### `client.Einvoicing`

E-invoicing: invoices validated, signed and cleared with the NRS.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `Entities(ctx, query)` | `GET /v1/einvoicing/entities` | Search NRS entities |
| `Entity(ctx, id, query)` | `GET /v1/einvoicing/entities/{id}` | An NRS entity |
| `SearchInvoices(ctx, query)` | `GET /v1/einvoicing/invoices` | Search a merchant's invoices |
| `SignInvoice(ctx, body)` | `POST /v1/einvoicing/invoices/sign` | Sign an invoice |
| `ValidateInvoice(ctx, body)` | `POST /v1/einvoicing/invoices/validate` | Validate an invoice with NRS |
| `ConfirmInvoice(ctx, irn, query)` | `GET /v1/einvoicing/invoices/{irn}/confirm` | Confirm an invoice at NRS |
| `DownloadInvoice(ctx, irn, query)` | `GET /v1/einvoicing/invoices/{irn}/download` | Download a signed invoice |
| `UpdatePayment(ctx, irn, body)` | `PATCH /v1/einvoicing/invoices/{irn}/payment` | Update an invoice's payment status |
| `PaymentQr(ctx, irn, body)` | `POST /v1/einvoicing/invoices/{irn}/payment-qr` | A QR code to pay an invoice |
| `Qr(ctx, irn, body)` | `POST /v1/einvoicing/invoices/{irn}/qr` | NRS's QR code for an invoice |
| `ConfirmTransmission(ctx, irn, body)` | `PATCH /v1/einvoicing/invoices/{irn}/transmit` | Confirm receipt of a sent invoice |
| `Transmit(ctx, irn, body)` | `POST /v1/einvoicing/invoices/{irn}/transmit` | Send a signed invoice to the buyer |
| `MakeIrn(ctx, body)` | `POST /v1/einvoicing/irn` | Make an IRN |
| `ValidateIrn(ctx, body)` | `POST /v1/einvoicing/irn/validate` | Check an IRN with NRS |
| `ListMerchants(ctx)` | `GET /v1/einvoicing/merchants` | List your merchants |
| `CreateMerchant(ctx, body)` | `POST /v1/einvoicing/merchants` | Register a merchant |
| `RemoveMerchant(ctx, id)` | `DELETE /v1/einvoicing/merchants/{id}` | Remove a merchant |
| `GetMerchant(ctx, id)` | `GET /v1/einvoicing/merchants/{id}` | Get a merchant |
| `UpdateMerchant(ctx, id, body)` | `PATCH /v1/einvoicing/merchants/{id}` | Change a merchant |
| `VatPostPayment(ctx, body)` | `POST /v1/einvoicing/reports/vat-postpayment` | Report VAT after payment |
| `Resources(ctx, list)` | `GET /v1/einvoicing/resources/{list}` | An NRS code list |
| `LookupTin(ctx, tin, query)` | `GET /v1/einvoicing/transmit/lookup/tin/{tin}` | Look up sent invoices by TIN |
| `LookupIrn(ctx, irn, query)` | `GET /v1/einvoicing/transmit/lookup/{irn}` | Look up a sent invoice by IRN |

### `client.Pit`

Hosted PIT: sessions on the page where a person files their personal income tax.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `ListSessions(ctx, query)` | `GET /v1/pit/sessions` | List your PIT sessions |
| `CreateSession(ctx, body)` | `POST /v1/pit/sessions` | Open a hosted PIT session |
| `GetSession(ctx, id)` | `GET /v1/pit/sessions/{id}` | Get a PIT session |
| `CancelSession(ctx, id)` | `POST /v1/pit/sessions/{id}/cancel` | Cancel a PIT session |
| `SessionLink(ctx, id, body)` | `POST /v1/pit/sessions/{id}/link` | Send a fresh link |

### `client.Countev`

Countev: items, stock and sales for each merchant.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `ListMerchants(ctx, query)` | `GET /v1/countev/merchants` | List your merchants |
| `CreateMerchant(ctx, body)` | `POST /v1/countev/merchants` | Create a merchant |
| `GetMerchant(ctx, id)` | `GET /v1/countev/merchants/{id}` | Get a merchant |
| `UpdateMerchant(ctx, id, body)` | `PATCH /v1/countev/merchants/{id}` | Update a merchant |
| `ListItems(ctx, id, query)` | `GET /v1/countev/merchants/{id}/items` | List items |
| `CreateItem(ctx, id, body)` | `POST /v1/countev/merchants/{id}/items` | Create an item |
| `GetItem(ctx, id, itemId)` | `GET /v1/countev/merchants/{id}/items/{itemId}` | Get an item |
| `UpdateItem(ctx, id, itemId, body)` | `PATCH /v1/countev/merchants/{id}/items/{itemId}` | Update an item |
| `OpeningStock(ctx, id, itemId, body)` | `POST /v1/countev/merchants/{id}/items/{itemId}/opening-stock` | Record stock on hand |
| `ListLocations(ctx, id)` | `GET /v1/countev/merchants/{id}/locations` | List locations |
| `CreateLocation(ctx, id, body)` | `POST /v1/countev/merchants/{id}/locations` | Add a location |
| `UpdateLocation(ctx, id, locationId, body)` | `PATCH /v1/countev/merchants/{id}/locations/{locationId}` | Update a location |
| `Report(ctx, id, report, query)` | `GET /v1/countev/merchants/{id}/reports/{report}` | An inventory report |
| `ListSales(ctx, id, query)` | `GET /v1/countev/merchants/{id}/sales` | List sales and returns |
| `CreateSale(ctx, id, body)` | `POST /v1/countev/merchants/{id}/sales` | Record a sale |
| `GetSale(ctx, id, saleId)` | `GET /v1/countev/merchants/{id}/sales/{saleId}` | Get a sale |
| `ReturnSale(ctx, id, saleId, body)` | `POST /v1/countev/merchants/{id}/sales/{saleId}/returns` | Take a return |
| `VoidSale(ctx, id, saleId, body)` | `POST /v1/countev/merchants/{id}/sales/{saleId}/void` | Void a sale |
| `StockLevels(ctx, id, query)` | `GET /v1/countev/merchants/{id}/stock` | Stock on hand |
| `AdjustStock(ctx, id, body)` | `POST /v1/countev/merchants/{id}/stock/adjustments` | Adjust stock to a count |
| `StockMovements(ctx, id, query)` | `GET /v1/countev/merchants/{id}/stock/movements` | Stock movements |
| `ReceiveStock(ctx, id, body)` | `POST /v1/countev/merchants/{id}/stock/receipts` | Receive stock |
| `TransferStock(ctx, id, body)` | `POST /v1/countev/merchants/{id}/stock/transfers` | Move stock between locations |
| `GetTransfer(ctx, id, transferId)` | `GET /v1/countev/merchants/{id}/stock/transfers/{transferId}` | Get a transfer |
| `ReceiveTransfer(ctx, id, transferId)` | `POST /v1/countev/merchants/{id}/stock/transfers/{transferId}/receive` | Receive a transfer |
| `ListTills(ctx, id)` | `GET /v1/countev/merchants/{id}/tills` | List tills |
| `CreateTill(ctx, id, body)` | `POST /v1/countev/merchants/{id}/tills` | Add a till |
| `RemoveTill(ctx, id, tillId)` | `DELETE /v1/countev/merchants/{id}/tills/{tillId}` | Remove a till |
| `UpdateTill(ctx, id, tillId, body)` | `PATCH /v1/countev/merchants/{id}/tills/{tillId}` | Rename or move a till |

### `client.Atlas`

Atlas: double-entry books, reports and financial statements for each merchant.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `ListMerchants(ctx, query)` | `GET /v1/atlas/merchants` | List your merchants |
| `CreateMerchant(ctx, body)` | `POST /v1/atlas/merchants` | Create a merchant |
| `GetMerchant(ctx, id)` | `GET /v1/atlas/merchants/{id}` | Get a merchant |
| `UpdateMerchant(ctx, id, body)` | `PATCH /v1/atlas/merchants/{id}` | Update a merchant |
| `Accounts(ctx, id)` | `GET /v1/atlas/merchants/{id}/accounts` | Chart of accounts |
| `CreateAccount(ctx, id, body)` | `POST /v1/atlas/merchants/{id}/accounts` | Add an account |
| `FinancialStatements(ctx, id, body)` | `POST /v1/atlas/merchants/{id}/reports/financial-statements` | Financial statements |
| `ManagementReport(ctx, id, body)` | `POST /v1/atlas/merchants/{id}/reports/management` | Management accounts |
| `Report(ctx, id, report, query)` | `GET /v1/atlas/merchants/{id}/reports/{report}` | A ledger report |
| `PostTransaction(ctx, id, body)` | `POST /v1/atlas/merchants/{id}/transactions` | Post a transaction |
| `GetTransaction(ctx, id, ref)` | `GET /v1/atlas/merchants/{id}/transactions/{ref}` | Get a transaction |
| `ReverseTransaction(ctx, id, ref, body)` | `POST /v1/atlas/merchants/{id}/transactions/{ref}/reverse` | Reverse a transaction |

### `client.Connect`

Connect with TaxStreem: act for businesses that connected your app.

| Method | Endpoint | What it does |
| --- | --- | --- |
| `ListConnections(ctx, query)` | `GET /v1/connect/connections` | List your connections |
| `Disconnect(ctx, id)` | `DELETE /v1/connect/connections/{id}` | Disconnect |
| `GetConnection(ctx, id)` | `GET /v1/connect/connections/{id}` | Get a connection |
| `ListBills(ctx, id, query)` | `GET /v1/connect/connections/{id}/bills` | List bills |
| `CreateBill(ctx, id, body)` | `POST /v1/connect/connections/{id}/bills` | Enter a bill |
| `GetBill(ctx, id, billId)` | `GET /v1/connect/connections/{id}/bills/{billId}` | Get a bill |
| `PayBill(ctx, id, billId, body)` | `POST /v1/connect/connections/{id}/bills/{billId}/payments` | Pay a bill |
| `Business(ctx, id)` | `GET /v1/connect/connections/{id}/business` | The business |
| `FinancialStatements(ctx, id, body)` | `POST /v1/connect/connections/{id}/financial-statements` | Financial statements |
| `ListInvoices(ctx, id, query)` | `GET /v1/connect/connections/{id}/invoices` | List invoices |
| `CreateInvoice(ctx, id, body)` | `POST /v1/connect/connections/{id}/invoices` | Raise an invoice |
| `GetInvoice(ctx, id, invoiceId)` | `GET /v1/connect/connections/{id}/invoices/{invoiceId}` | Get an invoice |
| `CreatePayout(ctx, id, body)` | `POST /v1/connect/connections/{id}/payouts` | Send a payout |
| `GetPayout(ctx, id, payoutId)` | `GET /v1/connect/connections/{id}/payouts/{payoutId}` | Get a payout |
| `Report(ctx, id, report, query)` | `GET /v1/connect/connections/{id}/reports/{report}` | A ledger report |
| `RequestReturn(ctx, id, body)` | `POST /v1/connect/connections/{id}/returns` | Ask to file a VAT or WHT return |
| `GetReturn(ctx, id, returnId)` | `GET /v1/connect/connections/{id}/returns/{returnId}` | Where a return stands |
| `Token(ctx, body)` | `POST /v1/connect/token` | Exchange the code for a connection |

<!-- methods:end -->

## Keeping up with the API

`generated.go` and the method list above are written by `python3 scripts/generate.py` from the API's OpenAPI description at `https://api.taxstreem.com/v1/openapi.json`. Run it, then `go test ./...`, when the API changes.
