# Notice

This project ships a list of third-party verification endpoints — URLs, headers
and body templates for services that send an OTP, an SMS or a verification call
when they are handed a phone number.

Those services are **not affiliated with this project**, do not endorse it, and
have given it no access or permission beyond what any ordinary sign-up form
gets. Every entry is a request a normal user could trigger by hand; nothing here
bypasses authentication or grants anything extra.

## Removal requests

If you operate one of these services and want your endpoint out:

- open an issue titled `endpoint removal` — no justification needed, or
- reach the maintainer through a private security advisory.

The entry is removed in the next commit and the tool keeps working for every
other endpoint. No argument, no hold-out list.

## On the sealed bank

The endpoint list is embedded in a sealed form rather than as readable text, so
it is not indexed, diffed or grepped from a clone. That is tidiness and a
smaller footprint, not a claim of ownership — the entries remain their
operators' property, and this notice is the channel for taking them out.

## Trademarks

Service names appear only to identify which endpoint sends what. All trademarks
belong to their owners.
