# arch-zfs-builder

Builds `zfs-linux` and `zfs-utils` packages for the Arch Linux kernels (`linux`, `linux-lts`) as soon as Arch Linux
publishes a new kernel, and serves them as a pacman repository. It runs in Kubernetes, or on one machine with Docker,
and has a web UI for the kernels, the builds and their logs.

**Documentation: https://markusressel.github.io/arch-zfs-builder/** · **Demo of the web UI:
https://markusressel.github.io/arch-zfs-builder/demo/**

![Dashboard: upstream sync state and package catalog](docs/screenshots/dashboard.png)

<details>
<summary>More screenshots</summary>

**Install:** pacman setup with copyable snippets for the chosen kernel.

![Install page with the pacman.conf section and the install command](docs/screenshots/install.png)

**Builds:** build any kernel and OpenZFS version, follow running jobs and open their logs.

![Builds page with the build form and the job history](docs/screenshots/builds.png)

**Analytics:** what needs attention, health per kernel, build durations and a filterable list of builds.

![Analytics page](docs/screenshots/analytics.png)

</details>

## Quick start

Deploy the server in Kubernetes with the manifests in [`deploy/k8s/`](deploy/k8s/), see
[Deploy in Kubernetes](https://markusressel.github.io/arch-zfs-builder/getting-started/kubernetes/). Then add the
repository on each client:

```ini
[zfslocal]
SigLevel = Optional TrustAll
Server = https://zfs.example.com/$repo/$arch
```

```bash
sudo pacman -Syu zfs-linux zfs-utils
```

When the repository has no package for the newest kernel yet, a full upgrade fails on the kernel dependency of
`zfs-linux`. [Updating while ZFS is held back](https://markusressel.github.io/arch-zfs-builder/guides/held-back-updates/)
has the command for that case.

## Development

```bash
just install-ui && just build-ui   # once: the server embeds the web UI
just dev                           # server with builds in local Docker, UI with hot reload on :5173
go test ./... && just test-ui
just docs-serve                    # this documentation on http://localhost:8001
```

See [Development](https://markusressel.github.io/arch-zfs-builder/development/).

## Acknowledgements

This project started as a fork of [jbrodriguez/arch-zfs-docker](https://github.com/jbrodriguez/arch-zfs-docker) by
Juan B. Rodriguez, a Docker image that builds `zfs-linux-lts` and `zfs-utils`. It has since grown into its own
project and is no longer connected to that fork.

## License

```text
arch-zfs-builder
Copyright (C) 2024  Markus Ressel

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
```
