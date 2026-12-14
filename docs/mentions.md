# Mentioning cluster owners

The report lists test clusters older than three days under "Please delete these!". The list names the cluster but not who created it, so nobody feels addressed.

When the owner of a cluster is known, the report appends a Slack mention to that line:

```
- `capa` / `example` / `org-alice` / `abc12` - <@U01ABCDEF>
```

Only clusters older than three days are mentioned. The report runs on weekdays at 08:00 and 17:00 UTC, so an owner is mentioned up to twice a day until the cluster is gone.

## How the owner is found

The report only knows the namespace of a cluster. A personal organization is named after its owner, so the namespace `org-alice` belongs to `alice`. The name after the `org-` prefix is looked up in the owners map. Names in the map are the organization name without the `org-` prefix, in lowercase, and listing the same name twice is an error. Clusters in other namespaces, and organizations without an entry, are listed without a mention.

List personal organizations only. An entry for a shared organization mentions that person for every cluster in it, twice a day. The mention is derived from the namespace name alone, so anyone who creates clusters in `org-alice` mentions Alice.

## Configuration

Set the `owners` value of the chart. The key is the organization name without the prefix, the value is the Slack user ID (the member ID from the Slack profile, not the display name):

```yaml
owners:
  alice: U01ABCDEF
  bob: U02GHIJKL
```

The chart passes the map to the job as `OWNER_SLACK_IDS` (`alice=U01ABCDEF,bob=U02GHIJKL`), which the `--owners` flag of `report` reads as well. An invalid entry makes the job fail before anything is posted.

Owners in the owners map are mentioned whether or not they are in the channel, so put them in it to make sure they see the context. The job does not check the response of the webhook, so a wrong or deactivated ID fails silently.

The Slack user IDs are not part of this repository. Set them in the configuration of the installation that runs the job.
