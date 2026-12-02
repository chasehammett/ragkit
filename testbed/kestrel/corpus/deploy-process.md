# Deploy process

## Release train

Beacon releases ship on a **two-week train**, every other Tuesday. Hotfixes can ship any weekday before 15:00 Mountain Time with an engineering manager's approval.

## Change approval

Every production change needs **two approving reviews**, at least one from the team that owns the service. Database migrations also need an approval from the Platform team.

## Freeze

No deploys from **December 15 through January 2**, except SEV1 fixes approved by the VP of Engineering.

## Rollback

Every deploy is a container image; rollback is `kr-deploy rollback <service>`, which restores the previous image within about 3 minutes. Roll back first, investigate second.
