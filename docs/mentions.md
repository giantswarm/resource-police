# Mentioning cluster owners

The report lists test clusters older than three days under "Please delete these!". The list names the cluster but not who created it, so nobody feels addressed.

When the owner of a cluster is known, the report appends a Slack mention to that line:

```
- `capa` / `example` / `org-alice` / `abc12` - <@U01ABCDEF>
```

Only clusters older than three days are mentioned. The report runs on weekdays at 08:00 and 17:00 UTC, so an owner is mentioned up to twice a day until the cluster is gone.

## How the owner is found

The report only knows the namespace of a cluster. A personal organization is named after its owner, so the namespace `org-alice` belongs to `alice`. The name after the `org-` prefix is looked up in the owners map. Names in the map are the organization name without the `org-` prefix, in lowercase, and listing the same name twice is an error. Clusters in other namespaces, and organizations without an entry (and without a match in the lookup below), are listed without a mention.

List personal organizations only. An entry for a shared organization mentions that person for every cluster in it, twice a day. The mention is derived from the namespace name alone, so anyone who creates clusters in `org-alice` mentions Alice.

## Looking the owner up by email address

Keeping a map of Slack IDs by hand does not scale. Instead the job can look the owner up in Slack. Set the email domain of the owners and a Slack token:

```yaml
ownerEmailDomain: example.com
slackLookupToken: <token>
```

For every `org-<name>` namespace with a cluster older than three days, the job asks Slack for the member with the email address `<name>@example.com` (`users.lookupByEmail`) and mentions that member. If nobody has that address, the job looks for a member whose Slack username, display name or real name equals `<name>`, ignoring case. So `org-dana` finds the member whose display name is Dana although their email address is not `dana@example.com`. The whole name has to match, not a part of it. Each organization is looked up once per run. The mention is still posted by the webhook, in the same channel as before.

The token needs the `users:read.email` scope for the lookup by email address and the `users:read` scope for the lookup by name. A bot token of a Slack app is enough. The chart puts it into the secret of the job as `slackLookupToken`, and the job reads it from `SLACK_LOOKUP_TOKEN`. The domain is read from `OWNER_EMAIL_DOMAIN` and must be in lower case. The lookup also runs with `--dryrun`, only the post to Slack is skipped. The chart refuses to render if the domain is set without a token.

What to expect:

- The lookup by name only considers active members of the workspace whose email address is in `ownerEmailDomain`. Bots, guests and members with another email domain are ignored. If more than one member matches, nobody is mentioned. A member whose address is known but deactivated, or who is a guest, is not mentioned and not looked up by name either, so a former colleague's old cluster does not mention someone else with a similar name. Slack display names can be changed by everyone, so the lookup by name is less reliable than the lookup by email address. The member list is read once per run, and only if an organization was not found by email address.
- An organization that matches neither an email address nor a name is listed without a mention. So is a deactivated member. This only holds if nobody matches: a shared organization called `org-ops` mentions whoever has `ops@<domain>`, and `org-max` mentions whoever has `max@<domain>` or, if there is none, the one member called Max, who may not be the person who created the cluster. List personal organizations only.
- A person whose organization name matches neither their email address nor a Slack name needs an entry in `owners`. Organization names are DNS labels and cannot contain a dot, so `alice.smith@<domain>` is never found for `org-alicesmith`. Entries in `owners` always win over the lookup, and they are not looked up.
- If Slack rate limits a request and asks to wait up to ten seconds, the job waits and repeats the request once. If Slack fails the lookup by email address (an invalid token, a rate limit that persists or asks for a longer wait), the job stops looking up, still posts the report, and adds a line about the failure to the errors at the end of the message. Mentions found before the failure stay. If only the lookup by name fails, for example because the token has no `users:read` scope, the lookups by email address carry on and only the lookups by name stop. The failure is reported in the message as well.
- The same rule as for explicit entries applies: a mention is derived from the namespace name alone, so anyone who creates clusters in `org-alice` mentions Alice.

## Configuration

Set the `owners` value of the chart. The key is the organization name without the prefix, the value is the Slack user ID (the member ID from the Slack profile, not the display name):

```yaml
owners:
  alice: U01ABCDEF
  bob: U02GHIJKL
```

The chart passes the map to the job as `OWNER_SLACK_IDS` (`alice=U01ABCDEF,bob=U02GHIJKL`), which the `--owners` flag of `report` reads as well. An invalid entry makes the job fail before anything is posted.

Owners from the owners map and members found by the lookup are mentioned whether or not they are in the channel, so put them in it to make sure they see the context. The job does not check the response of the webhook, so a wrong or deactivated ID fails silently.

The Slack user IDs and the token are not part of this repository. Set them in the configuration of the installation that runs the job.
