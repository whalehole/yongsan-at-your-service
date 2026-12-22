# yas — yongsan at your service

A Go command-line application for concurrent GitLab tagging and Docker builds. Tag one repository or a configured list, and build images from an exact commit or Git tag without cloning repository history. Missing required inputs are prompted for in an interactive terminal.

## Requirements and installation

- Go 1.23 or newer to build the application.
- A GitLab personal, group, or project access token with access to the selected projects.
- Docker CLI on `PATH` and a reachable Docker daemon for actual builds and image deletion, including image-deletion dry runs. GitLab operations and build dry runs do not need Docker.

From this repository:

```bash
go build -o bin/yas ./cmd/yas
./bin/yas version
```

The examples below use `yas`. Add the built binary's directory to `PATH`, install it in a directory already on `PATH`, or replace `yas` with the absolute path to your binary. You can run it from any directory: the single configuration file is always `yas.yaml` beside the actual executable after resolving symlinks. `working_directory` selects the artifact directory, defaulting to the executable's directory. The build above therefore uses `bin/yas.yaml` and defaults to outputs under `bin/`.

To embed a release version:

```bash
go build -ldflags "-X main.version=v1.0.0" -o bin/yas ./cmd/yas
```

Git does not need to be installed to run `yas`: repository operations use GitLab's REST API.

## Quick start

Build or install the executable first, then run the following from any directory. After initialization, set `working_directory` in the created file if you want artifacts in another directory.

```bash
yas config init
# Edit the full path printed by config init with your GitLab URL, access token,
# repository lists, source refs, and image settings.
yas config validate

yas tag batch --branch release/1.2 --dry-run
yas build batch --tag v1.2.0 --dry-run
```

After reviewing the dry-run results, run the operation without `--dry-run`:

```bash
yas tag batch --branch release/1.2
yas build batch --tag v1.2.0
```

`config init` creates a commented `yas.yaml` example beside the executable, prints the full file path, and refuses to overwrite an existing file. Replace the example project identifiers before performing operations. You can also use [yas.example.yaml](yas.example.yaml) as a reference.

### Working directory and configuration

YAS reads one configuration file: `yas.yaml` beside the actual executable. For `/tools/yas`, the file is always `/tools/yas.yaml`; invoking a symlink uses the resolved executable's location. Keep all application settings, including GitLab access, repository lists, concurrency, and reporting preferences, in this file.

Run `/tools/yas config init` to create that starter file. To save artifacts under `/data/yas`, set `working_directory` in the same file while retaining your other settings:

```yaml
# /tools/yas.yaml, beside /tools/yas
version: 1
working_directory: /data/yas
```

In this example, settings still come from `/tools/yas.yaml`, and artifacts go under `/data/yas`. `config init` always targets the executable's directory, regardless of `working_directory`.

An omitted, empty, or `null` `working_directory` uses the executable's directory. A relative value is resolved from that directory, and an absolute value is honored. This setting changes artifact paths only; YAS does not load a configuration from the selected directory. There is no `--config` option, invocation-directory or parent-directory search, or prompt for an alternative configuration filename. A missing required configuration directs you to `yas config init`.

If your settings currently live in an output-folder `yas.yaml`, manually consolidate them into the executable-side file, preserving your desired `working_directory`. The old output-folder file is ignored. Existing settings are not moved or merged automatically, and initialization never overwrites a file.

Relative command-line input/output paths are resolved from the configured working directory. Default batch reports use `reports/`, image archives use `images/<batch-id>/`, release drafts use `release-notes/yaml/`, and rendered release HTML uses `release-notes/html/` there. Absolute paths are honored. Repository build contexts and Dockerfile paths retain their repository-relative meanings.

Use a built executable for initialization and normal runs: `go run` creates a temporary executable, which also changes the configuration location and default artifact directory. Help, version, and the interactive root menu do not require configuration. `config init` creates it; `config validate` checks it locally without a token. Release rendering and Docker image deletion work without GitLab settings or a token. They read the executable-side `yas.yaml` if present for artifact paths and applicable local settings, or use defaults when it is absent; malformed YAML is reported as an error.

## GitLab authentication

Put your access token directly in `yas.yaml` beside the executable:

```yaml
gitlab:
  url: https://gitlab.com
  token: "your-gitlab-access-token"
```

A nonempty `gitlab.token` takes precedence over environment authentication. Keep the configuration private and out of version control.

Alternatively, leave `token` empty and use `gitlab.token_env` to name an environment variable containing the token (default: `GITLAB_TOKEN`). The CLI does not prompt for a token or load `.env` files automatically.

For classic access-token scopes:

- Use `api` for tagging because the command creates tags through the REST API.
- A build-only token can use `read_api` for the read-only branch/tag/commit and source-archive requests used by this application. A `read_repository` scope alone should not be assumed to cover all these REST endpoints.

