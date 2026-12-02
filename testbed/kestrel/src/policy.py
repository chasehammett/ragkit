"""Security, IT and HR policies, several in three versions (fictional)."""

EVERYONE = ["everyone"]
SEC = ["security"]
HR = ["hr"]
HRLEAD = ["hr", "leadership"]

DOCS = [
    # Password and MFA policy, three versions. Only 2026 is current.
    dict(id="policy-password-2024", title="Password and MFA policy (2024)", groups=EVERYONE, fmt="pdf", date="2024-02-01", status="superseded", body="""# Password and Multi-Factor Authentication Policy

Effective February 1, 2024.

## Passwords

- Minimum length: 12 characters, including at least one number and one symbol.
- Passwords must be changed every 90 days.
- The last 5 passwords cannot be reused.

## Multi-factor authentication

MFA is required for email, the VPN and all production systems. Approved methods: authenticator app or SMS code.

## Lockout

Accounts lock after 5 failed sign-in attempts for 15 minutes.
"""),
    dict(id="policy-password-2025", title="Password and MFA policy (2025)", groups=EVERYONE, fmt="pdf", date="2025-02-01", status="superseded", body="""# Password and Multi-Factor Authentication Policy

Effective February 1, 2025. Replaces the 2024 policy.

## Passwords

- Minimum length: 14 characters. No composition rules; passphrases are encouraged.
- Passwords are no longer changed on a schedule. Change it only if you suspect it is compromised.
- Use the company password manager for all work accounts.

## Multi-factor authentication

MFA is required for every company system. Approved methods: authenticator app or hardware security key. **SMS codes are deprecated** and will stop being accepted in 2026.

## Lockout

Accounts lock after 8 failed attempts for 15 minutes.
"""),
    dict(id="policy-password-2026", title="Password and MFA policy (2026)", groups=EVERYONE, fmt="pdf", date="2026-03-01", status="current", body="""# Password and Multi-Factor Authentication Policy

Effective March 1, 2026. Replaces the 2025 policy.

## Passwords

- Minimum length: 14 characters. Passphrases are encouraged.
- No scheduled password changes. Change a password immediately if you suspect compromise and tell Security in #security-help.
- All work credentials live in the company password manager.

## Multi-factor authentication

- Required for every company system.
- **Passkeys are required** to sign in to the Beacon admin console and the internal admin tools.
- **Hardware security keys are required for production access** (SSH, database consoles, cloud accounts). Each engineer is issued two keys; keep the spare at home.
- **SMS codes are prohibited.**

## Lockout

Accounts lock after 8 failed attempts. Unlock through the IT portal after identity verification; IT never asks for your password.

## Exceptions

Exceptions need written approval from the Security lead and expire after 90 days.
"""),
    # Data retention, three versions.
    dict(id="policy-retention-2024", title="Data retention policy (2024)", groups=EVERYONE, fmt="pdf", date="2024-01-15", status="superseded", body="""# Data Retention Policy

Effective January 15, 2024.

| Data | Retention |
| --- | --- |
| Customer work orders and attachments | 7 years |
| Application logs | 1 year |
| Audit logs | 7 years |
| Database backups | 30 days |
"""),
    dict(id="policy-retention-2025", title="Data retention policy (2025)", groups=EVERYONE, fmt="pdf", date="2025-04-01", status="superseded", body="""# Data Retention Policy

Effective April 1, 2025. Replaces the 2024 policy.

| Data | Retention |
| --- | --- |
| Customer work orders and attachments | 7 years |
| Application logs | 400 days |
| Audit logs | 7 years |
| Database backups | 35 days |

Deletion runs weekly. Legal holds override every period above.
"""),
    dict(id="policy-retention-2026", title="Data retention policy (2026)", groups=EVERYONE, fmt="pdf", date="2026-04-01", status="current", body="""# Data Retention Policy

Effective April 1, 2026. Replaces the 2025 policy.

| Data | Retention |
| --- | --- |
| Customer work orders and attachments | 6 years after the customer's contract ends, unless the contract sets a different period |
| Application logs | 180 days |
| Audit logs | 7 years |
| Database backups | 35 days |
| Mobile device diagnostic uploads | 30 days |

## Rules

- Deletion jobs run weekly and log what they deleted to the audit log.
- A legal hold suspends deletion for the data it covers until Legal releases it.
- Government contracts commonly set their own retention; the contract wins.
"""),
    dict(id="policy-acceptable-use", title="Acceptable use policy", groups=EVERYONE, fmt="pdf", date="2025-06-01", status="current", body="""# Acceptable Use Policy

Effective June 1, 2025.

- Company devices are for work. Light personal use is fine; storing personal media libraries is not.
- Never put customer data into personal accounts, personal devices, or public AI tools. Approved AI tools are listed in the IT portal under Approved Software.
- Do not install browser extensions that read page content unless they are on the approved list.
- Report lost or stolen devices to IT within **1 hour** at it-help@kestrelridge.example or #it-help.
"""),
    dict(id="policy-incident-reporting", title="Security incident reporting policy", groups=EVERYONE, fmt="md", date="2025-09-01", status="current", body="""# Reporting a security incident

If you think something is wrong (a phishing email you clicked, a lost laptop, a secret committed to a repository, a customer reporting suspicious activity), report it **immediately** in #security-help or by paging Security through PagerDuty (service: `security-oncall`).

Do not try to investigate on your own, do not delete evidence, and do not contact the affected customer yourself. Security will lead.

You will never be disciplined for reporting a mistake you made promptly.
"""),
    dict(id="policy-vuln-patching", title="Vulnerability management and patch SLAs", groups=SEC, fmt="md", date="2026-01-20", status="current", body="""# Vulnerability management

## Patch deadlines

| Severity (CVSS) | Internet-facing systems | Internal systems |
| --- | --- | --- |
| Critical (9.0+) | 72 hours | 7 days |
| High (7.0-8.9) | 7 days | 30 days |
| Medium (4.0-6.9) | 30 days | 90 days |
| Low | next scheduled maintenance | next scheduled maintenance |

Government contracts may require shorter deadlines; check the contract's security addendum.

## Exceptions

A missed deadline needs a documented exception approved by the Security lead with a compensating control and a new date no more than 30 days out.
"""),
    # IT
    dict(id="it-laptop", title="Laptop setup and refresh", groups=EVERYONE, fmt="md", date="2026-01-05", status="current", body="""# Laptops

New employees get a 14-inch MacBook Pro (engineers) or MacBook Air (everyone else). Laptops are refreshed every **3 years**, or sooner if repair costs more than half a replacement.

## Day-one setup

1. Sign in and enroll in device management (MDM) within **24 hours**; unenrolled devices lose access to company systems.
2. FileVault disk encryption is required and enforced by MDM.
3. Install the company password manager and set up your hardware security keys (engineers) or passkey (everyone).

Return your laptop within 5 business days of your last day.
"""),
    dict(id="it-vpn", title="KR Connect VPN", groups=EVERYONE, fmt="md", date="2025-11-03", status="current", body="""# KR Connect (VPN)

KR Connect is the company VPN, built on WireGuard. You need it for internal tools and for any production access.

- Install from the IT portal; it configures itself from your device certificate.
- Split tunneling is **disabled**: all traffic goes through the VPN while it is connected.
- Production access additionally requires your hardware security key at connect time.

If KR Connect will not connect, check that your device is enrolled in MDM, then post in #it-help with the output of `krconnect diag`.
"""),
    dict(id="it-software-request", title="Requesting software and tools", groups=EVERYONE, fmt="md", date="2026-02-01", status="current", body="""# Requesting software

Request software through the **Helm** IT portal (helm.kestrelridge.example). Approved tools install immediately.

Anything that will touch customer data needs a security review first, which takes about **5 business days**. AI tools always need review, even free ones.

Personal accessories and peripherals up to **$300 per year** can be expensed without approval; see the travel and expense policy.
"""),
    # HR: PTO versions
    dict(id="policy-pto-2024", title="Paid time off policy (2024)", groups=EVERYONE, fmt="pdf", date="2024-01-01", status="superseded", body="""# Paid Time Off

Effective January 1, 2024.

| Years of service | PTO days per year |
| --- | --- |
| 0 to 3 | 15 |
| 3 or more | 20 |

Up to 5 unused days carry over to the next year. PTO accrues each pay period.
"""),
    dict(id="policy-pto-2025", title="Paid time off policy (2025)", groups=EVERYONE, fmt="pdf", date="2025-01-01", status="superseded", body="""# Paid Time Off

Effective January 1, 2025. Replaces the 2024 policy.

| Years of service | PTO days per year |
| --- | --- |
| 0 to 4 | 18 |
| 5 or more | 23 |

Up to 10 unused days carry over. Requests longer than 3 days need one week's notice.
"""),
    dict(id="policy-pto-2026", title="Paid time off policy (2026)", groups=EVERYONE, fmt="pdf", date="2026-01-01", status="current", body="""# Paid Time Off

Effective January 1, 2026. Replaces the 2025 policy.

| Years of service | PTO days per year |
| --- | --- |
| 0 to 4 | 20 |
| 5 or more | 25 |

- Everyone also gets **2 floating holidays** per year, which do not carry over.
- Up to **10** unused PTO days carry over to the next year; any excess is forfeited on January 1.
- Requests longer than 3 consecutive days need **two weeks'** notice to your manager.
- Sick time is separate and unlimited within reason; see your manager.
"""),
    dict(id="policy-parental-leave", title="Parental leave", groups=EVERYONE, fmt="pdf", date="2025-07-01", status="current", body="""# Parental Leave

Effective July 1, 2025.

- Birthing parents: **16 weeks** fully paid.
- Non-birthing parents, including adoptive and foster parents: **12 weeks** fully paid.
- Eligible after **90 days** of employment.
- Leave can be taken in up to two blocks within 12 months of the child's arrival.

Tell HR at least 30 days before your planned start when you can. HR handles benefits continuation.
"""),
    dict(id="policy-remote-work", title="Remote work policy", groups=EVERYONE, fmt="md", date="2025-10-01", status="current", body="""# Remote work

Kestrel Ridge is remote-first. You can work from anywhere in the United States where we are registered as an employer: Idaho, New Mexico, Colorado, Utah, Arizona, Washington, Oregon and Texas. Working from another state for more than 30 days in a year needs HR approval.

- One-time home office stipend: **$600**.
- Internet reimbursement: **$50 per month**.
- Working from outside the US, even briefly, needs Security approval because of customer data residency commitments.
"""),
    dict(id="policy-travel-expense", title="Travel and expense policy", groups=EVERYONE, fmt="pdf", date="2026-01-15", status="current", body="""# Travel and Expense Policy

Effective January 15, 2026.

## Per diem for meals

| Location | Meals per day | Lodging cap per night |
| --- | --- | --- |
| Standard cities | $64 | $225 |
| High-cost cities (Seattle, Denver, Washington DC, San Francisco, New York) | $79 | $310 |

## Airfare

Economy for flights under 6 hours. Premium economy is allowed for flights of 6 hours or more.

## Submitting expenses

Submit within **30 days** of the trip with itemized receipts for anything over $25. Expenses submitted after 90 days are not reimbursed.

## Equipment

Accessories and peripherals up to $300 per year need no approval.
"""),
    dict(id="hr-holidays-2026", title="2026 company holidays", groups=EVERYONE, fmt="md", date="2025-11-20", status="current", body="""# 2026 company holidays

| Date | Holiday |
| --- | --- |
| January 1 | New Year's Day |
| January 19 | Martin Luther King Jr. Day |
| May 25 | Memorial Day |
| June 19 | Juneteenth |
| July 3 | Independence Day (observed) |
| September 7 | Labor Day |
| November 26 | Thanksgiving |
| November 27 | Day after Thanksgiving |
| December 24 | Christmas Eve |
| December 25 | Christmas Day |

Plus 2 floating holidays per person; see the PTO policy.
"""),
    dict(id="hr-performance-reviews", title="Performance review process", groups=EVERYONE, fmt="md", date="2026-03-10", status="current", body="""# Performance reviews

Reviews run twice a year, in **April** and **October**.

1. Self-review (one week).
2. Peer feedback: you nominate 3 to 5 peers; your manager picks at least 2.
3. Manager review and calibration across the department.
4. A conversation with your manager, then the written review is shared.

Promotions are decided in the October cycle only. Ratings: Below, Meets, Exceeds, Outstanding.
"""),
    dict(id="hr-comp-bands", title="Compensation bands 2026 (restricted)", groups=HRLEAD, fmt="pdf", date="2026-01-10", status="current", body="""# Engineering Compensation Bands, 2026

Restricted to HR and leadership. Base salary, US remote.

| Level | Title | Minimum | Maximum |
| --- | --- | --- | --- |
| E2 | Software Engineer II | $118,000 | $142,000 |
| E3 | Senior Software Engineer | $142,000 | $175,000 |
| E4 | Staff Software Engineer | $170,000 | $210,000 |
| E5 | Principal Engineer | $205,000 | $250,000 |
| M2 | Engineering Manager | $165,000 | $205,000 |

Offers above the band maximum need CFO approval.
"""),
    dict(id="hr-investigations", title="Workplace investigation procedure (restricted)", groups=HR, fmt="md", date="2025-08-01", status="current", body="""# Workplace investigation procedure

Restricted to the HR team.

1. Acknowledge the complaint within **2 business days**.
2. Assign an investigator who has no reporting relationship with anyone involved; use an outside investigator for complaints involving executives.
3. Interview the reporter, the subject and witnesses; keep notes in the HR case system only.
4. Conclude within **30 days** where possible, and inform both parties of the outcome without sharing other parties' private details.
5. Retaliation against a reporter is a separate violation and is investigated on its own.
"""),
]
