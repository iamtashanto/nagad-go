# Nagad Go SDK

Unofficial server-side client for Nagad hosted checkout. It connects to a payment bridge you run with Node.js and Redis. The bridge uses the existing Nagad server SDK for gateway authentication and payment verification. Run your own bridge with [the setup guide](https://nagad-sdk.tashanto.com/docs/integrations/).

## Install

```sh
go get github.com/iamtashanto/nagad-go@v0.1.0
```

## Try a demo without sandbox

Run the local payment bridge simulator with Node.js and npm.

```sh
npx --yes --package=nagad-server@0.1.3 nagad-demo
```

Use the bridge URL and bearer token printed in your terminal to configure this SDK.
Create a checkout, open the returned local URL and select a simulated outcome.
The demo uses no merchant credentials, Redis or real funds. [Open the demo guide](https://nagad-sdk.tashanto.com/docs/demo/).

## Connect

Set `NAGAD_BRIDGE_URL` to the bridge origin or reverse-proxy prefix and `NAGAD_BRIDGE_TOKEN` to the bridge's bearer credential. Both belong in server-side configuration.

```go
import (
    "context"
    "github.com/iamtashanto/nagad-go"
)

client, err := nagad.FromEnv(nil)
if err != nil {
    return err
}
checkout, err := client.Create(context.Background(), "ORDER001", "125.00", nil)
if err != nil {
    return err
}
// Persist checkout.PaymentID, then redirect to checkout.RedirectURL.
```

## Verify and fulfill

Create checkout from an authenticated merchant order with an amount stored in your database. Pass a BDT decimal string such as `"125.00"`. Save the payment reference returned by create against that order before redirecting. Treat the browser callback as a signal, look up the saved reference, and verify server-to-server. Fulfill only when the verified result has `paid: true` and its reference, order identifier, BDT amount and currency match your record. Use a database transaction or an outbox to make fulfillment idempotent.

A failed request can have an unknown outcome. Avoid retrying create automatically. The bridge's reconcile operation checks a previously saved payment reference. Merchant sandbox and live availability are documented in the [feature status](https://nagad-sdk.tashanto.com/docs/status/).

## License

MIT. Community project maintained by [TA Shanto](https://github.com/iamtashanto).