The token's scope and its owner's project access must both allow the requested operation. Group tokens are limited to their group; project tokens are limited to their project. Protected-tag rules still apply when creating tags. See [GitLab access-token scopes](https://docs.gitlab.com/security/tokens/access_token_scopes/) and [protected tags](https://docs.gitlab.com/user/project/protected_tags/).

For a self-managed server or an alternative token variable:

```yaml
gitlab:
  url: https://gitlab.example.com
  token_env: COMPANY_GITLAB_TOKEN
```

```bash
export COMPANY_GITLAB_TOKEN='your-access-token'
yas tag batch --branch release/1.2
```

`--gitlab-url` overrides the server URL. An explicit `--token-env NAME` selects environment authentication for that invocation, overriding a configured token. The URL can include a GitLab deployment prefix. Keep credentials out of the URL.

To skip certificate verification for a self-managed GitLab server, add this option to your existing `gitlab` block:

```yaml
gitlab:
  url: https://gitlab.stelabs.com
  insecure_skip_verify: true
```

`gitlab.insecure_skip_verify` defaults to `false`. Enabling it leaves the server's identity unchecked and can expose your access token to an impersonating server. The option applies to the application's GitLab HTTPS requests.

## Commands and interactive input

| Command | Purpose |
| --- | --- |
| `yas` | Show an operation menu when standard input is an interactive terminal; otherwise show help |
| `yas repo list` | List repositories in a configured GitLab group that contain an exact Git tag |
| `yas tag one` | Create a Git tag in one repository |
| `yas tag delete one` | Delete a named Git tag from one project |
| `yas tag delete batch` | Delete the same named Git tag from tagging projects |
| `yas tag batch` | Tag selected entries from `tagging.repositories` |
| `yas build one` | Build one image from a commit or Git tag |
| `yas build batch` | Build selected entries from `building.repositories` |
| `yas image delete batch` | Preview and delete exact matching tagged image references from the selected Docker daemon |
| `yas release scan` | Collect new release commits across selected repositories and write an editable YAML draft |
| `yas release render` | Turn selected release-notes YAML files into individual HTML documents with selectable grouping |
| `yas config init` | Create `yas.yaml` beside the executable without overwriting a file |
| `yas config validate` | Validate the entire configuration locally |
| `yas help [command]` | Display help, such as `yas help tag one` |
| `yas version` | Print the application version |

Every command also supports `--help`/`-h`.

### Optional group selection

Add group paths to `gitlab.groups` for single-repository prompts and repository discovery with `yas repo list`:

```yaml
gitlab:
  url: https://gitlab.com
  token: "your-gitlab-access-token"
  groups:
    - my-group
    - company/platform
```

When `--project` is missing, `yas tag one`, `yas tag delete one`, and `yas build one` offer those groups plus **Skip (enter full project path or ID)**. Select `company/platform` and enter `api` to use `company/platform/api`; enter `subgroup/api` to use `company/platform/subgroup/api`. After selecting a group, type only the path within it. Choose Skip to enter a full namespace/project path or numeric project ID without an automatic prefix.

For single-repository commands, omit `groups` or set `groups: []` to bypass group selection and enter the full project path directly. Explicit `--project` values bypass the menu and are never prefixed. Non-interactive commands still require `--project`. Batch group menus are derived from the project paths in the applicable repository list, independently of `gitlab.groups`, and select existing entries. `yas repo list` instead requires a configured group and discovers its repositories through GitLab.

### Group options for commands and batches

Single-repository command flags use the full project path or numeric ID directly:

```bash
yas tag one --project yas-dummy-group/dummy-1 --branch main --tag v1.2.0
yas tag delete one --project yas-dummy-group/dummy-1 --tag v1.2.0
yas build one --project yas-dummy-group/dummy-1 --tag v1.2.0 --image dummy-1:1.2.0
```

The `--group` and `--all-groups` flags apply to GitLab batch operations and release scans. `yas repo list` also accepts `--group` for one configured `gitlab.groups` entry, without an `--all-groups` option. Interactive single-repository flows still offer the optional `gitlab.groups` menu when `--project` is missing.

Interactive `tag batch`, `tag delete batch`, and `build batch` offer groups extracted from their own configured project lists plus **All groups**. For example, `yas-dummy-group/dummy-1` contributes the group `yas-dummy-group`; `company/team/service` contributes `company/team`. A numeric-only entry is offered under **Project IDs (no group path)**. Selecting a group limits execution to that exact full namespace, excluding other groups and nested namespaces.

The same filters are available without prompts:

```bash
yas tag batch --branch release/1.2 --group yas-dummy-group --tag v1.2.0
yas tag delete batch --group yas-dummy-group --tag v1.2.0
yas build batch --tag v1.2.0 --group yas-dummy-group
# Explicitly operate across the entire configured list:
yas tag batch --branch release/1.2 --all-groups
```

For batch operations and release scans, `--group` and `--all-groups` are mutually exclusive. An unknown group fails before any work. Repeatable `--only` values remain full configured project identifiers; when combined with `--group`, every selected project must belong to that group, otherwise the command fails. Supplying `--only` bypasses the group menu. In non-interactive mode, omitting group filters retains the existing behavior of processing the full list. These filters only select existing list entries; they do not add group prefixes to batch entries or discover projects on GitLab.

### Prompting

With an existing configuration and interactive standard input:

```bash
yas tag one
```

The CLI asks for a project, a source choice, the source branch/commit, and the destination Git tag. The source menu accepts a numbered choice: branch, commit, or commit with branch validation. Invalid interactive answers are explained and requested again.

Supplying some inputs skips those prompts:

```bash
yas tag one --project my-group/service-a --branch main
# Prompts only for the destination Git tag.
```

`yas build one` prompts for the project, source type (Git tag or commit), source value, and an optional output image override (Enter accepts the generated name). Optional settings use configuration or built-in defaults; the CLI does not ask you to fill every optional field.

Batch commands obtain repository details from their own configuration list and do not prompt for missing repository fields. A missing or invalid executable-side `yas.yaml` is reported before operation prompts begin.

For CI and scripts, provide all required flags and use `--non-interactive`. Missing values produce an error instead of waiting for input. This behavior also applies automatically when standard input is not a terminal; piping answers into a command does not enable prompts.

## List repositories by Git tag

`yas repo list` discovers the repositories directly owned by one configured GitLab group and checks which contain an exact Git tag. It reads GitLab metadata without downloading source archives, cloning history, invoking Docker, or changing tags. The parent command also accepts the aliases `repository`, `repositories`, and `repos`.

```bash
yas repo list --group my-group --tag 1.2.9
# Keep machine-readable results without a saved HTML report:
yas repo list --group my-group --tag 1.2.9 --format json --no-report
# Override the configured worker count and job timeout:
yas repo list --group my-group --tag 1.2.9 --concurrency 4 --timeout 5m
```

Configure at least one group under `gitlab.groups`. An explicit `--group` must exactly match one of those entries, even in non-interactive mode. In an interactive terminal, an omitted group is selected from that list, followed by a prompt for the exact Git tag. Tags are entered manually rather than selected from a remotely enumerated tag list. The root menu also offers **List repositories by Git tag**. Non-interactive calls require both `--group` and `--tag`; blank or invalid inputs return exit code `2`.

Discovery reads every page of the group's projects visible to the GitLab token. It includes direct repositories and excludes shared projects and nested subgroup repositories. The results are independent of `tagging.repositories`, `building.repositories`, and `release.repositories`; the command checks the discovered projects even when they are absent from those lists.

Set the default repository-check concurrency in `yas.yaml` beside the executable:

```yaml
repo_list:
  concurrency: 8
```

This section is optional; existing configurations without it use `8`. The value must be a positive integer, and an explicit `--concurrency N` overrides it for one invocation. The command uses a goroutine worker pool with up to `N` repositories checked at once, including each repository's selected-tag lookup and accompanying-tag checks. It waits for every repository job to complete before returning. The job timeout defaults to `2m` and can be changed with a positive `--timeout` value. These settings are independent of the other operations' configuration settings.

Results include every checked repository, with matches first, failed or incomplete lookups next, and absent tags last. Project-path order is preserved within each group:

| Status | Meaning |
| --- | --- |
| `found` | The exact Git tag exists; the result includes its commit SHA and title when available |
| `failed` | The tag lookup, access verification, or accompanying-tag listing failed |
| `skipped` | The tag was confirmed absent in an accessible repository |

For example, the report presents these outcomes in this order, regardless of which lookup finished first:

| Repository | Report result |
| --- | --- |
| `my-group/api` | MATCHED |
| `my-group/restricted` | FAILED |
| `my-group/no-release-tag` | ABSENT |

The report's **Git tag** cell distinguishes the selected tag from a sorted, unique list of all other tags pointing to that same commit. Matching uses resolved commit IDs for lightweight and annotated tags; tags on ancestors or different commits are excluded.

JSON results expose `accompanying_tags`, `accompanying_tags_status` (`complete` or `failed`), and `accompanying_tags_error` on failure. If this listing fails, the selected tag's SHA and title are retained, the row is `failed`, and the report marks the other-tag list as unavailable or incomplete. A failed listing is not treated as proof that no other tags exist, and other repositories continue to be checked.

Tag absence is a normal result. Other repository checks continue after an individual failure; any failed check returns exit code `1`, while a completed listing with only found/absent results returns `0`. Group discovery failures return `1` before repository jobs begin and do not create a report. `--dry-run` is rejected because this command already performs read-only lookups and produces the requested results/report.

The normal HTML report and report-opening settings apply: use `--report`, `--no-report`, `--open-report`, or `--no-open-report` as needed. JSON stdout contains the ordered per-repository results; report paths and progress remain on stderr. GitLab authentication uses the executable-side configuration and token settings.

## Tagging

### Tag one repository

Tag the current tip of a branch:

```bash
yas tag one \
  --project my-group/service-a \
  --branch main \
  --tag v1.2.0
```

Tag a specific commit:

```bash
yas tag one \
  --project my-group/service-a \
  --commit 0123456789abcdef0123456789abcdef01234567 \
  --tag v1.2.0
```

The hash above is illustrative. Short hashes such as `f63850b` are also accepted (at least 7 hexadecimal characters). GitLab resolves the prefix to a full SHA before any tag creation or build. Missing or ambiguous prefixes fail; use a longer hash in that case. If GitLab returns 404 for a short hash, yas falls back to paginated commit metadata across all branches and tags, checks for a unique commit match, and verifies its full SHA. This fallback downloads no source files, but can be slower on large repositories. It is limited to 100,000 listed commits and the job timeout; incomplete searches fail rather than assuming uniqueness. Only commits exposed by GitLab’s listing can be found.

```bash
yas tag one --project my-group/service-a --commit f63850b --tag v1.2.0
yas build one --project my-group/service-a --commit f63850b --image service-a:1.2.0
```

Supply both a commit and branch to verify reachability before tagging:

```bash
yas tag one \
  --project my-group/service-a \
  --commit 0123456789abcdef0123456789abcdef01234567 \
  --branch release/1.2 \
  --tag v1.2.0 \
  --message "Release 1.2.0"
```

The selected commit must be the resolved branch tip or an ancestor of it. It does not have to be the latest commit. Branch-only tagging resolves the branch once and creates the tag at that SHA.

Project identifiers can be positive numeric IDs or full namespace paths, including nested groups:

```bash
yas tag one --project 12345 --branch main --tag v1.2.0
yas tag one --project company/platform/api --branch main --tag v1.2.0
```

`--message` adds an annotation to a new tag. Without an effective message, the new tag is lightweight. Existing tags are handled as follows:

- Same destination commit: report `skipped` and leave the existing tag and its annotation unchanged.
- Different destination commit: report `failed`; the application never moves the tag.

### Tag a configured list

Run `yas tag batch` or select **Tag repositories from config** in the `yas` menu. Choose a group or **All groups**, then choose **Branch** or **Existing tag**. Enter the source name once and supply the new tag when prompted. Only projects listed under `tagging.repositories` are eligible.

To create `1.2.1` on the commit already tagged `1.2.0` in each repository, preview the batch, then run it without `--dry-run`.

```bash
yas tag batch --all-groups --from-tag 1.2.0 --tag 1.2.1 --dry-run
yas tag batch --all-groups --from-tag 1.2.0 --tag 1.2.1
```

YAS looks up the source tag independently in each repository and uses its full commit SHA, including for annotated tags. The source tag stays in place. This mode ignores configured `commit` pins and requires no branch lookup. The terminal and HTML report show both tags. JSON uses `reference` for the existing tag, `reference_type: "tag"` for the source type, and `tag` for the destination.

| Result | Meaning |
| --- | --- |
| PASS | YAS created the destination tag at the source commit. |
| SKIPPED | The destination already points to that commit. Its annotation stays unchanged. |
| ABSENT | YAS verified the source tag is missing and left the repository unchanged. This is a nonfatal result. |
| FAILED | The destination points elsewhere, a lookup could not be verified, or the write failed. YAS never moves an existing tag. Other jobs continue. |
| PLANNED | A dry run found a destination tag to create. |

For branch-based tagging, use `--branch`. YAS uses the branch tip unless a repository has a pinned commit. A pinned commit must belong to that branch. A missing branch fails that repository's job.

```bash
yas tag batch --branch release/1.2
yas tag batch --branch release/1.2 --tag v2.0.0 --message "Release 2.0.0"
yas tag batch --branch release/1.2 --concurrency 4
yas tag batch --branch release/1.2 --only my-group/service-a --only my-group/service-b
```

Supply exactly one of `--branch` and `--from-tag` in non-interactive mode. The source is selected at runtime, with no implicit branch or shared `--commit`. The `--tag` and `--message` flags override destination tags and annotations for all selected entries. If any selected entry lacks a destination after applying the config defaults, YAS asks for one tag to apply to the whole selection. Non-interactive commands require `--tag` in that case.

`--only` is repeatable and matches configured project identifiers exactly. For example, use `--only 12345` when the entry uses the numeric ID `12345`, rather than its namespace path. An unknown identifier is an error. All entries matching a selected identifier are included, so a tagging list can contain multiple distinct destination tags for one project.

Listing a repository inside a group does not discover or include other projects in that group.

### Delete a tag

Delete one exact Git tag from a single repository:

```bash
yas tag delete one --project my-group/service-a --tag v1.2.0
```

Delete the same tag from every distinct project in `tagging.repositories` concurrently:

```bash
yas tag delete batch --tag v1.2.0
# Preview without deleting:
yas tag delete batch --tag v1.2.0 --dry-run
# Optionally restrict projects or concurrency:
yas tag delete batch --tag v1.2.0 --only my-group/service-a --concurrency 4
```

Both commands prompt for missing required inputs in an interactive terminal. The tag to delete must be supplied through `--tag` or a prompt; it never comes from `defaults.tag` or an entry's `tag`. Batch deletion uses only project identifiers from the tagging list, ignores branch/commit/tag/message creation settings, and runs each distinct configured project identifier once. It does not use the building list.

Results are `deleted`, `skipped` for an already-absent tag in an accessible project, `planned` for an existing tag in a dry run, or `failed`. Permission errors and missing/inaccessible projects are failures. Independent jobs continue and any failure returns exit code 1. Existing timeout, JSON, non-interactive, authentication, and batch selection flags apply.

Deletion removes the remote Git tag regardless of its commit, and does not change local tags or delete Docker image tags. GitLab deletion permissions and protected-tag rules apply. These commands issue actual deletions unless `--dry-run` is supplied.

## Delete Docker images

`yas image delete batch` selects tagged image references from the Docker daemon chosen by your current Docker context and environment. It needs the Docker CLI and a reachable daemon. Configuration is optional, and no GitLab settings or token are required. This command removes daemon image references; `yas tag delete` removes GitLab tags. Images in a registry are not deleted. [Docker image removal reference](https://docs.docker.com/reference/cli/docker/image/rm/)

```bash
# Preview every tag whose repository basename is exactly accesscontrols-service:
yas image delete batch --name accesscontrols-service --dry-run
# Approve those matching removals:
yas image delete batch --name accesscontrols-service --yes
# Preview one exact tag across all repositories in the selected daemon:
yas image delete batch --tag 1.2.9 --dry-run
# Delete those exact tag matches with up to four simultaneous jobs:
yas image delete batch --tag 1.2.9 --yes --concurrency 4
# Narrow both the repository and tag:
yas image delete batch --name registry.example.com/team/accesscontrols-service --tag 1.2.9 --yes
```

| Selection | Matching rule |
| --- | --- |
| `--name accesscontrols-service` | Exact final repository component, across namespaces and registries |
| `--name registry.example.com/team/accesscontrols-service` | Exact full repository path |
| `--tag 1.2.9` | Exact tag across all repositories |
| Both `--name` and `--tag` | Both conditions must match |

Matching uses no wildcards or substring searches. Untagged/dangling images are excluded. The preview lists each matching full `repository:tag` reference and its image ID, even when several references share an ID.

With neither selection flag supplied, interactive mode offers selection by name or tag. It then displays the preview and asks for confirmation with **No** as the default. The root menu also offers **Delete Docker images**. `--yes` skips confirmation. Non-interactive deletion requires `--yes`; `--dry-run` previews planned work without requiring confirmation or removing references.

The application snapshots the inventory and displays the preview once. Each worker rechecks its reference before removal to confirm it still points to the snapshotted image ID: a changed reference fails, and a reference already absent is skipped. These checks are not atomic with removal, so concurrent Docker activity can still race with the command.

Set the default worker count in `yas.yaml` beside the executable:

```yaml
image_deletion:
  concurrency: 4
```

The value must be a positive integer and defaults to `4` when omitted or when the configuration file is absent. An explicit `--concurrency N` overrides the configured value for that invocation; use `--concurrency 1` for serial removal. A valid command-line override can replace a zero or negative configured value; malformed YAML or a value of the wrong type still fails to load. The actual worker count is the smaller of the selected concurrency and the number of matching references. Reports record the actual concurrency.

`--timeout` defaults to `2m` for inventory discovery and for each image-reference job. A job's timeout starts when its worker begins, excluding time waiting in the queue.

Removal always names the full matching `repository:tag`, never an image ID. The command supplies no `--force` and does not stop or remove containers. Nonmatching tags sharing the same image ID are not requested for deletion, and Docker retains image data still referenced elsewhere. Removing a tagged reference can therefore untag an image without reclaiming its layers. [Docker tag and image removal behavior](https://docs.docker.com/reference/cli/docker/image/rm/)

Results are `deleted`, `skipped`, `planned`, or `failed`, one per matching reference. Other jobs continue after an individual failure; any failure returns exit code `1`. Final results show successful deletions first, then failures, already-absent skips, and planned work, preserving sorted inventory order within each group. JSON results include `image` (the full reference), `image_id`, `project` (the repository), and `tag`, plus the outcome and failure details. A batch HTML report is saved under the working directory's `reports/` folder; use `--report PATH` to choose a new file or `--no-report` to disable it. These output paths follow the normal working-directory rules.

## Docker builds

### Build one image

From a Git tag:

```bash
yas build one \
  --project my-group/service-a \
  --tag v1.2.0 \
  --image service-a:1.2.0
```

From a commit:

```bash
yas build one \
  --project my-group/service-a \
  --commit 0123456789abcdef0123456789abcdef01234567 \
  --image service-a:1.2.0
```

Builds require exactly one source: `--tag` or `--commit`. Here **`--tag` is the source Git tag**, and **`--image` is the output Docker image name**. Explicit output image overrides must include a tag, such as `service-a:1.2.0` or `registry.example.com/team/service-a:1.2.0`.

For a service in a subdirectory:

```bash
yas build one \
  --project my-group/platform \
  --tag v1.2.0 \
  --context services/api \
  --dockerfile Dockerfile.release \
  --image platform-api:1.2.0 \
  --build-arg APP_VERSION=1.2.0
```

`context` is relative to the repository root. `dockerfile` is relative to the selected context. In this example, the source Dockerfile is `services/api/Dockerfile.release`. Paths must stay inside the selected repository/context and use forward slashes.

Every file needed by the Dockerfile must be available in the context. If your Dockerfile needs files from multiple repository directories, select a sufficiently broad context, such as `.`, and set the Dockerfile path within it.

### Build image and context overrides

The build configuration examples and local config omit `image` and `context`. Defaults are repository-name:runtime-tag (or resolved commit SHA for a single commit build), and context `.` (repository root). Choose overrides per invocation:

```bash
# Single repository:
yas build one --project group/service --tag v1 --image custom-service:test --context services/api --non-interactive
# Shared batch context and an image override for one selected project:
yas build batch --group my-group --tag v1 --context services/api --image my-group/service=custom-service:test --non-interactive
```

On `build one`, `--image` takes one image name with a Docker tag. On `build batch`, repeat `--image PROJECT=NAME:TAG` for each selected project to override; project identifiers must exactly match the config entries, and unselected/unknown projects or duplicate override keys are errors. Other selected projects use generated defaults. The selected image prefix also applies to these overrides.

Interactive single builds ask for an optional image override and context; Enter accepts the defaults. Interactive batches ask once for the shared context and automatically name every image from its repository and source tag/commit; they never prompt for individual image names. Only explicit batch `--image PROJECT=NAME:TAG` flags override those generated names; legacy configured image values are ignored. Explicit command-line overrides bypass their corresponding prompts. `--context` applies to all selected batch entries; if their layouts differ, run separate batches using `--only`. Non-interactive builds use defaults automatically when these options are omitted. Dockerfile paths remain relative to the selected context.

### Default Docker image names

`--image` and per-entry `image` are optional. When omitted, yas uses the repository's final path component (lowercased) as the image repository name, not the group path or a display name containing spaces. Numeric project IDs are resolved through GitLab to get that repository slug.

- `group/dummy-1` from Git tag `v1.2.0` becomes `dummy-1:v1.2.0`.
- A commit build uses its resolved full SHA as the Docker tag: `dummy-1:<full-sha>`.
- A selected image prefix is prepended, for example `registry.example.com/team/dummy-1:v1.2.0`.
- Explicit command-line or interactive image overrides replace the generated name.

```bash
yas build one --project group/dummy-1 --tag v1.2.0 --non-interactive
yas build one --project group/dummy-1 --commit f63850b7 --image-prefix registry.example.com/team --non-interactive
```

The interactive image prompt accepts Enter to use the default, or a custom image name with an explicit Docker tag. In batch configs, simply omit `image` to use the same naming rules. Use command-line flags or interactive prompts for overrides. If a Git tag cannot be used as a Docker tag (for example `release/v1` contains `/`), provide an explicit valid image override such as `dummy-1:release-v1`.

Every final output image name is reserved once per batch. If two repositories generate the same name/tag, one job claims that target and another fails rather than overwriting it; assign distinct image overrides for repositories with identical names. Images and resolved defaults appear in progress and final results.

### Choose an output image prefix

An image prefix is the registry hostname plus optional repository namespace, such as `registry.gitlab.stelabs.com/registry/container-images`. Configure choices under `building.image_prefixes`:

```yaml
building:
  image_prefixes:
    - registry.gitlab.stelabs.com/registry/container-images
    - localhost:5000/testing
```

The single-image interactive flow offers these options before asking for the image name. Selecting the first prefix and entering `my-service:v1.2.0` produces `registry.gitlab.stelabs.com/registry/container-images/my-service:v1.2.0`. A **Skip** choice keeps the name exactly as supplied. An empty/omitted list skips the menu. An explicit `--image` on `build one` bypasses the optional menu; use `--image-prefix` if you want it prefixed.

Batch builds offer the prefix menu once after group selection and apply the choice to every selected entry's configured image name. Prefixes never alter GitLab project paths or source refs. Fully specified non-interactive commands retain their image names unless an explicit prefix flag is provided.

```bash
yas build one --project group/my-service --tag v1.2.0 --image my-service:v1.2.0 --image-prefix registry.gitlab.stelabs.com/registry/container-images --non-interactive
yas build batch --tag v1.2.0 --group my-group --image-prefix registry.gitlab.stelabs.com/registry/container-images --non-interactive
yas build batch --tag v1.2.0 --all-groups --no-image-prefix --non-interactive
```

`--image-prefix` and `--no-image-prefix` are mutually exclusive and work on both build commands. Explicit prefix flags can name a valid prefix outside the list. Prefixes contain no URL scheme or image tag; a trailing slash is accepted. An image already starting with the selected prefix is left unchanged. A fully qualified image using a different registry is rejected rather than having a second registry prepended; choose Skip/`--no-image-prefix` or change that entry to a relative image name. A relative name can include additional namespaces, for example `team/service:v1`. Duplicate final output names are checked after prefixing. Progress and final results display the final image names.

This sets local image names only and does not push images. If you enable `--save`, the saved image retains the selected prefix when loaded again.

### Build a configured list

Choose one source Git tag per batch using `--tag`, or enter it once when prompted after group selection. The shared tag is resolved separately in every selected repository; missing tags fail only the affected job. There is no default source tag. Non-interactive batches require `--tag`.

```bash
yas build batch --group my-group --tag v1.2.0 --concurrency 4 --non-interactive
yas build batch --tag v1.2.0  # choose group, enter source tag, then choose image prefix
```

Build configs need only project paths and optional image/build settings. Remove per-entry `source` blocks; the examples and local config no longer include them. Older `source` entries are still parsed for compatibility, but the explicitly selected runtime batch tag takes precedence over them, including pinned commits. To build a specific commit, use `build one --commit`. Generated image names use the selected runtime tag; explicit runtime image overrides still control output naming.


```bash
yas build batch --tag v1.2.0
yas build batch --tag v1.2.0 --concurrency 3
yas build batch --tag v1.2.0 --only my-group/service-a
yas build batch --tag v1.2.0 --no-cache --pull
```

Only `building.repositories` is used. The shared source comes from runtime `--tag` or the tag prompt. Output names default to repository-name:runtime-tag, with optional command-line or interactive image overrides. Batch builds do not accept a shared `--commit`; per-project output overrides use repeatable `--image PROJECT=NAME:TAG`.

Both build commands accept:

| Flag | Meaning |
| --- | --- |
| `--context PATH` | Repository directory used as the build context |
| `--dockerfile PATH` | Dockerfile relative to that context |
| `--build-arg KEY=VALUE` | Build argument; repeatable, with later values winning for the same key |
| `--no-cache[=true\|false]` | Disable or enable Docker build-cache reuse |
| `--pull[=true\|false]` | Control refreshing referenced base images |
| `--overwrite-images[=true\|false]` | Build over an existing exact local image name/tag; default `true`; `false` reuses that image |
| `--save[=true\|false]` | Save each built or reused image as a Docker `.tar` archive; default `false` |
| `--save-dir PATH` | Parent directory for image archive batches; default `images/` under the working directory; does not enable saving by itself |

On batch builds, explicit build flags apply to every selected entry. Build arguments are ordinary build configuration, not a mechanism for supplying secrets.

### Reuse existing local images

`--overwrite-images` defaults to `true`, preserving the normal build behavior. Set it to `false` to reuse a local image when its complete repository name and tag exactly match the final output name, including any registry or namespace prefix:

```bash
yas build one --project my-group/service-a --tag v1.2.0 --overwrite-images=false
yas build batch --tag v1.2.0 --overwrite-images=false
```

The Git source reference is still resolved. If the local image exists, the job skips source-archive download and Docker build and records the reused image's full `image_id`. Matching checks the local name/tag only; it does not verify that the image contents correspond to the selected commit. If no matching image exists, the job builds normally.

Interactive builds ask once per invocation, after the save prompt, `Overwrite local images with the exact same name and tag? [Y/n]`. Enter or `yes` keeps overwriting enabled. An explicit `--overwrite-images` or `--overwrite-images=false` bypasses this prompt. This is a command-line setting, with no configuration-file field.

With `--dry-run --overwrite-images=false`, Docker is not invoked to check local image existence. The result describes the conditional plan: reuse the exact image if present, otherwise build it.

### Save built or reused images

Use `--save` on either build command to run `docker save` after a successful build or reuse of an existing image:

```bash
yas build one --project my-group/service-a --tag v1.2.0 --save
yas build batch --tag v1.2.0 --overwrite-images=false --save --save-dir ./release-images
# Load a saved archive into another Docker daemon:
docker load --input /path/to/release-images/20261125T093000.123456789Z/service-a_v1.2.0.tar
```

Interactive builds ask once, after the other build prompts, `Save built images as .tar files after build? [y/N]`. Enter or `no` leaves saving disabled. An explicit `--save` or `--save=false` bypasses this prompt. Non-interactive builds save only when `--save` is enabled; `--save-dir` selects the destination without enabling saves. Relative save directories are resolved from the configured working directory.

Each build invocation gets one unique archive batch ID based on UTC time, in the form `YYYYMMDDTHHMMSS.nnnnnnnnnZ`. All its saved images go into that subdirectory under `--save-dir`, including for a single-image build. Repeated runs use different subdirectories; the default layout within the working directory is:

```text
images/
  20261125T093000.123456789Z/
    service-a_v1.2.0.tar
    service-b_v1.2.0.tar
  20261125T093005.987654321Z/
    service-a_v1.2.0.tar
    service-b_v1.2.0.tar
```

Archive filenames follow the application's portable `<image>_<tag>.tar` convention. The image component is the final repository basename, excluding any registry or namespace; for example `registry.example.com/team/service-a:v1.2.0` becomes `service-a_v1.2.0.tar`. The filenames have no random suffix; Docker itself does not mandate a `.tar` filename convention. Image tags, including registry and namespace prefixes, are retained inside the archive for `docker load`.

The batch directory is created only when the first built or reused image reaches the save step, so disabled saves, dry runs, and runs where every job fails before saving create no archive directory. Missing parent directories are created as needed, and existing files are never overwritten. Two selected images that map to the same archive filename cause one job to fail before its Docker build; choose distinct image basenames or tags to resolve the collision. Saving does not remove the image from Docker or push it to a registry. The default `./images/` directory is ignored by Git in this repository.

Each save runs within its repository job's existing timeout and concurrency slot. Failed builds do not attempt a save. A reused image is still exported when `--save` is enabled. If saving fails or is canceled, the incomplete archive is removed and the overall job fails, while the build or reuse outcome is recorded separately. YAS does not remove the image. Other batch jobs continue normally.

Text results include save status and archive paths. JSON adds `build_status`, `save_status`, `archive`, and `save_error` when applicable, plus `batch_id` and the absolute `archive_directory` once the batch directory exists. Batch HTML reports show the archive batch ID and directory, build and save outcomes separately, save totals, archive paths, and save errors. A successful requested build-and-save workflow retains overall status `built`. Reuse records `build_status: skipped` and overall status `skipped`, including when its requested export succeeds with `save_status: saved`. An export failure records overall status `failed` and `save_status: failed`, while preserving `build_status: skipped` for the reused image.

`--dry-run --save` marks the build and save as planned without invoking Docker, creating the archive directory, or writing archives. Source resolution still contacts GitLab as described under dry runs.

### Source downloads and build environment

The application resolves the supplied commit or Git tag to a full commit SHA. When a build is required, it requests that SHA's GitLab source archive and builds from a temporary directory. A subdirectory context requests only that repository subdirectory. No repository history is cloned, and no `.git` directory is supplied. Temporary source files are removed after success, failure, or cancellation.

Docker reads `.dockerignore` from the selected build context according to its normal rules. These rules affect what Docker receives; they do not filter the files downloaded in the GitLab archive.

Builds use the `docker build` command and inherit your Docker configuration, environment, current Docker context, registry credentials, and daemon settings. The image is loaded into that daemon's image store. The application does not push images to a registry, even when the image name includes a registry hostname.

Source/archive limitations:

- Builds that need Git history or run commands such as `git describe` cannot obtain that information from this source snapshot. Supply required version information through build arguments or adapt the Dockerfile.
- Git submodules are unsupported and are not fetched. A `.gitmodules` file in the selected context causes the build to fail with an explanation.
- Archive requests explicitly include Git LFS blobs. Their availability still depends on the GitLab repository and server.
- Archives are limited to 1 GiB compressed, 2 GiB expanded tar data including metadata/padding, 1 GiB per file, and 100,000 archive entries. Unsupported hard links/special files and unsafe archive paths are rejected. Source symlinks must resolve to existing files or directories inside the selected context; broken, cyclic, or escaping links are rejected.
- A Git tag is resolved once per job. If someone moves it between separate runs, the next run can select a different commit. A configured commit SHA pins the source across runs; Docker dependencies and base images can still change independently.

GitLab imposes archive and API rate limits. Concurrency is a maximum number of active jobs, not a guarantee of request throughput. Read requests retry transient connection failures and selected temporary HTTP errors, including `429`, while respecting `Retry-After` and the job deadline. See [GitLab source archives](https://docs.gitlab.com/api/repositories/#retrieve-file-archive-from-a-repository).

## Scan changes for release notes

`yas release scan` reads `release.repositories` in `yas.yaml` beside the executable, collects commits reachable from the target release that are absent from the baseline history, and writes an editable YAML release-notes draft for human completion. It makes no Git changes, creates no tags, and does not invoke Docker.

Configure the components to include in release notes:

```yaml
release:
  concurrency: 8
  timeout: 2m
  repositories:
    - project: my-group/service-a
    - project: my-group/service-b
    - project: my-group/subgroup/service-c
```

This list is required for release scanning and is independent of the other operation settings. An omitted or empty `release.repositories` produces a clear error; there is no repository-list selection prompt or fallback to another list.

```bash
# Collect commits added since the baseline release tag:
yas release scan --from 2.2.7 --to 2.2.8
# Detect each repository's previous stable version automatically:
yas release scan --to 2.2.8 --previous --group my-group
# Select an individual configured component:
yas release scan --only my-group/service-a --from 2.2.7 --to 2.2.8
# Draft an untagged release from the current branch tip:
yas release scan --from 2.2.7 --to-branch release/2.2 --version 2.2.8 --output drafts/release-2.2.8.yaml
# Prefill the draft's deployment environment and planned release time:
yas release scan --from 2.2.7 --to 2.2.8 \
  --environment Staging --release-date-time '2026-11-28T20:00:00+08:00'
```

Choose exactly one target: `--to TAG`, `--to-branch BRANCH`, or `--to-commit SHA`. An explicit `--from TAG` selects the baseline release tag. `--from` and `--previous` are mutually exclusive. `--version` sets the draft's release label without changing the scanned revisions; by default the label comes from the target tag, branch, or commit. Branch and commit targets support drafts before a release tag exists and require an explicit `--from`.

The generated draft's `release.environment` and `release.date_time` start as empty strings for manual completion. `--environment` optionally supplies free text such as `Staging` or `Prod`; `--release-date-time` supplies an RFC3339 timestamp with a time zone. A blank release time is allowed, and scan timestamps are never substituted for the planned release time. New scans omit the legacy `release.date` field; older drafts can retain it for HTML date fallback.

With `--previous`, the target must be an existing stable semantic-version tag such as `2.2.8` or `v2.2.8`. Each repository independently selects its greatest existing lower stable version in the same major/minor series. A previous `2.2.7` can be selected for `2.2.8`; `2.1.9`, `2.3.0`, and prerelease tags are excluded. Optional `v` prefixes are supported. Missing previous versions or ambiguous tags for the same version fail that component rather than guessing.

`--group`, `--all-groups`, and repeatable `--only PROJECT` select components from `release.repositories`. Interactive group choices come from those project paths. A group matches the exact full namespace, excluding nested subgroups and similarly named groups. Selection happens before GitLab requests, so unselected repositories are not scanned. `--concurrency` and `--timeout` override `release.concurrency` and `release.timeout`, which default to `8` and `2m`.

In an interactive terminal, omitted source and output choices are prompted for after repository selection. The root `yas` operation menu also offers release scanning. Non-interactive scans require a target and either `--from` or `--previous`. The default output is `release-notes/yaml/release-notes-<version>.yaml` under the working directory; `--output` accepts a new `.yaml` or `.yml` path and creates missing parent directories. Explicit relative paths start from the working directory, and absolute paths are honored. Existing files are never overwritten, and the destination is reserved before scanning. The file uses permissions `0600`. Existing drafts are not moved automatically; files outside the default YAML folder can be selected manually when rendering or supplied through `--input`.

The YAML document contains:

- `schema_version` and editable `release` metadata, including blank summary/environment/date-time fields and `draft: true`.
- `scan` timestamps, execution settings, and changed/unchanged/failed totals.
- A top-level `changes` list with one blank starter for manually written release-wide changes.
- A top-level `authors` list immediately after `changes`, grouping each person's editable commits across all repositories. Each commit appears once and includes its repository `project`, title/message, full SHA, link, and editable fields; the author is recorded on the parent group only.
- Ordered `components` containing only repositories with new commits. These retain repository provenance such as status, baseline/target references, pinned SHAs, and duration, without repeating commit lists.
- A compact `scan_results` list immediately after `components`, recording other repositories as `unchanged` or `failed`, with an error for failures. These entries contain no empty commit lists, pinned ranges, or durations.
- Empty `upgrade_notes` and `known_issues` sections for editorial input.

New drafts include this actual starter item:

```yaml
changes:
  - id: 1
    description: ""
    breaking: false
    breaking_notes: ""
    change_request: null
    incident: null
```

Fill its description, or copy it and assign each additional change a unique positive ID. Before rendering, complete every description or remove unused starters; use `changes: []` when there are no release-wide changes to describe. Blank descriptions remain validation errors. High-level changes, external identifiers, and breaking notes are not inferred automatically.

Review and edit commit information under `authors[].commits[]`. Each entry starts with an optional change link and blank commit remarks:

```yaml
change_id: null
remarks: ""
```

Author groups are sorted alphabetically using case-insensitive names, with the exact name breaking ties. Exact names remain separate identities rather than being normalized or merged; missing or blank authors are grouped last. Within each author group, commits are sorted by full repository path while preserving their original order within each repository.

`null` means unassigned. Define each release-wide change once, including its change-request and incident identifiers when relevant, then set `change_id` on its related author-grouped commits. One change can cover many commits across repositories:

```yaml
changes:
  - id: 1
    description: Fix duplicate REST API request bug
    breaking: true
    breaking_notes: "Clients must send an idempotency key. Update API clients before deployment."
    change_request: 256
    incident: 128
authors:
  - author: Alice
    commits:
      - project: my-group/api
        sha: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
        title: Deduplicate API requests
        change_id: 1
        remarks: "Restores checkout after payment failures."
      - project: my-group/web
        sha: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
        title: Prevent duplicate request submission
        change_id: 1
components:
  - project: my-group/api
    status: changed
  - project: my-group/web
    status: changed
scan_results:
  - project: my-group/no-new-commits
    status: unchanged
  - project: my-group/unavailable
    status: failed
    error: Baseline tag could not be read.
```

`change_id` references the stable positive `id`, not the change's position in the list. Each commit currently links to at most one change. Change IDs must be unique positive integers, descriptions must be nonblank, and every non-null reference must identify a defined change; invalid definitions or dangling references stop rendering. `change_request` and `incident` belong to the release-wide change. New commit output contains `change_id` and `remarks`, without duplicated event identifiers.

For a breaking change, use `breaking_notes` to explain the impact, required action, or migration. The HTML Changes section shows these notes only when `breaking: true`, and displays a missing-notes notice if they are blank. Change-request and incident tags appear with the change definition; commit cards keep their author tag without repeating Change, Change Request, or Incident badges.

Existing `schema_version: 1` drafts remain supported, including older files with repository-local `components[].commits[]` lists or unchanged/failed repositories inside `components`. The reader normalizes the supported layouts for the existing HTML renderer without rewriting the input. The old commit key `change` is accepted as an input alias for `change_id`; supplying both keys is rejected. Legacy commit-level event identifiers migrate onto a linked change when consistent, and conflicting values are errors. Unlinked legacy identifiers remain supported for older-file grouping, but new scans do not emit them. For new edits, put event identifiers on the change definition and use `change_id` under `authors[].commits[]`.

Complete release-wide descriptions under `changes` and commit details under `authors[].commits[]`, keeping project paths, SHAs, and links for provenance. Add the release summary, upgrade instructions, and known issues before publishing.

References are resolved once per component, then GitLab's paginated commit listing is read for the pinned `BASELINE_SHA..TARGET_SHA` range. Every page is collected before a successful result is reported. A component is `changed` when this range contains new commits and `unchanged` when it contains none, even if the endpoint SHAs differ. This scan retrieves commit metadata and does not request file diffs.

A missing/inaccessible tag, denied request, timed-out listing, or incomplete pagination is a failed scan. New YAML saves commit entries under `authors`, changed-repository metadata under `components`, and compact unchanged/failed outcomes under `scan_results`, keeping absence of new commits distinct from incomplete checks. Any repository failure returns exit code `1`. Validation errors before scanning do not create a draft.

`--format text|json` controls the terminal summary. Both formats include every repository outcome, showing `changed` results first, then failures, then unchanged repositories. Original selection order is preserved within each group. JSON retains the full repository objects with scan metadata and commit lists; author grouping and the compact split apply only to saved YAML. Summary sorting does not reorder the saved draft, author reviews, or release-note content. Totals and failure exit codes still cover every checked repository. The YAML output path is announced on stderr, including with `--no-progress`. Release scans do not create the batch HTML operation report. `--dry-run` is rejected because scanning already performs read-only GitLab requests and writes the requested draft.

## Render release notes as HTML

After completing the editable YAML, generate one standalone HTML document per selected file:

```bash
# Interactively select recent drafts from release-notes/yaml/:
yas release render
# Render one explicit input to release-notes/html/release-notes-2.2.8.html:
yas release render --input release-notes/yaml/release-notes-2.2.8.yaml
# Render several files into a shared output folder:
yas release render \
  --input release-notes/yaml/release-notes-2.2.8.yaml \
  --input release-notes/yaml/release-notes-2.2.9.yaml \
  --output-dir releases/html --group-by change --non-interactive
# A single file can use a custom HTML filename:
yas release render --input /archive/release.yaml --output releases/custom.html
```

Without `--input`, an interactive terminal shows a checkbox picker for the latest ten drafts in the working directory's `release-notes/yaml/` folder. Use **Up/Down** to move, **Space** to toggle a file, and **Enter** to confirm. No files are preselected. Discovery includes only direct regular `.yaml`/`.yml` files, excludes symlinks and nested folders, and sorts by modification time newest first, with filename as the tie-breaker. Candidates are parsed after selection, so invalid YAML may appear in the list and then be reported as a per-file failure.

The picker also has a manual-path row that adds one path to the checked files; duplicate selections are removed. A relative manually entered filename starts from `release-notes/yaml/`, and an absolute path can select a file elsewhere. If the draft folder is missing, empty, or unreadable, the command explains this and falls back to manual entry.

Explicit `--input` is repeatable and preserves command-line path semantics: relative paths start from the configured working directory, and absolute paths are honored. Non-interactive rendering requires at least one `--input`.

Rendering needs no GitLab settings, token, Docker, or network connection. It reads `yas.yaml` beside the executable if present to resolve the artifact directory; invalid YAML is an error. Each selected YAML produces its own HTML document, without merging releases or rewriting the inputs. Each document includes its release-wide changes, completed commit information, identifiers, remarks, and release metadata. Repository coverage and incomplete-scan warnings include both `components` and `scan_results`, as well as repositories stored in the older mixed format. The header displays the environment and planned release date/time; legacy `release.date` provides date fallback when `date_time` is blank. The changes overview includes definitions without linked commits, and `breaking: true` displays a breaking-change badge. It displays the input's `release.draft` value as provided; rendering does not clear that flag.

Open the HTML in a browser to read it offline or print it. A dropdown switches between all six views without generating another file. `--group-by` selects the initial view and defaults to `repository`:

| Grouping | Commits grouped by |
| --- | --- |
| `repository` | Component project |
| `change-request` | The linked change's numeric `change_request` identifier |
| `incident` | The linked change's numeric `incident` identifier |
| `remarks` | Exact `remarks` string, including case and leading/trailing whitespace |
| `author` | Commit author |
| `change` | Release-wide change ID, combining linked commits across repositories |

Commits without a change assignment remain visible in an unassigned bucket. Change grouping uses the change ID, so distinct changes with the same description remain separate. Missing external identifiers, remarks, and authors also have explicit buckets. In every HTML grouping, commits are sorted alphabetically by full repository path while retaining their input order within each repository. Remarks are not trimmed, case-folded, or otherwise normalized when grouping.

The default output folder is `release-notes/html/` under the working directory. Each output uses its input's basename with a `.html` extension: `/archive/release.yaml` produces `<working-directory>/release-notes/html/release.html`. `--output-dir PATH` selects a shared output folder; a relative folder starts from the working directory, and an absolute folder is honored. `--output PATH` selects a filename for a single input only and is mutually exclusive with `--output-dir`. Existing files are never overwritten, and new HTML files use permissions `0600`.

Interactive rendering asks for the grouping once and applies it to all selected files. **Change** is option `6`, with the original five grouping choices retaining their numbers. A single input retains the HTML-filename prompt; multiple inputs receive one shared output-folder prompt. Enter accepts the respective default. Supplying `--output-dir` skips output prompting. The root `yas` menu also offers **Generate HTML release notes** and can be opened without configuration.

Rendering continues after individual read/parse failures or existing output files, preserving successful documents and returning exit code `1` when any input fails. If selected inputs would create the same output basename, all colliding selections fail before writing their HTML files; other inputs still proceed. Multi-file text and JSON summaries list successfully `rendered` files first, then failures, preserving original input-selection order within each group. JSON is an array of per-file results including input/output paths, status, error, and release counts/metadata. A single input keeps the existing JSON summary object. This summary ordering does not change the contents or ordering within each release document.

## YAML configuration

```yaml
version: 1
working_directory: ""

reports:
  auto_open: false

gitlab:
  url: https://gitlab.com
  token: "your-gitlab-access-token"

repo_list:
  concurrency: 8

tagging:
  concurrency: 8
  timeout: 2m
  repositories:
    - project: my-group/service-a
    - project: my-group/subgroup/service-b
      message: Hotfix release

building:
  concurrency: 2
  timeout: 30m
  defaults:
    dockerfile: Dockerfile
    no_cache: false
    pull: false
  repositories:
    - project: my-group/service-a
    - project: my-group/subgroup/service-c

image_deletion:
  concurrency: 4

release:
  concurrency: 8
  timeout: 2m
  repositories:
    - project: my-group/service-a
    - project: my-group/service-d
```

The lists are independent: this example tags services A and B, builds services A and C, and scans release changes for services A and D. Lists for unused operations may be empty. Running an operation with an empty applicable repository list fails clearly.

### Fields and defaults

| Field | Default / behavior |
| --- | --- |
| `version` | Required; must be `1` |
| `working_directory` | Artifact directory; omitted, empty, or `null` uses the resolved executable's directory; relative values start there; configuration always stays beside the executable |
| `reports.auto_open` | `false`; opt in to opening successfully saved batch reports with the system's default HTML handler |
| `gitlab.url` | `https://gitlab.com` |
| `gitlab.insecure_skip_verify` | `false`; enable explicitly to skip GitLab TLS certificate verification |
| `gitlab.token` | Optional access token stored directly in the config; takes precedence over environment authentication |
| `gitlab.groups` | Group/subgroup paths offered by single-repository prompts and required for `yas repo list`; defaults to an empty list |
| `gitlab.token_env` | `GITLAB_TOKEN`; used when `token` is empty or `--token-env` is supplied |
| `repo_list.concurrency` | `8`; positive goroutine worker count for repository/tag checks; overridden by `--concurrency` |
| `tagging.concurrency` | `8`; must be positive |
| `tagging.timeout` | `2m`; positive time limit for each repository job |
| `tagging.defaults.tag` | Optional destination tag fallback for batch entries |
| `tagging.defaults.message` | Optional annotation fallback for new tags |
| `tagging.repositories[].project` | Required project ID or full namespace/project path |
| `tagging.repositories[].branch` | Removed. Choose the source at runtime with `--branch`, `--from-tag`, or the interactive menu |
| `tagging.repositories[].commit` | Optional full or abbreviated commit SHA. Checked for reachability with `--branch` and ignored with `--from-tag` |
| `tagging.repositories[].tag` | Entry's destination Git tag; otherwise use tagging default |
| `tagging.repositories[].message` | Entry's tag annotation; otherwise use tagging default |
| `building.image_prefixes` | Optional list of output registry/namespace prefixes; empty by default |
| `building.concurrency` | `2`; must be positive |
| `building.timeout` | `30m`; positive time limit for each repository job |
| `building.defaults.dockerfile` | `Dockerfile` within the context |
| `building.defaults.no_cache` | `false` |
| `building.defaults.pull` | `false` |
| `building.defaults.build_args` | Empty mapping |
| `building.repositories[].project` | Required project ID or full namespace/project path |
| `building.repositories[].source` | Not needed; legacy values are superseded by the required runtime batch tag |
| Build options on a repository entry | Override corresponding build defaults |
| `image_deletion.concurrency` | `4`; positive worker count for Docker image deletion; overridden by `--concurrency` |
| `release.concurrency` | `8`; must be positive |
| `release.timeout` | `2m`; positive time limit for each component scan |
| `release.repositories[].project` | Required project ID or full namespace/project path for release scanning |

YAML fields are checked strictly: unknown fields, duplicate YAML keys, and multiple documents are errors. Commit hashes must be hexadecimal (7–40 characters, or a full 64-character SHA), and references, image names, paths, and build-argument names are validated. Duplicate tagging destinations for the same configured project/tag and duplicate output image names are rejected before execution.

### Override precedence

For an applicable setting:

```text
Explicit command-line flag
  > repository entry
  > operation defaults in yas.yaml
  > built-in defaults
```


```bash
yas build batch --tag v1.2.0 --no-cache=false --pull=false
```

The `one` commands use the shared connection settings, operation timeouts, applicable build defaults, and default tag annotation. They do not inherit a project, source, destination Git tag, or output image from a batch entry. Project and source fields must be supplied through flags or interactive answers; an omitted output image uses the repository-based default. In particular, `tagging.defaults.tag` is a batch fallback, not the destination tag for `tag one`.

`config validate` checks the entire YAML configuration as written. An operation validates its applicable settings and selected effective entries before scheduling jobs. A missing/invalid setting in an unrelated repository list does not supply input to a `one` command.

## Shared flags

| Flag | Applies to / effect |
| --- | --- |
| `--gitlab-url URL` | Override the operation's GitLab server URL |
| `--token-env NAME` | Override the environment variable containing the token |
| `--timeout DURATION` | Override each repository job's time limit, such as `5m` or `1h` |
| `--dry-run` | Preview requested work without changing Git tags, building images, or deleting Docker image references |
| `--format text\|json` | Operation result format; default `text` |
| `--no-progress` | Hide live operation progress; Docker logs and final results remain |
| `--non-interactive` | Error on missing required inputs instead of prompting |
| `--concurrency N` | Batch commands, release scans, and repository listing; maximum simultaneous jobs; overrides Docker image deletion's configured default (`4` when unset) |
| `--only PROJECT` | GitLab batch commands and release scans; repeatable selection from that operation's configured list |
| `--report PATH` | Batch commands and `repo list`; save the HTML report to a new `.html` file at this path |
| `--no-report` | Batch commands and `repo list`; disable saving and opening the report |
| `--open-report[=BOOL]` | Batch commands and `repo list`; override `reports.auto_open` to open saved reports (`false` disables it) |
| `--no-open-report[=BOOL]` | Batch commands and `repo list`; suppress automatic opening (`false` enables it) |
| `--name NAME` | Docker image deletion only; select an exact basename or full repository path |
| `--yes` | Docker image deletion only; approve the previewed removals without a confirmation prompt |

Run `yas repo list --help`, `yas tag one --help`, `yas tag batch --help`, `yas build one --help`, `yas build batch --help`, `yas image delete batch --help`, or `yas release scan --help` for command-specific flags. Configuration commands validate or write the fixed file; connection overrides and execution flags apply to their respective operation commands.

## Live progress

Tagging, tag deletion, and Docker builds display live timestamped progress on stderr by default, for interactive flows and fully specified commands alike. Each event identifies the job number, operation, repository, and target tag/image. START and STEP events show source resolution, branch validation, tag checks, archive download/extraction, and Docker execution as applicable. DONE events report the actual result and elapsed time, including skipped/failed/planned operations. Every event includes active-job and completed-job counts. Docker output remains labeled by repository and image.

For example, this illustrative output shows two jobs overlapping (actual timing and order vary):

```text
Running 3 job(s), concurrency=2 (maximum simultaneous jobs).
[14:03:00.001] job 1/3 [tag group/a -> v1] START resolving source commit | active=1 completed=0/3
[14:03:00.002] job 2/3 [tag group/b -> v1] START resolving source commit | active=2 completed=0/3
[14:03:00.140] job 2/3 [tag group/b -> v1] DONE created (138ms) | active=1 completed=1/3
[14:03:00.141] job 3/3 [tag group/c -> v1] START resolving source commit | active=2 completed=1/3
```

Concurrency is the maximum number of repository jobs; active jobs may be waiting for GitLab, downloading sources, or executing Docker. A single-repository command has one job. Progress is event-based, not a byte-level percentage or a guarantee that every active job is consuming CPU simultaneously. Dry runs show their actual checks and finish as planned/skipped/failed, not as completed writes or builds.

```bash
yas tag batch --branch release/1.2 --group my-group --concurrency 4
yas build batch --tag v1.2.0 --concurrency 2
# Suppress live operation events (Docker logs and final results remain):
yas tag batch --branch release/1.2 --no-progress
# JSON stdout stays separate from progress and Docker logs on stderr:
yas build batch --tag v1.2.0 --format json > results.json
```

Final text/JSON summaries and saved batch-report rows show successful outcomes first, then failures/incomplete results, absent/skipped outcomes, and planned work. Original configuration or inventory order is preserved within each group; live progress still follows actual execution order.

## Batch reports

`yas repo list`, `yas tag batch`, `yas tag delete batch`, `yas build batch`, and `yas image delete batch` automatically save a standalone HTML report in `reports/` under the configured working directory, including when selected jobs fail or the run is canceled. Each default filename contains the operation, a timestamp, and a unique suffix. Open the file in a browser to read, share, or print/save it as a PDF; it needs no internet connection or additional software to render beyond the browser. Single-repository commands do not create reports.

Each report includes:

- The operation, application version, GitLab server when applicable, and execution, dry-run, or read-only mode.
- Start and finish timestamps with time zones, total elapsed time, concurrency, and the per-job timeout.
- Total, passed, failed, skipped, and planned counts. Tagging from an existing tag also counts absent sources separately. Repository listings show checked, matched, absent, and failed counts.
- One row per selected job, grouped by outcome with successful results first and original selection order retained within each group. Rows show exact status, source reference, commit title beside the full resolved SHA when available, destination tag or image, duration, and failure details. A missing commit title is shown as unavailable and does not change the operation's outcome. Builds also show separate build/save outcomes, archive paths, and save errors when saving is requested. Docker image-deletion rows identify the image reference and snapshotted image ID.

`created`, `deleted`, and `built` count as **passed**. `skipped` and `planned` remain separate: a skipped main operation did not run, although a reused Docker image can still be exported when requested, and a planned dry-run job did not execute the operation. Dry-run reports describe the checks performed and do not prove that a later build or tag write will succeed. Reports contain result details rather than raw Docker logs, configuration contents, environment variables, command-line arguments, or build arguments.

```bash
# Save automatically in the working directory's reports/ folder:
yas build batch --tag v1.2.0
# Choose a new report file; missing parent directories are created:
yas tag batch --branch release/1.2 --report reports/release-1.2.html
# Keep JSON stdout for scripts while also saving the HTML report:
yas build batch --tag v1.2.0 --format json > results.json
# Disable the saved report for this invocation:
yas tag delete batch --tag old-release --no-report
```

`--report` accepts an absolute path or a path relative to the configured working directory and requires a `.html` extension. Existing files are never overwritten. `--report` and `--no-report` cannot be used together when reporting is disabled. The saved report path is printed to stderr, including with `--no-progress`, so text/JSON stdout retains its existing format.

Reports are saved without opening an application by default. To open them automatically with the operating system's default HTML handler/browser, add this to `yas.yaml` beside the executable:

```yaml
reports:
  auto_open: true
```

This setting applies to all five reporting commands listed above, including interactive and root-menu runs. Explicit `--open-report` or `--no-open-report` flags override it for one invocation:

```bash
yas build batch --tag v1.2.0 --open-report
yas tag batch --branch release/1.2 --no-open-report
```

`--open-report=false` disables opening; `--no-open-report=false` enables it. The two flag names are mutually exclusive whenever both are explicitly supplied, including with `false` values. `--no-report` suppresses both saving and opening even when the configuration enables automatic opening. An override that explicitly enables opening (`--open-report` or `--no-open-report=false`) cannot be combined with `--no-report=true`; `--open-report=false` can.

Opening happens only after a successful report save, including reports from failed or canceled batches. A failed save never opens a report. If the system launcher fails, a warning is written to stderr while the saved report, operation results, and original batch exit code are retained.

The report destination is reserved before jobs run; an unavailable destination stops execution before any repository operation starts. Configuration, validation, or prompt errors before execution do not create reports. Once jobs run, their results are saved before terminal output or the final failure is returned. A report-writing failure returns exit code `1` even if the repository operations succeeded; completed operations are not rolled back.

## Dry runs, results, and failures

```bash
yas tag batch --branch release/1.2 --dry-run
yas build batch --tag v1.2.0 --dry-run --format json
```

A dry run still requires the configured token and contacts GitLab. Tagging checks source existence, branch reachability where requested, and existing tag conflicts. Building resolves source refs but does not download archives, inspect Dockerfiles or build contexts remotely, contact Docker, or prove that a future build will succeed. A tagging dry run also cannot prove permission to create a new protected tag because it performs no write.

Operations report one result per selected job. Final terminal text, JSON summaries, and saved batch HTML reports use this order:

1. Successful results: `found`/MATCHED, `created`, `deleted`, `built`/PASS, release-scan `changed`, and HTML `rendered`.
2. Failed or incomplete results.
3. Absent, `skipped`, or `unchanged` results.
4. `planned` results.

Ordering is stable within each group: original configuration, inventory, or input-selection order is retained. Worker execution and live progress are unchanged. Release draft YAML and release-note content retain their existing author, change, and commit ordering. Results include the resolved commit SHA when available; JSON also contains operation/source/target fields, job duration, a `message` explaining confirmed outcomes, and an `error` for failures.

```bash
yas build batch --tag v1.2.0 --non-interactive --format json > results.json
```

JSON results go to standard output as an array. Prompts, errors, and labeled Docker logs go to standard error, keeping standard output usable for scripts. Text output includes a table and status totals.

For tag deletion, a missing-tag response is reported as `skipped` only after the repository is confirmed accessible; the explanation names the absent tag and repository. If verification fails after the initial tag lookup, the job is `failed` because absence cannot be confirmed, and no deletion was attempted. If verification fails after a deletion request returned `404`, the message states that the request was sent and its result is unconfirmed. A denial while looking up a tag is distinguished from a denial of the deletion request itself. Access denial can involve repository permissions, token permissions, or protected-tag rules; the error does not assume which rule caused it. Other unconfirmed write outcomes also preserve uncertainty instead of claiming that no change occurred. Failures before the build workflow begins mark the build as `not-run`; Docker command failures identify the image, command, and exit code and refer to the labeled Docker logs for details.

Jobs run through a bounded worker pool. A repository failure does not stop unrelated repositories, and a failed batch can have successful tags or images. There is no rollback. Re-running a tagging batch skips tags already pointing at the requested commit; by default, successful Docker builds can replace an existing local image tag.

The per-job timeout begins when a worker starts that job. It includes GitLab resolution, retry delays, source download/extraction, Docker builds, and requested image saves as applicable; queue waiting, configuration loading, and interactive prompts are outside this timeout. `Ctrl+C`/SIGINT and SIGTERM cancel outstanding work and running Docker commands. Already completed tags, images, and archives remain; temporary downloaded source and incomplete archives are cleaned up.

| Exit code | Meaning |
| --- | --- |
| `0` | All results were successful, skipped, confirmed absent, or planned |
| `1` | One or more operations failed, or an execution/output error occurred |
| `2` | Invalid/missing arguments, configuration, or credentials |

## Development and tests

```bash
go test -race ./...
go vet ./...
go build -o bin/yas ./cmd/yas
```

Tests exercise configuration parsing and precedence, GitLab API behavior with local HTTP servers, archive extraction and path/link checks, Docker argument construction using a test executable, and CLI execution/concurrency. Unit tests do not need a real GitLab token or a running Docker daemon. Testing against your GitLab server and Dockerfiles is still needed to verify project permissions and the actual build environment.
