# Known issues

| ID | Issue | Workaround | Status |
| --- | --- | --- | --- |
| KI-118 | Android 14: switching between Wi-Fi and cellular mid-sync can duplicate a photo | Duplicates are harmless; delete one in the job's attachments | Fix planned for 5.8 |
| KI-121 | CSV imports over 50,000 rows fail with BCN-1095 | Split the file into parts under 50,000 rows | By design |
| KI-124 | Map tiles slow to load on government networks that inspect TLS | Ask the customer's IT to allowlist tiles.beacon.example | Investigating |
| KI-127 | Route replay shows straight lines when a device had no GPS fix | None; the job record itself is correct | Won't fix |
