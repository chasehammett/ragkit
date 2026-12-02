# KR Connect (VPN)

KR Connect is the company VPN, built on WireGuard. You need it for internal tools and for any production access.

- Install from the IT portal; it configures itself from your device certificate.
- Split tunneling is **disabled**: all traffic goes through the VPN while it is connected.
- Production access additionally requires your hardware security key at connect time.

If KR Connect will not connect, check that your device is enrolled in MDM, then post in #it-help with the output of `krconnect diag`.
